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

type settingRow func(key, label, detail string, control func()) ui.Element

type settingsSection struct {
	name, icon string
	draw       func(*app, *ui.Context)
}

// Navigation, keyboard traversal and rendering use the same visible sections.
var settingsPages = [...]settingsSection{
	{"General", "settings", (*app).generalPage},
	{"Appearance", "text", (*app).appearancePage},
	{"Themes", "palette", (*app).themesPage},
	{"Shortcuts", "keyboard", (*app).shortcutsPage},
	{"Library", "folder", (*app).libraryPage},
	{"Publish", "link", (*app).publishPage},
	{settingsTrash, "trash-2", (*app).trashView},
	{"Agent", "terminal", (*app).agentPage},
	{"About", "info", (*app).aboutPage},
}

var availableSettings = visibleSections(onIOS)

func visibleSections(ios bool) []settingsSection {
	if !ios {
		return settingsPages[:]
	}
	return slices.DeleteFunc(slices.Clone(settingsPages[:]), func(pg settingsSection) bool { return pg.name == "Agent" })
}

// settingsColW is the settings' column, as wide as a card reads well.
const settingsColW = 780

func (a *app) openSettings() {
	a.dismissNavigation()
	a.pal = nil
	a.flushEditing() // saveBanner reports failed drafts in the fixed header
	if a.editing != nil {
		// Saved and done (flushEditing synced it): Settings' keys and
		// fields have the keyboard, which settingsRef takes below, and back
		// in the note Undo takes the typing back as from any block.
		a.editing, a.typing = nil, false
	}
	a.settingsOpen = true
	if a.th != nil {
		a.paletteDark = a.th.dark
	}
	a.settingsIndex = a.phone
	a.recording = ""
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
	a.recording, a.keyNote = "", ""
	a.outline.Focus()
}

// settingsPage draws Settings in place of the sidebar and the note.
func (a *app) settingsPage(c *ui.Context) {
	a.pickedFolder(c)
	th := a.th
	pages := availableSettings
	if a.settingsTabRefs == nil {
		a.settingsTabRefs = make([]ui.Ref, len(pages))
	}
	current := slices.IndexFunc(pages, func(pg settingsSection) bool { return pg.name == a.settingsTab })
	if current < 0 {
		current = 0
		a.settingsTab = pages[0].name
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
			tsUI.w(600).on(ui.Text(c, "Settings")).TextColor(th.text).Padding(4, 20, 8, 20)
			ui.Scroll(c.Key("settings tabs")).Grow(1).MinHeight(0).Clip().Role(ui.RoleTabList).Label("Settings pages").Padding(0, 8).Children(func() {
				for i, pg := range pages {
					on := a.settingsTab == pg.name
					r := a.navigationRow(c.Key("page " + pg.name)).
						Cursor(ui.CursorPointer).Role(ui.RoleTab).Label(pg.name).AccessSelected(on).Bind(&a.settingsTabRefs[i])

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
						next = (i + len(pages) - 1) % len(pages)
					case r.Shortcut(0, ui.KeyDown):
						next = (i + 1) % len(pages)
					case r.Clicked() && (!on || a.phone):
						next = i
					}
					if next >= 0 {
						current = next
						a.settingsIndex = false
						if a.settingsTab == settingsTrash && pages[next].name != settingsTrash {
							a.trashAsk = nil
						}
						a.settingsTab, a.recording, a.keyNote = pages[next].name, "", ""
						if a.settingsTab == "Themes" {
							a.paletteDark = th.dark
						}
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
	if a.recording == "" && (a.settingsTab != settingsTrash || a.trashAsk == nil) && body.Shortcut(0, ui.KeyEscape) {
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
				pages[current].draw(a, c)
			})
			return
		}
		ui.Scroll(c.Key("settings body " + a.settingsTab)).Transition(surfaceMotion).Grow(1).Shrink(1).MinHeight(0).Clip().Children(func() {
			ui.Column(c).Role(ui.RoleTabPanel).Label(a.settingsTab+" settings").Width(settingsColW).MaxWidthPercent(100).
				AlignSelf(ui.Center).Padding(8, pick[float32](a.phone, 14, 24), 64, pick[float32](a.phone, 14, 24)).Gap(6).Children(func() {
				ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Padding(0, 0, 10, 0).Children(func() {
					sectionTitle().on(ui.Text(c, a.settingsTab)).Font(uiFace).TextColor(th.headingColor()).Grow(1)
					if a.settingsTab == "Shortcuts" {
						ui.Column(c.Key("shortcut filter")).Width(200).MaxWidthPercent(100).Children(func() {
							a.filterInput(c, &a.keySearch, "Search shortcuts", "Search shortcuts", "Clear shortcut search")
						})
					}
				})
				if a.notice != "" {
					tsUI.on(ui.Text(c, a.notice)).TextColor(th.text2).Padding(8, 12).Radius(8).Background(th.hover)
				}
				if a.prefsSaveErr != "" { // stays until a save works: a notice alone fades
					ui.Column(c.Key("settings not saved")).Children(func() {
						a.card(c, "", func(row settingRow) {
							row("settings not saved", "Settings are not saved", a.prefsSaveErr+". Changes last until Grove quits.", func() {
								if a.button(c, "retry settings save", "Try again", false).Clicked() {
									a.saveSettings()
									c.Invalidate()
								}
							})
						})
					})
				}
				pages[current].draw(a, c)
			})
		})
	})

}

// --- Cards, rows and controls ------------------------------------------

// A shared background groups related settings under a small heading.
func (a *app) card(c *ui.Context, heading string, rows func(row settingRow)) {
	th := a.th
	if heading != "" {
		tsCaption.w(600).on(ui.Text(c, heading)).TextColor(th.text2).Padding(12, 2, 3, 2)
	}
	ui.Column(c.Key("card " + heading)).Background(th.panelFill()).Radius(12).Gap(2).Children(func() {
		rows(func(key, label, detail string, control func()) ui.Element {

			r := ui.Column(c.Key("row "+key)).Padding(10, 14).MinHeight(44)
			w, _ := c.Size()
			stack := false
			switch key {
			case "start", "mode", "ui font", "text font", "code font":
				stack = a.phone || w < 620
			case "folder", "theme", "text size", "ui size", "title size":
				stack = w < 800 || a.phone
			default:
				stack = w < 800 && strings.HasPrefix(key, "cmd fixed")
			}
			if stack {
				r.Gap(8)
			} else {
				r.Row().Gap(16).AlignItems(ui.Center)
			}
			r.Children(func() {
				copyCol := ui.Column(c).MinWidth(0).Gap(2)
				if !stack {
					copyCol.Grow(1).Shrink(1)
				}
				copyCol.Children(func() {
					tsUI.w(500).on(ui.Text(c, label)).TextColor(th.text)
					if detail != "" {
						tsCaption.w(400).on(ui.Text(c, detail)).TextColor(th.text2)
					}
				})
				if control != nil {
					ui.Row(c).MaxWidthPercent(100).Shrink(0).AlignItems(ui.Center).Gap(6).Children(control)
				}
			})
			return r
		})
	})
}

// Font and layout changes invalidate cached text measurements.
func (a *app) saveAppearance(c *ui.Context) {
	a.version++
	a.saveSettings()
	c.Invalidate()
}

// segmented is a choice of a few, on a track; set gets the value chosen.
func (a *app) segmented(c *ui.Context, key string, options [][2]string, current string, set func(string)) {
	settingsTrack(c.Key(key), a.th).MaxWidthPercent(100).Wrap().Role(ui.RoleRadioGroup).Label(key).Children(func() {
		for _, o := range options {
			b := a.settingsSegment(c, o[1], current == o[0], 0).Role(ui.RoleRadio).AccessSelected(current == o[0])
			if b.Clicked() && current != o[0] {
				set(o[0])
				a.saveAppearance(c)
			}
		}
	})
}

// switchRow makes a card's row a switch, on or off: the whole row takes
// the click, its knob drawn at the right. It reports a click.
func (a *app) switchRow(c *ui.Context, row settingRow, key, label, detail string, on bool) bool {
	th := a.th
	r := row(key, label, detail, func() {
		track := ui.Box(c.Key("knob")).Size(34, 20).Radius(10).Shrink(0).Transition(hoverMotion).
			Background(pick(on, th.accent, th.taskRim.Alpha(0.35)))
		progress := slideControl(track, on)
		track.Draw(func(p *ui.Painter, r ui.Rect) {
			x := r.X + 2 + (r.W-20)*progress
			p.Fill(ui.Rect{X: x, Y: r.Y + 2, W: 16, H: 16}, ui.RGB(255, 255, 255), 8)
		})
	})
	r.Role(ui.RoleSwitch).Label(label).Checked(on).Cursor(ui.CursorPointer).Focusable()
	return r.Clicked() || r.Shortcut(0, ui.KeySpace)
}

// Preview each font in its own face and keep the closed controls aligned.
func (a *app) dropdown(c *ui.Context, key string, options []familyChoice, current string, set func(string)) {
	th := a.th
	name := options[0].name
	if current != "" { // a saved family not offered (hand-edited, or since removed) is named as drawn
		name = current
	}
	for _, o := range options {
		if o.family == current {
			name = o.name
		}
	}
	b := ui.Row(c.Key("dropdown "+key)).Width(192).MaxWidthPercent(100).Height(a.controlHeight(34)).PaddingX(10).Gap(8).AlignItems(ui.Center).Radius(7).
		Cursor(ui.CursorPointer).Label(key).Description(name).Border(0.5, th.border).Background(th.surface).Transition(hoverMotion)
	if a.phone {
		b.WidthPercent(100)
	}
	if b.Hovered() || b.Focused() {
		b.Background(th.hover).Border(1, th.taskRim)
	}
	b.Children(func() {
		tsUI.on(ui.Text(c, name)).TextColor(th.text).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		iconEl(c, "chevron-down", th.text2)
	})
	a.pickerMenu(c, b, func(m *ui.Menu) {
		for _, o := range options {
			item := m.Item(o.name).Checked(o.family == current).Content(func(x ui.MenuItemContent) {
				t := tsUI.on(ui.Text(x.Context, o.name)).SingleLine()
				if o.family != "" {
					t.Font(o.family)
				}
			})
			if item.Chosen() && o.family != current {
				set(o.family)
				a.saveAppearance(c)
			}
		}
	})
}

// --- The pages ------------------------------------------------------------

func (a *app) generalPage(c *ui.Context) {
	a.card(c, "", func(row settingRow) {
		row("start", "On launch", "", func() {
			a.segmented(c, "On launch", [][2]string{{"", "Today"}, {"last", "Last page"}}, a.prefs.Start,
				func(v string) { a.prefs.Start = v })
		})
	})
	if onIOS {
		return
	}
	a.card(c, "Updates", func(row settingRow) {
		if a.switchRow(c, row, "auto update", "Check for updates automatically",
			"Checks GitHub twice daily. No notes are sent.", !a.prefs.NoAutoUpdate) {
			a.prefs.NoAutoUpdate = !a.prefs.NoAutoUpdate
			a.saveSettings()
			c.Invalidate()
		}
	})
}

func (a *app) appearancePage(c *ui.Context) {
	sizeOptions := [][2]string{{"small", "Small"}, {"", "Default"}, {"large", "Large"}}
	a.card(c, "", func(row settingRow) {
		row("mode", "Color scheme", "System follows your device.", func() {
			a.segmented(c, "Appearance", [][2]string{{"", "System"}, {"light", "Light"}, {"dark", "Dark"}}, a.prefs.Theme,
				func(v string) { a.prefs.Theme = v })
		})
		if a.switchRow(c, row, "motion", "Animation", "", !a.prefs.NoMotion) {
			a.prefs.NoMotion = !a.prefs.NoMotion
			a.saveAppearance(c)
		}
	})

	a.card(c, "Interface", func(row settingRow) {
		row("ui font", "Interface font", "Used in the sidebar, menus and settings.", func() {
			a.dropdown(c, "Interface font", uiFamilies, pick(a.prefs.UIFont == fontSans, "", a.prefs.UIFont), func(v string) { a.prefs.UIFont = v })
		})
		row("ui size", "Interface size", "", func() {
			a.segmented(c, "Interface size", sizeOptions, a.prefs.UISize,
				func(v string) { a.prefs.UISize = v })
		})
	})

	base := look.typ.body.size
	a.card(c, "Notes", func(row settingRow) {
		row("text font", "Note font", "", func() {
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
		row("text size", "Text size", "Zoom with ⌘+ or ⌘−. Reset with ⌘0.", func() {
			a.segmented(c, "Text size", sizes, cur, func(v string) { a.prefs.TextSize, _ = strconv.Atoi(v) })
		})
		if a.switchRow(c, row, "link brackets", "Show link brackets",
			"Keep [[brackets]] visible when you’re reading.", a.prefs.ShowBrackets) {
			a.prefs.ShowBrackets = !a.prefs.ShowBrackets
			a.saveAppearance(c)
		}
		row("title size", "Page title", "", func() {
			a.segmented(c, "Page title", sizeOptions, a.prefs.TitleSize,
				func(v string) { a.prefs.TitleSize = v })
		})
	})

	a.card(c, "Paper Mono", func(row settingRow) {
		cur := a.prefs.Weight
		if cur == 0 {
			cur = 400
		}
		row("weight", "Weight", "", nil)
		ui.Row(c).Padding(0, 14, 12, 14).Children(func() {
			settingsTrack(c.Key("font weights"), a.th).Wrap().MaxWidthPercent(100).Children(func() {
				for _, fw := range fontWeights {
					b := a.settingsSegment(c, strconv.Itoa(fw.weight), fw.weight == cur, fw.weight).Tooltip(fw.name)
					if b.Clicked() && fw.weight != cur {
						a.prefs.Weight = pick(fw.weight == 400, 0, fw.weight)
						a.saveAppearance(c)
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
func (a *app) themePreview(c *ui.Context, th *theme) {
	lines := []struct {
		depth int
		text  string
	}{
		{0, "Read [[Soil notes]] before **spring**."},
		{0, "TODO Plant seeds #garden"},
		{1, "Start with `peas` and beans."},
	}
	ui.Column(c.Key("preview")).Margin(0, 14, 14, 14).Padding(14, 16).Gap(rowGap).Radius(8).
		Background(th.surface).Label("Theme preview").Children(func() {
		tsTitle.on(ui.Text(c, "Garden plan")).TextColor(th.headingColor()).Padding(0, 0, 6, 0)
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
	a.card(c, "Graph", func(row settingRow) {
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
	a.card(c, "Journals", func(row settingRow) {
		row("journal title", "Journal title", "Today’s page is “"+title+"”.", nil)
		ui.Column(c).Padding(0, 8, 8, 8).Gap(1).Children(func() { a.journalTitleSettings(c, today) })
	})
	a.card(c, "Backups", func(row settingRow) {
		row("bak", "Copies before overwriting",
			"When a page changes on disk while it has unsaved edits, the other copy is kept in grove/bak.", nil)
	})
}

func (a *app) aboutPage(c *ui.Context) {
	a.card(c, "", func(row settingRow) {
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
		a.card(c, "Updates", func(row settingRow) {
			ui.Column(c).Padding(10, 14).Gap(4).Children(func() { a.updateSettings(c) })
		})
	}
}

const projectURL = "https://github.com/suhasdarsi/grove"

// --- Shortcuts -------------------------------------------------------------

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
		a.card(c, g, func(row settingRow) {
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
		a.emptyResult(c, "search", "No matching shortcuts")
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
			Background(th.hover).NoWrap()
	}
}

// keyCell is a command's keys: keycaps that record new ones when clicked.
func (a *app) keyCell(c *ui.Context, cmd *command) {
	th := a.th
	if cmd.fixed {
		ui.Row(c).Wrap().MaxWidthPercent(100).Gap(8).Children(func() {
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
