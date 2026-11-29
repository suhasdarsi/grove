package main

import (
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"
)

// tokKind is what a run of a block's Markdown is.
type tokKind int

const (
	tokPlain     tokKind = iota
	tokPunct             // **, [[, ]], `, ~~, ^^, *, _, ((, )): dim while editing, hidden at rest (but [[ ]])
	tokBold              // **words**
	tokItalic            // *words* or _words_
	tokCode              // `code`
	tokStrike            // ~~words~~
	tokHighlight         // ^^words^^
	tokLink              // the name inside [[ ]]
	tokTag               // #tag, or the name of #[[tag]]
	tokMarker            // TODO, DOING, DONE, ... at the start of the block
	tokPriority          // [#A], [#B], [#C]
	tokBlockRef          // the id inside (( ))
)

// tok is a run of a block's text, in runes, as TextRange counts them.
type tok struct {
	start, end int
	kind       tokKind
}

var markers = []string{"TODO", "DOING", "DONE", "LATER", "NOW", "WAITING", "CANCELED"}

// tokenize splits a block's Markdown into the runs DESIGN.md section 3
// styles. Runs do not nest: inside **bold** a [[link]] is bold text, not a
// link (a known limit, listed in the M2 report).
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
	at := func(i int, p string) bool {
		pr := []rune(p)
		if i+len(pr) > len(r) {
			return false
		}
		for k, ch := range pr {
			if r[i+k] != ch {
				return false
			}
		}
		return true
	}
	find := func(from int, p string) int {
		for j := from; j < len(r); j++ {
			if r[j] == '\n' && p != "`" {
				return -1 // inline runs end at the line's end
			}
			if at(j, p) {
				return j
			}
		}
		return -1
	}
	// wrap emits open, inner and close runs for a delimited span.
	wrap := func(i, open, j, close int, kind tokKind) int {
		emit(tok{i, i + open, tokPunct})
		emit(tok{i + open, j, kind})
		emit(tok{j, j + close, tokPunct})
		return j + close
	}
	i := 0
	for _, m := range markers {
		if strings.HasPrefix(s, m) && (len(s) == len(m) || s[len(m)] == ' ' || s[len(m)] == '\n') {
			emit(tok{0, len(m), tokMarker})
			i = len(m)
			break
		}
	}
	for i < len(r) {
		switch {
		case at(i, "[#") && i+3 < len(r) && strings.ContainsRune("ABC", r[i+2]) && r[i+3] == ']':
			emit(tok{i, i + 4, tokPriority})
			i += 4
			continue
		case r[i] == '`':
			if j := find(i+1, "`"); j > i+1 {
				i = wrap(i, 1, j, 1, tokCode)
				continue
			}
		case at(i, "**"):
			if j := find(i+2, "**"); j > i+2 {
				i = wrap(i, 2, j, 2, tokBold)
				continue
			}
		case at(i, "~~"):
			if j := find(i+2, "~~"); j > i+2 {
				i = wrap(i, 2, j, 2, tokStrike)
				continue
			}
		case at(i, "^^"):
			if j := find(i+2, "^^"); j > i+2 {
				i = wrap(i, 2, j, 2, tokHighlight)
				continue
			}
		case at(i, "(("):
			if j := find(i+2, "))"); j > i+2 {
				i = wrap(i, 2, j, 2, tokBlockRef)
				continue
			}
		case at(i, "#[["):
			if j := find(i+3, "]]"); j > i+3 {
				i = wrap(i, 3, j, 2, tokTag)
				continue
			}
		case at(i, "[["):
			if j := find(i+2, "]]"); j > i+2 {
				i = wrap(i, 2, j, 2, tokLink)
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
		case (r[i] == '*' || r[i] == '_') && (i == 0 || !isWord(r[i-1])) && i+1 < len(r) && !unicode.IsSpace(r[i+1]):
			d := string(r[i])
			if j := find(i+1, d); j > i+1 && !unicode.IsSpace(r[j-1]) && (j+1 == len(r) || !isWord(r[j+1])) {
				i = wrap(i, 1, j, 1, tokItalic)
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

func isWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// marker returns the block's task marker, "" for none.
func marker(s string) string {
	for _, m := range markers {
		if strings.HasPrefix(s, m) && (len(s) == len(m) || s[len(m)] == ' ' || s[len(m)] == '\n') {
			return m
		}
	}
	return ""
}

// editRanges colors the Markdown of the block being edited (DESIGN.md
// section 3, Editing): the punctuation in text/tertiary and the words in
// text/primary, links and tags keeping their colors at 500 and bold at 600
// so the words do not jump as the block goes in and out of editing. An
// input's ranges take a color and a weight only, so code is not in mono
// and highlight has no wash while editing.
func editRanges(s string, th *theme) []ui.TextRange {
	var out []ui.TextRange
	for _, t := range tokenize(s) {
		r := ui.TextRange{Start: t.start, End: t.end}
		switch t.kind {
		case tokPunct, tokPriority:
			r.Color = th.text3
		case tokBold:
			r.Weight = 600
		case tokLink:
			r.Color, r.Weight = th.link, 500
		case tokTag:
			r.Color, r.Weight = th.tag, 500
		case tokMarker:
			r.Color, r.Weight = th.text3, 500
		case tokCode, tokBlockRef:
			r.Color = th.text2
		default:
			continue
		}
		out = append(out, r)
	}
	return out
}

// restSpans renders a block that is not being edited (DESIGN.md section 3).
// The marker becomes the checkbox the row draws, so it is left out; the
// priority shows in JetBrains Mono, text/tertiary; ** ~~ ^^ ` * _ and (( ))
// are hidden and their words styled; [[ ]] stay, in text/tertiary, around
// the name in link at 500; tags are in tag at 500 with their #. A block
// reference shows the text of the block it names (resolve), as a chip. A
// DOING block's text is in task/doing, a DONE one struck through in
// text/tertiary, a CANCELED one struck through in task/canceled.
func restSpans(s string, th *theme, resolve func(id string) string) []ui.Span {
	r := []rune(s)
	base := ui.Span{Color: th.text}
	switch marker(s) {
	case "DONE":
		base = ui.Span{Color: th.text3, Strikethrough: true}
	case "CANCELED":
		base = ui.Span{Color: th.canceled, Strikethrough: true}
	case "DOING", "NOW":
		base = ui.Span{Color: th.doing}
	}
	var out []ui.Span
	toks := tokenize(s)
	for k, t := range toks {
		sp := base
		sp.Text = string(r[t.start:t.end])
		if k > 0 && toks[k-1].kind == tokMarker {
			sp.Text = strings.TrimPrefix(sp.Text, " ")
		}
		switch t.kind {
		case tokMarker:
			continue
		case tokPunct:
			if sp.Text != "[[" && sp.Text != "]]" && sp.Text != "#[[" {
				continue
			}
			if sp.Text == "#[[" {
				sp.Text, sp.Color, sp.Weight = "#", th.tag, 500
				break
			}
			if k > 0 && toks[k-1].kind == tokTag || k+1 < len(toks) && toks[k+1].kind == tokTag {
				continue // the brackets of #[[tag]] are hidden
			}
			sp.Color = th.text3
		case tokPriority:
			sp.Font, sp.Size, sp.Color, sp.Strikethrough = fontMono, 13, th.text3, false
		case tokBold:
			sp.Weight = 600
		case tokItalic:
			sp.Italic = true
		case tokCode:
			sp.Font, sp.Size = fontMono, 13
			sp.Background, sp.Radius, sp.PaddingX = th.hover, 4, 3
		case tokStrike:
			sp.Strikethrough = true
		case tokHighlight:
			sp.Background, sp.Radius = th.highlight, 2
		case tokLink:
			sp.Color, sp.Weight = th.link, 500
		case tokTag:
			sp.Color, sp.Weight = th.tag, 500
		case tokBlockRef:
			text := sp.Text
			if resolve != nil {
				if got := resolve(sp.Text); got != "" {
					text = got
				}
			}
			sp = ui.Span{Text: text, Color: th.text2, Italic: true, Background: th.hover,
				Radius: 4, PaddingX: 6, PaddingY: 2}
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
