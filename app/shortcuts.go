package main

import "github.com/egoist/mygo/ui"

// shortcutGroups are the keys Grove answers, as the Keyboard shortcuts
// panel lists them: each is a key and what it does.
var shortcutGroups = []struct {
	name string
	keys [][2]string
}{
	{"Anywhere", [][2]string{
		{"⌘,", "Open Settings"},
		{"⌘K", "Search pages and blocks"},
		{"⌘[  ⌘]", "Back, forward"},
		{"⌘\\", "Show or hide the sidebar"},
		{"t l", "Show or hide the sidebar"},
		{"g j", "Journals"},
		{"g p  g n", "The day before, the day after"},
	}},
	{"Editing a block", [][2]string{
		{"Enter", "New block"},
		{"Tab  ⇧Tab", "Indent, outdent"},
		{"⌘Enter", "Cycle TODO, DOING, DONE"},
		{"⌘.  ⌥⌘,", "Zoom in, zoom out"},
		{"⌘↑  ⌘↓", "Collapse, expand"},
		{"⌘O", "Open the link at the caret"},
		{"⌘Z  ⇧⌘Z", "Undo, redo"},
		{"Esc", "Choose the block"},
	}},
	{"Chosen blocks", [][2]string{
		{"↑  ↓", "Choose the block above, below"},
		{"⇧↑  ⇧↓", "Choose more"},
		{"⌥⇧↑  ⌥⇧↓", "Move up, down"},
		{"⌘C  ⌘X  ⌘V", "Copy, cut, paste as Markdown"},
		{"Delete", "Delete"},
	}},
}

// shortcutsView is the Keyboard shortcuts panel, as Settings is drawn:
// centered on the raised surface; Escape or a click outside closes it.
func (a *app) shortcutsView(c *ui.Context) {
	if !a.shortcutsOpen {
		return
	}
	th := a.th
	w, h := c.Size()
	ui.Overlay(c, func() {
		if ui.Box(c.Key("shortcuts scrim")).Absolute().Left(0).Top(0).Size(w, h).Clicked() {
			a.shortcutsOpen = false
			c.Invalidate()
		}
		const pw = 440
		panel := typed(ui.Column(c.Key("shortcuts"))).Absolute().Left((w-pw)/2).Top(max(h*0.1, 24)).Width(pw).
			Padding(20).Gap(2).Background(th.raised).Radius(12).Border(0.5, th.border).Shadow(0, 6, 20, 0, th.shadow).
			Label("Keyboard shortcuts").Bind(&a.shortcutsRef).Focusable().FocusRing(false).Transition(popMotion)
		if panel.Shortcut(0, ui.KeyEscape) {
			a.shortcutsOpen = false
			c.Invalidate()
		}
		panel.Children(func() {
			tsH3.on(ui.Text(c, "Keyboard shortcuts")).TextColor(th.text).Padding(0, 0, 8, 0)
			for _, g := range shortcutGroups {
				tsCaption.on(ui.Text(c, g.name)).TextColor(th.text2).Padding(10, 0, 2, 0)
				for _, k := range g.keys {
					ui.Row(c).Height(26).Gap(12).AlignItems(ui.Center).Children(func() {
						tsUI.on(ui.Text(c, k[1])).TextColor(th.text).Grow(1)
						tsUI.on(ui.Text(c, k[0])).TextColor(th.text2).NoWrap()
					})
				}
			}
		})
	})
}
