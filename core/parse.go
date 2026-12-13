package core

import (
	"bytes"
	"iter"
	"regexp"
	"strings"
)

// Document is a parsed Logseq file.
//
// Losslessness holds by construction: every byte of the input belongs to
// exactly one node. A block owns its head (its bullet line and the
// continuation and property lines indented under it, exactly as read) and
// its tail (any lines after that which are not part of it, as blank lines
// or prose at the wrong indentation, up to the next bullet). Everything
// before the first bullet belongs to the pre-block. Serialize writes the
// raw lines of every node that was not edited or moved, so for any input,
// valid UTF-8 or not, Serialize(ParseBytes(x)) == x.
type Document struct {
	// Blocks are the top-level blocks. When the file has text before its
	// first bullet, Blocks[0] is the pre-block (Pre is true), as SPEC.md's
	// addressing has it: the pre-block is index 0.
	Blocks []*Block

	BOM        bool   // the file starts with a UTF-8 byte order mark
	IndentUnit string // the file's dominant indent step: "\t", "  ", "    "
	Newline    string // the file's dominant line ending: "\n" or "\r\n"
	// finalNewline is whether the file's last line ended with a newline;
	// an edit that moves the last line elsewhere keeps the file's ending.
	finalNewline bool
}

// rawLine is one physical line: its text without the ending, and the
// ending itself ("\n", "\r\n", or "" for a last line without one).
type rawLine struct {
	text string
	end  string
}

// Pre returns the pre-block, or nil when the file has none.
func (d *Document) Pre() *Block {
	if len(d.Blocks) > 0 && d.Blocks[0].Pre {
		return d.Blocks[0]
	}
	return nil
}

var propertyLine = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_-]*):: (.*)$`)

// propertyMatch is propertyLine.FindStringSubmatch(s), without running the
// expression on a line that cannot match: one without ":: ".
func propertyMatch(s string) []string {
	if !strings.Contains(s, ":: ") {
		return nil
	}
	return propertyLine.FindStringSubmatch(s)
}

var markerLine = regexp.MustCompile(`^(TODO|DOING|DONE|LATER|NOW|WAITING|CANCELED)(?:\s+\[#([ABC])\])?(?:\s|$)`)

var bom = []byte{0xEF, 0xBB, 0xBF}

// splitLines splits raw into lines, keeping each line's ending. The lines
// share one copy of raw: one allocation a file, not one a line.
func splitLines(raw []byte) []rawLine {
	if len(raw) == 0 {
		return nil
	}
	s := string(raw)
	lines := make([]rawLine, 0, bytes.Count(raw, []byte{'\n'})+1)
	for len(s) > 0 {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			lines = append(lines, rawLine{text: s})
			break
		}
		text, end := s[:i], "\n"
		if len(text) > 0 && text[len(text)-1] == '\r' {
			text, end = text[:len(text)-1], "\r\n"
		}
		lines = append(lines, rawLine{text: text, end: end})
		s = s[i+1:]
	}
	return lines
}

// bullet reports whether a line starts a block: optional indentation, then
// "-" followed by a space, a tab or the end of the line. Logseq reads only
// "-" as a block in Markdown files: "* " and "+ " are list items inside a
// block (mldoc lib/syntax/lists0.ml; graph-parser block.cljs starts blocks
// only at headings, which "- " lines are).
func bullet(text string) (indent, content string, ok bool) {
	j := 0
	for j < len(text) && (text[j] == ' ' || text[j] == '\t') {
		j++
	}
	rest := text[j:]
	if rest == "-" {
		return text[:j], "", true
	}
	if len(rest) >= 2 && rest[0] == '-' && (rest[1] == ' ' || rest[1] == '\t') {
		return text[:j], rest[2:], true
	}
	return "", "", false
}

// width is how deep an indentation is, a tab counting as two spaces, so
// that tab and two-space files nest alike.
func width(indent string) int {
	w := 0
	for i := 0; i < len(indent); i++ {
		if indent[i] == '\t' {
			w += 2
		} else {
			w++
		}
	}
	return w
}

func isBlank(s string) bool { return strings.Trim(s, " \t") == "" }

// continues reports whether a line belongs under a block with the given
// indentation: blank, or that indentation followed by more whitespace.
func continues(text, indent string) bool {
	if isBlank(text) {
		return true
	}
	return strings.HasPrefix(text, indent) && len(text) > len(indent) &&
		(text[len(indent)] == ' ' || text[len(indent)] == '\t')
}

// unindent strips a continuation line's block indentation and the two
// spaces (or one tab) Logseq writes after it.
func unindent(text, indent string) string {
	if isBlank(text) {
		return ""
	}
	rest := text[len(indent):]
	switch {
	case strings.HasPrefix(rest, "  "):
		return rest[2:]
	case strings.HasPrefix(rest, " "), strings.HasPrefix(rest, "\t"):
		return rest[1:]
	}
	return rest
}

// ParseBytes parses one Logseq markdown file. It never fails and never
// drops a byte: see Document.
func ParseBytes(raw []byte) *Document { return parse(raw, nil) }

// codeLines is, for each of raw's lines, whether the parser reads it as
// code: a fence's line, or one inside it, wherever the fence opens (in a
// block's text, on its bullet line, before the first bullet).
func codeLines(raw []byte) []bool {
	var code []bool
	parse(raw, &code)
	return code
}

// fenced is, for each of a block's head lines after its bullet line,
// whether it is a fence's line, as setOwned reads them.
func (b *Block) fenced() []bool {
	head := b.head[1:]
	_, first, _ := bullet(b.head[0].text)
	var fence Fence
	fence.first(first, width(b.indent)+2, rawTexts(head, 0))
	out := make([]bool, len(head))
	for i, ln := range head {
		out[i] = fence.Line(ln.text, rawTexts(head, i+1)) || fence.In()
	}
	return out
}

// rawTexts yields the texts of lines[from:].
func rawTexts(lines []rawLine, from int) iter.Seq[string] {
	return func(yield func(string) bool) {
		for _, ln := range lines[from:] {
			if !yield(ln.text) {
				return
			}
		}
	}
}

// continuing yields the texts of lines[from:] while they continue a block
// at indent: the rest of that block's text, where its fence must close.
func continuing(lines []rawLine, from int, indent string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for _, ln := range lines[from:] {
			if !continues(ln.text, indent) || !yield(ln.text) {
				return
			}
		}
	}
}

func parse(raw []byte, code *[]bool) *Document {
	doc := &Document{IndentUnit: "\t", Newline: "\n", finalNewline: true}
	if bytes.HasPrefix(raw, bom) {
		doc.BOM = true
		raw = raw[len(bom):]
	}
	lines := splitLines(raw)
	if n := len(lines); n > 0 {
		doc.finalNewline = lines[n-1].end != ""
	}
	doc.Newline, doc.IndentUnit = dominant(lines)

	type open struct {
		b *Block
		w int
	}
	var stack []open
	var cur *Block      // the block whose lines are being read
	var curLine rawLine // cur's bullet line
	var owned []rawLine // lines after cur's bullet line
	var fence Fence     // cur's lines leave one open
	var preLines []rawLine
	// A fence in the text before the first bullet: its lines, bullets too,
	// are that text. It opens and closes unindented, where no block's
	// line is (a block's own lines are indented under its bullet), and
	// needs its closer: an unclosed or indented one is that text's, as
	// 0.17.0 read it, and never runs into the blocks.
	var preFence Fence
	if code != nil {
		*code = make([]bool, len(lines))
	}
	mark := func(i int, on bool) {
		if code != nil && on {
			(*code)[i] = true
		}
	}

	finish := func() {
		if cur != nil {
			cur.setOwned(curLine, owned)
			cur.openFence = fence.openRun()
		}
		owned = owned[:0] // setOwned copies what it keeps
		fence = Fence{}
	}
	for i, ln := range lines {
		indent, content, isBullet := bullet(ln.text)
		if cur == nil && (!isBullet || preFence.In()) {
			in := preFence.In()
			if preFence.In() {
				mark(i, preFence.Line(ln.text, nil) || in)
			} else if w, _, _ := opens(ln.text); w == 0 {
				mark(i, preFence.first(ln.text, 0, rawTexts(lines, i+1)))
			}
			preLines = append(preLines, ln)
			continue
		}
		if isBullet && cur != nil && fence.In() && width(indent) > width(cur.indent) {
			isBullet = false // a "- " line inside a code block of cur
		}
		if !isBullet {
			in := fence.In()
			if continues(ln.text, cur.indent) {
				mark(i, fence.Line(ln.text, continuing(lines, i+1, cur.indent)))
			}
			mark(i, in)
			owned = append(owned, ln)
			continue
		}
		finish()
		b := newBlock()
		b.indent = indent
		curLine = ln // its head, once its lines are read (finish)
		b.Content = content
		w := width(indent)
		for len(stack) > 0 && stack[len(stack)-1].w >= w {
			stack = stack[:len(stack)-1]
		}
		b.depth = len(stack)
		if len(stack) == 0 {
			doc.Blocks = append(doc.Blocks, b)
		} else {
			p := stack[len(stack)-1].b
			p.Children = append(p.Children, b)
		}
		stack = append(stack, open{b, w})
		cur = b
		// A fence opening on the bullet's line, closed in the block's text.
		mark(i, fence.first(content, width(indent)+2, continuing(lines, i+1, indent)))
	}
	finish()

	if len(preLines) > 0 {
		pre := newBlock()
		pre.Pre = true
		pre.head = preLines
		pre.readPre()
		doc.Blocks = append([]*Block{pre}, doc.Blocks...)
	}
	finalizeTree(doc.Blocks)
	if doc.Blocks == nil {
		doc.Blocks = []*Block{}
	}
	return doc
}

// setOwned splits the lines after a block's bullet line, first, into its
// head (first, then the continuation and property lines under it, up to
// the last such line that is not blank) and its tail (the rest, kept but
// not part of the block), and reads the head's content and properties.
func (b *Block) setOwned(first rawLine, owned []rawLine) {
	k := -1
	for i, ln := range owned {
		if !continues(ln.text, b.indent) {
			break
		}
		if !isBlank(ln.text) {
			k = i
		}
	}
	b.head = make([]rawLine, 1+k+1)
	b.head[0] = first
	copy(b.head[1:], owned[:k+1])
	b.tail = append([]rawLine(nil), owned[k+1:]...)
	head := owned[:k+1]
	if len(head) == 0 {
		return // the bullet's line alone: Content is its text as it stands
	}
	var fence Fence
	fence.first(b.Content, width(b.indent)+2, rawTexts(head, 0))
	var content strings.Builder // one string, not one per line: linear in a long block
	content.WriteString(b.Content)
	for i, ln := range head {
		rest := unindent(ln.text, b.indent)
		if fence.Line(ln.text, rawTexts(head, i+1)) || fence.In() {
			content.WriteByte('\n')
			content.WriteString(rest)
			continue
		}
		if m := propertyMatch(rest); m != nil {
			b.Properties = append(b.Properties, [2]string{m[1], m[2]})
			continue
		}
		content.WriteByte('\n')
		content.WriteString(rest)
	}
	b.Content = content.String()
}

// readPre reads the pre-block's properties (the property lines it starts
// with, as Logseq's page properties) and its content (the rest, without
// leading and trailing blank lines).
func (b *Block) readPre() {
	i := 0
	for i < len(b.head) {
		m := propertyMatch(b.head[i].text)
		if m == nil {
			break
		}
		b.Properties = append(b.Properties, [2]string{m[1], m[2]})
		i++
	}
	var rest []string
	for _, ln := range b.head[i:] {
		rest = append(rest, ln.text)
	}
	b.Content = strings.Trim(strings.Join(rest, "\n"), "\n")
}

// dominant returns the file's most used line ending and indent step.
func dominant(lines []rawLine) (newline, unit string) {
	crlf, lf, tabs := 0, 0, 0
	spaceWidths := map[int]int{}
	for _, ln := range lines {
		switch ln.end {
		case "\r\n":
			crlf++
		case "\n":
			lf++
		}
		indent, _, ok := bullet(ln.text)
		if !ok || indent == "" {
			continue
		}
		if indent[0] == '\t' {
			tabs++
		} else if strings.Trim(indent, " ") == "" {
			spaceWidths[len(indent)]++
		}
	}
	newline = "\n"
	if crlf > lf {
		newline = "\r\n"
	}
	spaces := 0
	minW := 0
	for w, n := range spaceWidths {
		spaces += n
		if minW == 0 || w < minW {
			minW = w
		}
	}
	unit = "\t"
	if spaces > tabs {
		unit = strings.Repeat(" ", max(minW, 2))
	}
	return newline, unit
}

// finalizeTree fills in the derived fields once a block's full content and
// properties are known.
func finalizeTree(blocks []*Block) {
	for _, b := range blocks {
		for _, kv := range b.Properties {
			switch kv[0] {
			case "collapsed":
				if kv[1] == "true" {
					b.Collapsed = true
				}
			case "id":
				b.ID = kv[1]
			}
		}
		if !b.Pre {
			applyMarker(b)
		}
		b.PageRefs, b.BlockRefs = collectRefs(b.Content, b.Properties)
		if b.Children == nil {
			b.Children = []*Block{}
		}
		finalizeTree(b.Children)
	}
}

func applyMarker(b *Block) {
	first := b.Content
	if idx := strings.IndexByte(first, '\n'); idx >= 0 {
		first = first[:idx]
	}
	if first == "" || !strings.ContainsRune("TDLNWC", rune(first[0])) { // no marker starts otherwise
		return
	}
	m := markerLine.FindStringSubmatch(first)
	if m == nil {
		return
	}
	marker := m[1]
	b.Marker = &marker
	b.Priority = m[2]
}
