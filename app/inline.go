package main

import (
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"
)

// DESIGN.md section 2 tokens (light), the ones the outline uses.
var (
	colPrimary  = ui.Hex("#18181B")
	colTertiary = ui.Hex("#A1A1AA")
	colAccent   = ui.Hex("#4F46E5")
	colLink     = ui.Hex("#2563EB")
	colTag      = ui.Hex("#0D9488")
	colDoing    = ui.Hex("#D97706")
	colDone     = ui.Hex("#059669")
	colCanceled = ui.Hex("#F43F5E")
	colHover    = ui.RGBA(0, 0, 0, 0.04)
)

// tokKind is what a run of a block's Markdown is.
type tokKind int

const (
	tokPlain  tokKind = iota
	tokPunct          // **, [[, ]]: shown dimmed while editing, hidden at rest
	tokBold           // the words between ** and **
	tokLink           // the name inside [[ ]]
	tokTag            // #tag or #[[tag]] (the # included for a plain tag)
	tokMarker         // TODO, DOING, DONE, ... at the start of the block
)

// tok is a run of a block's text, in runes, as TextRange counts them.
type tok struct {
	start, end int
	kind       tokKind
}

var markers = []string{"TODO", "DOING", "DONE", "LATER", "NOW", "WAITING", "CANCELED"}

// tokenize splits a block's Markdown into the runs DESIGN.md section 3
// styles: a task marker, **bold**, [[links]], #tags and #[[tags]]. It is the
// M0 subset; the full inline grammar (code spans, ((refs)), properties)
// comes with the real editor.
func tokenize(s string) []tok {
	r := []rune(s)
	var out []tok
	plainFrom := 0
	emit := func(t tok) {
		if t.start > plainFrom {
			out = append(out, tok{plainFrom, t.start, tokPlain})
		}
		out = append(out, t)
		plainFrom = t.end
	}
	i := 0
	for _, m := range markers {
		if strings.HasPrefix(s, m) && (len(s) == len(m) || s[len(m)] == ' ') {
			emit(tok{0, len(m), tokMarker})
			i = len(m)
			break
		}
	}
	at := func(i int, p string) bool { return strings.HasPrefix(string(r[i:min(len(r), i+len(p))]), p) }
	find := func(from int, p string) int {
		for j := from; j+len([]rune(p)) <= len(r); j++ {
			if at(j, p) {
				return j
			}
		}
		return -1
	}
	for i < len(r) {
		switch {
		case at(i, "**"):
			if j := find(i+2, "**"); j > i+2 {
				emit(tok{i, i + 2, tokPunct})
				emit(tok{i + 2, j, tokBold})
				emit(tok{j, j + 2, tokPunct})
				i = j + 2
				continue
			}
		case at(i, "#[["):
			if j := find(i+3, "]]"); j > i+3 {
				emit(tok{i, i + 3, tokPunct})
				emit(tok{i + 3, j, tokTag})
				emit(tok{j, j + 2, tokPunct})
				i = j + 2
				continue
			}
		case at(i, "[["):
			if j := find(i+2, "]]"); j > i+2 {
				emit(tok{i, i + 2, tokPunct})
				emit(tok{i + 2, j, tokLink})
				emit(tok{j, j + 2, tokPunct})
				i = j + 2
				continue
			}
		case r[i] == '#' && (i == 0 || unicode.IsSpace(r[i-1])):
			j := i + 1
			for j < len(r) && !unicode.IsSpace(r[j]) && !strings.ContainsRune(",.!?;:\"'()[]", r[j]) {
				j++
			}
			if j > i+1 {
				emit(tok{i, j, tokTag})
				i = j
				continue
			}
		}
		i++
	}
	if plainFrom < len(r) {
		out = append(out, tok{plainFrom, len(r), tokPlain})
	}
	return out
}

// marker returns the block's task marker, "" for none.
func marker(s string) string {
	for _, t := range tokenize(s) {
		if t.kind == tokMarker {
			return string([]rune(s)[t.start:t.end])
		}
	}
	return ""
}

// editRanges colors the Markdown of the block being edited (DESIGN.md
// section 3, Editing): punctuation in text/tertiary, link names in link at
// 500, tags in tag at 500, bold words at 700. The words keep the input's
// text/primary.
func editRanges(s string) []ui.TextRange {
	var out []ui.TextRange
	for _, t := range tokenize(s) {
		switch t.kind {
		case tokPunct:
			out = append(out, ui.TextRange{Start: t.start, End: t.end, Color: colTertiary})
		case tokBold:
			out = append(out, ui.TextRange{Start: t.start, End: t.end, Weight: 700})
		case tokLink:
			out = append(out, ui.TextRange{Start: t.start, End: t.end, Color: colLink, Weight: 500})
		case tokTag:
			out = append(out, ui.TextRange{Start: t.start, End: t.end, Color: colTag, Weight: 500})
		case tokMarker:
			out = append(out, ui.TextRange{Start: t.start, End: t.end, Color: colTertiary, Weight: 500})
		}
	}
	return out
}

// restSpans renders a block that is not being edited (DESIGN.md section 3):
// the marker becomes the checkbox the row draws, so it is left out here;
// ** is hidden and the words are bold; [[ ]] stay, in text/tertiary, around
// the name in link at 500; tags are in tag at 500 with their #. A DONE or
// CANCELED block's text is struck through in its color.
func restSpans(s string) []ui.Span {
	r := []rune(s)
	m := marker(s)
	base := ui.Span{Color: colPrimary}
	switch m {
	case "DONE":
		base = ui.Span{Color: colTertiary, Strikethrough: true}
	case "CANCELED":
		base = ui.Span{Color: colCanceled, Strikethrough: true}
	case "DOING", "NOW":
		base = ui.Span{Color: colDoing}
	}
	var out []ui.Span
	toks := tokenize(s)
	for k, t := range toks {
		sp := base
		sp.Text = string(r[t.start:t.end])
		switch t.kind {
		case tokMarker:
			continue
		case tokPlain:
			if k > 0 && toks[k-1].kind == tokMarker {
				sp.Text = strings.TrimPrefix(sp.Text, " ")
			}
		case tokPunct:
			if strings.Contains(sp.Text, "*") {
				continue // ** is hidden at rest
			}
			sp.Color = colTertiary
		case tokBold:
			sp.Weight = 700
		case tokLink:
			sp.Color, sp.Weight = colLink, 500
		case tokTag:
			sp.Color, sp.Weight = colTag, 500
		}
		if sp.Text != "" {
			out = append(out, sp)
		}
	}
	if len(out) == 0 {
		out = append(out, ui.Span{Text: " "}) // an empty block keeps its line
	}
	return out
}
