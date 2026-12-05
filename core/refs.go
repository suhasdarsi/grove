package core

import (
	"strings"
	"unicode"
)

// scanText walks text (which may hold several "\n"-joined lines) outside of
// fenced code blocks and inline code spans, and calls onPageRef for every
// [[Name]], #name or #[[two words]] it finds, and onBlockRef for every
// ((uuid)). Page references keep their first-seen original casing; callers
// that need case-insensitive sets build that themselves.
func scanText(text string, onPageRef func(string), onBlockRef func(string)) {
	var fence Fence
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if fence.Line(line, SliceLines(lines, i+1)) || fence.In() {
			continue
		}
		scanLine(line, onPageRef, onBlockRef)
	}
}

func scanLine(line string, onPageRef func(string), onBlockRef func(string)) {
	r := []rune(line)
	n := len(r)
	i := 0
	for i < n {
		if r[i] == '\\' {
			if end := EscapedTagEnd(r, i, n); end > i {
				i = end
				continue
			}
		}
		switch {
		case r[i] == '`':
			// An inline code span runs to the next backtick; skip it
			// whole. An unmatched backtick is just a character.
			j := i + 1
			for j < n && r[j] != '`' {
				j++
			}
			if j < n {
				i = j + 1
			} else {
				i++
			}
		case r[i] == '#' && i+1 < n && r[i+1] == '[' && i+2 < n && r[i+2] == '[':
			if close := indexOf(r, i+3, "]]"); close >= 0 {
				onPageRef(string(r[i+3 : close]))
				i = close + 2
			} else {
				i++
			}
		case r[i] == '#' && i > 0 && r[i-1] == '[' && i+2 < n && isPriorityLetter(r[i+1]) && r[i+2] == ']':
			// "[#A]" is a priority marker, not a tag.
			i += 3
		case r[i] == '#' && i+1 < n && isTagChar(r[i+1]):
			j := i + 1
			for j < n && isTagChar(r[j]) {
				j++
			}
			onPageRef(string(r[i+1 : j]))
			i = j
		case i+1 < n && r[i] == '[' && r[i+1] == '[':
			if close := indexOf(r, i+2, "]]"); close >= 0 {
				onPageRef(string(r[i+2 : close]))
				i = close + 2
			} else {
				i++
			}
		case i+1 < n && r[i] == '(' && r[i+1] == '(':
			if close := indexOf(r, i+2, "))"); close >= 0 {
				onBlockRef(string(r[i+2 : close]))
				i = close + 2
			} else {
				i++
			}
		default:
			i++
		}
	}
}

func isPriorityLetter(r rune) bool {
	return r == 'A' || r == 'B' || r == 'C'
}

func isTagChar(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' || r == '/'
}

// indexOf finds sep in r starting at or after from, returning its rune index.
func indexOf(r []rune, from int, sep string) int {
	seps := []rune(sep)
	for i := from; i+len(seps) <= len(r); i++ {
		ok := true
		for k, c := range seps {
			if r[i+k] != c {
				ok = false
				break
			}
		}
		if ok {
			return i
		}
	}
	return -1
}

// collectRefs gathers the page and block references of a block's own content
// and property values, deduplicating page refs without regard to case
// (keeping the first-seen casing) and block refs exactly.
func collectRefs(content string, properties [][2]string) (pageRefs, blockRefs []string) {
	seenPage := map[string]bool{}
	seenBlock := map[string]bool{}
	addPage := func(name string) {
		key := strings.ToLower(name)
		if !seenPage[key] {
			seenPage[key] = true
			pageRefs = append(pageRefs, name)
		}
	}
	addBlock := func(id string) {
		if !seenBlock[id] {
			seenBlock[id] = true
			blockRefs = append(blockRefs, id)
		}
	}
	scanText(content, addPage, addBlock)
	for _, kv := range properties {
		if !SupertagMarker(kv[0]) { // an icon's name links nothing
			scanText(kv[1], addPage, addBlock)
		}
	}
	if pageRefs == nil {
		pageRefs = []string{}
	}
	if blockRefs == nil {
		blockRefs = []string{}
	}
	return
}
