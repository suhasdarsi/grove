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

func (a *app) viewSwitch(c *ui.Context, v tableView, set func(tableView)) {
	th := a.th
	ui.Row(c.Key("view switch")).Gap(6).Shrink(0).Role(ui.RoleRadioGroup).Label("View").Children(func() {
		for _, cards := range []bool{false, true} {
			on := v.Cards == cards
			label := pick(cards, "Cards", "Table")
			b := ui.Row(c.Key(label)).Height(a.controlHeight(38)).PaddingX(9).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).Role(ui.RoleRadio).Checked(on).Focusable().Label(label + " view").Transition(hoverMotion)
			ink := th.text2
			if on {
				ink = th.text
				b.BorderWidth(0, 0, 2, 0).BorderColor(ink)
			} else if b.Hovered() || b.Focused() {
				ink = th.text
				b.Background(th.hover).Radius(6)
			}
			b.Children(func() {
				iconEl(c, pick(cards, "grid", "table"), ink).Size(15, 15)
				tsUI.w(500).on(ui.Text(c, label)).TextColor(ink)
			})
			if !on && (b.Clicked() || b.Shortcut(0, ui.KeyEnter) || b.Shortcut(0, ui.KeySpace)) {
				v.Cards = cards
				set(v)
				c.Invalidate()
			}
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
