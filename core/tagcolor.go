package core

import (
	"fmt"
	"hash/fnv"
	"slices"
	"strings"
)

// A tag's colour is a property of its definition block, as its icon is:
//
//	- Supertag fields
//	  supertag-template:: true
//	  supertag-color:: teal
//
// It is bookkeeping (HiddenProperty, SupertagMarker). The value is one of
// TagColors or "none"; a tag with no colour line, or one Grove does not
// know, takes DefaultTagColor, so every tag has a colour from the start.

// ColorProperty is the property holding a tag's colour.
const ColorProperty = "supertag-color"

// TagColors are the colours a tag can have, in the picker's order. Each
// theme draws each in its own shade.
var TagColors = []string{"blue", "teal", "green", "yellow", "orange", "red", "pink", "purple"}

// NoColor is the colour that draws a tag in the text colour.
const NoColor = "none"

// ValidTagColor is whether name is a colour a tag can have: one of
// TagColors, or NoColor.
func ValidTagColor(name string) bool {
	return name == NoColor || slices.Contains(TagColors, name)
}

// DefaultTagColor is the colour a tag takes when its page names none: one
// of TagColors by a stable hash of its name (case ignored), the same on
// every run and every machine.
func DefaultTagColor(tag string) string {
	h := fnv.New32a()
	h.Write([]byte(strings.ToLower(strings.TrimSpace(tag))))
	return TagColors[h.Sum32()%uint32(len(TagColors))]
}

// TagColorSet is the colour a tag's page names, as written, or "".
func TagColorSet(page *Document) string {
	return strings.ToLower(templateProp(page, ColorProperty))
}

// TagColor is the colour tag is drawn in: its page's when that is one
// Grove knows, else DefaultTagColor. page may be nil.
func TagColor(page *Document, tag string) string {
	if page != nil {
		if c := TagColorSet(page); ValidTagColor(c) {
			return c
		}
	}
	return DefaultTagColor(tag)
}

// SetTagColor sets the colour a tag's page names; "" removes the line (the
// tag goes back to its default). Only colour lines change, as for
// SetTagIcon. It reports whether the page changed.
func SetTagColor(doc *Document, name string) (bool, error) {
	if name != "" && !ValidTagColor(name) {
		return false, fmt.Errorf("not a colour: %q (one of %s, or %s)", name, strings.Join(TagColors, ", "), NoColor)
	}
	return setTemplateProp(doc, ColorProperty, name), nil
}
