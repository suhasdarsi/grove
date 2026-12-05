package main

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// A tag's results as cards: each a note's title, a thin rule, a preview
// of the note as the outline shows it (tasks with their boxes, children
// bulleted, links and marks styled, headings as headings), fading at the
// foot when there is more, then its fields that have values and its page
// when it is a block. Every card is the same size, on a grid of equal
// columns that reflows with the pane; group headings span it. Cards are
// read-only: a click opens the note.
//
// The grid is a list of lines, each a group's heading or a row of up to
// cols cards, so only the lines in view are built.

// controlLabelW is the widest a Sort or Group control's label gets.
const controlLabelW = 180

const (
	cardMinW      = 220 // a card is never narrower; the columns share what is left
	cardGap       = 12
	cardFieldRows = 2 // lines of fields a card shows; the rest are counted ("+N")
	cardFieldGap  = 6
	cardPad       = 12
	cardHeadH     = 40
	cardsPadX     = 2  // the grid's inset: card rims stay inside the clip
	cardsBarW     = 10 // room at the right for the scroll bar
	cardTitleN    = 2
	cardPreviewN  = 8 // preview lines read: more than a card shows, so it fades
	cardIndent    = 16
)

// cardH is every card's height: two title lines, the rule, six preview
// lines, the fields and the page, in the type scale drawn.
func cardH() float32 {
	return 2*cardPad + cardTitleN*tsH2.line + 2*6 + 1 + 6*tsUI.line + 6 + 2*tsCaption.line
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
	th := a.th
	if len(arr.out) == 0 {
		tsUI.on(ui.Text(c, "Nothing has this tag yet")).TextColor(th.text2).PaddingX(10)
		return
	}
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
	cardW := (w-2*cardsPadX-cardsBarW-float32(cols-1)*cardGap)/float32(cols) - 2*cardPad - 2 // inside its padding and rim
	a.cardList.Key = func(i int) any {
		if l := lines[i]; l.n == 0 {
			return "group " + arr.groups[l.group].id
		}
		return a.id(arr.out[lines[i].start].b)
	}
	list := ui.List(c, &a.cardList, len(lines), func(i int) {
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
				ui.Column(c.Key(a.id(e.b))).Grow(1).Basis(0).MinWidth(0).Children(func() { a.noteCard(c, tag, e, fields, cardW) })
			}
		})
	}).Grow(1).MinHeight(0).Gap(cardGap).KeepScrollbars(true)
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
func (a *app) noteCard(c *ui.Context, tag string, e taggedBlock, fields []supertagField, inner float32) {
	th := a.th
	title := a.resultTitle(tag, e)
	r := ui.Column(c.Key("card")).Grow(1).Height(cardH()).Padding(cardPad).Gap(6).Radius(8).Border(1, th.divider).
		Background(th.surface).Clip().Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable().Label("Open " + title)
	if r.Hovered() {
		r.Background(th.hover)
	}
	r.Children(func() {
		ui.Row(c.Key("head")).Gap(6).AlignItems(ui.Start).Shrink(0).Children(func() {
			if !e.b.Pre {
				if m := marker(e.b.Content); m != "" { // drawn, not a control: cards are read-only
					lh := tsH2.line
					ui.Box(c.Key("task")).Size(taskBox+4, lh).Shrink(0).Label(m).
						Draw(func(p *ui.Painter, rc ui.Rect) { drawTaskBox(p, rc, lh, m, th) })
				}
			}
			tsH2.on(ui.Text(c.Key("title"), pick(title == "", "Untitled", title))).TextColor(pick(title == "", th.text3, th.text)).
				MaxLines(cardTitleN).Grow(1).Shrink(1).MinWidth(0)
		})
		ui.Box(c.Key("rule")).Height(1).Shrink(0).Background(th.divider)
		lines := a.cardPreviewLines(tag, e)
		body := ui.Column(c.Key("preview")).Grow(1).Shrink(1).MinHeight(0).Clip().Gap(2)
		if h := body.Bounds().H; h > 0 && len(lines) > 0 { // the last line fades out, when there is more
			black := ui.RGB(0, 0, 0)
			from := max(0, 1-tsUI.line/h)
			body.MaskLinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{{Color: black, At: 0}, {Color: black, At: from}, {Color: ui.Transparent, At: 1}}})
		}
		body.Children(func() {
			for i, l := range lines {
				a.previewLine(c.Key("line "+itoa(i)), l)
			}
		})
		ui.Column(c.Key("foot")).Gap(4).Shrink(0).Children(func() {
			var parts []cardFieldParts
			for _, f := range fields {
				if fp, ok := a.cardFieldParts(tag, e, f.name); ok {
					parts = append(parts, fp)
				}
			}
			lines := a.cardFieldsFit(c, parts, inner)
			shown := 0
			for _, l := range lines {
				shown += l
			}
			from := 0
			for k, n := range lines { // each line as packed: none left to the layout to wrap
				last := k == len(lines)-1
				ui.Row(c.Key("fields " + itoa(k))).Gap(cardFieldGap).AlignItems(ui.Center).MinWidth(0).Children(func() {
					for _, fp := range parts[from : from+n] {
						a.cardField(c, fp)
					}
					if more := len(parts) - shown; last && more > 0 { // the rest, counted: open the note for them
						tsCaption.on(ui.Text(c.Key("more fields"), "+"+itoa(more))).TextColor(th.text3).SingleLine().Shrink(0).
							Label(plural(more, "more field"))
					}
				})
				from += n
			}
			if !e.b.Pre { // a block: the page it is on
				tsCaption.on(ui.Text(c.Key("page"), e.p.name)).TextColor(th.text3).SingleLine().MinWidth(0)
			}
		})
	})
	if r.Clicked() || r.Shortcut(0, ui.KeyEnter) {
		a.finishSupertagEdit(true)
		if e.b.Pre {
			a.goTo = &place{p: e.p}
		} else {
			a.goTo = &place{p: e.p, zoom: e.p.doc.PathOf(e.b)}
		}
		c.Invalidate()
	}
}

// previewLine is one line of a card's preview: indented one level at
// most, a task's box (drawn, inert), a child's bullet or number, then
// the text as the outline shows it at rest, links without brackets; a
// heading in its weight.
type previewLine struct {
	depth int    // 0 or 1
	mark  string // a task's marker
	num   int    // a numbered child's number; 0 a bullet (depth 1)
	head  bool   // a heading
	text  string // the Markdown shown, without a heading's #s
}

func (a *app) previewLine(c *ui.Context, l previewLine) {
	th := a.th
	lh := tsUI.line
	st := tsUI
	if l.head {
		st = tsUI.w(700)
		st.size++
	}
	ui.Row(c).Gap(6).AlignItems(ui.Start).Padding(0, 0, 0, float32(l.depth)*cardIndent).MinWidth(0).Shrink(0).Children(func() {
		switch {
		case l.depth > 0 && l.num > 0:
			tsUI.on(ui.Text(c.Key("num"), itoa(l.num)+".")).TextColor(th.text2).SingleLine().Shrink(0)
		case l.depth > 0:
			ui.Box(c.Key("bullet")).Size(6, lh).Shrink(0).Draw(func(p *ui.Painter, rc ui.Rect) {
				p.Fill(ui.Rect{X: rc.X + 1, Y: rc.Y + lh/2 - 2, W: 4, H: 4}, th.text3, 2)
			})
		}
		if l.mark != "" {
			ui.Box(c.Key("task")).Size(taskBox, lh).Shrink(0).Label(l.mark).
				Draw(func(p *ui.Painter, rc ui.Rect) { drawTaskBox(p, rc, lh, l.mark, th) })
		}
		runs := propRuns(l.text, th, a.g.resolve, a.g.supertagName)
		st.on(ui.RichText(c.Key("text"), spansOf(runs)...)).TextColor(th.text).MaxLines(2).Grow(1).Shrink(1).MinWidth(0)
	})
}

// cardPreviewLines are a result's first lines as a card shows them: a
// page's blocks after its header; a block's own further lines, then its
// children but the fields its tags define (its own field lines only);
// queries and definitions left out. Work stops at cardPreviewN lines:
// nothing past them is read. Kept until the next edit.
func (a *app) cardPreviewLines(tag string, e taggedBlock) []previewLine {
	if a.cardPrevAt != [2]int{a.edits, a.g.gen} || a.cardPrev == nil || len(a.cardPrev) > 4096 {
		a.cardPrev, a.cardPrevAt = map[*core.Block][]previewLine{}, [2]int{a.edits, a.g.gen}
	}
	if l, ok := a.cardPrev[e.b]; ok {
		return l
	}
	var lines []previewLine
	cut := func(l string) string {
		l = strings.TrimSpace(l)
		if len(l) > cardLineMax { // more than a card shows: cut at a rune
			n := cardLineMax
			for n > 0 && !utf8.RuneStart(l[n]) {
				n--
			}
			l = l[:n]
		}
		return l
	}
	addText := func(text string, depth int) {
		for text != "" && len(lines) < cardPreviewN {
			var l string
			l, text, _ = strings.Cut(text, "\n")
			if l = cut(l); l != "" {
				lines = append(lines, previewLine{depth: depth, text: l})
			}
		}
	}
	addBlock := func(b *core.Block, depth, num int) {
		first, more, _ := strings.Cut(b.Content, "\n")
		more = strings.Replace(more, orderListLine, "", 1)
		l := previewLine{depth: depth, num: num, mark: marker(first)}
		if lv, from, to := headingAt(first); lv > 0 {
			first, l.head = first[:from]+first[to:], true
		}
		l.text = cut(first)
		if l.text != "" || l.mark != "" {
			lines = append(lines, l)
		}
		addText(more, depth)
	}
	var blocks []*core.Block
	if e.b.Pre {
		blocks = e.p.doc.Blocks
	} else {
		_, more, _ := strings.Cut(e.b.Content, "\n")
		addText(more, 0)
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
			if len(lines) >= cardPreviewN {
				return
			}
			if b.Pre || property(b, "supertag-template") == "true" {
				continue
			}
			if depth == 0 && !e.b.Pre && field(b) {
				continue // a field: shown below, not as text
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
	a.cardPrev[e.b] = lines
	return lines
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

// cardPreview is a card's preview as plain text, a line each: what the
// filter matches.
func (a *app) cardPreview(tag string, e taggedBlock) string {
	var out []string
	for _, l := range a.cardPreviewLines(tag, e) {
		if t := strings.TrimSpace(plainRuns(propRuns(l.text, a.th, a.g.resolve, a.g.supertagName))); t != "" {
			out = append(out, t)
		}
	}
	return strings.Join(out, "\n")
}

// cardFieldParts is how a card shows a field: a choice's option alone, a
// checkbox's box and name, else the name and the value as the outline
// shows it. Not shown: an empty value.
type cardFieldParts struct {
	name, value, label string
	kind               byte // 'c' choice, 'x' checkbox, 0 a name and value
	yes                bool // a checkbox's tick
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
		return cardFieldParts{name: name, value: fit, label: name + ": " + fit, kind: 'c'}, true
	case fits && def.TypeOf() == core.TypeCheckbox:
		return cardFieldParts{name: name, value: fit, label: name + ": " + fit, kind: 'x', yes: fit == core.CheckboxYes}, true
	}
	shown := value
	if def.TypeOf() == core.TypeDate {
		if day, ok := core.DateOf(value, a.g.dateFmt); ok {
			shown = a.g.dayName(day)
		}
	} else {
		shown = plainRuns(a.cellRuns(def, value))
	}
	return cardFieldParts{name: name, value: shown, label: name + ": " + shown}, true
}

func (a *app) cardField(c *ui.Context, f cardFieldParts) {
	th := a.th
	k := c.Key("field " + f.name)
	switch f.kind {
	case 'c':
		tsCaption.on(ui.Text(k, f.value)).TextColor(th.text2).Background(th.hover).Radius(5).Padding(1, 6).SingleLine().Shrink(1).MinWidth(0).
			Label(f.label)
	case 'x':
		ui.Row(k).Gap(3).AlignItems(ui.Center).Shrink(1).MinWidth(0).Label(f.label).Children(func() {
			ui.Icon(c, icon(pick(f.yes, "square-check-big", "square"))).Size(12, 12).Shrink(0).TextColor(th.text2)
			tsCaption.on(ui.Text(c, f.name)).TextColor(th.text2).SingleLine().Shrink(1).MinWidth(0)
		})
	default:
		ui.Row(k).Gap(4).AlignItems(ui.Center).Shrink(1).MinWidth(0).Label(f.label).Children(func() {
			tsCaption.on(ui.Text(c, f.name)).TextColor(th.text3).SingleLine().Shrink(0)
			tsCaption.on(ui.Text(c, f.value)).TextColor(th.text2).SingleLine().Shrink(1).MinWidth(0)
		})
	}
}

// fieldW is the width a card's field takes, as cardField draws it.
func (a *app) fieldW(c *ui.Context, f cardFieldParts) float32 {
	switch f.kind {
	case 'c':
		return a.captionW(c, f.value) + 12
	case 'x':
		return 12 + 3 + a.captionW(c, f.name)
	}
	return a.captionW(c, f.name) + 4 + a.captionW(c, f.value)
}

// captionW is text's width in the caption style, kept per text until the
// type changes.
func (a *app) captionW(c *ui.Context, text string) float32 {
	key := captionKey{text, tsCaption}
	if w, ok := a.captionWs[key]; ok {
		return w
	}
	if a.captionWs == nil || len(a.captionWs) > 4096 {
		a.captionWs = map[captionKey]float32{}
	}
	sp := ui.Span{Text: text, Size: tsCaption.size, Weight: wt(tsCaption.weight)}
	if tsCaption.face != faceUI {
		sp.Font = faceName(tsCaption.face)
	}
	w, _ := c.MeasureText(0, sp)
	w += tsCaption.track * tsCaption.size * float32(utf8.RuneCountInString(text))
	a.captionWs[key] = w
	return w
}

type captionKey struct {
	text string
	st   textStyle
}

// cardFieldsFit packs fields into the lines a card shows: as many, in
// order, as fill cardFieldRows lines of width w, with the count of the
// rest ("+N") at the end of the last; a field wider than a line takes a
// line, cut. It returns how many go on each line (one line, maybe of
// none, for the count alone).
func (a *app) cardFieldsFit(c *ui.Context, fields []cardFieldParts, w float32) []int {
	if len(fields) == 0 {
		return nil
	}
	type end struct {
		line int
		x    float32
	}
	var ends []end // after each field placed: its line and the x it ends at
	line, x := 0, float32(0)
	for _, f := range fields {
		fw := min(a.fieldW(c, f), w)
		if x > 0 && x+cardFieldGap+fw > w {
			line, x = line+1, 0
		}
		if line >= cardFieldRows {
			break
		}
		x += pick[float32](x > 0, cardFieldGap, 0) + fw
		ends = append(ends, end{line, x})
	}
	n := len(ends)
	if n < len(fields) { // the count goes after the last shown: fields give way to it from the end
		for ; n > 0; n-- {
			more := a.captionW(c, "+"+itoa(len(fields)-n))
			if e := ends[n-1]; e.x+cardFieldGap+more <= w || e.line < cardFieldRows-1 {
				break
			}
		}
	}
	lines := []int{0}
	for _, e := range ends[:n] {
		for len(lines) <= e.line {
			lines = append(lines, 0)
		}
		lines[e.line]++
	}
	if n < len(fields) && n > 0 && ends[n-1].x+cardFieldGap+a.captionW(c, "+"+itoa(len(fields)-n)) > w {
		lines = append(lines, 0) // the count on a line of its own
	}
	return lines
}

// cardLineMax is how much of a line a card reads: more than three lines
// of its width hold.
const cardLineMax = 240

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
	ui.Row(c.Key("view switch")).Padding(2).Gap(2).Radius(7).Background(th.hover).Shrink(0).
		Role(ui.RoleRadioGroup).Label("View").Children(func() {
		for _, cards := range []bool{true, false} {
			label := pick(cards, "Cards", "List")
			on := v.Cards == cards
			b := ui.Box(c.Key(label)).Size(26, 24).Center().Radius(5).Cursor(ui.CursorPointer).
				Role(ui.RoleRadio).Checked(on).Focusable().Label(label + " view").Tooltip(label)
			col := th.text2
			if on {
				b.Background(th.surface)
				col = th.text
			} else if b.Hovered() {
				col = th.text
			}
			b.Children(func() { ui.Icon(c, reiconSVG(pick(cards, "grid", "menu"))).Size(16, 16).TextColor(col) })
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
	b.Children(func() { iconEl(c, iconName, col) })
	return b
}

// tagFilterControl is the filter of a tag's results: a button that opens
// a field; what is typed keeps the results whose title or preview holds
// it. Esc clears and closes it.
func (a *app) tagFilterControl(c *ui.Context, tag string) {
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
		return
	}
	ui.Row(c.Key("filter field")).Height(28).Width(200).Shrink(1).MinWidth(120).PaddingX(8).Gap(6).AlignItems(ui.Center).
		Radius(6).Background(th.hover).Children(func() {
		iconEl(c, "search", th.text2)
		ui.TextInputBase(c.Key("filter"), &a.tagFilter).Bind(&a.tagFilterRef).Label("Filter #" + tag).Grow(1).MinWidth(0).
			Font(uiFace).FontSize(tsUI.size).LineHeight(tsUI.lh()).TextColor(th.text).CaretColor(th.accent).SelectionColor(th.textSel).
			Placeholder("Filter").PlaceholderColor(th.text3).
			OnTextKey(func(k ui.TextKey) bool {
				a.tagFilter = k.Text()
				if k.Key == ui.KeyEscape && k.Mods == 0 {
					a.tagFilter, a.tagFilterOn = "", false
				}
				c.Invalidate()
				return k.Key == ui.KeyEscape
			})
	})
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
		if strings.Contains(strings.ToLower(a.resultTitle(tag, e)), q) || strings.Contains(strings.ToLower(a.cardPreview(tag, e)), q) {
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
	if b.Hovered() || b.Focused() {
		b.Background(th.hover)
	}
	b.Children(func() {
		tsCaption.on(ui.Text(c, label)).TextColor(pick(v.Sort == "", th.text2, th.text)).SingleLine().
			MaxWidth(controlLabelW).Shrink(1).MinWidth(0) // a long field name ends in an ellipsis
		iconEl(c, "chevron-down", th.text3)
	})
	b.Menu(func(m *ui.Menu) {
		choose := func(col string) {
			v.Sort = col
			if col == "" {
				v.Desc = false
			}
			set(v)
			c.Invalidate()
		}
		if m.Item("No sorting").Chosen() {
			choose("")
		}
		if m.Item("Title").Chosen() {
			choose(columnTitle)
		}
		for _, f := range fields {
			if m.Item(f).Chosen() {
				choose(f)
			}
		}
		if m.Item("Page").Chosen() {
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
