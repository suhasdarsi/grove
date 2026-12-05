package main

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// A tag's results as cards, as Bear's note list: each a note's title, the
// first lines under it, its fields that have values, and its page when
// it is a block. The cards share one width on a common grid that reflows
// with the pane; group headings span it. Cards are read-only: a click
// opens the note.
//
// The grid is a list of lines, each a group's heading or a row of up to
// cols cards, so only the lines in view are built. A row is as tall as
// its tallest card, and every card in it stretches to that: the title,
// up to three lines of body, then the fields right under it.

// controlLabelW is the widest a Sort or Group control's label gets.
const controlLabelW = 180

const (
	cardMinW    = 220 // a card is never narrower; the columns share what is left
	cardGap     = 12
	cardFieldsN = 6 // fields a card shows; more are counted ("+N")
	cardPad     = 12
	cardHeadH   = 40
	cardsPadX   = 2 // the grid's inset: card rims stay inside the clip
	cardTitleN  = 2
	cardBodyN   = 3
)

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
	cols := cardCols(w - 2*cardsPadX)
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
	a.cardList.Key = func(i int) any {
		if l := lines[i]; l.n == 0 {
			return "group " + arr.groups[l.group].id
		}
		return a.id(arr.out[lines[i].start].b)
	}
	list := ui.List(c, &a.cardList, len(lines), func(i int) {
		l := lines[i]
		if l.n == 0 {
			ui.Row(c).Height(cardHeadH).AlignItems(ui.End).Padding(0, cardsPadX+2, 4, cardsPadX+2).Children(func() {
				a.groupHeading(c, arr.groups[l.group])
			})
			return
		}
		ui.Row(c).AlignItems(ui.Stretch).Gap(cardGap).PaddingX(cardsPadX).Children(func() {
			for k := 0; k < cols; k++ {
				if k >= l.n { // the last row's empty places keep the others' width
					ui.Box(c.Key("empty " + itoa(k))).Grow(1).Basis(0)
					continue
				}
				e := arr.out[l.start+k]
				ui.Column(c.Key(a.id(e.b))).Grow(1).Basis(0).MinWidth(0).Children(func() { a.noteCard(c, tag, e, fields) })
			}
		})
	}).Grow(1).MinHeight(0).Gap(cardGap).KeepScrollbars(true)
	if a.cardsW = list.Bounds().W; cardCols(a.cardsW-2*cardsPadX) != cols {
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
func (a *app) noteCard(c *ui.Context, tag string, e taggedBlock, fields []supertagField) {
	th := a.th
	title := a.resultTitle(tag, e)
	r := ui.Column(c.Key("card")).Grow(1).Padding(cardPad).Gap(6).Radius(8).Border(1, th.divider).
		Background(th.surface).Clip().Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable().Label("Open " + title)
	if r.Hovered() {
		r.Background(th.hover)
	}
	r.Children(func() {
		ui.Row(c.Key("head")).Gap(6).AlignItems(ui.Start).Children(func() {
			ui.Box(c.Key("icon")).Height(tsUI.line).Center().Shrink(0).Children(func() { a.tagIcon(c, tag, 16, th.text2) })
			if !e.b.Pre {
				if m := marker(e.b.Content); m != "" { // drawn, not a control: cards are read-only
					lh := float32(22)
					ui.Box(c.Key("task")).Size(24, lh).Shrink(0).Label(m).
						Draw(func(p *ui.Painter, rc ui.Rect) { drawTaskBox(p, rc, lh, m, th) })
				}
			}
			tsUI.w(600).on(ui.Text(c.Key("title"), pick(title == "", "Untitled", title))).TextColor(pick(title == "", th.text3, th.text)).
				MaxLines(cardTitleN).Grow(1).Shrink(1).MinWidth(0)
		})
		if body := a.cardPreview(tag, e); body != "" {
			tsCaption.on(ui.Text(c.Key("body"), body)).TextColor(th.text2).MaxLines(cardBodyN).MinWidth(0)
		}
		ui.Row(c.Key("fields")).Gap(6).Wrap().AlignItems(ui.Center).MinWidth(0).Shrink(0).Children(func() {
			shown, more := 0, 0
			for _, f := range fields {
				if strings.TrimSpace(a.fieldValue(e.b, f.name)) == "" {
					continue
				}
				if shown == cardFieldsN {
					more++
					continue
				}
				a.cardField(c, tag, e, f.name)
				shown++
			}
			if more > 0 { // the rest, counted: open the note for them
				tsCaption.on(ui.Text(c.Key("more fields"), "+"+itoa(more))).TextColor(th.text3).SingleLine().Shrink(0).
					Label(plural(more, "more field"))
			}
		})
		if !e.b.Pre { // a block: the page it is on
			tsCaption.on(ui.Text(c.Key("page"), e.p.name)).TextColor(th.text3).SingleLine().MinWidth(0).Shrink(0)
		}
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

// cardField is a field with a value, quietly: a choice as a chip, a box
// as a tick or an empty box and its name, a date as its day's journal
// title, anything else as its name and value. An empty value shows
// nothing. A value too long for the card ends in an ellipsis.
func (a *app) cardField(c *ui.Context, tag string, e taggedBlock, name string) {
	th := a.th
	value := strings.TrimSpace(a.fieldValue(e.b, name))
	if value == "" {
		return
	}
	def := a.fieldDefOf(tag, name)
	fit, fits := def.Fit(value, a.g.dateFmt)
	k := c.Key("field " + name)
	switch {
	case fits && def.TypeOf() == core.TypeChoice:
		tsCaption.on(ui.Text(k, fit)).TextColor(th.text2).Background(th.hover).Radius(5).Padding(1, 6).SingleLine().Shrink(1).MinWidth(0).
			Label(name + ": " + fit)
		return
	case fits && def.TypeOf() == core.TypeCheckbox:
		ui.Row(k).Gap(3).AlignItems(ui.Center).Shrink(1).MinWidth(0).Label(name + ": " + fit).Children(func() {
			ui.Icon(c, icon(pick(fit == core.CheckboxYes, "square-check-big", "square"))).Size(12, 12).Shrink(0).TextColor(th.text2)
			tsCaption.on(ui.Text(c, name)).TextColor(th.text2).SingleLine().Shrink(1).MinWidth(0)
		})
		return
	}
	shown := value
	if def.TypeOf() == core.TypeDate {
		if day, ok := core.DateOf(value, a.g.dateFmt); ok {
			shown = a.g.dayName(day)
		}
	} else {
		shown = plainRuns(a.cellRuns(def, value))
	}
	ui.Row(k).Gap(4).AlignItems(ui.Center).Shrink(1).MinWidth(0).Label(name + ": " + shown).Children(func() {
		tsCaption.on(ui.Text(c, name)).TextColor(th.text3).SingleLine().Shrink(0)
		tsCaption.on(ui.Text(c, shown)).TextColor(th.text2).SingleLine().Shrink(1).MinWidth(0)
	})
}

// cardPreview is the first lines under a result's title, as plain text
// with links without their brackets: a page's blocks after its header; a
// block's own further lines, then its children but the fields its tags
// define (its own field lines only); queries and definitions left out.
// Work stops at cardBodyN lines, and a line is read only as far as a card
// could show it.
func (a *app) cardPreview(tag string, e taggedBlock) string {
	var lines []string
	add := func(text string) {
		for text != "" && len(lines) < cardBodyN {
			var l string
			l, text, _ = strings.Cut(text, "\n")
			l = strings.TrimSpace(l)
			if len(l) > cardLineMax { // more than a card shows: cut at a rune
				cut := cardLineMax
				for cut > 0 && !utf8.RuneStart(l[cut]) {
					cut--
				}
				l = l[:cut]
			}
			if t := strings.TrimSpace(plainRuns(propRuns(l, a.th, a.g.resolve, a.g.supertagName))); t != "" {
				lines = append(lines, t)
			}
		}
	}
	var blocks []*core.Block
	if e.b.Pre {
		blocks = e.p.doc.Blocks
	} else {
		_, more, _ := strings.Cut(e.b.Content, "\n")
		add(more)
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
	var walk func([]*core.Block, bool)
	walk = func(bs []*core.Block, top bool) {
		for _, b := range bs {
			if len(lines) >= cardBodyN {
				return
			}
			if b.Pre || property(b, "supertag-template") == "true" {
				continue
			}
			if top && !e.b.Pre && field(b) {
				continue // a field: shown below, not as text
			}
			if _, query := parseSupertagQuery(b.Content); query {
				continue
			}
			add(b.Content)
			walk(b.Children, false)
		}
	}
	walk(blocks, true)
	return strings.Join(lines, "\n")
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

// viewSwitch chooses List or Cards for the tag's view.
func (a *app) viewSwitch(c *ui.Context, v tableView, set func(tableView)) {
	th := a.th
	ui.Row(c.Key("view switch")).Height(24).Padding(2).Gap(2).Radius(6).Background(th.hover).Shrink(0).
		Role(ui.RoleRadioGroup).Label("View").Children(func() {
		for _, cards := range []bool{false, true} {
			label := pick(cards, "Cards", "List")
			on := v.Cards == cards
			b := ui.Row(c.Key(label)).Height(20).PaddingX(8).AlignItems(ui.Center).Radius(5).Cursor(ui.CursorPointer).
				Role(ui.RoleRadio).Checked(on).Focusable().Label(label + " view")
			if on {
				b.Background(th.surface)
			}
			b.Children(func() {
				tsCaption.on(ui.Text(c, label)).TextColor(pick(on, th.text, th.text2)).SingleLine()
			})
			if (b.Clicked() || b.Shortcut(0, ui.KeyEnter)) && !on {
				v.Cards = cards
				set(v)
				c.Invalidate()
			}
		}
	})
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
