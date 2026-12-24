package core

import (
	"slices"
	"strings"
)

// A definition's children that are no field are the type's starter
// content: copied under a block (or onto a page) as the type is put on
// it, and left there when it is taken off.

// Starter is the starter content a tag's page defines; nil for none.
func Starter(page *Document) []*Block {
	t := TemplateBlock(page)
	if t == nil {
		return nil
	}
	var out []*Block
	for _, row := range t.Children {
		if _, field := ReadField(firstLineOf(row.Content)); field {
			continue
		}
		if strings.TrimSpace(row.Content) == "" && len(row.Children) == 0 {
			continue
		}
		out = append(out, row)
	}
	return out
}

// AddStarter copies starter under parent (nil: at the page's top level),
// without the originals' ids. A block that is there already, its
// children with it, is left out, so putting a type back adds nothing
// twice. It reports whether it added anything.
func AddStarter(doc *Document, parent *Block, starter []*Block) bool {
	var siblings []*Block
	if parent == nil {
		siblings = doc.Blocks
	} else {
		siblings = parent.Children
	}
	var missing []*Block
	for _, b := range starter {
		if !holds(siblings, b) {
			missing = append(missing, b)
		}
	}
	if len(missing) == 0 {
		return false
	}
	copies := pastedBlocks(Markdown(missing))
	var strip func(bs []*Block)
	strip = func(bs []*Block) {
		for _, b := range bs {
			props := [][2]string{}
			for _, kv := range b.Properties {
				if kv[0] != "id" { // an id names one block
					props = append(props, kv)
				}
			}
			b.Properties, b.ID = props, ""
			strip(b.Children)
		}
	}
	strip(copies)
	if parent != nil {
		parent.Children = append(parent.Children, copies...)
		return true
	}
	if n := len(doc.Blocks); n > 0 { // a page's one empty block gives way
		if last := doc.Blocks[n-1]; !last.Pre && last.Content == "" && len(last.Properties) == 0 && len(last.Children) == 0 &&
			(n == 1 || n == 2 && doc.Blocks[0].Pre) {
			doc.Blocks = doc.Blocks[:n-1]
		}
	}
	doc.Blocks = append(doc.Blocks, copies...)
	return true
}

// holds reports whether one of blocks has all of want: its whole text,
// its properties and, the same way, its children. What was written beside
// those since does not matter, nor does an id or a fold.
func holds(blocks []*Block, want *Block) bool {
	return slices.ContainsFunc(blocks, func(b *Block) bool {
		if b.Pre || strings.TrimSpace(b.Content) != strings.TrimSpace(want.Content) {
			return false
		}
		for _, kv := range want.Properties {
			if kv[0] != "id" && kv[0] != "collapsed" && !slices.Contains(b.Properties, kv) {
				return false
			}
		}
		for _, child := range want.Children {
			if !holds(b.Children, child) {
				return false
			}
		}
		return true
	})
}

// DefinitionOnly is whether a page holds a tag's definition and nothing
// else of its own: no header text, tags or properties but bookkeeping,
// and no other block with anything in it.
func DefinitionOnly(doc *Document) bool {
	t := TemplateBlock(doc)
	if t == nil {
		return false
	}
	for _, b := range doc.Blocks {
		switch {
		case b == t:
		case b.Pre:
			if strings.TrimSpace(b.Content) != "" {
				return false
			}
			for _, kv := range b.Properties {
				if !HiddenProperty(kv[0]) {
					return false
				}
			}
		case strings.TrimSpace(b.Content) != "" || len(b.Children) > 0 || len(b.Properties) > 0:
			return false
		}
	}
	return true
}
