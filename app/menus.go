package main

import (
	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Use MyGo's menu mechanics (including keyboard navigation and submenu
// placement) with the active Grove palette, even when it differs from macOS.
func (a *app) pickerMenu(c *ui.Context, button ui.Element, build func(*ui.Menu)) {
	a.themedMenu(c, button, build, false)
}

func (a *app) contextMenu(c *ui.Context, button ui.Element, build func(*ui.Menu)) {
	a.themedMenu(c, button, build, true)
}

func (a *app) themedMenu(c *ui.Context, button ui.Element, build func(*ui.Menu), secondary bool) {
	th := a.th
	original := c.Theme()
	t := *original
	t.Text, t.TextMuted, t.Border = th.text, th.text2, th.divider.Alpha(0)
	t.Accent, t.AccentText, t.SurfaceHover = th.sideChosen, th.text, th.hover
	t.Font, t.FontSize = uiFace, tsUI.size
	c.SetTheme(&t)
	defer c.SetTheme(original)
	opts := ui.PopoverMenuOptions{
		Panel: func(panel ui.Element) {
			width, _ := c.Size()
			_, right, _, left := c.SafeArea()
			limit := min(400, width-left-right-16)
			minWidth := min(limit, max(192, min(320, button.Bounds().W)))
			if secondary {
				minWidth = min(210, limit)
			}
			typed(panel).Transition(menuMotion).MinWidth(minWidth).MaxWidth(limit).Padding(5).Radius(11).
				Background(th.raised).NoShadow().Shadow(0, 6, 20, 0, th.shadow)
		},
		Item: func(item ui.Element) {
			tsUI.on(item).MinHeight(a.controlHeight(34)).Padding(5, 9).Radius(6).Cursor(ui.CursorPointer)
		},
	}
	if secondary {
		button.PopoverMenu(build, opts)
	} else {
		button.PopoverMenuButton(build, ui.PopoverMenuButtonOptions{Panel: opts.Panel, Item: opts.Item})
	}
}

// propertyIcon uses the same symbols in the header and the type picker.
func propertyIcon(c *ui.Context, kind string, ink ui.Color) {
	switch kind {
	case core.TypeText, core.TypeEmail:
		tsCaption.on(ui.Text(c, pick(kind == core.TypeText, "Aa", "@"))).SingleLine().TextColor(ink).Shrink(0)
	default:
		glyph := map[string]string{core.TypeRelation: "link", core.TypeRollup: "hashtag", core.TypeChoice: "circle-arrow-down", core.TypeMulti: "text", core.TypeCheckbox: "square-check-big", core.TypeDate: "calendar", core.TypeURL: "link", core.TypeNumber: "hashtag"}[kind]
		iconEl(c, glyph, ink).Size(15, 15)
	}
}

func propertyAction(label, symbol string) func(ui.MenuItemContent) {
	return func(x ui.MenuItemContent) {
		c := x.Context
		ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(17, 17).Center().Shrink(0).Children(func() {
				switch symbol {
				case "asc", "desc":
					iconEl(c, "arrow-right", x.Muted).Rotate(pick[float32](symbol == "asc", -90, 90))
				case "settings", "x":
					iconEl(c, symbol, x.Muted)
				default:
					propertyIcon(c, symbol, x.Muted)
				}
			})
			tsUI.on(ui.Text(c, label)).TextColor(x.Text).Shrink(1).MinWidth(0)
		})
	}
}

// Touch targets stay usable on phones and on wide iPad layouts.
func (a *app) controlHeight(desktop float32) float32 {
	if a.phone || onIOS {
		return max(44, desktop)
	}
	return desktop
}
