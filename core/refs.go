package core

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// scanText walks text (which may hold several "\n"-joined lines) outside of
// fenced code blocks and inline code spans, and calls onPageRef for every
// [[Name]], #name or #[[two words]] it finds, and onBlockRef for every
// ((uuid)). Page references keep their first-seen original casing; callers
// that need case-insensitive sets build that themselves.
func scanText(text string, onPageRef func(string), onBlockRef func(string)) {
	if !strings.ContainsAny(text, "`~") { // no fence can open: every line is scanned
		for {
			i := strings.IndexByte(text, '\n')
			if i < 0 {
				scanLine(text, onPageRef, onBlockRef)
				return
			}
			scanLine(text[:i], onPageRef, onBlockRef)
			text = text[i+1:]
		}
	}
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
	if !strings.ContainsAny(line, "\\`#[(") { // what every reference starts with
		return
	}
	var buf [256]rune // most lines: no allocation for their runes
	r := buf[:0]
	ascii := true
	for _, c := range line {
		r = append(r, c)
		ascii = ascii && c < utf8.RuneSelf
	}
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
				pageRef(onPageRef, runeString(line, r, ascii, i+3, close))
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
			onPageRef(runeString(line, r, ascii, i+1, j))
			i = j
		case i+1 < n && r[i] == '[' && r[i+1] == '[':
			if close := indexOf(r, i+2, "]]"); close >= 0 {
				pageRef(onPageRef, runeString(line, r, ascii, i+2, close))
				i = close + 2
			} else {
				i++
			}
		case i+1 < n && r[i] == '(' && r[i+1] == '(':
			if close := indexOf(r, i+2, "))"); close >= 0 {
				onBlockRef(runeString(line, r, ascii, i+2, close))
				i = close + 2
			} else {
				i++
			}
		default:
			i++
		}
	}
}

// pageRef reports a bracketed name as the page it names: "[[ Foo ]]" is
// Foo's, and "[[ ]]" names none.
func pageRef(on func(string), name string) {
	if name = strings.TrimSpace(name); name != "" {
		on(name)
	}
}

// runeString is string(r[from:to]), r being s's runes: for an ASCII s,
// where runes are bytes, the same text sliced from s without a copy.
func runeString(s string, r []rune, ascii bool, from, to int) string {
	if ascii {
		return s[from:to]
	}
	return string(r[from:to])
}

func isPriorityLetter(r rune) bool {
	return r == 'A' || r == 'B' || r == 'C'
}

func isTagChar(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r) || r == '_' || r == '-' || r == '/' // a mark: Devanagari's vowel signs, an accent written apart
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
	var pageSeen, blockSeen seenSet
	addPage := func(name string) {
		if pageSeen.add(strings.ToLower(name)) {
			pageRefs = append(pageRefs, name)
		}
	}
	addBlock := func(id string) {
		if blockSeen.add(id) {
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

// seenSet is a set of strings: the first few searched in order, in the
// set itself (no allocation for most blocks), a map past those.
type seenSet struct {
	small [16]string
	n     int
	m     map[string]bool
}

// add reports whether key is new, and adds it.
func (s *seenSet) add(key string) bool {
	if s.m != nil {
		if s.m[key] {
			return false
		}
		s.m[key] = true
		return true
	}
	if slices.Contains(s.small[:s.n], key) {
		return false
	}
	if s.n < len(s.small) {
		s.small[s.n] = key
		s.n++
		return true
	}
	s.m = make(map[string]bool, 2*len(s.small))
	for _, k := range s.small {
		s.m[k] = true
	}
	s.m[key] = true
	return true
}
