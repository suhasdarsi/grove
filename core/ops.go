package core

import (
	"fmt"
	"strings"
)

// Op is one structural edit, as described in SPEC.md's CLI contract: the
// shape `apply` reads from its ops.json file.
type Op struct {
	Op      string `json:"op"`
	At      []int  `json:"at"`
	Offset  int    `json:"offset"`
	Content string `json:"content"`
}

// ApplyOps runs ops against doc, in order, mutating it in place.
func ApplyOps(doc *Document, ops []Op) error {
	for _, op := range ops {
		if err := applyOne(doc, op); err != nil {
			return err
		}
	}
	return nil
}

func applyOne(doc *Document, op Op) error {
	if b, _, _, _, ok := locate(doc, op.At); ok && b.Pre {
		// The pre-block holds the page's properties and whatever comes
		// before the first bullet: it is not part of the outline, so only
		// its text can change (or it can be removed).
		switch op.Op {
		case "set_content", "set_property", "delete", "paste":
		default:
			return nil
		}
	}
	switch op.Op {
	case "indent":
		return opIndent(doc, op.At)
	case "outdent":
		return opOutdent(doc, op.At)
	case "move_up":
		return opMove(doc, op.At, true)
	case "move_down":
		return opMove(doc, op.At, false)
	case "split":
		return opSplit(doc, op.At, op.Offset)
	case "merge_prev":
		return opMergePrev(doc, op.At)
	case "delete":
		return opDelete(doc, op.At)
	case "toggle_collapse":
		return opToggleCollapse(doc, op.At)
	case "cycle_todo":
		return opCycleTodo(doc, op.At)
	case "set_content":
		return opSetContent(doc, op.At, op.Content)
	case "paste":
		return opPaste(doc, op.At, op.Content)
	case "set_property":
		return opSetProperty(doc, op.At, op.Offset, op.Content)
	default:
		return fmt.Errorf("unknown op %q", op.Op)
	}
}

// locate finds the block at path, along with its parent (nil for a
// top-level block), the slice of siblings it lives in, and its index there.
func locate(doc *Document, path []int) (block *Block, parent *Block, siblings *[]*Block, idx int, ok bool) {
	if len(path) == 0 {
		return nil, nil, nil, 0, false
	}
	siblings = &doc.Blocks
	for depth, i := range path {
		if i < 0 || i >= len(*siblings) {
			return nil, nil, nil, 0, false
		}
		block = (*siblings)[i]
		idx = i
		if depth < len(path)-1 {
			parent = block
			siblings = &parent.Children
		}
	}
	return block, parent, siblings, idx, true
}

func errNoBlock(at []int) error { return fmt.Errorf("no block at %v", at) }

func insertAt(s []*Block, i int, b *Block) []*Block {
	s = append(s, nil)
	copy(s[i+1:], s[i:])
	s[i] = b
	return s
}

// removeAt returns s without s[i], in a new array: s itself is left as it
// was, and nothing keeps the removed block (append(s[:i:i], s[i+1:]...)
// would give back s's own array, the removed block still in it, when i
// is its last).
func removeAt(s []*Block, i int) []*Block {
	out := make([]*Block, 0, len(s)-1)
	return append(append(out, s[:i]...), s[i+1:]...)
}

// SetCollapsed persists the fold state, including for blocks with projected children.
func (b *Block) SetCollapsed(val bool) {
	b.Collapsed = val
	kept := make([][2]string, 0, len(b.Properties)+1)
	for _, kv := range b.Properties {
		if kv[0] != "collapsed" {
			kept = append(kept, kv)
		}
	}
	if val {
		kept = append(kept, [2]string{"collapsed", "true"})
	}
	b.Properties = kept
	b.edited = true
}

func recomputeDerived(b *Block) {
	b.Marker = nil
	b.Priority = ""
	applyMarker(b)
	b.PageRefs, b.BlockRefs = collectRefs(b.Content, b.Properties)
}

func newEditedBlock(content string) *Block {
	b := newBlock()
	b.Content = content
	b.edited = true
	b.depth = -1
	recomputeDerived(b)
	return b
}

func opIndent(doc *Document, at []int) error {
	_, _, siblings, idx, ok := locate(doc, at)
	if !ok {
		return fmt.Errorf("no block at %v", at)
	}
	if idx == 0 {
		return nil // no sibling above: nothing, per SPEC.md
	}
	block := (*siblings)[idx]
	prev := (*siblings)[idx-1]
	if prev.Pre {
		return nil
	}
	*siblings = removeAt(*siblings, idx)
	if prev.Collapsed {
		prev.SetCollapsed(false)
	}
	prev.Children = append(prev.Children, block)
	return nil
}

func opOutdent(doc *Document, at []int) error {
	if len(at) < 2 {
		return nil // a top-level block has no parent to outdent past
	}
	block, parent, siblings, idx, ok := locate(doc, at)
	if !ok {
		return fmt.Errorf("no block at %v", at)
	}
	following := append([]*Block{}, (*siblings)[idx+1:]...)
	*siblings = (*siblings)[:idx]
	block.Children = append(block.Children, following...)

	grandSiblings, parentIdx, ok := siblingsOf(doc, at[:len(at)-1])
	if !ok {
		return fmt.Errorf("no parent at %v", at[:len(at)-1])
	}
	_ = parent
	*grandSiblings = insertAt(*grandSiblings, parentIdx+1, block)
	return nil
}

// siblingsOf is like locate but for a path that already names the block
// whose containing slice and index are wanted.
func siblingsOf(doc *Document, path []int) (*[]*Block, int, bool) {
	_, _, siblings, idx, ok := locate(doc, path)
	return siblings, idx, ok
}

func opMove(doc *Document, at []int, up bool) error {
	_, parent, siblings, idx, ok := locate(doc, at)
	if !ok {
		return fmt.Errorf("no block at %v", at)
	}
	if up {
		if idx > 0 {
			if (*siblings)[idx-1].Pre {
				return nil // the pre-block stays first
			}
			(*siblings)[idx-1], (*siblings)[idx] = (*siblings)[idx], (*siblings)[idx-1]
			return nil
		}
		if len(at) == 1 {
			return nil // the first block of the page: nowhere to go
		}
		grandSiblings, parentIdx, ok := siblingsOf(doc, at[:len(at)-1])
		if !ok || parentIdx == 0 {
			return nil // the parent is also at the edge: stop (best effort)
		}
		uncle := (*grandSiblings)[parentIdx-1]
		if uncle.Pre {
			return nil
		}
		block := parent.Children[0]
		parent.Children = parent.Children[1:]
		uncle.Children = append(uncle.Children, block)
		return nil
	}
	if idx < len(*siblings)-1 {
		(*siblings)[idx], (*siblings)[idx+1] = (*siblings)[idx+1], (*siblings)[idx]
		return nil
	}
	if len(at) == 1 {
		return nil
	}
	grandSiblings, parentIdx, ok := siblingsOf(doc, at[:len(at)-1])
	if !ok || parentIdx == len(*grandSiblings)-1 {
		return nil
	}
	uncle := (*grandSiblings)[parentIdx+1]
	last := len(parent.Children) - 1
	block := parent.Children[last]
	parent.Children = parent.Children[:last]
	uncle.Children = insertAt(uncle.Children, 0, block)
	return nil
}

func opSplit(doc *Document, at []int, offset int) error {
	block, _, siblings, idx, ok := locate(doc, at)
	if !ok {
		return fmt.Errorf("no block at %v", at)
	}
	runes := []rune(block.Content)
	if offset < 0 {
		offset = 0
	}
	if offset > len(runes) {
		offset = len(runes)
	}
	if offset == 0 {
		empty := newEditedBlock("")
		*siblings = insertAt(*siblings, idx, empty)
		return nil
	}
	before, after := string(runes[:offset]), string(runes[offset:])
	block.Content = before
	block.edited = true
	recomputeDerived(block)
	next := newEditedBlock(after)
	if len(block.Children) > 0 && !block.Collapsed {
		block.Children = insertAt(block.Children, 0, next)
	} else {
		*siblings = insertAt(*siblings, idx+1, next)
	}
	return nil
}

func lastVisibleDescendant(b *Block) *Block {
	for !b.Collapsed && len(b.Children) > 0 {
		b = b.Children[len(b.Children)-1]
	}
	return b
}

func opMergePrev(doc *Document, at []int) error {
	block, parent, siblings, idx, ok := locate(doc, at)
	if !ok {
		return fmt.Errorf("no block at %v", at)
	}
	var target *Block
	if idx > 0 {
		if (*siblings)[idx-1].Pre {
			return nil // nothing in the outline above it
		}
		target = lastVisibleDescendant((*siblings)[idx-1])
	} else if parent != nil {
		target = parent
	} else {
		return nil // the first block of the page: nothing above it
	}
	// What moves to target is copied: block's content and properties are
	// slices of its own lines, which would otherwise outlive it with them.
	if target.Content == "" {
		target.Content = strings.Clone(block.Content) // += would keep block's string
	} else {
		target.Content += block.Content
	}
	for _, kv := range block.Properties {
		target.Properties = append(target.Properties, [2]string{strings.Clone(kv[0]), strings.Clone(kv[1])})
	}
	if hasText(block.tail) {
		target.addTail(block.tail)
	}
	target.edited = true
	recomputeDerived(target)
	*siblings = removeAt(*siblings, idx)
	if target == parent {
		// merged into its parent: its children take its place, before
		// its later siblings, so nothing changes order
		for i, c := range block.Children {
			*siblings = insertAt(*siblings, idx+i, c)
		}
	} else {
		target.Children = append(target.Children, block.Children...)
	}
	return nil
}

// opDelete removes the block and its children. Text the block owned but
// was not part of it (its tail: prose or other lines Logseq would show in
// its body) is not thrown away with it: it moves to the node just before
// it in the file. A tail of only blank lines goes with the block.
func opDelete(doc *Document, at []int) error {
	block, parent, siblings, idx, ok := locate(doc, at)
	if !ok {
		return fmt.Errorf("no block at %v", at)
	}
	*siblings = removeAt(*siblings, idx)
	if !hasText(block.tail) {
		return nil
	}
	var before *Block
	switch {
	case idx > 0:
		before = (*siblings)[idx-1]
		if !before.Pre {
			before = lastDescendant(before)
		}
	case parent != nil:
		before = parent
	default:
		before = newBlock()
		before.Pre = true
		doc.Blocks = insertAt(doc.Blocks, 0, before)
	}
	before.addTail(block.tail)
	return nil
}

// addTail puts lines after b's tail, and keeps whether b's lines leave a
// code fence open.
func (b *Block) addTail(lines []rawLine) {
	b.tail = append(b.tail, lines...)
	for _, ln := range lines {
		if !b.Pre && continues(ln.text, b.indent) {
			f := openBackticks(b.openFence)
			f.Line(ln.text, nil) // a fence that needs its closer opens with it, not here
			b.openFence = f.openRun()
		}
	}
}

func lastDescendant(b *Block) *Block {
	for len(b.Children) > 0 {
		b = b.Children[len(b.Children)-1]
	}
	return b
}

func hasText(lines []rawLine) bool {
	for _, ln := range lines {
		if !isBlank(ln.text) {
			return true
		}
	}
	return false
}

func opToggleCollapse(doc *Document, at []int) error {
	block, _, _, _, ok := locate(doc, at)
	if !ok {
		return fmt.Errorf("no block at %v", at)
	}
	if len(block.Children) == 0 {
		return nil // nothing to hide
	}
	block.SetCollapsed(!block.Collapsed)
	return nil
}

func opCycleTodo(doc *Document, at []int) error {
	block, _, _, _, ok := locate(doc, at)
	if !ok {
		return fmt.Errorf("no block at %v", at)
	}
	parts := strings.SplitN(block.Content, "\n", 2)
	first := parts[0]

	cur := ""
	if block.Marker != nil {
		cur = *block.Marker
	}
	next := ""
	switch cur {
	case "TODO":
		next = "DOING"
	case "DOING":
		next = "DONE"
	case "DONE":
		next = ""
	case "":
		next = "TODO"
	default:
		next = "" // LATER, NOW, WAITING, CANCELED are not part of the cycle
	}

	if m := markerLine.FindStringSubmatchIndex(first); m != nil {
		after := first[m[3]:]
		if next == "" {
			first = strings.TrimPrefix(after, " ")
		} else {
			first = next + after
		}
	} else if next != "" {
		if first == "" {
			first = next
		} else {
			first = next + " " + first
		}
	}

	if len(parts) > 1 {
		block.Content = first + "\n" + parts[1]
	} else {
		block.Content = first
	}
	block.edited = true
	recomputeDerived(block)
	return nil
}

// opSetProperty replaces the block's property at index i with content, a
// raw "key:: value" line; i == len(Properties) adds one at the end and an
// empty content removes the one at i. Page properties are the pre-block's.
func opSetProperty(doc *Document, at []int, i int, content string) error {
	block, _, _, _, ok := locate(doc, at)
	if !ok {
		return fmt.Errorf("no block at %v", at)
	}
	n := len(block.Properties)
	if i < 0 || i > n || content == "" && i == n {
		return fmt.Errorf("no property %d at %v", i, at)
	}
	switch {
	case content == "":
		block.Properties = append(block.Properties[:i:i], block.Properties[i+1:]...)
	default:
		m := propertyLine.FindStringSubmatch(content)
		if m == nil {
			return fmt.Errorf("not a property line: %q", content)
		}
		kv := [2]string{m[1], m[2]}
		if i == n {
			block.Properties = append(block.Properties, kv)
		} else {
			ps := append([][2]string(nil), block.Properties...)
			ps[i] = kv
			block.Properties = ps
		}
	}
	block.edited = true
	recomputeDerived(block)
	return nil
}

func opSetContent(doc *Document, at []int, content string) error {
	block, _, _, _, ok := locate(doc, at)
	if !ok {
		return fmt.Errorf("no block at %v", at)
	}
	block.Content = content
	block.edited = true
	recomputeDerived(block)
	return nil
}
