package core

import (
	"regexp"
	"strings"
)

// Document is a parsed Logseq file: the pre-block (page properties, if any)
// and the tree of real blocks, plus enough about how it was written to
// serialize an untouched parse back out byte for byte.
type Document struct {
	IndentUnit      string // "\t" or "  ", however this file indents
	TrailingNewline bool
	Pre             *Block // nil when the file has no page properties
	Blocks          []*Block
}

var propertyLine = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_-]*):: (.*)$`)

var markerWords = []string{"TODO", "DOING", "DONE", "LATER", "NOW", "WAITING", "CANCELED"}

var markerLine = regexp.MustCompile(`^(TODO|DOING|DONE|LATER|NOW|WAITING|CANCELED)(?:\s+\[#([ABC])\])?(?:\s|$)`)

// ParseBytes parses one Logseq markdown file.
func ParseBytes(raw []byte) *Document {
	text := string(raw)
	trailingNewline := strings.HasSuffix(text, "\n")
	if trailingNewline {
		text = text[:len(text)-1]
	}
	var lines []string
	if text != "" || !trailingNewline {
		lines = strings.Split(text, "\n")
	}

	doc := &Document{TrailingNewline: trailingNewline}

	// The pre-block: property lines at column 0 before the first bullet.
	i := 0
	var preLines []string
	var preProps [][2]string
	for i < len(lines) {
		line := lines[i]
		if strings.HasPrefix(line, "- ") || strings.TrimSpace(line) == "" {
			break
		}
		m := propertyLine.FindStringSubmatch(line)
		if m == nil {
			break
		}
		preLines = append(preLines, line)
		preProps = append(preProps, [2]string{m[1], m[2]})
		i++
	}
	if len(preLines) > 0 {
		if i < len(lines) && strings.TrimSpace(lines[i]) == "" {
			i++
		}
		pre := newBlock()
		pre.Pre = true
		pre.Lines = preLines
		pre.Properties = preProps
		pre.PageRefs, pre.BlockRefs = collectRefs("", preProps)
		doc.Pre = pre
	}
	body := lines[i:]

	doc.IndentUnit = detectIndentUnit(body)
	doc.Blocks = parseBody(body, doc.IndentUnit)
	return doc
}

func detectIndentUnit(lines []string) string {
	sawTab := false
	sawSpace := false
	for _, line := range lines {
		j := 0
		for j < len(line) && (line[j] == ' ' || line[j] == '\t') {
			j++
		}
		if !strings.HasPrefix(line[j:], "- ") {
			continue
		}
		prefix := line[:j]
		if prefix == "" {
			continue
		}
		if strings.Contains(prefix, "\t") {
			sawTab = true
		} else {
			sawSpace = true
		}
	}
	if sawTab {
		return "\t"
	}
	if sawSpace {
		return "  "
	}
	return "\t"
}

func parseBody(lines []string, unit string) []*Block {
	var roots []*Block
	var stack []*Block
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue // blank lines between blocks are not yet preserved
		}
		if depth, rest, ok := bulletDepth(line, unit); ok {
			content := rest[2:]
			b := newBlock()
			b.Lines = []string{"- " + content}
			b.Content = content
			applyMarker(b)
			if depth == 0 {
				roots = append(roots, b)
			} else if depth <= len(stack) {
				parent := stack[depth-1]
				parent.Children = append(parent.Children, b)
			} else {
				// Malformed indentation: treat as a child of the
				// deepest open block rather than losing the line.
				parent := stack[len(stack)-1]
				parent.Children = append(parent.Children, b)
				depth = len(stack)
			}
			if depth < len(stack) {
				stack = stack[:depth]
			}
			stack = append(stack, b)
			continue
		}
		if len(stack) == 0 {
			continue // stray line before any bullet; ignore
		}
		cur := stack[len(stack)-1]
		curDepth := len(stack) - 1
		expectedPrefix := strings.Repeat(unit, curDepth) + "  "
		rest := strings.TrimPrefix(line, expectedPrefix)
		if rest == line {
			// Prefix didn't match exactly (e.g. odd indentation); fall
			// back to whatever whitespace is actually there.
			trimmed := strings.TrimLeft(line, " \t")
			rest = trimmed
		}
		cur.Lines = append(cur.Lines, "  "+rest)
		if m := propertyLine.FindStringSubmatch(rest); m != nil {
			cur.Properties = append(cur.Properties, [2]string{m[1], m[2]})
		} else {
			cur.Content += "\n" + rest
		}
	}
	finalizeTree(roots)
	if roots == nil {
		roots = []*Block{}
	}
	return roots
}

// bulletDepth reports the nesting depth of a bullet line by counting leading
// repeats of unit, and the line with that prefix stripped.
func bulletDepth(line, unit string) (depth int, rest string, ok bool) {
	rest = line
	for strings.HasPrefix(rest, unit) {
		rest = rest[len(unit):]
		depth++
	}
	if strings.HasPrefix(rest, "- ") {
		return depth, rest, true
	}
	return 0, "", false
}

// finalizeTree fills in the derived fields (properties already set during
// parsing are re-scanned here for collapsed/id, and refs are computed) once
// a block's full content and properties are known.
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
	m := markerLine.FindStringSubmatch(first)
	if m == nil {
		return
	}
	marker := m[1]
	b.Marker = &marker
	b.Priority = m[2]
}
