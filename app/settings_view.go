package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Settings take the window's place, as a page: a rail of pages where the
// sidebar was, with a back arrow in its top strip, and the chosen page's
// settings in a centred column of cards. Each row says what it does in a
// line, its control on the right. Escape or the arrow goes back to the
// notes.

const settingsTrash = "Trash"

var settingsPages = [...]struct{ name, icon string }{
	{"General", "settings"}, {"Appearance", "palette"}, {"Shortcuts", "keyboard"},
	{"Library", "folder"}, {"Publish", "link"}, {settingsTrash, "trash-2"}, {"Agent", "terminal"}, {"About", "info"},
}

// settingsColW is the settings' column, as wide as a card reads well.
const settingsColW = 640

func (a *app) openSettings() {
	a.dismissNavigation()
	a.pal = nil
	a.flushEditing() // saveBanner reports failed drafts in the fixed header
	a.settingsOpen = true
	a.settingsIndex = a.phone
	a.settingsDrop, a.recording = "", ""
	a.settingsRef.Focus()
}

// openSettingsAt opens Settings on page name.
func (a *app) openSettingsAt(name string) {
	a.openSettings()
	a.settingsIndex = false
	a.settingsTab = name
}

func (a *app) closeSettings() {
	if a.settingsTab == settingsTrash {
		a.trashAsk = nil
	}
	if a.drive.confirm != nil {
		releaseGrant(a.drive.confirm.Token)
		a.drive.confirm = nil
	}
	a.settingsOpen = false
	a.settingsDrop, a.recording, a.keyNote = "", "", ""
	a.outline.Focus()
}

// settingsPage draws Settings in place of the sidebar and the note.
func (a *app) settingsPage(c *ui.Context) {
	a.pickedFolder(c)
	th := a.th
	if a.settingsTab == "" || !slices.ContainsFunc(settingsPages[:], func(p struct{ name, icon string }) bool { return p.name == a.settingsTab }) {
		a.settingsTab = settingsPages[0].name
	}
	w, _ := c.Size()
	rail := min(float32(sidebarW), max(176, w-520))
	if a.phone {
		_, right, _, left := c.SafeArea()
		rail = w - left - right
	}
	if !a.phone || a.settingsIndex {
		ui.Column(c.Key("settings rail")).Width(rail).Shrink(0).Children(func() {
			ui.Row(c.Key("strip")).Height(stripH).Shrink(0).PaddingX(12).AlignItems(ui.Center).Justify(ui.End).DragWindow().Children(func() {
				if a.iconButton(c, "back to notes", "arrow-left", "Back to notes", true).Clicked() {
					a.closeSettings()
					c.Invalidate()
				}
			})
			tsUI.w(600).on(ui.Text(c, "Settings")).TextColor(th.text).Padding(4, 22, 8, 22)
			ui.Column(c).Role(ui.RoleTabList).Label("Settings pages").Padding(0, 12).Gap(1).Children(func() {
				for i, pg := range settingsPages {
					if onIOS && pg.name == "Agent" {
						continue
					}
					on := a.settingsTab == pg.name
					r := ui.Row(c.Key("page " + pg.name)).Height(pick[float32](a.phone || onIOS, 46, 30)).PaddingX(10).Gap(10).AlignItems(ui.Center).Radius(6).
						Cursor(ui.CursorPointer).Role(ui.RoleTab).Label(pg.name).AccessSelected(on).Bind(&a.settingsTabRefs[i]).Transition(hoverMotion)
					if on {
						r.Background(th.sideChosen)
					} else if r.Hovered() {
						r.Background(th.hover)
					}
					r.Children(func() {
						iconEl(c, pg.icon, pick(on, th.text, th.text2))
						tsUI.w(pick(on, 500, tsUI.weight)).on(ui.Text(c, pg.name)).TextColor(th.sideText).SingleLine()
					})
					next := -1
					switch {
					case r.Shortcut(0, ui.KeyUp):
						next = (i + len(settingsPages) - 1) % len(settingsPages)
					case r.Shortcut(0, ui.KeyDown):
						next = (i + 1) % len(settingsPages)
					case r.Clicked() && (!on || a.phone):
						next = i
					}
					if next >= 0 && onIOS && settingsPages[next].name == "Agent" {
						if next > i {
							next++
						} else {
							next--
						}
					}
					if next >= 0 {
						a.settingsIndex = false
						if a.settingsTab == settingsTrash && settingsPages[next].name != settingsTrash {
							a.trashAsk = nil
						}
						a.settingsTab, a.settingsDrop, a.recording, a.keyNote = settingsPages[next].name, "", "", ""
						a.settingsTabRefs[next].Focus()
						c.Invalidate()
					}
				}
			})
		})
		if a.phone {
			return
		}
	}
	body := ui.Column(c.Key("settings")).Grow(1).Shrink(1).MinWidth(0).Background(th.surface).
		Label("Settings").Bind(&a.settingsRef).Focusable().FocusRing(false)
	if look.sideRule {
		body.Draw(func(p *ui.Painter, r ui.Rect) { p.Fill(ui.Rect{X: r.X, Y: r.Y, W: 1, H: r.H}, th.divider, 0) })
	}
	if a.recording == "" && a.settingsDrop == "" && (a.settingsTab != settingsTrash || a.trashAsk == nil) && body.Shortcut(0, ui.KeyEscape) {
		if a.settingsTab == "Shortcuts" && a.keySearch != "" {
			a.keySearch = ""
		} else {
			a.closeSettings()
		}
		c.Invalidate()
	}
	body.Children(func() {
		if a.phone {
			ui.Row(c.Key("phone back")).Height(48).AlignItems(ui.Center).PaddingX(8).Children(func() {
				if a.button(c, "settings index", "‹ Settings", false).Clicked() {
					a.settingsIndex = true
					a.settingsDrop = ""
					a.trashAsk = nil
					c.Invalidate()
				}
				ui.Box(c).Grow(1)
				if a.button(c, "notes", "Done", true).Clicked() {
					a.closeSettings()
					c.Invalidate()
				}
			})
			a.saveBanner(c)
		} else {
			// Keep the controls under the pointer stationary if a write fails
			// while the user is acting on a migration preview.
			ui.Column(c.Key("strip")).Height(stripH).Shrink(0).Justify(ui.Center).DragWindow().Children(func() { a.saveBanner(c) })
		}
		if a.settingsTab == settingsTrash {
			if a.notice != "" {
				tsUI.on(ui.Text(c, a.notice)).TextColor(th.text2).Padding(8, a.gut, 0, a.gut)
			}
			ui.Column(c.Key("trash panel")).Role(ui.RoleTabPanel).Label("Trash settings").Grow(1).Children(func() {
				a.trashView(c)
			})
			return
		}
		ui.Scroll(c.Key("settings body " + a.settingsTab)).Grow(1).Shrink(1).MinHeight(0).Clip().Children(func() {
			ui.Column(c).Role(ui.RoleTabPanel).Label(a.settingsTab+" settings").Width(settingsColW).MaxWidthPercent(100).
				AlignSelf(ui.Center).Padding(8, pick[float32](a.phone, 14, 24), 64, pick[float32](a.phone, 14, 24)).Gap(6).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Padding(0, 0, 12, 0).Children(func() {
					sectionTitle().on(ui.Text(c, a.settingsTab)).Font(uiFace).TextColor(th.text).Grow(1)
					if a.settingsTab == "Shortcuts" {
						a.shortcutSearch(c)
					}
				})
				if a.notice != "" {
					tsUI.on(ui.Text(c, a.notice)).TextColor(th.text2).Padding(8, 12).Radius(8).Background(th.hover)
				}
				switch a.settingsTab {
				case "Appearance":
					a.appearancePage(c)
				case "Shortcuts":
					a.shortcutsPage(c)
				case "Publish":
					a.publishPage(c)
				case "Library":
					a.libraryPage(c)
				case "Agent":
					a.agentPage(c)
				case "About":
					a.aboutPage(c)
				default:
					a.generalPage(c)
				}
			})
		})
	})
	a.dropdownView(c)
}

// --- Cards, rows and controls ------------------------------------------

// card is a group of settings: a small heading over a raised card whose
// rows (row) are parted by hairlines.
func (a *app) card(c *ui.Context, heading string, rows func(row func(key, label, detail string, control func()) ui.Element)) {
	th := a.th
	if heading != "" {
		listText().w(600).on(ui.Text(c, heading)).TextColor(th.text).Padding(14, 2, 4, 2)
	}
	ui.Column(c.Key("card "+heading)).Background(th.raised).Radius(10).Border(0.5, th.border).Children(func() {
		n := 0
		rows(func(key, label, detail string, control func()) ui.Element {
			first := n == 0
			n++
			r := ui.Column(c.Key("row "+key)).Padding(10, 14).MinHeight(44)
			w, _ := c.Size()
			stack := a.phone && control != nil && (key == "mode" || key == "start" || key == "ui font" || key == "text font" || key == "code font") || w < 800 && (key == "folder" || key == "theme" || key == "text size" || key == "ui size" || key == "title size")
			if stack {
				r.Gap(8)
			} else {
				r.Row().Gap(16).AlignItems(ui.Center)
			}
			if !first {
				r.Draw(func(p *ui.Painter, rc ui.Rect) {
					p.Fill(ui.Rect{X: rc.X + 14, Y: rc.Y, W: rc.W - 28, H: 1}, th.divider, 0)
				})
			}
			r.Children(func() {
				copyCol := ui.Column(c).MinWidth(0).Gap(2)
				if !stack {
					copyCol.Grow(1).Shrink(1)
				}
				copyCol.Children(func() {
					tsUI.on(ui.Text(c, label)).TextColor(th.text)
					if detail != "" {
						tsCaption.w(400).on(ui.Text(c, detail)).TextColor(th.text2)
					}
				})
				if control != nil {
					ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(6).Children(control)
				}
			})
			return r
		})
	})
}

// segmented is a choice of a few, on a track; set gets the value chosen.
func (a *app) segmented(c *ui.Context, key string, options [][2]string, current string, set func(string)) {
	settingsTrack(c.Key(key), a.th).MaxWidthPercent(100).Wrap().Role(ui.RoleRadioGroup).Label(key).Children(func() {
		for _, o := range options {
			b := a.settingsSegment(c, o[1], current == o[0], 0).Role(ui.RoleRadio).AccessSelected(current == o[0])
			if b.Clicked() && current != o[0] {
				set(o[0])
				a.version++ // what is measured lays out again
				a.saveSettings()
				c.Invalidate()
			}
		}
	})
}

// switchRow makes a card's row a switch, on or off: the whole row takes
// the click, its knob drawn at the right. It reports a click.
func (a *app) switchRow(c *ui.Context, row func(string, string, string, func()) ui.Element, key, label, detail string, on bool) bool {
	th := a.th
	r := row(key, label, detail, func() {
		ui.Box(c.Key("knob")).Size(34, 20).Radius(10).Shrink(0).Transition(hoverMotion).
			Background(pick(on, th.accent, th.taskRim.Alpha(0.35))).Draw(func(p *ui.Painter, r ui.Rect) {
			x := pick(on, r.X+r.W-18, r.X+2)
			p.Fill(ui.Rect{X: x, Y: r.Y + 2, W: 16, H: 16}, ui.RGB(255, 255, 255), 8)
		})
	})
	r.Role(ui.RoleSwitch).Label(label).Checked(on).Cursor(ui.CursorPointer).Focusable()
	return r.Clicked() || r.Shortcut(0, ui.KeySpace)
}

// dropdown is a button showing the chosen option's name; it opens the
// options under it (dropdownView), and set gets the one chosen.
func (a *app) dropdown(c *ui.Context, key string, options []familyChoice, current string, set func(string)) {
	th := a.th
	name := options[0].name
	for _, o := range options {
		if o.family == current {
			name = o.name
		}
	}
	b := ui.Row(c.Key("dropdown "+key)).Height(28).PaddingX(10).Gap(6).AlignItems(ui.Center).Radius(6).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(key).Border(0.5, th.border).Background(th.surface).Transition(hoverMotion)
	if b.Hovered() {
		b.Background(th.hover)
	}
	b.Children(func() {
		tsUI.on(ui.Text(c, name)).TextColor(th.text).SingleLine()
		iconEl(c, "chevron-down", th.text2)
	})
	b.Focusable()
	if b.Clicked() || b.Shortcut(0, ui.KeyEnter) || b.Shortcut(0, ui.KeySpace) {
		a.settingsDrop = pick(a.settingsDrop == key, "", key)
		a.dropAt = b.Bounds()
		a.dropOptions, a.dropSet, a.dropCur = options, set, current
		c.Invalidate()
	}
	if a.settingsDrop == key {
		a.dropAt = b.Bounds()
	}
}

// dropdownView draws the open dropdown's options over the page.
func (a *app) dropdownView(c *ui.Context) {
	if a.settingsDrop == "" {
		return
	}
	th := a.th
	w, h := c.Size()
	ui.Overlay(c, func() {
		if ui.Box(c.Key("drop scrim")).Absolute().Left(0).Top(0).Size(w, h).Clicked() {
			a.settingsDrop = ""
			c.Invalidate()
		}
		const mw = 220
		at := a.dropAt
		height := min(h-16, 12+29*float32(len(a.dropOptions)))
		top := at.Y + at.H + 4
		if top+height > h-8 {
			top = max(8, at.Y-height-4)
		}
		m := a.popover(ui.Column(c.Key("drop")).Absolute().Left(max(8, min(at.X+at.W-mw, w-mw-8))).Top(top).Width(mw).MaxHeight(height).
			Padding(6).Gap(1).Label(a.settingsDrop))
		if m.Shortcut(0, ui.KeyEscape) {
			a.settingsDrop = ""
			c.Invalidate()
		}
		m.Children(func() {
			ui.Scroll(c.Key("font choices")).Shrink(1).Children(func() {
				ui.Column(c).Gap(1).Children(func() {
					for _, o := range a.dropOptions {
						chosen := o.family == a.dropCur
						r := ui.Row(c.Key("option " + o.name)).Height(28).PaddingX(8).Gap(8).AlignItems(ui.Center).Radius(6).
							Cursor(ui.CursorPointer).Role(ui.RoleMenuItem).Label(o.name).Transition(hoverMotion)
						if r.Hovered() {
							r.Background(th.hover)
						}
						r.Children(func() {
							if chosen {
								iconEl(c, "check", th.text)
							} else {
								ui.Box(c).Size(16, 16).Shrink(0)
							}
							t := tsUI.on(ui.Text(c, o.name)).TextColor(th.text).SingleLine()
							if o.family != "" {
								t.Font(o.family) // each in its own face
							}
						})
						r.Focusable()
						if r.Clicked() || r.Shortcut(0, ui.KeyEnter) || r.Shortcut(0, ui.KeySpace) {
							a.dropSet(o.family)
							a.settingsDrop = ""
							a.version++
							a.saveSettings()
							c.Invalidate()
						}
					}
				})
			})
		})
	})
}

// --- The pages ------------------------------------------------------------

func (a *app) generalPage(c *ui.Context) {
	a.card(c, "Start", func(row func(string, string, string, func()) ui.Element) {
		row("start", "On launch", "What Grove shows when it opens.", func() {
			a.segmented(c, "On launch", [][2]string{{"", "Today"}, {"last", "Last page"}}, a.prefs.Start,
				func(v string) { a.prefs.Start = v })
		})
	})
	if onIOS {
		return
	}
	a.card(c, "Updates", func(row func(string, string, string, func()) ui.Element) {
		if a.switchRow(c, row, "auto update", "Check for updates automatically",
			"Twice a day Grove asks GitHub for its latest release. Nothing about you or your notes is sent.", !a.prefs.NoAutoUpdate) {
			a.prefs.NoAutoUpdate = !a.prefs.NoAutoUpdate
			a.saveSettings()
			c.Invalidate()
		}
	})
}

func (a *app) appearancePage(c *ui.Context) {
	a.card(c, "", func(row func(string, string, string, func()) ui.Element) {
		row("mode", "Appearance", "Follow the system, or always light or dark.", func() {
			a.segmented(c, "Appearance", [][2]string{{"", "System"}, {"light", "Light"}, {"dark", "Dark"}}, a.prefs.Theme,
				func(v string) { a.prefs.Theme = v })
		})
		row("motion", "Animation", "Off: pages, menus and folding change at once.", func() {
			a.segmented(c, "Animation", [][2]string{{"", "On"}, {"off", "Off"}}, pick(a.prefs.NoMotion, "off", ""),
				func(v string) { a.prefs.NoMotion = v == "off" })
		})
	})

	a.card(c, "Theme", func(row func(string, string, string, func()) ui.Element) {
		var opts [][2]string
		for _, t := range themeSpecs {
			opts = append(opts, [2]string{t.id, t.name})
		}
		row("theme", "Built-in theme", "Colors, type and spacing, light and dark.", func() {
			a.segmented(c, "Theme", opts, a.prefs.Look, func(v string) { a.setLook(v) })
		})
		a.themePreview(c)
	})

	a.card(c, "Interface", func(row func(string, string, string, func()) ui.Element) {
		row("ui font", "Interface font", "The sidebar, menus and Settings; the notes have their own.", func() {
			a.dropdown(c, "Interface font", uiFamilies, pick(a.prefs.UIFont == fontSans, "", a.prefs.UIFont), func(v string) { a.prefs.UIFont = v })
		})
		row("ui size", "Interface size", "", func() {
			a.segmented(c, "Interface size", [][2]string{{"small", "Small"}, {"", "Default"}, {"large", "Large"}}, a.prefs.UISize,
				func(v string) { a.prefs.UISize = v })
		})
	})

	base := look.typ.body.size
	a.card(c, "Notes", func(row func(string, string, string, func()) ui.Element) {
		row("text font", "Note font", "Blocks. Theme's: Paper Mono, or a serif in Reading.", func() {
			a.dropdown(c, "Note font", textFamilies, a.prefs.TextFont, func(v string) { a.prefs.TextFont = v })
		})
		row("code font", "Code font", "Inline code and code blocks.", func() {
			a.dropdown(c, "Code font", codeFamilies, a.prefs.CodeFont, func(v string) { a.prefs.CodeFont = v })
		})
		sizes := [][2]string{{strconv.Itoa(int(base) - 2), "Small"}, {"", "Default"}, {strconv.Itoa(int(base) + 2), "Large"}, {strconv.Itoa(int(base) + 4), "Extra large"}}
		cur := ""
		if a.prefs.TextSize > 0 {
			cur = strconv.Itoa(a.prefs.TextSize)
			if !slices.ContainsFunc(sizes, func(o [2]string) bool { return o[0] == cur }) {
				sizes = append(sizes, [2]string{cur, cur + " pt"}) // as the zoom keys left it
			}
		}
		row("text size", "Text size", "⌘+ and ⌘− step it; ⌘0 puts it back.", func() {
			a.segmented(c, "Text size", sizes, cur, func(v string) { a.prefs.TextSize, _ = strconv.Atoi(v) })
		})
		if a.switchRow(c, row, "link brackets", "Show link brackets",
			"Off: [[Page]] shows as Page, in the link colour; the brackets appear while you edit inside the link.", a.prefs.ShowBrackets) {
			a.prefs.ShowBrackets = !a.prefs.ShowBrackets
			a.version++
			a.saveSettings()
			c.Invalidate()
		}
		row("title size", "Page title", "", func() {
			a.segmented(c, "Page title", [][2]string{{"small", "Small"}, {"", "Default"}, {"large", "Large"}}, a.prefs.TitleSize,
				func(v string) { a.prefs.TitleSize = v })
		})
	})

	a.card(c, "Paper Mono", func(row func(string, string, string, func()) ui.Element) {
		cur := a.prefs.Weight
		if cur == 0 {
			cur = 400
		}
		row("weight", "Weight", "All of Grove's text, at one of Paper Mono's eight weights.", nil)
		ui.Row(c).Padding(0, 14, 12, 14).Children(func() {
			settingsTrack(c.Key("font weights"), a.th).Wrap().MaxWidthPercent(100).Children(func() {
				for _, fw := range fontWeights {
					b := a.settingsSegment(c, strconv.Itoa(fw.weight), fw.weight == cur, fw.weight).Tooltip(fw.name)
					if b.Clicked() && fw.weight != cur {
						a.prefs.Weight = pick(fw.weight == 400, 0, fw.weight)
						a.version++
						a.saveSettings()
						c.Invalidate()
					}
				}
			})
		})
		for _, o := range fontOptions {
			on := slices.Contains(a.prefs.Features, o.tag)
			if a.switchRow(c, row, "option "+o.tag, o.name, o.sample, on) {
				a.toggleFontOption(o.tag)
				c.Invalidate()
			}
		}
	})
}

// setLook chooses a theme. Moon haze and Ink are drawn with Paper Mono's
// narrow spaces: choosing one turns them on, and they stay a setting of
// their own.
func (a *app) setLook(id string) {
	a.prefs.Look = id
	if t := themeByID(id); t.narrow && !slices.Contains(a.prefs.Features, "ss03") {
		a.prefs.Features = append(a.prefs.Features, "ss03")
	}
}

// themePreview is a small note in the theme, type and families chosen,
// drawn by the outline's own pieces as they change.
func (a *app) themePreview(c *ui.Context) {
	th := a.th
	lines := []struct {
		depth int
		text  string
	}{
		{0, "Raised beds face **south**; the mix is in [[Soil notes]]."},
		{0, "DONE Order the seed potatoes"},
		{0, "TODO Build the cold frame #garden"},
		{0, "Beds"},
		{1, "Bed 1: potatoes, then `legumes`"},
		{1, "> Water before nine."},
	}
	ui.Column(c.Key("preview")).Margin(0, 14, 14, 14).Padding(20, 24).Gap(rowGap).Radius(8).
		Background(th.surface).Border(0.5, th.border).Label("Theme preview").Children(func() {
		tsTitle.on(ui.Text(c, "Garden plan")).TextColor(th.text).Padding(0, 0, 6, 0)
		for i, l := range lines {
			runs := restRuns(l.text, th, nil)
			m := marker(l.text)
			ui.Row(c.Key(i)).Padding(0, 0, 0, float32(l.depth)*arrowW).Gap(bulletGap).AlignItems(ui.Start).Children(func() {
				ui.Box(c).Size(bulletW, tsBody.line).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
					d := look.bulletD
					p.Fill(ui.Rect{X: r.X + r.W/2 - d/2, Y: r.Y + r.H/2 - d/2, W: d, H: d}, th.bullet, d/2)
				})
				if m != "" {
					ui.Box(c).Size(taskBox, tsBody.line).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) { drawTaskBox(p, r, tsBody.line, m, th) })
				}
				ui.RichText(c, spansOf(runs)...).Font(textFace).FontSize(tsBody.size).LineHeight(tsBody.lh()).Grow(1)
			})
		}
	})
}

func (a *app) libraryPage(c *ui.Context) {
	th := a.th
	a.card(c, "Graph", func(row func(string, string, string, func()) ui.Element) {
		if onIOS {
			label := "On this device"
			if a.prefs.Shared {
				label = "Files"
			}
			row("folder", "Graph folder", label+" · "+folderLabel(a.dir), nil)
			return
		}
		row("folder", "Graph folder", settingsPathSummary(a.dir), func() {
			if a.button(c, "show folder", "Show in Finder", false).Clicked() && a.reveal != nil {
				a.reveal(a.dir)
			}
			if a.button(c, "choose", pick(a.picking != nil, "Choosing…", "Choose…"), false).Clicked() {
				a.chooseFolder()
				c.Invalidate()
			}
		})
	})
	if a.drive.pick != nil {
		a.driveCard(c)
	}
	a.pageTagsCard(c)
	today := a.clock().Format(dayLayout)
	title, _ := core.FormatJournalName(today, a.g.dateFmt)
	a.card(c, "Journals", func(row func(string, string, string, func()) ui.Element) {
		row("journal title", "Journal title", "Today's page is named "+title+". Kept in grove/config.json.", nil)
		ui.Column(c).Padding(0, 8, 8, 8).Gap(1).Children(func() { a.journalTitleSettings(c, today) })
	})
	a.card(c, "Backups", func(row func(string, string, string, func()) ui.Element) {
		row("bak", "Copies before overwriting",
			"When a page changes on disk while it has unsaved edits, the other copy is kept in grove/bak.", nil)
	})
	_ = th
}

func (a *app) aboutPage(c *ui.Context) {
	th := a.th
	a.card(c, "", func(row func(string, string, string, func()) ui.Element) {
		row("about", "Grove", "A fast outliner for Markdown. Your notes stay plain files in your folder.", nil)
		row("project", "Project page", projectURL, func() {
			if a.button(c, "open project", "Open", false).Clicked() {
				if onIOS {
					mygo.Shell.OpenExternal(projectURL)
				} else if a.upd != nil {
					a.upd.openURL(projectURL)
				}
			}
		})
	})
	if a.upd != nil {
		a.card(c, "Updates", func(row func(string, string, string, func()) ui.Element) {
			ui.Column(c).Padding(10, 14).Gap(4).Children(func() { a.updateSettings(c) })
		})
	}
	_ = th
}

const projectURL = "https://github.com/suhasdarsi/grove"

// --- Shortcuts -------------------------------------------------------------

func (a *app) shortcutSearch(c *ui.Context) {
	th := a.th
	ui.Row(c.Key("key search")).Width(200).Height(28).PaddingX(8).Gap(6).AlignItems(ui.Center).Radius(6).
		Border(0.5, th.border).Background(th.surface).Children(func() {
		iconEl(c, "search", th.text2)
		ui.TextInputBase(c.Key("key search input"), &a.keySearch).Placeholder("Search shortcuts").Label("Search shortcuts").
			Font(uiFace).FontSize(tsUI.size).LineHeight(tsUI.lh()).Grow(1).MinWidth(0).TextColor(th.text).CaretColor(th.accent).SelectionColor(th.textSel).PlaceholderColor(th.text2).FocusRing(false)
		if a.keySearch != "" && a.iconButton(c, "clear keys", "x", "Clear shortcut search", true).Clicked() {
			a.keySearch = ""
			c.Invalidate()
		}
	})
}

// shortcutsPage lists every command by group, its keys as keycaps: a
// command's can be pressed anew (click its keys), cleared (Delete while
// recording) or put back; the fixed ones are listed as they are.
func (a *app) shortcutsPage(c *ui.Context) {
	th := a.th
	q := strings.ToLower(strings.TrimSpace(a.keySearch))
	clash := a.conflicts()
	if a.keyNote != "" {
		tsUI.on(ui.Text(c, a.keyNote)).TextColor(th.text2).Padding(6, 2)
	}
	found := false
	for _, g := range commandGroups {
		var in []*command
		for i := range commands {
			cmd := &commands[i]
			if cmd.group != g {
				continue
			}
			keys := a.binding(cmd.id).label() + " " + cmd.shows + " " + strings.Join(cmd.keys, " ")
			if q != "" && !strings.Contains(strings.ToLower(cmd.name+" "+keys), q) {
				continue
			}
			in = append(in, cmd)
		}
		if len(in) == 0 {
			continue
		}
		found = true
		a.card(c, g, func(row func(string, string, string, func()) ui.Element) {
			for _, cmd := range in {
				detail := ""
				if other, ok := clash[cmd.id]; ok {
					detail = "Same keys as " + other
				}
				row("cmd "+cmd.id, cmd.name, detail, func() { a.keyCell(c, cmd) })
			}
		})
	}
	if !found {
		tsUI.on(ui.Text(c, "No matching shortcuts")).TextColor(th.text2).Padding(12, 2)
	}
	if q != "" {
		return
	}
	ui.Row(c).Padding(16, 0).Children(func() {
		if a.button(c, "reset keys", "Restore default shortcuts", false).Clicked() {
			a.resetKeys()
			a.keyNote = "Every shortcut is back to its default."
			c.Invalidate()
		}
	})
}

// keycaps draws keys as chips.
func (a *app) keycaps(c *ui.Context, caps []string) {
	th := a.th
	for i, k := range caps {
		tsCaption.on(ui.Text(c.Key(i), k)).TextColor(th.text).MinWidth(20).Center().Padding(1, 6).Radius(5).
			Background(th.hover).Border(0.5, th.border).NoWrap()
	}
}

// keyCell is a command's keys: keycaps that record new ones when clicked.
func (a *app) keyCell(c *ui.Context, cmd *command) {
	th := a.th
	if cmd.fixed {
		ui.Row(c).Gap(10).Children(func() {
			if cmd.shows != "" {
				for i, chord := range strings.Split(cmd.shows, "   ") {
					ui.Row(c.Key(i)).Gap(3).Children(func() { a.keycaps(c, strings.Fields(chord)) })
				}
			}
			for i, k := range cmd.keys {
				ui.Row(c.Key("k" + strconv.Itoa(i))).Gap(3).Children(func() { a.keycaps(c, parseCombo(k).caps()) })
			}
		})
		return
	}
	k := a.binding(cmd.id)
	if def := parseCombo(cmd.key); k != def && a.recording != cmd.id {
		if a.iconButton(c, "reset "+cmd.id, "rotate-cw", "Restore "+def.label(), true).Clicked() {
			a.bind(cmd.id, def)
			a.keyNote = ""
			c.Invalidate()
		}
	}
	recording := a.recording == cmd.id
	cell := ui.Row(c.Key("keys "+cmd.id)).MinWidth(96).Height(28).PaddingX(6).Gap(3).AlignItems(ui.Center).Justify(ui.Center).
		Radius(6).Cursor(ui.CursorPointer).Role(ui.RoleButton).Label("Keys for "+cmd.name).Bind(&a.recordRef(cmd.id).ref).
		Focusable().Border(pick(recording, float32(1.5), 0.5), pick(recording, th.accent, th.border)).Transition(hoverMotion)
	if cell.Hovered() && !recording {
		cell.Background(th.hover)
	}
	cell.HandleInput(func(ev ui.InputEvent) bool {
		if a.recording != cmd.id || ev.Kind != ui.InputKeyDown {
			return false
		}
		a.record(cmd, combo{ev.Mods, ev.Key})
		return true
	})
	cell.Children(func() {
		switch {
		case recording:
			tsCaption.w(400).on(ui.Text(c, "Press keys…")).TextColor(th.text2)
		case k.zero():
			tsCaption.w(400).on(ui.Text(c, "None")).TextColor(th.text2)
		default:
			a.keycaps(c, k.caps())
		}
	})
	if cell.Clicked() {
		a.recording = pick(recording, "", cmd.id)
		a.keyNote = pick(recording, "", "Press the new keys for "+cmd.name+"; Delete clears them, Escape keeps them.")
		a.recordRef(cmd.id).ref.Focus()
		c.Invalidate()
	}
}

// recordRefs keeps a focus handle per command's key cell.
type recordRef struct{ ref ui.Ref }

func (a *app) recordRef(id string) *recordRef {
	if a.recordRefs == nil {
		a.recordRefs = map[string]*recordRef{}
	}
	r := a.recordRefs[id]
	if r == nil {
		r = &recordRef{}
		a.recordRefs[id] = r
	}
	return r
}

// record takes a key pressed while cmd's keys were recording.
func (a *app) record(cmd *command, k combo) {
	switch {
	case k.zero(): // a modifier alone: wait for the key
		return
	case k.mods == 0 && k.key == ui.KeyEscape:
		a.keyNote = ""
	case k.mods == 0 && (k.key == ui.KeyBackspace || k.key == ui.KeyDelete):
		a.bind(cmd.id, combo{})
		a.keyNote = cmd.name + " has no keys now."
	case !k.bindable():
		a.keyNote = k.label() + " types text. Use ⌘, ⌃ or ⌥ with it."
		return
	case fixedBy(k) != nil:
		a.keyNote = k.label() + " is " + fixedBy(k).name + ", which keeps its keys."
		return
	default:
		if took := a.bind(cmd.id, k); took != "" {
			a.keyNote = fmt.Sprintf("%s now does %s; %s has no keys.", k.label(), cmd.name, took)
		} else {
			a.keyNote = ""
		}
	}
	a.recording = ""
}
