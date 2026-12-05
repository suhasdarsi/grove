package core

import (
	"strings"
	"unicode"
)

// Supertags: a tag that defines fields. A tag's page defines them in a
// block marked `supertag-template:: true`, one child "Name: default" each.
//
// A block carries a tag in its text ("Draft post #[[Blog Post]]") and its
// fields as child blocks ("Status: Draft").
//
// A page carries tags in its header, the text before its first bullet: a
// first line made only of tags, then its fields one a line in the same
// "Name: value" form, up to the first blank line:
//
//	#[[Blog Post]] #idea
//	Status: Draft
//	Published: [[2026-12-01]]
//
//	- The first block of the page
//
// A line there is a field only if one of the page's tags defines that
// name; any other line is the page's own text. Older `key:: value` page
// properties stay above the tags and are read as fields of the same name.

// TemplateMarker is the property marking a tag page's field definitions.
const TemplateMarker = "supertag-template"

// ActionItem is the built-in tag Today uses for carried tasks.
const ActionItem = "Action Item"

// builtinFields are the fields a built-in tag has even without a
// definition block.
var builtinFields = map[string][]string{"action item": {"Due", "Captured", "Source"}}

// Field is one "Name: value" line.
type Field struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// ReadField reads a "Name: value" line. Whether it is a field depends on
// the tags around it (see above); this only reads its shape.
func ReadField(line string) (Field, bool) {
	name, value, ok := strings.Cut(line, ":")
	name = strings.TrimSpace(name)
	if !ok || name == "" || strings.ContainsAny(name, "[]#\t") || strings.HasPrefix(value, ":") {
		return Field{}, false
	}
	return Field{Name: name, Value: strings.TrimSpace(value)}, true
}

// FieldLine writes a field as its line.
func FieldLine(f Field) string {
	if f.Value == "" {
		return f.Name + ":"
	}
	return f.Name + ": " + f.Value
}

// TagMarkdown writes a tag: #name, or #[[name]] when the name has
// characters a bare tag can't.
func TagMarkdown(name string) string {
	if name == "" || strings.ContainsFunc(name, func(r rune) bool { return !isTagRune(r) }) {
		return "#[[" + name + "]]"
	}
	return "#" + name
}

func isTagRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' || r == '/'
}

// TagLine reads a line made only of tags and spaces: the tags, or false
// for any other line (a "# Heading" is not one).
func TagLine(line string) ([]string, bool) {
	r := []rune(strings.TrimSpace(line))
	var tags []string
	for i := 0; i < len(r); {
		if r[i] == ' ' || r[i] == '\t' {
			i++
			continue
		}
		if r[i] != '#' || i+1 >= len(r) {
			return nil, false
		}
		var name string
		if i+2 < len(r) && r[i+1] == '[' && r[i+2] == '[' {
			end := strings.Index(string(r[i+3:]), "]]")
			if end < 0 {
				return nil, false
			}
			inner := []rune(string(r[i+3:])[:end])
			name = strings.TrimSpace(string(inner))
			i += 3 + len(inner) + 2
			if name == "" || strings.ContainsAny(name, "[]") {
				return nil, false
			}
		} else {
			j := i + 1
			for j < len(r) && isTagRune(r[j]) {
				j++
			}
			name = string(r[i+1 : j])
			i = j
			if name == "" {
				return nil, false
			}
		}
		if i < len(r) && r[i] != ' ' && r[i] != '\t' {
			return nil, false
		}
		tags = append(tags, name)
	}
	return tags, len(tags) > 0
}

// TemplateFields are the fields a tag page's definition block defines,
// with their defaults, plus a built-in tag's own. page may be nil.
func TemplateFields(tag string, page *Document) []Field {
	var fields []Field
	add := func(f Field) {
		for _, old := range fields {
			if strings.EqualFold(old.Name, f.Name) {
				return
			}
		}
		fields = append(fields, f)
	}
	if t := TemplateBlock(page); t != nil {
		for _, row := range t.Children {
			first, _, _ := strings.Cut(row.Content, "\n")
			if f, ok := ReadField(first); ok {
				add(f)
			}
		}
	}
	for _, name := range builtinFields[strings.ToLower(tag)] {
		add(Field{Name: name})
	}
	return fields
}

// TemplateBlock is a tag page's definition block, or nil.
func TemplateBlock(page *Document) *Block {
	if page == nil {
		return nil
	}
	for _, b := range page.Blocks {
		for _, kv := range b.Properties {
			if kv[0] == TemplateMarker && kv[1] == "true" {
				return b
			}
		}
	}
	return nil
}

// Header is a page's tags and the lines after them, as read from its
// header (see above).
type Header struct {
	Tags []string
	// Lines are the header's lines after the tag line, up to the first
	// blank one: the candidate fields. Rest is the header's text after
	// them (or all of it when there is no tag line).
	Lines []string
	Rest  string
}

// ReadHeader reads a page's header.
func ReadHeader(doc *Document) Header { return PreHeader(doc.Pre()) }

func readHeader(content string) Header {
	first, after, _ := strings.Cut(content, "\n")
	tags, ok := TagLine(first)
	if !ok {
		return Header{Rest: content}
	}
	h := Header{Tags: tags}
	lines := strings.Split(after, "\n")
	if after == "" {
		lines = nil
	}
	n := 0
	for n < len(lines) && strings.TrimSpace(lines[n]) != "" {
		n++
	}
	h.Lines = lines[:n]
	h.Rest = strings.Trim(strings.Join(lines[n:], "\n"), "\n")
	return h
}

func (h Header) content() string {
	var out []string
	if len(h.Tags) > 0 {
		var tags []string
		for _, t := range h.Tags {
			tags = append(tags, TagMarkdown(t))
		}
		out = append(out, strings.Join(tags, " "))
	}
	out = append(out, h.Lines...)
	text := strings.Join(out, "\n")
	if h.Rest != "" {
		if text != "" {
			text += "\n\n"
		}
		text += h.Rest
	}
	return text
}

// HeaderField is the page's value for name: its field line, else a
// property of that name. ok is false when it has neither.
func HeaderField(doc *Document, name string) (string, bool) {
	return PreField(doc.Pre(), name)
}

// PreField is HeaderField for the page's header block (nil for none).
func PreField(pre *Block, name string) (string, bool) {
	if pre == nil {
		return "", false
	}
	for _, line := range readHeader(pre.Content).Lines {
		if f, ok := ReadField(line); ok && strings.EqualFold(f.Name, name) {
			return f.Value, true
		}
	}
	for _, kv := range pre.Properties {
		if strings.EqualFold(kv[0], name) {
			return kv[1], true
		}
	}
	return "", false
}

// PreHeader is ReadHeader for the page's header block.
func PreHeader(pre *Block) Header {
	if pre == nil {
		return Header{}
	}
	return readHeader(pre.Content)
}

// setHeader writes h as the page's header text, keeping its properties,
// creating the header if the page has none.
func setHeader(doc *Document, h Header) {
	pre := doc.Pre()
	text := h.content()
	if pre == nil {
		if text == "" {
			return
		}
		pre = newBlock()
		pre.Pre = true
		pre.head = []rawLine{{"", doc.Newline}} // a blank line before the first bullet
		doc.Blocks = insertAt(doc.Blocks, 0, pre)
	}
	if pre.Content == text {
		return
	}
	pre.Content = text
	pre.edited = true
	recomputeDerived(pre)
	if text == "" && len(pre.Properties) == 0 && !hasText(pre.tail) {
		doc.Blocks = removeAt(doc.Blocks, 0)
	}
}

// AddPageTag tags the page, writing fields (with their defaults) that it
// has no value for yet. It reports false when the page already has it.
func AddPageTag(doc *Document, tag string, fields []Field) bool {
	h := ReadHeader(doc)
	for _, t := range h.Tags {
		if strings.EqualFold(t, tag) {
			return false
		}
	}
	h.Tags = append(h.Tags, tag)
	for _, f := range fields {
		if _, ok := HeaderField(doc, f.Name); ok || hasLine(h.Lines, f.Name) {
			continue
		}
		h.Lines = append(h.Lines, FieldLine(f))
	}
	setHeader(doc, h)
	return true
}

func hasLine(lines []string, name string) bool {
	for _, line := range lines {
		if f, ok := ReadField(line); ok && strings.EqualFold(f.Name, name) {
			return true
		}
	}
	return false
}

// RemovePageTag removes the tag from the page's header. Its field lines
// stay: they are the person's values, and read as plain text once no tag
// defines them. It reports false when the page doesn't have the tag.
func RemovePageTag(doc *Document, tag string) bool {
	h := ReadHeader(doc)
	for i, t := range h.Tags {
		if strings.EqualFold(t, tag) {
			h.Tags = append(h.Tags[:i:i], h.Tags[i+1:]...)
			if len(h.Tags) == 0 { // no tag line: the lines become the header's text
				rest := strings.Join(h.Lines, "\n")
				if h.Rest != "" {
					rest = strings.Trim(rest+"\n\n"+h.Rest, "\n")
				}
				h = Header{Rest: rest}
			}
			setHeader(doc, h)
			return true
		}
	}
	return false
}

// SetPageField sets a page field: its field line, else an older property
// of that name, else a new field line after the others. The page must
// have a tag line (AddPageTag) for a new line to be read as a field.
func SetPageField(doc *Document, name, value string) {
	h := ReadHeader(doc)
	for i, line := range h.Lines {
		if f, ok := ReadField(line); ok && strings.EqualFold(f.Name, name) {
			label, _, _ := strings.Cut(line, ":")
			h.Lines[i] = FieldLine(Field{Name: strings.TrimSpace(label), Value: value})
			setHeader(doc, h)
			return
		}
	}
	if pre := doc.Pre(); pre != nil {
		for i, kv := range pre.Properties {
			if strings.EqualFold(kv[0], name) {
				_ = opSetProperty(doc, []int{0}, i, kv[0]+":: "+value)
				return
			}
		}
	}
	h.Lines = append(h.Lines, FieldLine(Field{Name: name, Value: value}))
	setHeader(doc, h)
}
