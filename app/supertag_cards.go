package main

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// A tag's results as cards: each a note's title (body size, 600, two
// lines at most), a quiet preview of what it says (its first blocks as
// running text, a step smaller, in text/secondary: five lines at most,
// one ellipsis at the end), and one line at the foot of its state: the
// choices as chips, a date, then other fields as room allows, "+N" for
// the rest, the page for a block at the right. Every card is the same
// size, on a grid of equal columns that reflows with the pane; group
// headings span it. Cards are read-only: a click opens the note.
//
// The grid is a list of lines, each a group's heading or a row of up to
// cols cards, so only the lines in view are built.

// controlLabelW is the widest a Sort or Group control's label gets.
const controlLabelW = 180

// cardRule draws a rule under the title (tried; the calmer card has none).
var cardRule = false

const (
	cardMinW     = 220 // a card is never narrower; the columns share what is left
	cardGap      = 16
	cardPad      = 20
	cardRadius   = 12
	cardTitleGap = 8  // between the title and the preview
	cardFootGap  = 14 // at least, above the foot
	cardFieldGap = 8
	cardHeadH    = 40
	cardsPadX    = 2 // the grid's inset: card rims stay inside the clip
	cardsBarW    = 2 // the grid's inset at the right: as at the left; the scroll bar overlays and fades
	cardTitleN   = 3
	cardEndPad   = 48  // below the last row
	cardFootMax  = 4   // the foot's parts: status, date, two more
	cardPreviewN = 4   // preview lines a card shows
	cardBlocksN  = 8   // blocks read for them: more than five lines' worth
	cardTextMax  = 600 // bytes of a block read: more than five lines hold
	cardIndent   = 12  // a child's one small step in
)

// Cards share the list scale, with a stronger title and quieter metadata.
func cardTitleSt() textStyle {
	st := listText().w(600)
	st.size += 2
	st.line += 2
	st.face = faceSans
	return st
}

func cardTextSt() textStyle {
	st := listText()
	st.face = faceSans
	return st
}

func cardFootSt() textStyle {
	st := tsUI
	st.face = faceSans
	return st
}

// cardFootH is the foot's height: a pill's line.
func cardFootH() float32 { return cardFootSt().line + 4 }

// cardFill is a card's fill: the note's surface a little lifted toward
// the text colour (more under the pointer), in light and dark alike.
func (a *app) cardFill(hover bool) ui.Color {
	th := a.th
	if !th.dark { // light: a lighter card than the note, so it reads against it
		return th.surface.Mix(th.raised, pick[float32](hover, 0.95, 0.7))
	}
	return th.surface.Mix(th.text, pick[float32](hover, 0.085, 0.045))
}

// cardRim is a card's rim: faint in dark, firmer in light.
func (a *app) cardRim() ui.Color {
	return a.th.divider.Alpha(pick[float32](a.th.dark, 0.35, 0.8))
}

// cardLine is one line of the grid: group k's heading (n == 0), or the
// cards of rows start..start+n.
type cardLine struct {
	group, start, n int
}

// cardCols is how many cards fit across w.
func cardCols(w float32) int {
	return max(1, int((w+cardGap)/(cardMinW+cardGap)))
}

// cardLines are the grid's lines for arr in cols columns: kept with the
// arrangement, made again when either changes.
func (a *app) cardLines(arr *arrangement, cols int) []cardLine {
	if a.cardsOf == arr && a.cardsCols == cols && a.cardsLines != nil {
		return a.cardsLines
	}
	var lines []cardLine
	chunk := func(start, count int) {
		for i := 0; i < count; i += cols {
			lines = append(lines, cardLine{group: -1, start: start + i, n: min(cols, count-i)})
		}
	}
	if len(arr.groups) == 0 {
		chunk(0, len(arr.out))
	}
	for k, g := range arr.groups {
		lines = append(lines, cardLine{group: k})
		chunk(g.start, g.count)
	}
	a.cardsOf, a.cardsCols, a.cardsLines = arr, cols, lines
	return lines
}

// cardGrid draws the tag's results as cards.
func (a *app) cardGrid(c *ui.Context, tag string, arr *arrangement) {
	w := a.cardsW
	if w == 0 {
		w = itemMaxW - 28
	}
	cols := cardCols(w - 2*cardsPadX - cardsBarW)
	lines := a.cardLines(arr, cols)
	v := a.tagView(tag)
	v.Cards = false
	target := -1 // the line the anchor's result is on, while it is being reached
	switch {
	case a.viewAnchor != nil && a.anchorCards: // from the list: the same first result in view
		a.cardsView = v
		if i := resultIndex(arr, a.viewAnchor); i >= 0 {
			target = cardLineOf(lines, arr, i)
			a.cardList.ScrollTo(target, ui.Start)
		} else {
			a.viewAnchor = nil
		}
	case v != a.cardsView: // another sort or grouping starts at the top
		a.cardsView = v
		a.cardList.ScrollTo(0, ui.Start)
	}
	fields := a.supertagFields(tag)
	var opening sharedLine
	if strings.TrimSpace(a.tagFilter) == "" || a.tagFilterFor != strings.ToLower(tag) { // filtered: first lines in full, so what matched shows
		opening = a.sharedOpening(tag, arr)
	}
	cardW := (w-2*cardsPadX-cardsBarW-float32(cols-1)*cardGap)/float32(cols) - 2*cardPad - 2 // inside its padding and rim
	a.cardList.Key = func(i int) any {
		if l := lines[i]; l.n == 0 {
			return "group " + arr.groups[l.group].id
		}
		return a.id(arr.out[lines[i].start].b)
	}
	list := ui.List(c.Key("card results"), &a.cardList, len(lines), func(i int) {
		l := lines[i]
		if l.n == 0 {
			ui.Row(c).Height(cardHeadH).AlignItems(ui.End).Padding(0, cardsPadX+2+cardsBarW, 4, cardsPadX+2).Children(func() {
				a.groupHeading(c, arr.groups[l.group])
			})
			return
		}
		ui.Row(c).AlignItems(ui.Stretch).Gap(cardGap).Padding(0, cardsPadX+cardsBarW, 0, cardsPadX).Children(func() {
			for k := 0; k < cols; k++ {
				if k >= l.n { // the last row's empty places keep the others' width
					ui.Box(c.Key("empty " + itoa(k))).Grow(1).Basis(0)
					continue
				}
				e := arr.out[l.start+k]
				ui.Column(c.Key(a.id(e.b))).Grow(1).Basis(0).MinWidth(0).Children(func() { a.noteCard(c, tag, e, fields, cardW, opening) })
			}
		})
	}).Width(itemMaxW-28).MaxWidthPercent(100).AlignSelf(ui.Center).Transition(surfaceMotion).Grow(1).MinHeight(0).Gap(cardGap).Padding(0, 0, cardEndPad, 0)
	if a.cardsW = list.Bounds().W; cardCols(a.cardsW-2*cardsPadX-cardsBarW) != cols {
		c.Invalidate() // the pane changed width: reflow
	} else if target >= 0 {
		// Kept until the columns are the pane's and the rows above are
		// measured: then the line in view is the anchor's.
		if first, _ := a.cardList.Visible(); first == target || a.anchorTries >= 8 {
			a.viewAnchor, a.anchorTries = nil, 0
		} else {
			a.anchorTries++
			c.Invalidate()
		}
	}
}

// noteCard is one result as a card.
func (a *app) noteCard(c *ui.Context, tag string, e taggedBlock, fields []supertagField, inner float32, opening sharedLine) {
	th := a.th
	title := a.cardTitle(tag, e)
	shownTitle := curly(title)
	if ic := a.cardIcon(e); ic != "" && title != "" {
		shownTitle = ic + " " + shownTitle
	}
	r := ui.Column(c.Key("card")).Transition(hoverMotion).Grow(1).Padding(cardPad).Radius(cardRadius).Border(1, a.cardRim()).
		Background(a.cardFill(false)).Clip().Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable().Label("Open " + title)
	if r.Hovered() || r.Focused() { // a stronger fill and a visible rim
		r.Background(a.cardFill(true)).BorderColor(th.divider.Mix(th.text3, 0.45))
	}
	r.Children(func() {
		tst := cardTitleSt()
		titleW := inner
		ui.Row(c.Key("head")).Gap(6).AlignItems(ui.Start).Shrink(0).Children(func() {
			if !e.b.Pre {
				if marker(e.b.Content) != "" {
					titleW -= taskBox + 4 + 6
				}
				if m := marker(e.b.Content); m != "" { // drawn, not a control: cards are read-only
					lh := tst.line
					ui.Box(c.Key("task")).Size(taskBox+4, lh).Shrink(0).Label(m).
						Draw(func(p *ui.Painter, rc ui.Rect) { drawTaskBox(p, rc, lh, m, th) })
				}
			}
			if title != "" {
				shownTitle = a.cutWords(c, shownTitle, tst, titleW, cardTitleN, false)
			}
			tst.on(ui.Text(c.Key("title"), pick(title == "", "Untitled", shownTitle))).TextColor(pick(title == "", th.text3, th.text)).
				MaxLines(cardTitleN).Grow(1).Shrink(1).MinWidth(0)
		})
		if cardRule {
			ui.Box(c.Key("rule")).Height(1).Shrink(0).Margin(cardTitleGap, 0, 0, 0).Background(th.divider)
		}
		ui.Column(c.Key("preview")).Grow(1).Shrink(1).MinHeight(0).Clip().Padding(cardTitleGap, 0, 0, 0).Children(func() {
			if blocks := a.shownPreview(tag, e, opening); len(blocks) > 0 {
				a.cardPreviewText(c, blocks, inner)
			} else {
				cardTextSt().on(ui.Text(c.Key("none"), "No description")).TextColor(th.text2).SingleLine()
			}
		})
		ui.Column(c.Key("foot")).MinHeight(cardFootH()).Shrink(0).Margin(cardFootGap, 0, 0, 0).Gap(8).MinWidth(0).Children(func() {
			a.cardFoot(c, tag, e, fields, inner)
		})
	})
	a.sourceLink(c, r, e.p, e.b)
}

// previewBlock is one block of a card's preview, as plain running text:
// a task's marker (its box drawn, inert), a child's bullet or number one
// small step in, and the words as they read, without Markdown: links
// their text, a URL its host, code and emphasis as plain text, a heading
// as a line of text.
type previewBlock struct {
	depth int    // 0 or 1
	mark  string // a task's marker
	num   int    // a numbered child's number; 0 a bullet (depth 1)
	head  bool   // a heading: a little weight, the same size
	text  string
	// The first block's first line, cleaned, and the rest of it without
	// that line (sharedOpening); leadHead, that line is a heading.
	lead, rest string
	leadHead   bool
}

// cardPreviewText draws the preview: each block from a new line, wrapping
// to the card's width w, at most cardPreviewN lines in all, the last
// shown ending in one ellipsis when there is more.
func (a *app) cardPreviewText(c *ui.Context, blocks []previewBlock, w float32) {
	th := a.th
	st := cardTextSt()
	left := cardPreviewN
	for i, b := range blocks {
		if left == 0 {
			break
		}
		lead := float32(b.depth) * cardIndent
		var markW float32
		switch {
		case b.mark != "":
			markW = taskBox + 6
		case b.depth > 0 && b.num > 0:
			markW = a.textW(c, itoa(b.num)+".", st) + 6
		case b.depth > 0:
			markW = 6 + 6
		}
		text := curly(b.text)
		bw := w - lead - markW
		n := a.linesOf(c, text, st, bw)
		more := i < len(blocks)-1
		shown := min(n, left)
		if n >= left && (more || n > left) { // the last that shows, cut: one ellipsis, after a whole word
			text = a.cutWords(c, text, st, bw, shown, true)
		}
		left -= shown
		ui.Row(c.Key("block "+itoa(i))).Gap(6).AlignItems(ui.Start).Padding(0, 0, 0, lead).MinWidth(0).Shrink(0).Children(func() {
			switch {
			case b.mark != "":
				lh := st.line
				ui.Box(c.Key("task")).Size(taskBox, lh).Shrink(0).Label(b.mark).
					Draw(func(p *ui.Painter, rc ui.Rect) { drawTaskBox(p, rc, lh, b.mark, th) })
			case b.depth > 0 && b.num > 0:
				st.on(ui.Text(c.Key("num"), itoa(b.num)+".")).TextColor(th.text3).SingleLine().Shrink(0)
			case b.depth > 0:
				lh := st.line
				ui.Box(c.Key("bullet")).Size(6, lh).Shrink(0).Draw(func(p *ui.Painter, rc ui.Rect) {
					p.Fill(ui.Rect{X: rc.X + 1, Y: rc.Y + lh/2 - 2, W: 4, H: 4}, th.text3, 2)
				})
			}
			bst := st
			if b.head {
				bst = st.w(500)
			}
			bst.on(ui.Text(c.Key("text"), text)).TextColor(th.text2).MaxLines(shown).Grow(1).Shrink(1).MinWidth(0)
		})
	}
}

// linesOf is how many lines text takes in style st at width w, kept per
// what is measured (measureKey).
func (a *app) linesOf(c *ui.Context, text string, st textStyle, w float32) int {
	sp := spanIn(text, st)
	key := keyOf(sp, w)
	if n, ok := a.lineNs[key]; ok {
		return n
	}
	if a.lineNs == nil || len(a.lineNs) > 4096 {
		a.lineNs = map[measureKey]int{}
	}
	_, one := c.MeasureText(0, spanIn("x", st))
	_, h := c.MeasureText(max(w, 1), sp)
	n := 1
	if one > 0 {
		n = max(1, int(h/one+0.5))
	}
	a.lineNs[key] = n
	return n
}

// spanIn is text as a span of style st, as st.on draws it.
func spanIn(text string, st textStyle) ui.Span {
	return ui.Span{Text: text, Size: st.size, Weight: wt(st.weight), Font: faceName(st.face), Features: typeFeatures,
		LetterSpacing: st.track * st.size}
}

// measureKey is what a measurement depends on: the span as drawn (its
// text, family, effective weight, features, size and spacing, which the
// fonts and weight in Settings change) and the width it wraps at (0 for
// none).
type measureKey struct {
	text, font, features string
	size, spacing, w     float32
	weight               int
}

func keyOf(sp ui.Span, w float32) measureKey {
	return measureKey{text: sp.Text, font: sp.Font, features: sp.Features, size: sp.Size, spacing: sp.LetterSpacing, w: w, weight: int(sp.Weight)}
}

// cardPreviewBlocks are a result's first blocks as its card reads them:
// a page's blocks after its header; a block's own further lines, then its
// children but the fields its tags define (its own field lines only);
// queries and definitions left out. Work stops at cardBlocksN blocks:
// nothing past them is read. Kept until the next edit.
func (a *app) cardPreviewBlocks(tag string, e taggedBlock) []previewBlock {
	m := a.cardMemo(tag, e.b)
	if !m.prevOK {
		m.prev, m.prevOK = a.previewBlocks(tag, e, cardBlocksN), true
	}
	return m.prev
}

// previewBlocks reads a result's first limit preview blocks (cardPreviewBlocks).
func (a *app) previewBlocks(tag string, e taggedBlock, limit int) []previewBlock {
	var out []previewBlock
	soft := "" // the first line with only its file and publishing notes gone: all that is left of a bare page
	add := func(l previewBlock, lines string) {
		if len(out) >= limit {
			return
		}
		lines = previewMarkup(lines)
		plain := a.readable(lines, cardTextMax, "")
		if soft == "" {
			soft = softMeta(plain)
		}
		l.text = withoutMeta(plain) // cleaned, then cut: never half a link
		if l.text == "" && l.mark == "" {
			return
		}
		if len(out) == 0 { // its first line apart: what sharedOpening compares
			lines = strings.TrimLeft(lines, " \t\n")
			first, rest, _ := strings.Cut(lines, "\n")
			level, _, _ := headingAt(first)
			l.leadHead = l.leadHead || l.head || level > 0
			l.lead = withoutMeta(a.readable(previewMarkup(first), cardTextMax, ""))
			if strings.TrimSpace(rest) != "" {
				l.rest = withoutMeta(a.readable(previewMarkup(rest), cardTextMax, ""))
			}
		}
		out = append(out, l)
	}
	addBlock := func(b *core.Block, depth, num int) {
		text := strings.Replace(b.Content, orderListLine, "", 1)
		first, _, _ := strings.Cut(text, "\n")
		l := previewBlock{depth: depth, num: num, mark: marker(first)}
		if l.mark != "" { // drawn as its box
			text = strings.TrimLeft(text[len(l.mark):], " ")
			first, _, _ = strings.Cut(text, "\n")
		}
		if lv, from, to := headingAt(first); lv > 0 {
			text, l.head = text[:from]+text[to:], true
		} else if from, to, ok := quoteAt(first); ok {
			text = text[:from] + text[to:]
		}
		add(l, text)
	}
	var blocks []*core.Block
	if e.b.Pre {
		// A description says what the note is: it is the preview, when
		// the page has one; else its first real paragraph (below).
		if desc, ok := core.PreField(e.p.doc.Pre(), "description", a.tagDefs); ok && strings.TrimSpace(desc) != "" {
			if add(previewBlock{}, desc); len(out) > 0 {
				return out
			}
		}
		// The page's own prose before its first bullet comes first: what
		// follows its header (tag line, fields) and properties.
		if pre := e.p.doc.Pre(); pre != nil {
			if prose := core.HeaderText(pre, core.PreHeader(pre, a.tagDefs)); prose != "" {
				lv, _, _ := headingAt(firstLine(strings.TrimLeft(prose, " \t\n")))
				add(previewBlock{leadHead: lv > 0}, proseText(prose))
			}
		}
		blocks = e.p.doc.Blocks
	} else {
		if _, more, _ := strings.Cut(e.b.Content, "\n"); more != "" {
			add(previewBlock{}, more)
		}
		blocks = e.b.Children
	}
	tags := core.BlockTags(e.b)
	field := func(b *core.Block) bool { // one of the result's own field lines
		f, ok := core.ReadField(firstLine(b.Content))
		if !ok {
			return false
		}
		for _, t := range tags {
			if a.tagDefines(t, f.Name) {
				return true
			}
		}
		return a.tagDefines(tag, f.Name)
	}
	var walk func([]*core.Block, int)
	walk = func(bs []*core.Block, depth int) {
		n := 0
		for _, b := range bs {
			if len(out) >= limit {
				return
			}
			if b.Pre || core.IsTemplate(b) {
				continue
			}
			if depth == 0 && !e.b.Pre && field(b) {
				continue // a field: shown at the foot, not as text
			}
			if _, query := parseSupertagQuery(b.Content); query {
				continue
			}
			num := 0
			if numbered(b) {
				n++
				num = n
			} else {
				n = 0
			}
			addBlock(b, min(depth, 1), num)
			walk(b.Children, depth+1)
		}
	}
	walk(blocks, 0)
	if len(out) == 0 && soft != "" {
		out = append(out, previewBlock{text: soft, lead: soft})
	}
	return out
}

// sharedLine is what most cards of a view open with: the opening their
// first lines share (lineOpening) and the longest start those lines have
// in common, cut where a sentence or label ends. A card removes only
// that start from its first line.
type sharedLine struct{ key, prefix string }

// sharedOpening is what most cards of arr open with, none when fewer than
// 3 cards, or not more than half of them, share their first line's
// opening (lineOpening), as boilerplate does ("Part of Personal
// Portfolio. File: content/blog/x.md"). A heading is never counted. Read
// once for the result set: arr is made again for another set, edit or
// graph.
func (a *app) sharedOpening(tag string, arr *arrangement) sharedLine {
	if arr.openingOK {
		return arr.opening
	}
	arr.openingOK = true
	if len(arr.out) < 3 {
		return sharedLine{}
	}
	leads := make([]string, len(arr.out))
	count := map[string]int{}
	best, most := "", 0
	for i, e := range arr.out {
		var first []previewBlock
		if m := a.cardMemos[cardMemoKey{e.b, tag}]; m != nil && m.prevOK && a.cardMemoAt == [2]int{a.edits, a.g.gen} {
			first = m.prev
		} else {
			first = a.previewBlocks(tag, e, 1) // its first block only, not kept: 10k cards would crowd the memo
		}
		if len(first) == 0 || first[0].lead == "" || first[0].leadHead {
			continue
		}
		leads[i] = first[0].lead
		o := lineOpening(first[0].lead)
		if count[o]++; count[o] > most {
			best, most = o, count[o]
		}
	}
	if most < 3 || most*2 <= len(arr.out) {
		return sharedLine{}
	}
	var group []string
	for _, l := range leads {
		if l != "" && lineOpening(l) == best {
			group = append(group, l)
		}
	}
	if p := commonStart(group); strings.TrimSpace(p) != "" {
		arr.opening = sharedLine{key: best, prefix: p}
	}
	return arr.opening
}

// commonStart is the longest start every line shares, cut back to the
// last sentence or label boundary inside it.
func commonStart(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	first := lines[0]
	n := len(first)
	for _, line := range lines[1:] {
		k := 0
		for k < n && k < len(line) && line[k] == first[k] {
			k++
		}
		n = k
	}
	last := 0
	for i, r := range first {
		end := i + utf8.RuneLen(r)
		if end > n {
			break
		}
		spaceAfter := end < n && first[end] == ' '
		if openingBoundary(r, spaceAfter) {
			last = end
			if spaceAfter {
				last++
			}
		}
	}
	return first[:last]
}

// openingBoundary recognizes a sentence end or a label colon.
func openingBoundary(mark rune, spaceAfter bool) bool {
	return strings.ContainsRune("。！？：", mark) || spaceAfter && strings.ContainsRune(".!?:", mark)
}

// lineOpening groups first lines by their first sentence or label when
// more text follows. Otherwise it uses the first four words, or the line.
func lineOpening(line string) string {
	line = strings.TrimSpace(line)
	for i, r := range line {
		end := i + utf8.RuneLen(r)
		if end < len(line) && openingBoundary(r, line[end] == ' ') {
			return line[:end]
		}
	}
	if f := strings.Fields(line); len(f) > 4 {
		return strings.Join(f[:4], " ")
	}
	return line
}

// pathLike recognizes a short filename extension or a path with an
// explicit file label or root. A slash can also join terms in prose.
func pathLike(s, prefix string) bool {
	if s == "" || strings.ContainsFunc(s, unicode.IsSpace) {
		return false
	}
	if strings.ContainsAny(s, `/\`) && strings.ContainsFunc(s, unicode.IsLetter) {
		label := strings.TrimRight(strings.TrimSpace(prefix), ":：")
		label = label[strings.LastIndexByte(label, ' ')+1:]
		if strings.EqualFold(label, "file") || strings.EqualFold(label, "path") ||
			strings.HasPrefix(s, "/") || strings.HasPrefix(s, "\\") ||
			strings.HasPrefix(s, "./") || strings.HasPrefix(s, ".\\") ||
			strings.HasPrefix(s, "../") || strings.HasPrefix(s, "..\\") ||
			len(s) > 2 && s[1] == ':' && (s[2] == '/' || s[2] == '\\') {
			return true
		}
	}
	dot := strings.LastIndexByte(s, '.')
	if dot <= 0 || dot == len(s)-1 {
		return false
	}
	extension := s[dot+1:]
	for _, r := range extension {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return utf8.RuneCountInString(extension) <= 5
}

// shownPreview is the preview a card shows: its first line without the
// start most cards in the view share (sharedOpening); the whole line goes
// when nothing is left of it, or only a file's name or path, unless it is
// all the card has. Kept with the card's memo, looked up before anything
// is worked out.
func (a *app) shownPreview(tag string, e taggedBlock, opening sharedLine) []previewBlock {
	prev := a.cardPreviewBlocks(tag, e)
	if opening.prefix == "" || len(prev) == 0 {
		return prev
	}
	m := a.cardMemo(tag, e.b)
	if m.shownOK && m.shownFor == opening {
		return m.shown
	}
	shown := prev
	if lead := prev[0].lead; !prev[0].leadHead && strings.HasPrefix(lead, opening.prefix) && lineOpening(lead) == opening.key {
		rem := strings.TrimSpace(lead[len(opening.prefix):])
		switch {
		case rem != "" && !pathLike(rem, opening.prefix): // its own words stay
			shown = slices.Clone(prev)
			shown[0].text = rem
			if prev[0].rest != "" {
				shown[0].text += " " + prev[0].rest
			}
		case prev[0].rest != "":
			shown = slices.Clone(prev)
			shown[0].text, shown[0].head, shown[0].lead, shown[0].rest = prev[0].rest, false, "", ""
		case len(prev) > 1:
			shown = prev[1:]
		}
	}
	m.shown, m.shownFor, m.shownOK = shown, opening, true
	return shown
}

// cardMemo is what a card of b in tag's view keeps between frames: its
// cleaned title, its preview and its foot's fields, sorted. All of it is
// read from the notes and the tag's definition, so it is kept until the
// next edit or graph change.
type cardMemo struct {
	title                    string
	prev                     []previewBlock
	parts                    []cardFieldParts
	titleOK, prevOK, partsOK bool
	shown                    []previewBlock // prev as shown: shownPreview
	shownFor                 sharedLine
	shownOK                  bool
}

type cardMemoKey struct {
	b   *core.Block
	tag string
}

func (a *app) cardMemo(tag string, b *core.Block) *cardMemo {
	if at := [2]int{a.edits, a.g.gen}; a.cardMemoAt != at || a.cardMemos == nil || len(a.cardMemos) > 4096 {
		a.cardMemos, a.cardMemoAt = map[cardMemoKey]*cardMemo{}, at
	}
	k := cardMemoKey{b, tag}
	m := a.cardMemos[k]
	if m == nil {
		m = &cardMemo{}
		a.cardMemos[k] = m
	}
	return m
}

// cardTitle is a card's title: a page's name; a block's first line as a
// reader reads it (readable), without its task marker (drawn as its box)
// and without the tag whose view this is.
func (a *app) cardTitle(tag string, e taggedBlock) string {
	if e.b.Pre {
		return e.p.name
	}
	m := a.cardMemo(tag, e.b)
	if !m.titleOK {
		line := firstLine(e.b.Content)
		if mk := marker(line); mk != "" {
			line = line[len(mk):]
		}
		m.title, m.titleOK = a.readable(line, cardTextMax, tag), true
	}
	return m.title
}

// cardParts are the foot's candidates for a card: each field with a
// value as the foot shows it, in the foot's order (footOrder).
func (a *app) cardParts(tag string, e taggedBlock, fields []supertagField) []cardFieldParts {
	m := a.cardMemo(tag, e.b)
	if !m.partsOK {
		var parts []cardFieldParts
		for _, f := range fields {
			if fp, ok := a.cardFieldParts(tag, e, f.name); ok {
				parts = append(parts, fp)
			}
		}
		slices.SortStableFunc(parts, func(x, y cardFieldParts) int { return footOrder(x) - footOrder(y) })
		m.parts, m.partsOK = parts, true
	}
	return m.parts
}

// orderListLine marks a numbered block, as Logseq writes it: a line of
// its text (its key has a dot, so Grove does not read it as a property).
const orderListLine = "logseq.order-list-type:: number"

// numbered reports a block Logseq numbers.
func numbered(b *core.Block) bool {
	for _, l := range strings.Split(b.Content, "\n")[1:] {
		if strings.TrimSpace(l) == orderListLine {
			return true
		}
	}
	return false
}

// cardPreview is a card's preview as plain text, a block a line: what the
// filter matches.
func (a *app) cardPreview(tag string, e taggedBlock) string {
	var out []string
	for _, b := range a.cardPreviewBlocks(tag, e) {
		if b.text != "" {
			out = append(out, b.text)
		}
	}
	return strings.Join(out, "\n")
}

// cardFieldParts is how a card's foot shows a field: a choice's option
// alone, as a chip; a date alone; a ticked checkbox as its name with a
// tick; else the name and the value. Not shown: an empty value, an
// unticked box.
type cardFieldParts struct {
	name, value, label string
	kind               byte // 'c' choice, 'm' multi-select, 'd' date, 'x' ticked checkbox, 0 a name and value
	status             bool // a choice that is the note's state (Status, Draft or Published): a pill with a colour of its own
}

func (a *app) cardFieldParts(tag string, e taggedBlock, name string) (cardFieldParts, bool) {
	value := strings.TrimSpace(a.fieldValue(e.b, name))
	if value == "" {
		return cardFieldParts{}, false
	}
	def := a.fieldDefOf(tag, name)
	fit, fits := def.Fit(value, a.g.dateFmt)
	switch {
	case fits && def.TypeOf() == core.TypeChoice:
		return cardFieldParts{name: name, value: fit, label: name + ": " + fit, kind: 'c', status: strings.EqualFold(name, "status")}, true
	case fits && def.TypeOf() == core.TypeMulti:
		return cardFieldParts{name: name, value: fit, label: name + ": " + fit, kind: 'm'}, true
	case fits && def.TypeOf() == core.TypeCheckbox: // owner's rule: ticked shows a tick and the label; unticked shows nothing and is not counted in +N
		return cardFieldParts{name: name, value: fit, label: name + ": " + fit, kind: 'x'}, fit == core.CheckboxYes
	case def.TypeOf() == core.TypeDate:
		if day, ok := core.DateOf(value, a.g.dateFmt); ok {
			shown := shownDay(day)
			return cardFieldParts{name: name, value: shown, label: name + ": " + shown, kind: 'd'}, true
		}
	}
	shown := plainRuns(a.cellRuns(def, value))
	return cardFieldParts{name: name, value: shown, label: name + ": " + shown}, true
}

// footOrder is where a field goes on the foot: the status, then dates, then
// other choices, ticked boxes, then the rest.
func footOrder(f cardFieldParts) int {
	switch {
	case f.kind == 'c' && f.status:
		return 0
	case f.kind == 'd':
		return 1
	case f.kind == 'c', f.kind == 'm':
		return 2
	case f.kind == 'x':
		return 3
	}
	return 4
}

// cardFoot is the card's one line of state: its fields in footOrder as
// many as fit whole in w (the status as a pill first, then the date), the
// count of the rest quietly at the right, then the page for a block, if
// it fits whole. Nothing is cut.
func (a *app) cardFoot(c *ui.Context, tag string, e taggedBlock, fields []supertagField, w float32) {
	th := a.th
	st := cardFootSt()
	top, more := footParts(a.cardParts(tag, e, fields), func(f cardFieldParts) bool { return a.fieldW(c, f) <= w })
	row := func(key string, parts []cardFieldParts, last func()) {
		if len(parts) == 0 && last == nil {
			return
		}
		ui.Row(c.Key(key)).Wrap().Gap(cardFieldGap).AlignItems(ui.Center).MinWidth(0).Children(func() {
			for _, f := range parts {
				a.cardField(c, f, f.kind == 0 && a.fieldW(c, f) > w/4)
			}
			if last != nil {
				last()
			}
		})
	}
	var page func()
	same := false // a journal page is named by its date, which row 1 already shows
	for _, f := range top {
		same = same || f.kind == 'd' && (f.label == e.p.name || f.value == e.p.name)
	}
	if !e.b.Pre && !same { // a block: the page it is on, whole or not at all
		x := float32(0)
		for _, f := range more {
			x += pick[float32](x > 0, cardFieldGap, 0) + a.fieldW(c, f)
		}
		if pw := a.textW(c, e.p.name, st); x+pick[float32](x > 0, cardFieldGap, 0)+pw <= w {
			page = func() { st.on(ui.Text(c.Key("page"), e.p.name)).TextColor(th.text3).SingleLine().Shrink(0) }
		}
	}
	if len(top)+len(more) > 0 || page != nil {
		ui.Box(c.Key("metadata rule")).FillWidth().Height(1).Shrink(0).Background(th.divider)
	}
	row("foot state", top, nil)
	row("foot more", more, page)
}

// footParts are the parts a card's foot shows, the same layout for every
// card: row 1 the status, then a date; row 2 at most two more (a field's
// chip or value) in footOrder. Nothing is counted behind a "+N".
func footParts(parts []cardFieldParts, fits func(cardFieldParts) bool) (top, more []cardFieldParts) {
	status, date := false, false
	for _, f := range parts {
		if !fits(f) { // a value is never cut: one wider than the card is left out
			continue
		}
		switch {
		case f.kind == 'c' && f.status && !status:
			status = true
			top = append(top, f)
		case f.kind == 'd' && !date:
			date = true
			top = append(top, f)
		case f.kind == 'd': // one date only
		case len(more) < 2:
			more = append(more, f)
		}
	}
	return top, more
}

// footFit picks the fields shown on the foot: in order, each that fits
// whole in what is left of w (one that does not is skipped and counted),
// leaving room for the count of those not shown.
func (a *app) footFit(c *ui.Context, parts []cardFieldParts, w float32) []int {
	fit := func(room float32) ([]int, float32) {
		var shown []int
		x := float32(0)
		for k, f := range parts {
			if fw := a.fieldW(c, f) + pick[float32](x > 0, cardFieldGap, 0); x+fw <= room {
				shown = append(shown, k)
				x += fw
			}
		}
		return shown, x
	}
	shown, x := fit(w)
	for range 3 { // room for the count: fit again in less (its digits may grow)
		if len(shown) == len(parts) {
			break
		}
		count := a.textW(c, "+"+itoa(len(parts)-len(shown)), cardFootSt()) + pick[float32](x > 0, cardFieldGap, 0)
		if x+count <= w {
			break
		}
		shown, x = fit(w - count - cardFieldGap)
	}
	return shown
}

func (a *app) cardField(c *ui.Context, f cardFieldParts, align bool) {
	th := a.th
	st := cardFootSt()
	k := c.Key("field " + f.name)
	switch f.kind {
	case 'c':
		a.statePill(k, st, f.value, f.status).Label(f.label)
	case 'm': // a pill for each option
		ui.Row(k).Gap(4).AlignItems(ui.Center).Shrink(0).Label(f.label).Children(func() {
			for _, o := range core.MultiValues(f.value) {
				a.statePill(c.Key(o), st, o, false)
			}
		})
	case 'd':
		st.on(ui.Text(k, f.value)).TextColor(th.text2).SingleLine().Shrink(0).Label(f.label)
	case 'x':
		ui.Row(k).Gap(3).AlignItems(ui.Center).Shrink(0).Label(f.label).Children(func() {
			ui.Icon(c, icon("check")).Size(12, 12).Shrink(0).TextColor(th.text2)
			st.on(ui.Text(c, f.name)).TextColor(th.text2).SingleLine().Shrink(0)
		})
	default:
		r := ui.Row(k).Gap(4).AlignItems(ui.Center).Shrink(0).Label(f.label)
		// Compact field pairs can share a line. Longer pairs get a value column.
		if align {
			r.FillWidth()
		}
		r.Children(func() {
			st.on(ui.Text(c, f.name)).TextColor(th.text2).SingleLine().Grow(pick[float32](align, 1, 0)).MinWidth(0)
			st.on(ui.Text(c, f.value)).TextColor(th.text).SingleLine().Shrink(0)
		})
	}
}

// controlSt is the type of a toolbar control: the caption, in the UI sans
// for card collections.
func controlSt(sans bool) textStyle {
	st := tsCaption
	if sans {
		st.face, st.track = faceSans, 0
	}
	return st
}

// cardsHeading is the tag's name and its count at the left of the cards'
// toolbar ("Blog Post · 13", "3 of 13" while filtered), in the cards' sans.
func (a *app) cardsHeading(c *ui.Context, name string, shown, total int) {
	th := a.th
	count := itoa(total)
	if shown != total {
		count = itoa(shown) + " of " + count
	}
	ui.Row(c.Key("cards heading")).Gap(8).AlignItems(ui.Baseline).Shrink(1).MinWidth(0).Margin(0, 6, 0, 0).Label(name + ", " + count).Children(func() {
		sectionTitle().on(ui.Text(c, name)).TextColor(th.headingColor()).SingleLine().Shrink(1).MinWidth(0)
		tsUI.on(ui.Text(c, "· "+count)).TextColor(th.text2).SingleLine().Shrink(0)
	})
}

// statePill is a choice's value as a pill, on a card's foot and in a
// table's cell alike: amber for a Draft status, the accent's tint for
// another status, the quiet fill for any other choice.
func (a *app) statePill(k *ui.Context, st textStyle, value string, status bool) ui.Element {
	th := a.th
	fill, ink := th.hover, th.text2
	switch {
	case status && strings.EqualFold(value, "draft"): // not out yet: amber
		if th.dark {
			fill, ink = ui.Hex("#E5B95C").Alpha(0.14), ui.Hex("#E5B95C")
		} else {
			fill, ink = ui.Hex("#F6EBD3"), ui.Hex("#8A5A12")
		}
	case status: // out: the accent's tint
		fill, ink = th.accent.Alpha(0.16), th.accentText
	}
	return st.w(500).on(ui.Text(k, value)).TextColor(ink).Background(fill).Radius(cardPillRadius).Padding(2, cardPillPad).SingleLine().Shrink(0)
}

// cardPillRadius and cardPillPad are a state pill's corner and side padding.
const (
	cardPillRadius = 9
	cardPillPad    = 8
)

// fieldW is the width a field takes on the foot, as cardField draws it.
func (a *app) fieldW(c *ui.Context, f cardFieldParts) float32 {
	st := cardFootSt()
	switch f.kind {
	case 'c':
		return a.textW(c, f.value, st.w(500)) + 2*cardPillPad
	case 'm':
		w := float32(0)
		for i, o := range core.MultiValues(f.value) {
			w += a.textW(c, o, st.w(500)) + 2*cardPillPad + pick[float32](i > 0, 4, 0)
		}
		return w
	case 'd':
		return a.textW(c, f.value, st)
	case 'x':
		return 12 + 3 + a.textW(c, f.name, st)
	}
	return a.textW(c, f.name, st) + 4 + a.textW(c, f.value, st)
}

// textW is text's width in style st, kept per what is measured
// (measureKey).
func (a *app) textW(c *ui.Context, text string, st textStyle) float32 {
	sp := spanIn(text, st)
	key := keyOf(sp, 0)
	if w, ok := a.captionWs[key]; ok {
		return w
	}
	if a.captionWs == nil || len(a.captionWs) > 4096 {
		a.captionWs = map[measureKey]float32{}
	}
	w, _ := c.MeasureText(0, sp)
	a.captionWs[key] = w
	return w
}

// cardLineOf is the grid line showing result i.
func cardLineOf(lines []cardLine, arr *arrangement, i int) int {
	for k, l := range lines {
		if l.n > 0 && i >= l.start && i < l.start+l.n {
			if k > 0 && lines[k-1].n == 0 && l.start == arr.groups[lines[k-1].group].start {
				return k - 1 // the first of its group: from the heading
			}
			return k
		}
	}
	return 0
}

// viewSwitch chooses Cards or List for the tag's view: two icons.
func (a *app) viewSwitch(c *ui.Context, v tableView, set func(tableView)) {
	th := a.th
	track := ui.Row(c.Key("view switch")).Padding(2).Gap(2).Radius(7).Background(th.hover).Shrink(0).
		Role(ui.RoleRadioGroup).Label("View")
	x := 2 + 28*slideControl(track, !v.Cards)
	track.Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X + x, Y: r.Y + 2, W: 26, H: 24}, th.surface, 5)
	}).Children(func() {
		for _, cards := range []bool{true, false} {
			label := pick(cards, "Cards", "List")
			on := v.Cards == cards
			b := ui.Box(c.Key(label)).Size(26, 24).Center().Radius(5).Cursor(ui.CursorPointer).
				Role(ui.RoleRadio).Checked(on).Focusable().Label(label + " view").Tooltip(label)
			col := th.text2
			if on {
				col = th.text
			} else if b.Hovered() {
				col = th.text
			}
			b.Children(func() { pressIcon(b, ui.Icon(c, icon(pick(cards, "grid", "menu"))).Size(16, 16).TextColor(col)) })
			if (b.Clicked() || b.Shortcut(0, ui.KeyEnter)) && !on {
				v.Cards = cards
				set(v)
				c.Invalidate()
			}
		}
	})
}

// toolButton is a toolbar's icon button: focusable, with a tooltip, and
// shown as on while on.
func (a *app) toolButton(c *ui.Context, key, iconName, tip, label string, on bool) ui.Element {
	th := a.th
	b := ui.Box(c.Key(key)).Size(28, 28).Shrink(0).Radius(6).Center().Label(label).Tooltip(tip).
		Role(ui.RoleButton).Focusable().Cursor(ui.CursorPointer).Transition(hoverMotion)
	col := th.text2
	if on || b.Hovered() || b.Focused() {
		b.Background(th.hover)
		col = th.text
	}
	b.Children(func() { pressIcon(b, iconEl(c, iconName, col)) })
	return b
}

// tagFilterControl is the filter of a tag's results: a button that opens
// a field; what is typed keeps the results whose title or preview holds
// it. Esc clears and closes it.
func (a *app) tagFilterControl(c *ui.Context, tag string, sans bool) bool {
	th := a.th
	if a.tagFilterFor != strings.ToLower(tag) {
		a.tagFilterFor, a.tagFilter, a.tagFilterOn = strings.ToLower(tag), "", false
	}
	if !a.tagFilterOn {
		if b := a.toolButton(c, "filter", "search", "Filter", "Filter", false); b.Clicked() || b.Shortcut(0, ui.KeyEnter) {
			a.tagFilterOn = true
			a.tagFilterRef.Focus()
			c.Invalidate()
		}
		return false
	}
	before := a.tagFilter
	submit := false
	ui.Row(c.Key("filter field")).Height(28).Width(200).Shrink(1).MinWidth(120).PaddingX(8).Gap(6).AlignItems(ui.Center).
		Radius(6).Background(th.hover).Children(func() {
		iconEl(c, "search", th.text2)
		in := ui.TextInputBase(c.Key("filter"), &a.tagFilter).Bind(&a.tagFilterRef).Label("Filter #" + tag).Grow(1).MinWidth(0).
			Font(pick(sans, faceName(faceSans), uiFace)).FontSize(tsUI.size).LineHeight(tsUI.lh()).TextColor(th.text).CaretColor(th.accent).SelectionColor(th.textSel).
			Placeholder("Filter").PlaceholderColor(th.text3).
			OnTextKey(func(k ui.TextKey) bool {
				a.tagFilter = k.Text()
				if k.Key == ui.KeyEscape && k.Mods == 0 {
					k.SetText("")
					a.tagFilter, a.tagFilterOn = "", false
				}
				c.Invalidate()
				return k.Key == ui.KeyEscape
			})
		submit = in.Submitted()
		if a.tagFilter != "" {
			if a.iconButton(c, "clear filter", "x", "Clear filter", true).Clicked() {
				a.tagFilter = ""
				a.tagFilterRef.Focus()
				c.Invalidate()
			}
		}
	})
	if before != a.tagFilter {
		a.supertagNodes.ScrollTo(0, ui.Start)
		a.cardList.ScrollTo(0, ui.Start)
		a.viewAnchor = nil
		c.Invalidate()
	}
	return submit
}

// filterResults keeps the results whose title or preview holds the
// filter's words, in their order; all of them while it is empty. Kept
// until the next edit or another filter.
func (a *app) filterResults(tag string, rows []taggedBlock) []taggedBlock {
	q := strings.ToLower(strings.TrimSpace(a.tagFilter))
	if q == "" || a.tagFilterFor != strings.ToLower(tag) {
		return rows
	}
	key := filterKey{tag: strings.ToLower(tag), q: q, edits: a.edits, gen: a.g.gen, n: len(rows)}
	if a.filteredAt == key {
		return a.filtered
	}
	var out []taggedBlock
	for _, e := range rows {
		if strings.Contains(strings.ToLower(a.cardTitle(tag, e)), q) || strings.Contains(strings.ToLower(a.cardPreview(tag, e)), q) {
			out = append(out, e)
		}
	}
	a.filteredAt, a.filtered = key, out
	return out
}

type filterKey struct {
	tag, q        string
	edits, gen, n int
}

// sortControl is the cards' sort: a button whose menu sorts by the title,
// a field or the page, ascending or descending, or not at all (the list
// sorts by its column headings).
func (a *app) sortControl(c *ui.Context, fields []string, v tableView, set func(tableView)) {
	th := a.th
	label := "Sort"
	switch v.Sort {
	case "":
	case columnTitle:
		label = "Sort: Title" + sortArrow(v, v.Sort)
	case columnPage:
		label = "Sort: Page" + sortArrow(v, v.Sort)
	default:
		label = "Sort: " + v.Sort + sortArrow(v, v.Sort)
	}
	b := ui.Row(c.Key("sort by")).Height(24).PaddingX(8).Gap(4).AlignItems(ui.Center).Radius(5).Shrink(1).MinWidth(0).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable().Label("Sort by").Tooltip("Sort by a field")
	b.Transition(hoverMotion)
	if b.Hovered() || b.Focused() {
		b.Background(th.hover)
	}
	b.Children(func() {
		controlSt(true).on(ui.Text(c, label)).TextColor(pick(v.Sort == "", th.text2, th.text)).SingleLine().
			MaxWidth(controlLabelW).Shrink(1).MinWidth(0) // a long field name ends in an ellipsis
		iconEl(c, "chevron-down", th.text3)
	})
	a.pickerMenu(c, b, func(m *ui.Menu) {
		choose := func(col string) {
			v.Sort = col
			if col == "" {
				v.Desc = false
			}
			set(v)
			c.Invalidate()
		}
		if m.Item("No sorting").Checked(v.Sort == "").Chosen() {
			choose("")
		}
		if m.Item("Title").Checked(v.Sort == columnTitle).Chosen() {
			choose(columnTitle)
		}
		for _, f := range fields {
			if m.Item(f).Checked(strings.EqualFold(v.Sort, f)).Chosen() {
				choose(f)
			}
		}
		if m.Item("Page").Checked(v.Sort == columnPage).Chosen() {
			choose(columnPage)
		}
		m.Separator()
		if m.Item(pick(v.Desc, "Ascending", "Descending")).Disabled(v.Sort == "").Chosen() {
			v.Desc = !v.Desc
			set(v)
			c.Invalidate()
		}
	})
}

// firstResultShown is the first result in view in the tag's list or
// cards: what a switch between them keeps in view.
func (a *app) firstResultShown(arr *arrangement, cards bool) int {
	if cards {
		first, _ := a.cardList.Visible()
		if first < 0 || first >= len(a.cardsLines) {
			return 0
		}
		if l := a.cardsLines[first]; l.n > 0 {
			return l.start
		} else if l.group < len(arr.groups) {
			return arr.groups[l.group].start
		}
		return 0
	}
	first, _ := a.supertagNodes.Visible()
	if first < 0 || first >= arr.count() {
		return 0
	}
	if l := arr.line(first); l >= 0 {
		return l
	} else {
		return arr.groups[-1-l].start
	}
}

// resultIndex is where b's result is in arr, or -1.
func resultIndex(arr *arrangement, b *core.Block) int {
	for i, e := range arr.out {
		if e.b == b {
			return i
		}
	}
	return -1
}

// proseText is a page's prose as a card reads it: each line without the
// heading or quote marks a bullet's first line goes without; fenced
// lines as written.
func proseText(s string) string {
	lines := strings.Split(s, "\n")
	var fence core.Fence
	for i, line := range lines {
		t := strings.TrimLeft(line, " \t")
		if fence.Line(t, core.SliceLines(lines, i+1)); fence.In() {
			continue
		}
		for strings.HasPrefix(t, ">") {
			t = strings.TrimLeft(t[1:], " ")
		}
		if lv, from, to := headingAt(t); lv > 0 {
			t = t[:from] + t[to:]
		}
		lines[i] = t
	}
	return strings.Join(lines, "\n")
}

var (
	aliasLink  = regexp.MustCompile(`\[\[[^\]|]*\|([^\]]+)\]\]`) // [[page|words]]: the words
	footnoteAt = regexp.MustCompile(`\[\^[^\]\s]+\]`)            // [^1]
	// What a note says about itself, not about its subject: "Part of
	// [project]." and "File: path.md" at its start.
	metaStart = regexp.MustCompile(`^\s*(?:Part of [^.]*\.\s*)?(?:File:\s*\S+\.[A-Za-z]{1,5}\.?\s*)?`)
)

// previewMarkup is a note's text without the Markdown a card does not
// read: a link's alias keeps its words, a footnote mark goes.
func previewMarkup(s string) string {
	s = aliasLink.ReplaceAllString(s, "$1")
	return footnoteAt.ReplaceAllString(s, "")
}

// withoutMeta is a block's text (already plain) without its housekeeping:
// the project and file it opens with, and a "Draft:" note, which runs to
// the end of the block. What is left may be nothing.
func withoutMeta(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, "Draft: "); i == 0 || i > 0 && strings.HasSuffix(strings.TrimRight(s[:i], " "), ".") {
		s = s[:i]
	}
	s = metaStart.ReplaceAllString(s, "")
	if strings.HasPrefix(s, "File:") || strings.HasPrefix(s, "Draft:") {
		return ""
	}
	return strings.TrimSpace(s)
}
