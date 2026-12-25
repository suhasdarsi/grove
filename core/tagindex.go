package core

import (
	"sort"
	"strings"
)

// The graph's supertags, for the grove command: which pages and blocks
// have a tag, and their fields. The app keeps its own index (app/graph.go)
// and reads tags the same way.

// Tagged is a page or block that has a tag.
type Tagged struct {
	Page   string            `json:"page"`
	File   string            `json:"file"`
	Kind   string            `json:"kind"`           // "page" or "block"
	Text   string            `json:"text,omitempty"` // a block's first line
	Path   []int             `json:"path,omitempty"` // a block's path, as apply takes it
	Fields map[string]string `json:"fields"`         // the tag's fields: their values
}

// TagInfo is one tag of the graph.
type TagInfo struct {
	Name   string  `json:"name"`
	Fields []Field `json:"fields"`         // with their defaults
	Pages  int     `json:"pages"`          // pages that have it themselves
	Blocks int     `json:"blocks"`         // blocks that have it
	Icon   string  `json:"icon,omitempty"` // its page's icon (IconProperty), as written
	Color  string  `json:"color"`          // the colour it is drawn in (TagColor): its page's, else its default
	// Clash is the files that are all the tag's page ("A B.md",
	// "A%20B.md"), when more than one is: its fields, icon and colour are
	// then one file's of them, and writes to it are refused.
	Clash []string `json:"clash,omitempty"`
}

// BlockTags are a block's tags, in order, read as the app reads them
// (ScanTags over its text and its property values, but a supertag
// marker's); a page's header
// block has its tag line's. A live query's block ("#tag | Field =
// value") and a tag's definition block have none.
func BlockTags(b *Block) []string {
	if b.Pre {
		return PreHeader(b, nil).Tags
	}
	if IsTemplate(b) {
		return nil
	}
	if IsQuery(b.Content) {
		return nil
	}
	var tags []string
	add := func(name string) { tags = append(tags, name) }
	ScanTags(b.Content, add)
	for _, kv := range b.Properties {
		if !SupertagMarker(kv[0]) { // an icon's or colour's name is never a tag use
			ScanTags(kv[1], add)
		}
	}
	return tags
}

// IsQuery is whether a block's text is a live query: its first line a
// lone tag, a pipe, then the condition.
func IsQuery(content string) bool {
	line := strings.TrimSpace(firstLineOf(content))
	head, _, pipe := strings.Cut(line, "|")
	if !pipe {
		return false
	}
	toks, ok := tagTokens(strings.TrimSpace(head))
	return ok && len(toks) == 1
}

// BlockField is a block's value for a field: its "Name: value" child
// when a tag of the block defines Name (otherwise that child is text),
// else a property of that name; a page's, from its header (PreField).
func BlockField(b *Block, name string, defs Defs) (string, bool) {
	if b.Pre {
		return PreField(b, name, defs)
	}
	if HiddenProperty(name) {
		return "", false
	}
	template := IsTemplate(b) // a tag's definition: its children are the defaults
	if _, def := defined(BlockTags(b), defs, name); !def && !template {
		for _, kv := range b.Properties {
			if strings.EqualFold(kv[0], name) {
				return kv[1], true
			}
		}
		return "", false
	}
	for _, child := range b.Children {
		if f, ok := ReadField(firstLineOf(child.Content)); ok && strings.EqualFold(f.Name, name) {
			return f.Value, true
		}
	}
	for _, kv := range b.Properties {
		if strings.EqualFold(kv[0], name) {
			return kv[1], true
		}
	}
	return "", false
}

// MissingFields are the fields b's tags define that b has neither a line
// nor a property for: a view shows them as empty rows, writing nothing
// until one is filled. A page's header has its own (PreField).
func MissingFields(b *Block, defs Defs) []Field {
	if b.Pre {
		return nil
	}
	var have map[string]bool
	var out []Field
	for _, tag := range BlockTags(b) {
		for _, f := range defs(tag) {
			if have == nil {
				have = map[string]bool{}
				for _, child := range b.Children {
					if line, ok := ReadField(firstLineOf(child.Content)); ok {
						have[strings.ToLower(line.Name)] = true
					}
				}
				for _, kv := range b.Properties {
					have[strings.ToLower(kv[0])] = true
				}
			}
			if key := strings.ToLower(f.Name); !have[key] && !f.Legacy {
				have[key] = true
				out = append(out, f)
			}
		}
	}
	return out
}

// FieldsCheck reads tags' fields for a write: Fields is TagFields, and
// Err the first tag it was asked about whose page is two files
// (Unambiguous), whose fields would be one file's of the two. A write
// that read fields through it refuses with Err before anything is written.
type FieldsCheck struct {
	g   *Graph
	Err error
}

// CheckFields is a FieldsCheck on g.
func (g *Graph) CheckFields() *FieldsCheck { return &FieldsCheck{g: g} }

func (c *FieldsCheck) Fields(tag string) []Field {
	if c.Err == nil {
		c.Err = c.g.Unambiguous(tag)
	}
	return c.g.TagFields(tag)
}

// TagFields are the fields tag defines, with their defaults.
func (g *Graph) TagFields(tag string) []Field {
	var doc *Document
	if p := g.ByLower[strings.ToLower(tag)]; p != nil && p.HasFile {
		doc = &Document{Blocks: p.Top}
	}
	return TemplateFields(tag, doc)
}

// Tagged lists the pages and blocks that have tag, pages in file order.
func (g *Graph) Tagged(tag string) []Tagged {
	fields := g.TagFields(tag)
	var out []Tagged
	for _, p := range g.Pages {
		if !p.HasFile {
			continue
		}
		walkUses(p.Top, nil, func(path []int, b *Block) {
			if !hasTag(BlockTags(b), tag) {
				return
			}
			t := Tagged{Page: p.Name, File: p.File, Kind: "block", Fields: map[string]string{}}
			if b.Pre {
				t.Kind = "page"
			} else {
				t.Text, t.Path = firstLineOf(b.Content), path
			}
			for _, f := range fields {
				v, _ := BlockField(b, f.Name, g.TagFields)
				t.Fields[f.Name] = v
			}
			out = append(out, t)
		})
	}
	return out
}

// Tags lists every tag used or defined in the graph, by name.
func (g *Graph) Tags() []TagInfo {
	byKey := map[string]*TagInfo{}
	add := func(name string) *TagInfo {
		key := strings.ToLower(name)
		if byKey[key] == nil {
			byKey[key] = &TagInfo{Name: name}
		}
		return byKey[key]
	}
	for _, p := range g.Pages {
		if !p.HasFile {
			continue
		}
		if TemplateBlock(&Document{Blocks: p.Top}) != nil {
			add(p.Name)
		}
		walkUses(p.Top, nil, func(_ []int, b *Block) {
			seen := map[string]bool{}
			for _, t := range BlockTags(b) {
				if seen[strings.ToLower(t)] {
					continue
				}
				seen[strings.ToLower(t)] = true
				info := add(t)
				if b.Pre {
					info.Pages++
				} else {
					info.Blocks++
				}
			}
		})
	}
	out := make([]TagInfo, 0, len(byKey))
	for _, info := range byKey {
		if p := g.ByLower[strings.ToLower(info.Name)]; p != nil {
			info.Name = p.Name
		}
		info.Fields = g.TagFields(info.Name)
		info.Color = DefaultTagColor(info.Name)
		for _, p := range g.Clashes[strings.ToLower(info.Name)] {
			if !p.Journal {
				info.Clash = append(info.Clash, p.File)
			}
		}
		if p := g.ByLower[strings.ToLower(info.Name)]; p != nil && p.HasFile {
			doc := &Document{Blocks: p.Top}
			info.Icon = TagIcon(doc)
			info.Color = TagColor(doc, info.Name)
		}
		if info.Fields == nil {
			info.Fields = []Field{}
		}
		out = append(out, *info)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

func hasTag(tags []string, tag string) bool {
	for _, t := range tags {
		if strings.EqualFold(t, tag) {
			return true
		}
	}
	return false
}

// SameFieldValue is whether a field's value is the one asked for: the
// same text, ignoring case, spaces at the ends and [[ ]] around it.
func SameFieldValue(actual, want string) bool {
	norm := func(v string) string {
		v = strings.TrimSpace(v)
		if strings.HasPrefix(v, "[[") && strings.HasSuffix(v, "]]") {
			v = v[2 : len(v)-2]
		}
		return strings.TrimSpace(v)
	}
	return actual != "" && strings.EqualFold(norm(actual), norm(want))
}
