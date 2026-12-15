package main

import (
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// tokKind is what a run of a block's Markdown is.
type tokKind int

const (
	tokPlain     tokKind = iota
	tokPunct             // **, [[, ]], `, ~~, ^^, *, _, ((, )): dim while editing, hidden at rest (but [[ ]])
	tokCode              // `code`
	tokFence             // a line inside a ``` code fence
	tokFenceMark         // a ``` line opening or closing a fence
	tokLink              // the name inside [[ ]]
	tokTag               // #tag, or the name of #[[tag]]
	tokMarker            // TODO, DOING, DONE, ... at the start of the block
	tokPriority          // [#A], [#B], [#C]
	tokBlockRef          // the id inside (( ))
)

// Styles a run takes from the spans around it: they nest, so a link in
// bold is a bold link.
const (
	styleBold uint8 = 1 << iota
	styleItalic
	styleStrike
	styleHighlight
)

// tok is a run of a block's text, in runes, as TextRange counts them.
// target is the page a link or tag (and its brackets) names, or the id a
// block reference names.
type tok struct {
	start, end int
	kind       tokKind
	style      uint8
	target     string
}

var markers = []string{"TODO", "DOING", "DONE", "LATER", "NOW", "WAITING", "CANCELED"}

// markerFirst is whether a marker starts with a byte.
var markerFirst = func() (first [256]bool) {
	for _, m := range markers {
		first[m[0]] = true
	}
	return first
}()

// tokenize splits a block's Markdown into the runs DESIGN.md section 3
// styles. Lines of a ``` or ~~~ fence are code; elsewhere each line is read on
// its own, inline code first, so a link in code is no link (as core reads
// references).
func tokenize(s string) []tok {
	r := []rune(s)
	var out []tok
	i := 0
	if m := marker(s); m != "" {
		out = append(out, tok{start: 0, end: len(m), kind: tokMarker})
		i = len(m)
	}
	var fence core.Fence
	for i <= len(r) {
		end := i
		for end < len(r) && r[end] != '\n' {
			end++
		}
		in := fence.In()
		isFence := fence.LineRunes(r[i:end], core.RuneLines(r, end+1))
		switch {
		case isFence || in:
			if end > i {
				out = append(out, tok{start: i, end: end, kind: pick(isFence, tokFenceMark, tokFence)})
			}
		default:
			out = tokRange(r, i, end, 0, out)
		}
		if end < len(r) {
			out = append(out, tok{start: end, end: end + 1, kind: tokPlain})
		}
		i = end + 1
	}
	return out
}

// tokRange reads r[from:to], one line, with the styles around it.
func tokRange(r []rune, from, to int, style uint8, out []tok) []tok {
	plain := from
	emit := func(t tok) {
		if t.start > plain {
			out = append(out, tok{start: plain, end: t.start, kind: tokPlain, style: style})
		}
		if t.end > t.start {
			t.style |= style
			out = append(out, t)
		}
		plain = t.end
	}
	at := func(i int, p string) bool {
		k := 0
		for _, ch := range p {
			if i+k >= to || r[i+k] != ch {
				return false
			}
			k++
		}
		return true
	}
	find := func(from int, p string) int {
		for j := from; j < to; j++ {
			if at(j, p) {
				return j
			}
		}
		return -1
	}
	// nest emits a styled span: its punctuation, and its inside read again.
	nest := func(i, open, j, close int, st uint8) int {
		emit(tok{start: i, end: i + open, kind: tokPunct})
		out = tokRange(r, i+open, j, style|st, out)
		plain = j
		emit(tok{start: j, end: j + close, kind: tokPunct})
		return j + close
	}
	// wrap emits a span whose inside is one run: code, a link, a reference.
	wrap := func(i, open, j, close int, kind tokKind) int {
		target := ""
		if kind == tokLink || kind == tokTag || kind == tokBlockRef {
			target = strings.TrimSpace(string(r[i+open : j]))
		}
		emit(tok{start: i, end: i + open, kind: tokPunct, target: target})
		emit(tok{start: i + open, end: j, kind: kind, target: target})
		emit(tok{start: j, end: j + close, kind: tokPunct, target: target})
		return j + close
	}
	i := from
	for i < to {
		if r[i] == '\\' {
			if end := core.EscapedTagEnd(r, i, to); end > i {
				emit(tok{start: i, end: i + 1, kind: tokPunct})
				emit(tok{start: i + 1, end: end, kind: tokPlain})
				i = end
				continue
			}
		}
		switch {
		case at(i, "[#") && i+3 < to && strings.ContainsRune("ABC", r[i+2]) && r[i+3] == ']':
			emit(tok{start: i, end: i + 4, kind: tokPriority})
			i += 4
			continue
		case r[i] == '`':
			if j := find(i+1, "`"); j > i+1 {
				i = wrap(i, 1, j, 1, tokCode)
				continue
			}
		case at(i, "**"):
			if j := find(i+2, "**"); j > i+2 {
				i = nest(i, 2, j, 2, styleBold)
				continue
			}
		case at(i, "~~"):
			if j := find(i+2, "~~"); j > i+2 {
				i = nest(i, 2, j, 2, styleStrike)
				continue
			}
		case at(i, "^^"):
			if j := find(i+2, "^^"); j > i+2 {
				i = nest(i, 2, j, 2, styleHighlight)
				continue
			}
		case at(i, "=="):
			if j := find(i+2, "=="); j > i+2 {
				i = nest(i, 2, j, 2, styleHighlight)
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
		case r[i] == '#' && (i == 0 || unicode.IsSpace(r[i-1]) || r[i-1] == '(' || r[i-1] == '*' || r[i-1] == '_'):
			j := i + 1
			for j < to && isTagChar(r[j]) {
				j++
			}
			if j > i+1 {
				emit(tok{start: i, end: j, kind: tokTag, target: string(r[i+1 : j])})
				i = j
				continue
			}
		case (r[i] == '*' || r[i] == '_') && (i == 0 || !isWord(r[i-1])) && i+1 < to && !unicode.IsSpace(r[i+1]):
			d := string(r[i])
			if j := find(i+1, d); j > i+1 && !unicode.IsSpace(r[j-1]) && (j+1 >= to || !isWord(r[j+1])) {
				i = nest(i, 1, j, 1, styleItalic)
				continue
			}
		}
		i++
	}
	if plain < to {
		out = append(out, tok{start: plain, end: to, kind: tokPlain, style: style})
	}
	return out
}

func isWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// isTagChar is what a #tag is made of, as core reads tags (so the tag a
// click opens is the one the index knows).
func isTagChar(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r) || r == '_' || r == '-' || r == '/' // a mark: Devanagari's vowel signs, an accent written apart
}

// marker returns the block's task marker, "" for none.
func marker(s string) string {
	if s == "" || !markerFirst[s[0]] { // most blocks: no marker starts so
		return ""
	}
	for _, m := range markers {
		if strings.HasPrefix(s, m) && (len(s) == len(m) || s[len(m)] == ' ' || s[len(m)] == '\n') {
			return m
		}
	}
	return ""
}

// linkAt returns the page (or, for a block reference, the id) the run
// holding rune offset i of s names: a caret inside [[Name]], on its
// brackets or at either end of it, is in the link. ok is false when there
// is none.
func linkAt(s string, i int) (target string, kind tokKind, ok bool) {
	toks := tokenize(s)
	for k, t := range toks {
		if t.target == "" || i < t.start || i > t.end {
			continue
		}
		kind := t.kind
		if kind == tokPunct { // a bracket: the kind is its link's
			for _, u := range toks[max(k-1, 0):min(k+2, len(toks))] {
				if u.kind != tokPunct && u.target == t.target {
					kind = u.kind
				}
			}
		}
		return t.target, kind, true
	}
	return "", 0, false
}

// editRanges colors the Markdown of the block being edited (DESIGN.md
// section 3, Editing): the punctuation in text/tertiary and the words in
// text/primary, links and tags keeping their colors at the text's weight
// (bold, 600, only inside ** **) so the words do not jump as the block
// goes in and out of editing. An
// input's ranges take a color and a weight only, so code is not in mono
// and highlight has no wash while editing.
func editRanges(s string, th *theme, sel ...int) []ui.TextRange {
	var out []ui.TextRange
	toks := tokenize(s)
	hide := hiddenBrackets(toks, sel)
	for k, t := range toks {
		r := ui.TextRange{Start: t.start, End: t.end}
		if t.style&styleBold != 0 {
			r.Weight = 600
		}
		switch t.kind {
		case tokPunct:
			r.Color, r.Weight = th.text3, 0
			if hide[k] {
				r.Color = bracketFaint(th)
			}
		case tokPriority:
			r.Color, r.Weight = th.text2, 0
		case tokLink: // the colour tells a link, never the weight
			r.Color = th.link
		case tokTag:
			r.Color, _ = tagColors(t.target, th)
		case tokMarker:
			r.Color, r.Weight = th.text2, 500
		case tokCode, tokBlockRef, tokFence, tokFenceMark:
			r.Color = th.text2
		}
		if r.Color == (ui.Color{}) && r.Weight == 0 {
			continue
		}
		if r.Weight != 0 {
			r.Weight = wt(r.Weight)
		}
		out = append(out, r)
	}
	return out
}

// bracketFaint is a bracket of a link the caret is not in, in the block
// being edited: barely there. An input's range can change only a colour
// and a weight, not take the bracket's width away, so a bracket made
// invisible would leave a gap that reads as a stray double space; a faint
// one says what the room is. The link the caret is in shows its brackets
// in text/tertiary, and at rest they are gone (restRuns).
func bracketFaint(th *theme) ui.Color { return th.text3.Alpha(0.3) }

// hiddenBrackets is the indexes of toks whose [[ and ]] are hidden in the
// block being edited: those of each link the selection (sel is its two
// ends, in runes; none means no selection known) does not touch, as
// Craft shows them; all of them show while linkBrackets is on or the
// selection is unknown.
func hiddenBrackets(toks []tok, sel []int) map[int]bool {
	if linkBrackets || len(sel) != 2 {
		return nil
	}
	lo, hi := min(sel[0], sel[1]), max(sel[0], sel[1])
	var out map[int]bool
	for k, t := range toks {
		if t.kind != tokLink || k == 0 || k+1 >= len(toks) || toks[k-1].kind != tokPunct || toks[k+1].kind != tokPunct {
			continue
		}
		open, shut := toks[k-1], toks[k+1]
		if lo <= shut.end && hi >= open.start { // the selection touches the link, its brackets included
			continue
		}
		if out == nil {
			out = map[int]bool{}
		}
		out[k-1], out[k+1] = true, true
	}
	return out
}

// linkBrackets is whether a block at rest shows its links' [[ ]]
// (Settings › Appearance, settings.ShowBrackets); useType sets it each
// frame. Off by default (Craft's way): the block edited shows the
// brackets of the link its caret is in, whose text is the file's.
var linkBrackets = false

// run is one span of a block at rest and where it comes from: the source
// runes [src0, src1) of the block's Markdown, and the page (or block id)
// it links to, if any.
type run struct {
	span       ui.Span
	src0, src1 int
	target     string
	kind       tokKind
}

// restSpans renders a block that is not being edited (DESIGN.md section 3).
func restSpans(s string, th *theme, resolve func(id string) string) []ui.Span {
	return spansOf(restRuns(s, th, resolve))
}

func spansOf(runs []run) []ui.Span {
	out := make([]ui.Span, len(runs))
	for i, r := range runs {
		out[i] = r.span
	}
	return atWeight(out)
}

// atWeight moves the weights spans set to the chosen text weight (wt),
// in place; a span without one takes its element's, moved already.
func atWeight(spans []ui.Span) []ui.Span {
	for i := range spans {
		if spans[i].Weight != 0 {
			spans[i].Weight = wt(spans[i].Weight)
		}
	}
	return spans
}

// restRuns is restSpans with where each span comes from. The marker
// becomes the checkbox the row draws, so it is left out; the priority
// is a caption-size chip with its letter; ** ~~ ^^ ` * _ and (( )) are
// hidden and their words styled, nested styles adding up; [[ ]] stay, in
// text/tertiary, around the name in link; tags are in tag with their #.
// Links and tags are told by their colour alone: their weight is the
// text's around them, bold only inside ** **. A block reference shows the text of the block it names
// (resolve), as a chip. A DOING block's text is in task/doing, a DONE one
// struck through in text/secondary, a CANCELED one struck through in
// text/secondary too.
func restRuns(s string, th *theme, resolve func(id string) string, tagName ...func(string) string) []run {
	r := []rune(s)
	base := ui.Span{Color: th.text}
	switch marker(s) {
	case "DONE":
		base = ui.Span{Color: th.text2, Strikethrough: true}
	case "CANCELED":
		base = ui.Span{Color: th.text2, Strikethrough: true} // muted, never the error red
	case "DOING", "NOW":
		base = ui.Span{Color: th.doing}
		if look.calmTasks {
			base.Color = th.text
		}
	}
	var out []run
	toks := tokenize(s)
	for k, t := range toks {
		sp := base
		src0 := t.start
		sp.Text = string(r[t.start:t.end])
		if k > 0 && toks[k-1].kind == tokMarker && strings.HasPrefix(sp.Text, " ") {
			sp.Text = sp.Text[1:]
			src0++
		}
		if t.style&styleBold != 0 {
			sp.Weight = 600
		}
		if t.style&styleItalic != 0 {
			sp.Italic = true
		}
		if t.style&styleStrike != 0 {
			sp.Strikethrough = true
		}
		if t.style&styleHighlight != 0 {
			sp.Background, sp.Radius, sp.PaddingX, sp.PaddingY = th.highlight, 3, 2, 1
		}
		switch t.kind {
		case tokMarker:
			continue
		case tokPunct:
			if sp.Text != "[[" && sp.Text != "]]" && sp.Text != "#[[" {
				continue
			}
			if sp.Text == "#[[" {
				continue // the bracketed supertag draws its own #
			}
			if !linkBrackets {
				continue // Settings › Appearance: the link's colour says it is one
			}
			if k > 0 && toks[k-1].kind == tokTag || k+1 < len(toks) && toks[k+1].kind == tokTag {
				continue // the brackets of #[[tag]] are hidden
			}
			sp.Color = th.text3
		case tokPriority: // a caption-size chip with the letter (DESIGN.md 0.9)
			sp = ui.Span{Text: strings.Trim(sp.Text, "[#]"), Size: tsCaption.size, Weight: 600, Color: th.text2,
				Background: th.hover, Radius: 4, PaddingX: 5, PaddingY: 1}
		case tokCode: // on a chip; linkText draws its rim (DESIGN.md 0.12)
			sp.Font, sp.Size, sp.Color = codeFace, tsMono.size, th.text
			sp.Background, sp.Radius, sp.PaddingX = th.codeBg, 3, 3
		case tokFence, tokFenceMark: // on the block's code panel (codePanel), not a chip
			sp.Font, sp.Size, sp.Color = codeFace, tsMono.size, th.text
		case tokLink: // its color wins over the styles around it (DESIGN.md section 3)
			sp.Color = th.link
			sp.Italic, sp.Strikethrough = false, base.Strikethrough // the weight is the text's: bold only in ** **
			sp.Background, sp.Radius, sp.PaddingX, sp.PaddingY = ui.Color{}, 0, 0, 0
		case tokTag:
			if k > 0 && toks[k-1].kind == tokPunct && string(r[toks[k-1].start:t.start]) == "#[[" {
				sp.Text = "#" + sp.Text
				src0 = toks[k-1].start
			}
			if len(tagName) > 0 {
				sp.Text = "#" + tagName[0](t.target)
			}
			w := sp.Weight
			sp = supertagSpan(sp.Text, th)
			sp.Strikethrough, sp.Weight = base.Strikethrough, w
		case tokBlockRef:
			text := sp.Text
			if resolve != nil {
				if got := resolve(sp.Text); got != "" {
					text = got
				}
			}
			sp = ui.Span{Text: text, Color: th.text2, Italic: true, Background: th.hover,
				Radius: 4, PaddingX: 6, PaddingY: 2, Weight: sp.Weight}
		}
		if sp.Text != "" {
			out = append(out, run{span: sp, src0: src0, src1: t.end, target: t.target, kind: t.kind})
		}
	}
	out = hidePrefix(s, out, th)
	if len(out) == 0 {
		out = append(out, run{span: ui.Span{Text: " "}}) // an empty block keeps its line
	}
	return out
}

// hidePrefix takes a heading's "## " or a quote's "> " out of the runs
// at rest; a heading's words take its style's weight and tracking, and
// ### and deeper text/secondary (the row sets the size).
func hidePrefix(s string, out []run, th *theme) []run {
	lv, from, to := headingAt(s)
	if lv == 0 {
		var ok bool
		if from, to, ok = quoteAt(s); !ok {
			return out
		}
	}
	kept := out[:0]
	for _, r := range out { // the prefix is ASCII after an ASCII lead: bytes are runes
		if r.src0 < to && r.src1 > from && r.src0 >= from {
			cut := min(to-r.src0, runeLen(r.span.Text))
			r.span.Text = string([]rune(r.span.Text)[cut:])
			r.src0 = to
		}
		if lv > 0 {
			st := headingStyle(lv)
			r.span.Weight = max(r.span.Weight, st.weight)
			if st.track != 0 && r.span.LetterSpacing == 0 {
				r.span.LetterSpacing = st.track * st.size
			}
			if th != nil && (r.span.Color.A == 0 || r.span.Color == th.text) {
				if lv >= 3 {
					r.span.Color = th.text2
				} else if th.titleInk.A != 0 {
					r.span.Color = th.titleInk
				}
			}
		}
		if r.span.Text != "" {
			kept = append(kept, r)
		}
	}
	return kept
}

// textHit is what is under a point of a block shown at rest: the source
// offset nearest it (where a click puts the caret) and the link whose
// glyphs it is over, if any (run is -1 when none).
type textHit struct {
	src    int
	run    int
	target string
	kind   tokKind
}

// hitRuns finds what is at (x, y), relative to the text's top left, in
// runs laid out as a row's text is (Paper Mono at size, line height lh, width
// w, at the chosen weight and options): by shaping them as MyGo draws them.
func hitRuns(runs []run, family string, size, lh, w, x, y float32) textHit {
	f := fontIn(family, size, wt(400))
	f.LineHeight = lh
	l := ui.ShapeRichText(spansOf(runs), f, w)
	// display rune offset of each run, and UTF-16 offset of each rune
	var disp []rune
	starts := make([]int, len(runs)+1)
	for i, r := range runs {
		starts[i] = len(disp)
		disp = append(disp, []rune(r.span.Text)...)
	}
	starts[len(runs)] = len(disp)
	u16 := make([]int, len(disp)+1)
	for i, ch := range disp {
		u16[i+1] = u16[i] + len(utf16.Encode([]rune{ch}))
	}
	idx := l.IndexAt(ui.Point{X: x, Y: y})
	d := 0
	for d < len(disp) && u16[d] < idx {
		d++
	}
	hit := textHit{run: -1}
	// the glyph under the point: just before the nearest caret or just after it
	for _, g := range []int{d - 1, d} {
		if g < 0 || g >= len(disp) || disp[g] == '\n' {
			continue
		}
		c0, c1 := l.Caret(u16[g]), l.Caret(u16[g+1])
		if c0.Y != c1.Y || y < c0.Y || y >= c0.Y+c0.H {
			continue
		}
		if x >= min(c0.X, c1.X) && x < max(c0.X, c1.X) {
			for k := range runs {
				if g >= starts[k] && g < starts[k+1] && runs[k].target != "" {
					hit.run, hit.target, hit.kind = k, runs[k].target, runs[k].kind
				}
			}
		}
	}
	if hit.kind == tokPunct { // a bracket: the kind is its link's
		for _, r := range runs[max(hit.run-1, 0):min(hit.run+2, len(runs))] {
			if r.kind != tokPunct && r.target == hit.target {
				hit.kind = r.kind
			}
		}
	}
	// the source offset of display offset d
	for k := range runs {
		if d < starts[k] || d > starts[k+1] || runs[k].src0 == runs[k].src1 && runs[k].target == "" {
			continue
		}
		o, n := d-starts[k], starts[k+1]-starts[k]
		rk := runs[k]
		if n == rk.src1-rk.src0 { // shown as written
			hit.src = rk.src0 + o
		} else if o*2 < n { // shown otherwise (a chip, "#" for "#[["): its nearer end
			hit.src = rk.src0
		} else {
			hit.src = rk.src1
		}
		if d < starts[k+1] {
			break
		}
	}
	return hit
}
