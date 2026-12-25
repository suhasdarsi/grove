package core

import "strings"

// A reference field takes what has one type: the tagged pages and blocks
// of it. Its definition names the type, in a line a person can type:
//
//	- Author:
//		- type: reference
//		- from: Person
//
// A value is an ordinary [[page]] or ((block id)) link, and the limit only
// guides what is offered: any other value stays as written. A type with no
// definition leaves the field to be used as text.

// typeWord is a type's name as a definition's line has it: plain, or
// written as a tag or a link.
func typeWord(s string) string {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "#"))
	if strings.HasPrefix(s, "[[") && strings.HasSuffix(s, "]]") && len(s) >= 4 {
		s = strings.TrimSpace(s[2 : len(s)-2])
	}
	return s
}

// refLinks splits a value that is nothing but [[page]] and ((block))
// links, separated by commas or spaces; false for any other. A page's
// name may hold commas, so only whole links are told apart.
func refLinks(value string) ([]string, bool) {
	var out []string
	s := strings.TrimSpace(value)
	for s != "" {
		end := "]]"
		switch {
		case strings.HasPrefix(s, "[["):
		case strings.HasPrefix(s, "(("):
			end = "))"
		default:
			return nil, false
		}
		name, rest, ok := strings.Cut(s[2:], end)
		if !ok || strings.TrimSpace(name) == "" || strings.ContainsAny(name, "\r\n[]") {
			return nil, false
		}
		out = append(out, s[:len(s)-len(rest)])
		if s = strings.TrimSpace(rest); strings.HasPrefix(s, ",") {
			if s = strings.TrimSpace(s[1:]); s == "" {
				return nil, false
			}
		}
	}
	return out, len(out) > 0
}

// BlockTitle is a tagged block's name: its first line without its tags.
func BlockTitle(b *Block) string {
	title := firstLineOf(b.Content)
	for _, tag := range BlockTags(b) {
		title, _ = RemoveTagText(title, tag)
	}
	return strings.TrimSpace(title)
}

// RefNames are the names a reference value is known by: each [[page]]'s,
// and the title of each ((block)) that block finds. A value that is not
// all links, or a block that is not found, is its own name.
func RefNames(value string, block func(id string) *Block) []string {
	links, ok := refLinks(value)
	if !ok {
		return []string{strings.TrimSpace(value)}
	}
	for i, link := range links {
		name := strings.TrimSpace(link[2 : len(link)-2])
		if strings.HasPrefix(link, "[[") {
			links[i] = name
		} else if b := block(name); b != nil {
			links[i] = BlockTitle(b)
		}
	}
	return links
}

// RefName is RefNames as one: what a reference value sorts and groups by.
func RefName(value string, block func(id string) *Block) string {
	return strings.Join(RefNames(value, block), ", ")
}

// MatchRef is MatchValue for a reference: a filter finds a value by the
// name of what it links to, or by any one of several.
func (f Field) MatchRef(actual, want, format string, block func(id string) *Block) bool {
	if f.MatchValue(actual, want, format) {
		return true
	}
	if strings.TrimSpace(actual) == "" {
		return false
	}
	name := RefName(want, block)
	for _, n := range append(RefNames(actual, block), RefName(actual, block)) {
		if SameFieldValue(n, name) {
			return true
		}
	}
	return false
}

// TypedPage is how the page called name is spelled, when it has the type
// typ itself. A type with no definition is none: the field is text then.
func (g *Graph) TypedPage(name, typ string) (string, bool) {
	def := g.ByLower[strings.ToLower(typ)]
	if def == nil || !def.HasFile || TemplateBlock(&Document{Blocks: def.Top}) == nil {
		return "", false
	}
	p := g.ByLower[strings.ToLower(strings.TrimSpace(name))]
	if p == nil || !p.HasFile || len(p.Top) == 0 || !p.Top[0].Pre || !hasTag(BlockTags(p.Top[0]), typ) {
		return "", false
	}
	return p.Name, true
}

// BlockByID finds the graph's blocks by id, reading them all the first
// time one is asked for.
func (g *Graph) BlockByID() func(id string) *Block {
	var ids map[string]*Block
	return func(id string) *Block {
		if ids == nil {
			ids = map[string]*Block{}
			for _, p := range g.Pages {
				walkBlocks(p.Top, nil, func(_ []int, b *Block) {
					if b.ID != "" && ids[b.ID] == nil {
						ids[b.ID] = b
					}
				})
			}
		}
		return ids[id]
	}
}
