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

// keepEnds gives regenerated lines the endings they were read with, by
// place, not by text: the lines equal from the block's start keep theirs
// by index, those equal from its end by index from the end, and only the
// changed middle keeps end, the block's. One pass each way: an edit
// changes only the bytes of the lines it changed. Old lines are compared
// at indentation ind.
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

// emitHead writes b's head at indentation ind.
func emitHead(out []rawLine, b *Block, ind string, doc *Document) []rawLine {
	if b.edited || len(b.head) == 0 {
		end := lineEnd(b, doc)
		from := len(out)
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
		keepEnds(out[from:], b.head, b.indent, ind)
		return out
	}
	if ind == b.indent {
		return append(out, b.head...)
	}
	for _, ln := range b.head {
		if !isBlank(ln.text) {
			ln.text = ind + ln.text[len(b.indent):]
		}
		out = append(out, ln)
	}
	return out
}

// emitPre writes the pre-block: verbatim, or, once edited, its properties,
// then its content, then the blank lines that ended it as read.
func emitPre(out []rawLine, b *Block, doc *Document) []rawLine {
	if !b.edited {
		out = append(out, b.head...)
		return append(out, b.tail...)
	}
	end := lineEnd(b, doc)
	from := len(out)
	for _, kv := range b.Properties {
		out = append(out, rawLine{kv[0] + ":: " + kv[1], end})
	}
	if b.Content != "" {
		for _, l := range strings.Split(b.Content, "\n") {
			out = append(out, rawLine{l, end})
		}
	}
	n := len(b.head)
	for n > 0 && isBlank(b.head[n-1].text) {
		n--
	}
	keepEnds(out[from:], b.head[:n], "", "")
	out = append(out, b.head[n:]...)
	return append(out, b.tail...)
}
