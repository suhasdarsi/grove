package core

import (
	"fmt"
	"strings"
)

// A tag's icon is a property of its definition block, the one Grove
// keeps its fields under:
//
//	- Supertag fields
//	  supertag-template:: true
//	  supertag-icon:: book-open
//
// It is bookkeeping (HiddenProperty): never shown as text or as a field.
// The value names a Reicon outline icon; a name Grove does not know shows
// as no icon.

// IconProperty is the property holding a tag's icon.
const IconProperty = "supertag-icon"

// SupertagMarker is whether a property is one of the supertag markers
// (supertag-template, supertag-icon, supertag-color), whose values are
// never read for tags or links. Other properties' values are, hidden or
// not.
func SupertagMarker(key string) bool {
	return strings.EqualFold(key, TemplateMarker) || strings.EqualFold(key, IconProperty) || strings.EqualFold(key, ColorProperty)
}

// TemplateContent is the definition block's text when Grove adds it.
const TemplateContent = "Supertag fields"

// TagIcon is the icon a tag's page names, or "": the first icon line.
func TagIcon(page *Document) string { return templateProp(page, IconProperty) }

// templateProp is the first key line's value on page's definition
// block, or "".
func templateProp(page *Document, key string) string {
	if b := TemplateBlock(page); b != nil {
		for _, kv := range b.Properties {
			if strings.EqualFold(kv[0], key) {
				return strings.TrimSpace(kv[1])
			}
		}
	}
	return ""
}

// ValidIconName is whether name could name an icon: lower-case letters,
// digits and single dashes.
func ValidIconName(name string) bool {
	if name == "" || name[0] == '-' || name[len(name)-1] == '-' || strings.Contains(name, "--") {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}

// SetTagIcon sets the icon a tag's page names; "" removes it. Only icon
// lines change: the first is rewritten in place (its indentation and
// ending kept) and any others removed; a new one goes right under the
// supertag-template line, indented and ended as that line is. A page
// without a definition block gets one at its end; everything above it
// stays. It reports whether the page changed.
func SetTagIcon(doc *Document, name string) (bool, error) {
	if name != "" && !ValidIconName(name) {
		return false, fmt.Errorf("not an icon name: %q", name)
	}
	return setTemplateProp(doc, IconProperty, name), nil
}

// setTemplateProp sets key's line on doc's definition block to name ("",
// none), as SetTagIcon describes, and reports whether doc changed.
func setTemplateProp(doc *Document, key, name string) bool {
	b := TemplateBlock(doc)
	if b == nil {
		if name == "" {
			return false
		}
		AppendBlock(doc, nil, TemplateContent, [2]string{TemplateMarker, "true"}, [2]string{key, name})
		return true
	}
	// The properties as read, with the icon's set as asked.
	var props [][2]string
	placed := false
	for _, kv := range b.Properties {
		if !strings.EqualFold(kv[0], key) {
			props = append(props, kv)
			continue
		}
		if name != "" && !placed {
			props = append(props, [2]string{key, name})
			placed = true
		}
	}
	if name != "" && !placed {
		var with [][2]string
		for _, kv := range props {
			with = append(with, kv)
			if kv[0] == TemplateMarker && !placed {
				with = append(with, [2]string{key, name})
				placed = true
			}
		}
		props = with
	}
	if equalProps(props, b.Properties) {
		return false
	}
	if b.edited || len(b.head) == 0 { // regenerated anyway
		b.Properties = props
		b.edited = true
		return true
	}
	// Edit the raw lines: everything else is written as read. A page's
	// properties are the lines it starts with (readPre); a block's are
	// its owned lines outside a fence (setOwned).
	var head []rawLine
	lines := b.head
	if !b.Pre {
		head, lines = []rawLine{b.head[0]}, b.head[1:]
	}
	inFence, done, leading := false, false, true
	for _, ln := range lines {
		var m []string
		if b.Pre {
			if leading {
				m = propertyLine.FindStringSubmatch(ln.text)
				leading = m != nil
			}
		} else {
			rest := unindent(ln.text, b.indent)
			if isFence(rest) {
				inFence = !inFence
			}
			if !inFence {
				m = propertyLine.FindStringSubmatch(rest)
			}
		}
		if m == nil {
			head = append(head, ln)
			continue
		}
		lead := ln.text[:len(ln.text)-len(strings.TrimLeft(ln.text, " \t"))]
		switch {
		case strings.EqualFold(m[1], key):
			if name != "" && !done {
				head = append(head, rawLine{lead + key + ":: " + name, ln.end})
				done = true
			}
		case m[1] == TemplateMarker && name != "" && !done && !hasProp(b, key):
			head = append(head, ln, rawLine{lead + key + ":: " + name, ln.end})
			done = true
		default:
			head = append(head, ln)
		}
	}
	b.head = head
	b.Properties = props
	return true
}

func hasProp(b *Block, key string) bool {
	for _, kv := range b.Properties {
		if strings.EqualFold(kv[0], key) {
			return true
		}
	}
	return false
}

func equalProps(a, b [][2]string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
