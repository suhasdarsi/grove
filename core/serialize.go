package core

import (
	"cmp"
	"slices"
	"strings"
)

// Serialize renders doc back to the bytes of a Logseq markdown file.
//
// Every node that was neither edited nor moved is written as the raw lines
// it was read from, so an untouched document comes back byte for byte. An
// edited block's head is regenerated from its Content and Properties; a
// moved block's lines keep their text and get a new indentation, in the
// file's own indent step. A block's tail always follows it verbatim. Lines
// keep their own endings; a regenerated line takes its block's ending, or
// the file's dominant one. Serialize does not change doc.
func Serialize(doc *Document) []byte {
	var out []rawLine
	blocks := doc.Blocks
	if len(blocks) > 0 && blocks[0].Pre {
		out = emitPre(out, blocks[0], doc)
		blocks = blocks[1:]
	}
	out = emitSiblings(out, blocks, 0, -1, "", doc)

	n := len(bom)
	for _, ln := range out {
		n += len(ln.text) + max(len(ln.end), len(doc.Newline))
	}
	buf := make([]byte, 0, n) // one allocation, however large the page
	if doc.BOM {
		buf = append(buf, bom...)
	}
	for i, ln := range out {
		buf = append(buf, ln.text...)
		buf = append(buf, endOf(ln, i == len(out)-1, doc)...)
	}
	return buf
}

// endOf is the ending a line is written with: its own; a line that was
// last and no longer is gets the file's; the file's last line ends as
// the file did (none when it had none, but an empty line keeps one: it is
// only there by its ending). readsBack writes by the same rule.
func endOf(ln rawLine, last bool, doc *Document) string {
	switch {
	case !last:
		return cmp.Or(ln.end, doc.Newline)
	case !doc.finalNewline && ln.text != "":
		return ""
	default:
		return cmp.Or(ln.end, doc.Newline)
	}
}

// lastBlock is the block whose lines end the file: the last one, and
// its last descendant.
func lastBlock(doc *Document) *Block {
	bs := doc.Blocks
	var b *Block
	for len(bs) > 0 {
		b = bs[len(bs)-1]
		bs = b.Children
	}
	return b
}

// emitSiblings writes the blocks at depth whose parent was written with
// parentIndent (parentWidth is -1 at the top level).
func emitSiblings(out []rawLine, blocks []*Block, depth, parentWidth int, parentIndent string, doc *Document) []rawLine {
	if len(blocks) == 0 {
		return out
	}
	var prev *string
	var last string // the previous sibling's indentation, once there is one
	for _, b := range blocks {
		ind := chooseIndent(b, depth, parentWidth, parentIndent, prev, doc)
		last, prev = ind, &last
		out = emitHead(out, b, ind, doc)
		out = append(out, b.tail...)
		if b.openFence && !b.edited && ind == b.indent && len(b.Children) > 0 {
			misreads++ // children put under lines that leave a fence open read as its text
		}
		out = emitSiblings(out, b.Children, depth+1, width(ind), ind, doc)
	}
	return out
}

// chooseIndent decides where b goes. b keeps the indentation it was read
// with while it is at the depth it was read at and that indentation still
// puts it under the same parent after the same previous sibling: deeper
// than its parent and no deeper than that sibling. Otherwise it takes the
// previous sibling's indentation, or its parent's plus one indent step.
func chooseIndent(b *Block, depth, parentWidth int, parentIndent string, prev *string, doc *Document) string {
	w := width(b.indent)
	if b.depth == depth && len(b.head) > 0 && w > parentWidth && (prev == nil || w <= width(*prev)) {
		return b.indent
	}
	if prev != nil {
		return *prev
	}
	if parentWidth < 0 {
		return ""
	}
	return parentIndent + doc.IndentUnit
}

func lineEnd(b *Block, doc *Document) string {
	if len(b.head) > 0 && b.head[0].end != "" {
		return b.head[0].end
	}
	return doc.Newline
}

// A block's head as read, line by line: each line is one of its content
// lines (the bullet line is content line 0), one of its properties, or a
// line that is neither (blank lines around a pre-block's text).
type headLine struct {
	kind byte // 'c' content, 'p' property, 'x' other
	text string
	key  string
	ln   rawLine
}

// blockLines classifies a block's head as setOwned reads it.
func blockLines(b *Block) []headLine {
	items := make([]headLine, 0, len(b.head))
	_, first, _ := bullet(b.head[0].text)
	items = append(items, headLine{kind: 'c', text: first, ln: b.head[0]})
	inFence := false
	for _, ln := range b.head[1:] {
		rest := unindent(ln.text, b.indent)
		if isFence(rest) {
			inFence = !inFence
		}
		if !inFence {
			if m := propertyLine.FindStringSubmatch(rest); m != nil {
				items = append(items, headLine{kind: 'p', key: m[1], text: m[2], ln: ln})
				continue
			}
		}
		items = append(items, headLine{kind: 'c', text: rest, ln: ln})
	}
	return items
}

// preLines classifies the pre-block's head as readPre reads it: its
// leading property lines, the empty lines around its text, its text.
func preLines(b *Block) []headLine {
	items := make([]headLine, 0, len(b.head))
	i := 0
	for ; i < len(b.head); i++ {
		m := propertyLine.FindStringSubmatch(b.head[i].text)
		if m == nil {
			break
		}
		items = append(items, headLine{kind: 'p', key: m[1], text: m[2], ln: b.head[i]})
	}
	lo, hi := i, len(b.head)
	for lo < hi && b.head[lo].text == "" {
		lo++
	}
	for hi > lo && b.head[hi-1].text == "" {
		hi--
	}
	for k := i; k < len(b.head); k++ {
		kind := byte('x')
		if k >= lo && k < hi {
			kind = 'c'
		}
		items = append(items, headLine{kind: kind, text: b.head[k].text, ln: b.head[k]})
	}
	return items
}

// mergeHead writes an edited head over the one it was read as, changing
// only the lines whose content changed. Every other line is written as it
// was read, in its place, byte for byte (moved by reindent when the block
// moved). Content lines, and properties, are each paired with the new
// ones by align: never reordered. A pair that is equal is the old line; a
// changed pair is rewritten in the old line's place, with its ending; an
// old line with no pair goes; a new one with no pair goes after the line
// of the new one before it (before that of the one after it, when none is
// before). New properties with none old to go by go at the end of the
// head (pre-block: at its start); new text with none old, after the
// properties. mk makes a content line (its index among the new lines)
// and mkProp a property line; both end with end.
func mergeHead(out []rawLine, items []headLine, content []string, props [][2]string, firstFixed, pre bool,
	reindent func(rawLine) rawLine, mk func(i int, s string) string, mkProp func(k, v string) string, end string) []rawLine {
	var oc, op []int // the items that are content lines, and properties
	for i, it := range items {
		switch it.kind {
		case 'c':
			oc = append(oc, i)
		case 'p':
			op = append(op, i)
		}
	}
	cp := align(len(oc), len(content), func(i, j int) bool { return items[oc[i]].text == content[j] }, firstFixed)
	pp := align(len(op), len(props), func(i, j int) bool { return items[op[i]].key == props[j][0] && items[op[i]].text == props[j][1] }, false)
	before := map[int][]rawLine{}
	after := map[int][]rawLine{}
	var start, last []rawLine
	// place puts the new lines no old one is paired with by their paired
	// neighbours; deflt takes those with none.
	place := func(olds []int, pair []int, n int, line func(j int) rawLine, deflt func(rawLine)) {
		oldOf := make([]int, n) // the item a new one is paired with, or -1
		for j := range oldOf {
			oldOf[j] = -1
		}
		for i, j := range pair {
			if j >= 0 {
				oldOf[j] = olds[i]
			}
		}
		next := make([]int, n+1) // the item the first paired new one from j on is paired with: one pass, from the end
		next[n] = -1
		for j := n - 1; j >= 0; j-- {
			next[j] = next[j+1]
			if oldOf[j] >= 0 {
				next[j] = oldOf[j]
			}
		}
		prev := -1
		for j := 0; j < n; j++ {
			if oldOf[j] >= 0 {
				prev = oldOf[j]
				continue
			}
			switch {
			case prev >= 0:
				after[prev] = append(after[prev], line(j))
			default:
				if next := next[j+1]; next >= 0 {
					before[next] = append(before[next], line(j))
				} else {
					deflt(line(j))
				}
			}
		}
	}
	lastProp := -1
	if len(op) > 0 {
		lastProp = op[len(op)-1]
	}
	place(op, pp, len(props), func(j int) rawLine { return rawLine{mkProp(props[j][0], props[j][1]), end} }, func(ln rawLine) {
		if pre {
			start = append(start, ln)
		} else {
			last = append(last, ln)
		}
	})
	place(oc, cp, len(content), func(j int) rawLine { return rawLine{mk(j, content[j]), end} }, func(ln rawLine) {
		switch {
		case pre && lastProp >= 0:
			after[lastProp] = append(after[lastProp], ln)
		case pre:
			start = append(start, ln)
		default:
			last = append(last, ln)
		}
	})
	newOf := make([]int, len(items))
	for i := range newOf {
		newOf[i] = -1
	}
	for k, i := range oc {
		newOf[i] = cp[k]
	}
	for k, i := range op {
		newOf[i] = pp[k]
	}
	keepEnd := func(ln rawLine) string {
		if ln.end != "" {
			return ln.end
		}
		return end
	}
	out = append(out, start...)
	for i, it := range items {
		out = append(out, before[i]...)
		j := newOf[i]
		switch {
		case it.kind == 'x':
			out = append(out, reindent(it.ln))
		case j < 0: // gone
		case it.kind == 'c' && it.text == content[j], it.kind == 'p' && props[j] == [2]string{it.key, it.text}:
			out = append(out, reindent(it.ln))
		case it.kind == 'c':
			out = append(out, rawLine{mk(j, content[j]), keepEnd(it.ln)})
		default:
			out = append(out, rawLine{mkProp(props[j][0], props[j][1]), keepEnd(it.ln)})
		}
		out = append(out, after[i]...)
	}
	return append(out, last...)
}

// alignMax bounds the table align compares a changed middle with: beyond
// it, the middle is paired in order.
const alignMax = 1 << 16

// align pairs old elements 0..n-1 with new ones 0..m-1, in order: the
// equal start and end, then, in the middle between them, the longest run
// of equal ones in order, and between two of those (and before and after
// them) the rest in order, one with one. fixFirst pairs the first two
// whatever they hold. It returns each old element's new one, or -1.
func align(n, m int, eq func(i, j int) bool, fixFirst bool) []int {
	pair := make([]int, n)
	for i := range pair {
		pair[i] = -1
	}
	lo := 0
	if fixFirst && n > 0 && m > 0 {
		pair[0], lo = 0, 1
	}
	for lo < n && lo < m && eq(lo, lo) {
		pair[lo] = lo
		lo++
	}
	hiA, hiB := n, m
	for hiA > lo && hiB > lo && eq(hiA-1, hiB-1) {
		hiA, hiB = hiA-1, hiB-1
		pair[hiA] = hiB
	}
	a, b := hiA-lo, hiB-lo
	var anchors [][2]int
	if a > 0 && b > 0 && a*b <= alignMax {
		dp := make([]int32, (a+1)*(b+1)) // dp[i*(b+1)+j]: the longest run in a[i:], b[j:]
		for i := a - 1; i >= 0; i-- {
			for j := b - 1; j >= 0; j-- {
				switch {
				case eq(lo+i, lo+j):
					dp[i*(b+1)+j] = dp[(i+1)*(b+1)+j+1] + 1
				default:
					dp[i*(b+1)+j] = max(dp[(i+1)*(b+1)+j], dp[i*(b+1)+j+1])
				}
			}
		}
		for i, j := 0, 0; i < a && j < b; {
			switch {
			case eq(lo+i, lo+j):
				anchors = append(anchors, [2]int{lo + i, lo + j})
				i, j = i+1, j+1
			case dp[(i+1)*(b+1)+j] >= dp[i*(b+1)+j+1]:
				i++
			default:
				j++
			}
		}
	}
	pa, pb := lo-1, lo-1
	for _, an := range append(anchors, [2]int{hiA, hiB}) {
		for k := 1; pa+k < an[0] && pb+k < an[1]; k++ {
			pair[pa+k] = pb + k // changed in place
		}
		if an[0] < hiA {
			pair[an[0]] = an[1]
		}
		pa, pb = an[0], an[1]
	}
	return pair
}

// emitHead writes b's head at indentation ind.
func emitHead(out []rawLine, b *Block, ind string, doc *Document) []rawLine {
	reindent := func(ln rawLine) rawLine {
		if ind != b.indent && !isBlank(ln.text) {
			ln.text = ind + ln.text[len(b.indent):]
		}
		return ln
	}
	if len(b.head) > 0 && !b.edited {
		if ind == b.indent {
			return append(out, b.head...)
		}
		from := len(out)
		for _, ln := range b.head {
			out = append(out, reindent(ln))
		}
		if !readsBack(out[from:], b, ind, doc) {
			misreads++ // moved where a line of its tail reads as its own: counted
		}
		return out
	}
	mk := func(i int, s string) string {
		switch {
		case i == 0:
			return ind + "- " + s
		case s == "":
			return ""
		}
		return ind + "  " + s
	}
	from := len(out)
	if len(b.head) > 0 {
		mkProp := func(k, v string) string { return ind + "  " + k + ":: " + v }
		out = mergeHead(out, blockLines(b), strings.Split(b.Content, "\n"), b.Properties, true, false,
			reindent, mk, mkProp, lineEnd(b, doc))
		// The file must read back as the block held: the real parser, on
		// these lines, its tail and a child after them, finds the same
		// text, properties in order, tail and child. If not, the head is
		// written anew as Grove wrote it before keeping lines: its text,
		// then its properties.
		if readsBack(out[from:], b, ind, doc) {
			return out
		}
		out = out[:from]
	}
	end := lineEnd(b, doc)
	for i, l := range strings.Split(b.Content, "\n") {
		out = append(out, rawLine{mk(i, l), end})
	}
	for _, kv := range b.Properties {
		out = append(out, rawLine{ind + "  " + kv[0] + ":: " + kv[1], end})
	}
	keepEnds(out[from:], b.head, b.indent, ind)
	if !readsBack(out[from:], b, ind, doc) {
		misreads++ // text that reads as more than it is (an open fence, a "- " line): written as typed
	}
	return out
}

// misreads counts blocks written that do not read back as they were:
// tests report it.
var misreads int

// readsBack reports whether head, written at ind before b's tail, reads
// back with the real parser as b: its text, its properties in order, its
// tail, and (when it has children) a child after it still a child.
func readsBack(head []rawLine, b *Block, ind string, doc *Document) bool {
	var sb strings.Builder
	writeLines(&sb, head, b.tail, b == lastBlock(doc), doc)
	kids := 0
	if len(b.Children) > 0 { // its children stay its children (an open fence would take them)
		sb.WriteString(ind + "  - \x00probe\n")
		kids = 1
	}
	d := ParseBytes([]byte(sb.String()))
	if len(d.Blocks) != 1 || d.Blocks[0].Pre {
		return false
	}
	r := d.Blocks[0]
	return r.Content == b.Content && slices.Equal(r.Properties, b.Properties) && sameTexts(r.tail, b.tail) &&
		len(r.Children) == kids && (kids == 0 || r.Children[0].Content == "\x00probe")
}

// writeLines writes head and tail with the endings Serialize gives them
// (endOf; a line's text may end in a \r its ending makes part of it):
// eof when they end the file.
func writeLines(sb *strings.Builder, head, tail []rawLine, eof bool, doc *Document) {
	n := len(head) + len(tail)
	for i, ln := range head {
		sb.WriteString(ln.text)
		sb.WriteString(endOf(ln, eof && i == n-1, doc))
	}
	for i, ln := range tail {
		sb.WriteString(ln.text)
		sb.WriteString(endOf(ln, eof && len(head)+i == n-1, doc))
	}
}

func sameTexts(a, b []rawLine) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a { // a last line's \r, given an ending only here, reads as part of it
		if strings.TrimSuffix(a[i].text, "\r") != strings.TrimSuffix(b[i].text, "\r") {
			return false
		}
	}
	return true
}

// keepEnds gives regenerated lines the endings they were read with, by
// place, not by text: the lines equal from the block's start keep theirs
// by index, those equal from its end by index from the end, and only the
// changed middle keeps end, the block's. Old lines are compared at
// indentation ind.
func keepEnds(lines []rawLine, old []rawLine, oldIndent, ind string) {
	at := func(k int) string {
		text := old[k].text
		if !isBlank(text) && strings.HasPrefix(text, oldIndent) {
			text = ind + text[len(oldIndent):]
		}
		return text
	}
	keep := func(i, k int) {
		if old[k].end != "" {
			lines[i].end = old[k].end
		}
	}
	n := min(len(lines), len(old))
	p := 0
	for ; p < n && lines[p].text == at(p); p++ {
		keep(p, p)
	}
	for s := 1; s <= n-p && lines[len(lines)-s].text == at(len(old)-s); s++ {
		keep(len(lines)-s, len(old)-s)
	}
}

// emitPre writes the pre-block: verbatim, or, once edited, merged over
// its lines as read (mergeHead): properties first, then its text. It is
// checked as a block is (readsBack), and written as before when it does
// not read back.
func emitPre(out []rawLine, b *Block, doc *Document) []rawLine {
	if !b.edited {
		out = append(out, b.head...)
		return append(out, b.tail...)
	}
	var content []string
	if b.Content != "" {
		content = strings.Split(b.Content, "\n")
	}
	same := func(ln rawLine) rawLine { return ln }
	mk := func(_ int, s string) string { return s }
	mkProp := func(k, v string) string { return k + ":: " + v }
	from := len(out)
	out = mergeHead(out, preLines(b), content, b.Properties, false, true, same, mk, mkProp, lineEnd(b, doc))
	if preReadsBack(out[from:], b, doc) {
		return append(out, b.tail...)
	}
	out = out[:from]
	end := lineEnd(b, doc)
	for _, kv := range b.Properties {
		out = append(out, rawLine{mkProp(kv[0], kv[1]), end})
	}
	for _, l := range content {
		out = append(out, rawLine{l, end})
	}
	n := len(b.head)
	for n > 0 && isBlank(b.head[n-1].text) {
		n--
	}
	keepEnds(out[from:], b.head[:n], "", "")
	out = append(out, b.head[n:]...)
	if !preReadsBack(out[from:], b, doc) {
		misreads++
	}
	return append(out, b.tail...)
}

// preReadsBack is readsBack for the pre-block: its lines, its tail, then
// a block, read as the same pre-block and that block.
func preReadsBack(head []rawLine, b *Block, doc *Document) bool {
	var sb strings.Builder
	eof := len(doc.Blocks) == 1 // the page header alone: its lines end the file
	writeLines(&sb, head, b.tail, eof, doc)
	blocks := 1
	if !eof {
		sb.WriteString("- \x00probe\n")
		blocks = 2
	}
	d := ParseBytes([]byte(sb.String()))
	if len(d.Blocks) != blocks || !d.Blocks[0].Pre {
		return false
	}
	r := d.Blocks[0]
	return r.Content == b.Content && slices.Equal(r.Properties, b.Properties) && sameTexts(r.tail, b.tail) &&
		(eof || d.Blocks[1].Content == "\x00probe")
}
