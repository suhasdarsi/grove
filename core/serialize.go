package core

import "strings"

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
		end := ln.end
		switch {
		case i < len(out)-1:
			if end == "" {
				end = doc.Newline // a line that was last no longer is
			}
		case !doc.finalNewline:
			end = ""
		case end == "":
			end = doc.Newline
		}
		buf = append(buf, ln.text...)
		buf = append(buf, end...)
	}
	return buf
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
// moved). Content lines are matched by the longest equal start and end;
// the changed middle is written where the old middle was (where it would
// be inserted, when nothing old was there). Properties are matched by
// name, in order: one with the same value stays as read, one with a new
// value is rewritten in its place, one removed goes, and a new one is
// added after the last property (pre-block) or at the end of the head.
// mk makes a regenerated content line (its index among the new lines) and
// mkProp a property line; both end with end. Linear in the head's size.
func mergeHead(out []rawLine, items []headLine, content []string, props [][2]string, firstFixed, pre bool,
	reindent func(rawLine) rawLine, mk func(i int, s string) string, mkProp func(k, v string) string, end string) []rawLine {
	var old []int // indexes of content items
	for i, it := range items {
		if it.kind == 'c' {
			old = append(old, i)
		}
	}
	nOld, nNew := len(old), len(content)
	p := 0
	for p < nOld && p < nNew && items[old[p]].text == content[p] {
		p++
	}
	lim := p
	if firstFixed && lim == 0 {
		lim = 1 // the first new line is the bullet line, where the old one was
	}
	s := 0
	for nOld-s-1 >= lim && nNew-s-1 >= lim && items[old[nOld-s-1]].text == content[nNew-s-1] {
		s++
	}
	midOld, midNew := old[p:nOld-s], content[p:nNew-s]
	// Where the new middle goes: at the first old middle line, else after
	// the last equal line of the start, else before the first of the end.
	at, after := -1, false
	switch {
	case len(midOld) > 0:
		at = midOld[0]
	case p > 0:
		at, after = old[p-1], true
	case s > 0:
		at = old[nOld-s]
	}
	emitMid := func() {
		for k, l := range midNew {
			e := end // a line in an old line's place keeps that line's ending
			if k < len(midOld) && items[midOld[k]].ln.end != "" {
				e = items[midOld[k]].ln.end
			}
			out = append(out, rawLine{mk(p+k, l), e})
		}
	}
	// Properties: each old one takes the first new one of its name not yet
	// taken; the old ones left take the new ones left, in order (a renamed
	// property stays in its place).
	byKey := map[string][]int{}
	for i, kv := range props {
		byKey[kv[0]] = append(byKey[kv[0]], i)
	}
	used := make([]bool, len(props))
	match := make([]int, len(items))
	lastProp := -1
	var left []int
	for i, it := range items {
		match[i] = -1
		if it.kind != 'p' {
			continue
		}
		lastProp = i
		if q := byKey[it.key]; len(q) > 0 {
			byKey[it.key] = q[1:]
			match[i], used[q[0]] = q[0], true
		} else {
			left = append(left, i)
		}
	}
	for j := range props {
		if len(left) == 0 {
			break
		}
		if !used[j] {
			match[left[0]], used[j] = j, true
			left = left[1:]
		}
	}
	added := make([]bool, len(props))
	copy(added, used)
	addNewProps := func() {
		for i, kv := range props {
			if !added[i] {
				added[i] = true
				out = append(out, rawLine{mkProp(kv[0], kv[1]), end})
			}
		}
	}
	inMid := make(map[int]bool, len(midOld))
	for _, i := range midOld {
		inMid[i] = true
	}
	if at < 0 && !(pre && lastProp >= 0) {
		emitMid() // no content lines as read: the text goes first
		if pre {
			addNewProps()
		}
	}
	for i, it := range items {
		if i == at && !after {
			emitMid()
		}
		switch {
		case it.kind == 'p':
			if j := match[i]; j >= 0 {
				if props[j] == [2]string{it.key, it.text} {
					out = append(out, reindent(it.ln))
				} else {
					out = append(out, rawLine{mkProp(props[j][0], props[j][1]), it.ln.end})
				}
			}
			if pre && i == lastProp {
				addNewProps()
				if at < 0 {
					emitMid()
				}
			}
		case it.kind == 'c' && inMid[i]:
			// replaced by the new middle
		default:
			out = append(out, reindent(it.ln))
		}
		if i == at && after {
			emitMid()
		}
	}
	addNewProps()
	return out
}

// emitHead writes b's head at indentation ind.
func emitHead(out []rawLine, b *Block, ind string, doc *Document) []rawLine {
	reindent := func(ln rawLine) rawLine {
		if ind != b.indent && !isBlank(ln.text) {
			ln.text = ind + ln.text[len(b.indent):]
		}
		return ln
	}
	if len(b.head) == 0 {
		end := lineEnd(b, doc)
		lines := strings.Split(b.Content, "\n")
		out = append(out, rawLine{ind + "- " + lines[0], end})
		for _, l := range lines[1:] {
			if l == "" {
				out = append(out, rawLine{"", end})
			} else {
				out = append(out, rawLine{ind + "  " + l, end})
			}
		}
		for _, kv := range b.Properties {
			out = append(out, rawLine{ind + "  " + kv[0] + ":: " + kv[1], end})
		}
		return out
	}
	if b.edited {
		mk := func(i int, s string) string {
			switch {
			case i == 0:
				return ind + "- " + s
			case s == "":
				return ""
			}
			return ind + "  " + s
		}
		mkProp := func(k, v string) string { return ind + "  " + k + ":: " + v }
		from := len(out)
		out = mergeHead(out, blockLines(b), strings.Split(b.Content, "\n"), b.Properties, true, false,
			reindent, mk, mkProp, lineEnd(b, doc))
		// The lines kept must still read as what they were: a code fence
		// opened or closed around a property line changes that. If not,
		// the whole head is written anew, text then properties.
		re := &Block{indent: ind, head: out[from:]}
		var c strings.Builder
		var ps [][2]string
		for k, it := range blockLines(re) {
			if it.kind == 'p' {
				ps = append(ps, [2]string{it.key, it.text})
				continue
			}
			if k > 0 {
				c.WriteByte('\n')
			}
			c.WriteString(it.text)
		}
		if c.String() == b.Content && sameProps(ps, b.Properties) {
			return out
		}
		out = out[:from]
		lines := strings.Split(b.Content, "\n")
		end := lineEnd(b, doc)
		for i, l := range lines {
			out = append(out, rawLine{mk(i, l), end})
		}
		for _, kv := range b.Properties {
			out = append(out, rawLine{mkProp(kv[0], kv[1]), end})
		}
		return out
	}
	if ind == b.indent {
		return append(out, b.head...)
	}
	for _, ln := range b.head {
		out = append(out, reindent(ln))
	}
	return out
}

// emitPre writes the pre-block: verbatim, or, once edited, merged over
// its lines as read (mergeHead): properties first, then its text.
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
	re := &Block{head: out[from:]}
	re.readPre()
	if re.Content != b.Content || !sameProps(re.Properties, b.Properties) {
		// Kept lines that no longer read as they did: properties, then
		// the text, then the empty lines that ended it as read.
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
		out = append(out, b.head[n:]...)
	}
	return append(out, b.tail...)
}

// sameProps reports whether a and b hold the same properties, in any
// order.
func sameProps(a, b [][2]string) bool {
	if len(a) != len(b) {
		return false
	}
	n := map[[2]string]int{}
	for _, kv := range a {
		n[kv]++
	}
	for _, kv := range b {
		if n[kv] == 0 {
			return false
		}
		n[kv]--
	}
	return true
}
