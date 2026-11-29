package core

import "strings"

// Clone returns a deep copy of doc, as undo keeps it.
func (d *Document) Clone() *Document { return cloneDocument(d) }

// At returns the block at path (indices into Blocks, then Children), or nil.
func (d *Document) At(path []int) *Block {
	b, _, _, _, ok := locate(d, path)
	if !ok {
		return nil
	}
	return b
}

// PathOf returns the path of b in d, or nil when b is not in d.
func (d *Document) PathOf(b *Block) []int {
	var found []int
	var walk func(bs []*Block, prefix []int) bool
	walk = func(bs []*Block, prefix []int) bool {
		for i, c := range bs {
			p := append(prefix[:len(prefix):len(prefix)], i)
			if c == b {
				found = p
				return true
			}
			if walk(c.Children, p) {
				return true
			}
		}
		return false
	}
	walk(d.Blocks, nil)
	return found
}

// Markdown renders blocks and their descendants as an indented Markdown
// outline, one tab per level, as Logseq copies blocks: the text another
// outliner (or Grove's paste) reads back as the same tree.
func Markdown(blocks []*Block) string {
	var sb strings.Builder
	var emit func(b *Block, depth int)
	emit = func(b *Block, depth int) {
		ind := strings.Repeat("\t", depth)
		lines := strings.Split(b.Content, "\n")
		sb.WriteString(ind + "- " + lines[0] + "\n")
		for _, l := range lines[1:] {
			if l == "" {
				sb.WriteString("\n")
			} else {
				sb.WriteString(ind + "  " + l + "\n")
			}
		}
		for _, kv := range b.Properties {
			sb.WriteString(ind + "  " + kv[0] + ":: " + kv[1] + "\n")
		}
		for _, c := range b.Children {
			emit(c, depth+1)
		}
	}
	for _, b := range blocks {
		emit(b, 0)
	}
	return sb.String()
}

// pastedBlocks reads text as an outline to insert: its bullets with their
// nesting, any text before the first bullet as a block of its own. Every
// block is new, so Serialize writes it in the file's own format.
func pastedBlocks(text string) []*Block {
	doc := ParseBytes([]byte(text))
	var out []*Block
	for _, b := range doc.Blocks {
		if b.Pre {
			if b.Content == "" && len(b.Properties) == 0 {
				continue
			}
			b.Pre = false
			recomputeDerived(b)
		}
		out = append(out, b)
	}
	var mark func(bs []*Block)
	mark = func(bs []*Block) {
		for _, b := range bs {
			for _, ln := range b.tail {
				if !isBlank(ln.text) {
					b.Content += "\n" + strings.TrimLeft(ln.text, " \t")
				}
			}
			b.edited = true
			b.depth = -1
			b.head, b.tail = nil, nil
			mark(b.Children)
		}
	}
	mark(out)
	return out
}

// opPaste inserts the outline in content after the block at at, as its
// siblings; an empty at appends to the top level.
func opPaste(doc *Document, at []int, content string) error {
	blocks := pastedBlocks(content)
	if len(at) == 0 {
		doc.Blocks = append(doc.Blocks, blocks...)
		return nil
	}
	_, _, siblings, idx, ok := locate(doc, at)
	if !ok {
		return errNoBlock(at)
	}
	for i, b := range blocks {
		*siblings = insertAt(*siblings, idx+1+i, b)
	}
	return nil
}
