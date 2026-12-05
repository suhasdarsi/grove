package main

import (
	"strings"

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
// cols cards, so only the lines in view are built.

const (
	cardMinW   = 220 // a card is never narrower; the columns share what is left
	cardGap    = 12
	cardH      = 204 // every card: the grid aligns
	cardPad    = 12
	cardHeadH  = 40
	cardsPadX  = 2 // the grid's inset: card rims stay inside the clip
	cardTitleN = 2
	cardBodyN  = 3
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
	if v := a.tagView(tag); v != a.cardsView { // another sort or grouping starts at the top
		a.cardsView = v
		a.cardList.ScrollTo(0, ui.Start)
	}
	lines := a.cardLines(arr, cols)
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
		ui.Row(c).Height(cardH).Gap(cardGap).PaddingX(cardsPadX).Children(func() {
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
	}
}

// noteCard is one result as a card.
func (a *app) noteCard(c *ui.Context, tag string, e taggedBlock, fields []supertagField) {
	th := a.th
	title := a.resultTitle(tag, e)
	r := ui.Column(c.Key("card")).Height(cardH).Padding(cardPad).Gap(6).Radius(8).Border(1, th.divider).
		Background(th.surface).Clip().Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable().Label("Open " + title)
	if r.Hovered() {
		r.Background(th.hover)
	}
	r.Children(func() {
		ui.Row(c.Key("head")).Gap(6).AlignItems(ui.Start).Children(func() {
			ui.Box(c.Key("icon")).Height(tsUI.line).Center().Shrink(0).Children(func() { a.tagIcon(c, tag, 16, th.text2) })
			if !e.b.Pre {
				if m := marker(e.b.Content); m != "" {
					a.checkbox(c, row{p: e.p, b: e.b, projected: true}, m, 22)
				}
			}
			tsUI.w(600).on(ui.Text(c.Key("title"), pick(title == "", "Untitled", title))).TextColor(pick(title == "", th.text3, th.text)).
				MaxLines(cardTitleN).Grow(1).Shrink(1).MinWidth(0)
		})
		if body := a.cardPreview(tag, e); body != "" {
			tsCaption.on(ui.Text(c.Key("body"), body)).TextColor(th.text2).MaxLines(cardBodyN).MinWidth(0)
		}
		ui.Box(c.Key("space")).Grow(1)
		ui.Row(c.Key("fields")).Gap(6).Wrap().AlignItems(ui.Center).MaxHeight(44).Clip().MinWidth(0).Shrink(0).Children(func() {
			for _, f := range fields {
				a.cardField(c, tag, e, f.name)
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

// cardField is a field with a value, quietly: a choice as a chip, a
// ticked box as a tick and its name, a date as its day's journal title,
// anything else as its name and value. An empty value, or a box not
// ticked, shows nothing.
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
		tsCaption.on(ui.Text(k, fit)).TextColor(th.text2).Background(th.hover).Radius(5).Padding(1, 6).SingleLine().Shrink(0).
			Label(name + ": " + fit)
		return
	case fits && def.TypeOf() == core.TypeCheckbox:
		if fit != core.CheckboxYes {
			return
		}
		ui.Row(k).Gap(3).AlignItems(ui.Center).Shrink(0).Label(name + ": " + fit).Children(func() {
			ui.Icon(c, icon("check")).Size(12, 12).TextColor(th.text2)
			tsCaption.on(ui.Text(c, name)).TextColor(th.text2).SingleLine()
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
	ui.Row(k).Gap(4).AlignItems(ui.Center).Shrink(0).Label(name + ": " + shown).Children(func() {
		tsCaption.on(ui.Text(c, name)).TextColor(th.text3).SingleLine()
		tsCaption.on(ui.Text(c, shown)).TextColor(th.text2).SingleLine()
	})
}

// cardPreview is the first lines under a result, as plain text with links
// without their brackets: a page's blocks after its header, a block's
// children but its fields; queries and definitions left out. At most
// cardBodyN lines are read.
func (a *app) cardPreview(tag string, e taggedBlock) string {
	var blocks []*core.Block
	if e.b.Pre {
		blocks = e.p.doc.Blocks
	} else {
		blocks = e.b.Children
	}
	defines := func(b *core.Block, name string) bool {
		for _, t := range core.BlockTags(b) {
			if a.tagDefines(t, name) {
				return true
			}
		}
		return a.tagDefines(tag, name)
	}
	var lines []string
	var walk func([]*core.Block, *core.Block)
	walk = func(bs []*core.Block, parent *core.Block) {
		for _, b := range bs {
			if len(lines) >= cardBodyN {
				return
			}
			if b.Pre || property(b, "supertag-template") == "true" {
				continue
			}
			first := firstLine(b.Content)
			if f, ok := core.ReadField(first); ok && parent != nil && defines(parent, f.Name) {
				continue // a field: shown below, not as text
			}
			if _, query := parseSupertagQuery(b.Content); query {
				continue
			}
			for _, l := range strings.Split(b.Content, "\n") {
				if t := strings.TrimSpace(plainRuns(propRuns(strings.TrimSpace(l), a.th, a.g.resolve, a.g.supertagName))); t != "" && len(lines) < cardBodyN {
					lines = append(lines, t)
				}
			}
			walk(b.Children, b)
		}
	}
	walk(blocks, pickBlock(e.b.Pre, nil, e.b))
	return strings.Join(lines, "\n")
}

func pickBlock(c bool, x, y *core.Block) *core.Block {
	if c {
		return x
	}
	return y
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
	b := ui.Row(c.Key("sort by")).Height(24).PaddingX(8).Gap(4).AlignItems(ui.Center).Radius(5).Shrink(0).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable().Label("Sort by").Tooltip("Sort by a field")
	if b.Hovered() || b.Focused() {
		b.Background(th.hover)
	}
	b.Children(func() {
		tsCaption.on(ui.Text(c, label)).TextColor(pick(v.Sort == "", th.text2, th.text)).SingleLine()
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
