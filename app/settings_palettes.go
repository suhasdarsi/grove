package main

import "github.com/egoist/mygo/ui"

// These two controls also link the Appearance preview to the full gallery.
// Editing the other mode never forces a change to the system appearance.
func (a *app) paletteSelectors(c *ui.Context, gallery bool) {
	th := a.th
	row := ui.Row(c.Key("palette modes")).Gap(10)
	if gallery {
		row.Role(ui.RoleTabList).Label("Color palettes")
	} else {
		row.Margin(0, 14, 12, 14)
	}
	if a.phone && !gallery {
		row.Column().AlignItems(ui.Stretch)
	}
	row.Children(func() {
		for _, dark := range []bool{false, true} {
			mode := pick(dark, "Dark", "Light")
			choice := a.prefs.palette(dark)
			name := pick(choice.name == "", look.name, choice.name)
			colors := choice.colors
			active := gallery && dark == a.paletteDark
			b := ui.Row(c.Key(mode)).MinWidth(0).Padding(8, 10).MinHeight(a.controlHeight(42)).AlignItems(ui.Center).Gap(8).Radius(9).
				Label(mode+" palette").Description(name).Role(ui.RoleButton).Focusable().Cursor(ui.CursorPointer).
				Background(colors.surface).Border(1, th.border)
			if gallery || !a.phone {
				b.Width(0).Grow(1)
			}
			if gallery {
				b.Role(ui.RoleTab).AccessSelected(active)
			}
			if active || b.Focused() || b.Hovered() {
				b.Border(pick[float32](active, 2, 1), colors.accent)
			}
			b.Children(func() {
				ui.Box(c).Size(12, 12).Shrink(0).Radius(6).Background(colors.accent)
				labels := ui.Row(c).Gap(6).Grow(1).MinWidth(0).AlignItems(ui.Center)
				if gallery {
					labels.Column().Gap(1).AlignItems(ui.Start)
				}
				labels.Children(func() {
					tsUI.w(600).on(ui.Text(c, mode)).TextColor(colors.headingColor()).SingleLine().Shrink(0)
					label := tsCaption.w(400).on(ui.Text(c, name)).TextColor(colors.text2).MinWidth(0)
					if !gallery {
						label.SingleLine().Shrink(1)
					}
				})
				if !gallery {
					iconEl(c, "chevron-right", colors.text2)
				} else if active {
					iconEl(c, "check", colors.accentText)
				}
			})
			if b.Clicked() || b.Shortcut(0, ui.KeyEnter) || b.Shortcut(0, ui.KeySpace) {
				a.paletteDark = dark
				if !gallery {
					a.settingsTab = "Themes"
					a.settingsRef.Focus()
				}
				c.Invalidate()
			}
		}
	})
}

func (a *app) themesPage(c *ui.Context) {
	th := a.th
	a.paletteSelectors(c, true)
	dark := a.paletteDark
	mode := pick(dark, "dark", "light")
	hint := "Choose a palette for " + mode + " mode."
	if th.dark != dark {
		hint = "Your selection will appear when Grove switches to " + mode + " mode."
	}
	tsUI.on(ui.Text(c, hint)).TextColor(th.text2).Padding(7, 0, 9, 0)

	choices := []colorPalette{{colors: themeFor(dark)}}
	for _, p := range colorPalettes {
		if p.colors.dark == dark {
			choices = append(choices, p)
		}
	}
	selected := a.prefs.palette(dark)
	width, _ := c.Size()
	cols := 2
	if a.phone || width < 670 {
		cols = 1
	}
	ui.Column(c.Key("gallery " + mode)).Transition(surfaceMotion).Gap(10).Role(ui.RoleRadioGroup).Label("Palettes for " + mode + " mode").Children(func() {
		for i := 0; i < len(choices); i += cols {
			ui.Row(c.Key(i)).Gap(10).Children(func() {
				for j := i; j < i+cols; j++ {
					if j >= len(choices) {
						ui.Box(c).Width(0).Grow(1)
						continue
					}
					p := choices[j]
					if a.paletteTile(c, p, selected.id == p.id) && selected.id != p.id {
						if dark {
							a.prefs.DarkPalette = p.id
						} else {
							a.prefs.LightPalette = p.id
						}
						a.version++
						a.saveSettings()
						c.Invalidate()
					}
				}
			})
		}
	})
}

func (a *app) paletteTile(c *ui.Context, p colorPalette, checked bool) bool {
	th := p.colors
	name := p.name
	if name == "" {
		name = look.name + " default"
	}
	b := ui.Column(c.Key(name)).Transition(hoverMotion).Width(0).Grow(1).MinWidth(0).Padding(14, 16).Gap(6).
		Background(th.surface).Radius(11).Border(1, a.th.border).
		Label(name).Role(ui.RoleRadio).Checked(checked).AccessSelected(checked).Focusable().Cursor(ui.CursorPointer)
	if checked {
		b.Border(2, th.accent)
	} else if b.Hovered() {
		b.Border(1, th.accent)
	}
	b.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			sectionTitle().on(ui.Text(c, name)).TextColor(th.headingColor()).Grow(1).MinWidth(0)
			if checked {
				ui.Box(c).Size(18, 18).Radius(9).Shrink(0).Background(th.accent).Center().Children(func() {
					iconEl(c, "check", th.checkInk).Size(13, 13)
				})
			}
		})
		listText().on(ui.RichText(c, ui.Span{Text: "A quiet ", Color: th.text}, ui.Span{Text: "morning", Color: th.text, Weight: wt(600)}, ui.Span{Text: " by the lake.", Color: th.text}))
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			iconEl(c, "link", th.link).Size(14, 14)
			listText().on(ui.Text(c, "Field notes")).TextColor(th.link)
		})
	})
	return b.Clicked() || b.Shortcut(0, ui.KeyEnter) || b.Shortcut(0, ui.KeySpace)
}
