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

// TemplateContent is the definition block's text when Grove adds it.
const TemplateContent = "Supertag fields"

// TagIcon is the icon a tag's page names, or "".
func TagIcon(page *Document) string {
	if b := TemplateBlock(page); b != nil {
		for _, kv := range b.Properties {
			if strings.EqualFold(kv[0], IconProperty) {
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

// SetTagIcon sets the icon a tag's page names; "" removes it. Only the
// icon's line changes; a page without a definition block gets one at its
// end. It reports whether the page changed.
func SetTagIcon(doc *Document, name string) (bool, error) {
	if name != "" && !ValidIconName(name) {
		return false, fmt.Errorf("not an icon name: %q", name)
	}
	b := TemplateBlock(doc)
	if b == nil {
		if name == "" {
			return false, nil
		}
		if len(doc.Blocks) == 1 && doc.Blocks[0].Content == "" && len(doc.Blocks[0].Properties) == 0 && len(doc.Blocks[0].Children) == 0 && !doc.Blocks[0].Pre {
			doc.Blocks = nil // an empty new page: the block replaces its blank one
		}
		AppendBlock(doc, nil, TemplateContent, [2]string{TemplateMarker, "true"}, [2]string{IconProperty, name})
		return true, nil
	}
	for i, kv := range b.Properties {
		if strings.EqualFold(kv[0], IconProperty) {
			if strings.TrimSpace(kv[1]) == name {
				return false, nil
			}
			line := ""
			if name != "" {
				line = IconProperty + ":: " + name
			}
			return true, ApplyOps(doc, []Op{{Op: "set_property", At: doc.PathOf(b), Offset: i, Content: line}})
		}
	}
	if name == "" {
		return false, nil
	}
	return true, ApplyOps(doc, []Op{{Op: "set_property", At: doc.PathOf(b), Offset: len(b.Properties), Content: IconProperty + ":: " + name}})
}
