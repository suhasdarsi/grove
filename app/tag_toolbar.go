package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *app) tagPageTitle(c *ui.Context, name string, shown, total int) {
	th := a.th
	count := itoa(total)
	if shown != total {
		count = itoa(shown) + " of " + count
	}
	ui.Row(c.Key("tag page title")).AlignItems(ui.Center).Gap(8).Margin(0, 0, 14, 0).Shrink(0).Label(name + ", " + count).Children(func() {
		ui.Box(c.Key("tag icon")).Size(34, 34).Shrink(0).Center().Children(func() { a.tagIcon(c, name, 26, th.text) })
		tsTitle.w(700).on(ui.Text(c, name)).SingleLine().TextColor(th.headingColor()).Shrink(1).MinWidth(0).Tooltip(name)
		if total > 0 {
			tsUI.on(ui.Text(c, count)).TextColor(th.text2).Shrink(0)
		}
	})
}

func (a *app) tagNewButton(c *ui.Context, p *pageState) {
	th := a.th
	b := ui.Row(c.Key("create")).Height(a.controlHeight(28)).PaddingX(10).AlignItems(ui.Center).Gap(5).Radius(6).Shrink(0).Role(ui.RoleButton).Focusable().Label("New").Cursor(ui.CursorPointer).Background(th.accent).Transition(hoverMotion)
	if b.Hovered() || b.Focused() {
		b.Background(th.accent.Alpha(.84))
	}
	b.Children(func() {
		iconEl(c, "plus", th.checkInk).Size(14, 14)
		tsUI.w(600).on(ui.Text(c, "New")).TextColor(th.checkInk)
	})
	if b.Clicked() || b.Shortcut(0, ui.KeyEnter) || b.Shortcut(0, ui.KeySpace) {
		if a.pickerType(p.name) {
			if e := a.supertagEdit; e != nil && e.newNote && e.p == p {
				e.ref.Focus()
			} else {
				a.startSupertagEdit(c, supertagCell{p: p, newNote: true}, "")
			}
		} else {
			a.finishSupertagEdit(true)
			a.createTaggedBlock(p)
		}
		c.Invalidate()
	}
}

func (a *app) tagNewInput(c *ui.Context, p *pageState) {
	e := a.supertagEdit
	if e == nil || !e.newNote || e.p != p {
		return
	}
	ui.Row(c.Key("new tagged page")).Height(a.controlHeight(42)).AlignItems(ui.Center).PaddingX(8).Gap(8).Background(a.th.hover).Radius(6).Children(func() {
		iconEl(c, "file-text", a.th.text2)
		a.supertagInput(c, e, "New note title")
		if a.tagButton(c, "cancel note", "Cancel", false) {
			e.done = -1
			c.Invalidate()
		}
		if a.tagButton(c, "save note", "Create", true) {
			e.done = 2
			c.Invalidate()
		}
	})
	if e.titleError != "" {
		tsCaption.on(ui.Text(c, e.titleError)).TextColor(a.th.canceledText).Padding(4, 8)
	}
}

func (a *app) commitTagNote(e *supertagEdit) {
	name := strings.TrimSpace(e.text)
	if e.done != 2 {
		return
	}
	if name == "" {
		e.titleError = "Enter a title"
	} else if err := a.createTypedLinkPage(name, e.p); err != nil {
		e.titleError = err.Error()
	} else {
		a.navigate(place{p: a.g.find(name)})
		return
	}
	e.done = 0
	e.seen = true
	a.supertagEdit = e
	e.ref.Focus()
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

// controlLabelW is the most a toolbar control's label takes.
const controlLabelW = 180

// controlSt is the type of a toolbar control: the caption, in the UI sans
// when sans is set.
func controlSt(sans bool) textStyle {
	st := tsCaption
	if sans {
		st.face, st.track = faceSans, 0
	}
	return st
}

// sortControl is the table's sort: a button whose menu sorts by the
// title, a field or the page, ascending or descending, or not at all (the
// column headings sort too).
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
