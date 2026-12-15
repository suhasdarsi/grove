package main

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// curly is s with its straight quotes as curly ones, for showing: an
// apostrophe inside or after a word closes (Doesn't, CrowdStrike's), a
// quote after a space, a bracket or at the start opens. The note's own
// text is not changed.
func curly(s string) string {
	if !strings.ContainsAny(s, `'"`) {
		return s
	}
	r := []rune(s)
	opens := func(i int) bool {
		if i == 0 {
			return true
		}
		return unicode.IsSpace(r[i-1]) || strings.ContainsRune("([{—–-/“‘", r[i-1]) // after an opening quote too: "'Tis
	}
	for i, ch := range r {
		switch ch {
		case '\'':
			r[i] = pick(opens(i) && i+1 < len(r) && !unicode.IsSpace(r[i+1]), '‘', '’')
		case '"':
			r[i] = pick(opens(i), '“', '”')
		}
	}
	return string(r)
}

// cutWords is text as it shows in at most lines lines of style st at
// width w: whole when it fits (and force is false), else cut after a
// whole word and ended with one ellipsis, never half a word.
func (a *app) cutWords(c *ui.Context, text string, st textStyle, w float32, lines int, force bool) string {
	if lines < 1 {
		lines = 1
	}
	if !force && a.linesOf(c, text, st, w) <= lines {
		return text
	}
	words := strings.Fields(text)
	build := func(k int) string {
		return strings.TrimRight(strings.Join(words[:k], " "), ".,;:!?-–— ") + "…"
	}
	if force && len(words) > 0 && a.linesOf(c, build(len(words)), st, w) <= lines {
		return build(len(words))
	}
	lo, hi := 1, len(words) // the most words that fit with the ellipsis
	best := 0
	for lo <= hi {
		mid := (lo + hi) / 2
		if a.linesOf(c, build(mid), st, w) <= lines {
			best, lo = mid, mid+1
		} else {
			hi = mid - 1
		}
	}
	if best == 0 {
		if len(words) == 0 {
			return text
		}
		best = 1
	}
	return build(best)
}

var fileNote = regexp.MustCompile(`\s*File:\s*\S+\.[A-Za-z]{1,5}\.?\s*`)

// softMeta is a block's text without its file and publishing notes, but
// with the project it says it is part of: what a card shows when nothing
// else of the page says more.
func softMeta(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, "Draft: "); i == 0 || i > 0 && strings.HasSuffix(strings.TrimRight(s[:i], " "), ".") {
		s = s[:i]
	}
	s = strings.TrimSpace(fileNote.ReplaceAllString(s, " "))
	if strings.HasPrefix(s, "File:") || strings.HasPrefix(s, "Draft:") {
		return ""
	}
	return s
}

// cardIcon is the emoji a page names as its icon (an icon or emoji
// property that is symbols, not an icon's name), or "".
func (a *app) cardIcon(e taggedBlock) string {
	if !e.b.Pre {
		return ""
	}
	for _, key := range []string{"icon", "emoji"} {
		v, ok := core.PreField(e.p.doc.Pre(), key, a.tagDefs)
		v = strings.TrimSpace(v)
		if !ok || v == "" || len([]rune(v)) > 8 || strings.ContainsFunc(v, func(r rune) bool { return r < 0x80 && (unicode.IsLetter(r) || unicode.IsDigit(r)) }) {
			continue
		}
		return v
	}
	return ""
}
