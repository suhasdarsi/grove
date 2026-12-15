package main

import (
	"fmt"
	"time"

	"grove/core"

	"github.com/egoist/mygo/ui"
)

// headerRow is the slim row over the note (DESIGN.md section 0), with no
// fill and no line: the sidebar toggle (when the sidebar is hidden, after
// the traffic lights), back and forward, then the
// breadcrumb; the calendar (on journal pages), search and the "more"
// menu on the right.
func (a *app) headerRow(c *ui.Context) {
	th := a.th
	left := float32(12)
	if bar := c.TitleBar(); (a.sideHidden || a.compactSplit) && bar.Height > 0 { // the traffic lights are over the header
		left = max(lightsEnd, bar.Left+8)
	}
	// The header drags the window, and a double click on it zooms it, as
	// on a title bar; its buttons and crumbs keep their clicks.
	hdr := ui.Row(c.Key("header")).Height(headerH).Shrink(0).Padding(0, 12, 0, left).Gap(2).AlignItems(ui.Center).DragWindow()
	hdr.Children(func() {
		if a.sideHidden || a.compactSplit { // shown, the sidebar holds it in its top strip
			a.sideToggle(c)
		}
		if a.iconButton(c, "back", "arrow-left", "Back", len(a.back) > 0).Clicked() {
			a.goBack()
		}
		if !a.phone && a.iconButton(c, "forward", "arrow-right", "Forward", len(a.fwd) > 0).Clicked() {
			a.goForward()
		}
		ui.Row(c.Key("crumbs")).Grow(1).Shrink(1).MinWidth(0).ClipX().PaddingX(8).Gap(6).AlignItems(ui.Center).Children(func() {
			crumb := func(key, label string, here bool) ui.Element {
				if here { // the current segment: text color, 500
					return tsCrumbHere.on(ui.Text(c.Key(key), label)).SingleLine().Shrink(1).TextColor(th.text)
				}
				t := tsUI.on(ui.Text(c.Key(key), label)).SingleLine().Shrink(1)
				t.TextColor(th.text2).Cursor(ui.CursorPointer)
				if t.Hovered() {
					t.TextColor(th.text)
				}
				return t
			}
			sep := func(key string) { tsUI.on(ui.Text(c.Key(key), "›")).TextColor(th.text3) }
			switch {
			case a.pageList == knowledgePage:
				if a.knowledge.object == "" {
					break
				}
				if crumb("collection", a.knowledge.section, a.knowledge.object == "").Clicked() && a.knowledge.object != "" {
					if singularKind[a.knowledge.section] != "" {
						a.openGroup(a.knowledge.section)
					} else {
						a.browse(a.knowledge.section, "")
					}
				}
			case a.supertagDirectory:
				crumb("supertags", "Tags", true)
			case a.pageList != 0:
				crumb("pages", pageListTitle(a.pageList), true)
			case a.supertagDetail:
				if crumb("supertags", "Tags", false).Clicked() {
					a.navigate(place{supertags: true})
				}
				sep("sep")
				name := a.g.supertagName(a.shown.name)
				ui.Row(c.Key("tag crumb")).Gap(5).AlignItems(ui.Center).Shrink(1).MinWidth(0).Children(func() {
					a.tagIcon(c, name, 18, th.text2) // its icon (or #) in its colour, beside the name
					crumb("tag", name, true).Label("#" + name)
				})
			case a.zoom != nil:
				a.breadcrumb(c)
			case a.journal:
				if a.knowledge.wide {
					crumb("journals", "Journal   /   "+a.clock().Format("January 2006"), true)
				} else {
					crumb("journals", "Journals", true)
				}
			case a.shown.journal():
				if crumb("journals", "Journals", false).Clicked() {
					a.navigate(place{journal: true})
				}
				sep("sep")
				crumb("page", a.shown.shownName(), true)
			default:
				if tile := a.pageTile(a.shown); tile.svg != nil {
					tile.element(c, 18)
				}
				crumb("page", a.shown.name, true)
			}
		})
		if !a.offNote() && (a.journal || a.shown.journal() && a.zoom == nil) {
			cal := a.iconButton(c, "calendar", "calendar", "Calendar", true)
			if cal.Clicked() {
				a.openCalendar(cal.Bounds())
			}
		}
		if !onIOS && !a.phone && !a.chat.open && !a.knowledge.wide && a.button(c, "askClaude", "Ask Claude", false).Clicked() {
			a.openClaude()
		}
		if !onIOS && !a.knowledge.wide {
			m := a.iconButton(c, "collections", "grid", "Knowledge", true)
			a.pickerMenu(c, m, func(menu *ui.Menu) {
				for _, name := range append([]string{"Review", "Activity"}, collections...) {
					if menu.Item(name).Chosen() {
						if singularKind[name] != "" {
							a.openGroup(name)
						} else {
							a.browse(name, "")
						}
					}
				}
			})
		}
		if !onIOS && !a.chat.open && a.hasKnowledgePanel() && a.iconButton(c, "knowledge", "panel-right", "From this note", true).Tooltip("Knowledge panel").Clicked() {
			k := &a.knowledge
			width, _ := c.Size()
			visible := a.showKnowledgePanel(width)
			k.hidden = visible
			k.expanded = !visible
			c.Invalidate()
		}
		if a.iconButton(c, "search", "search", "Search", true).Clicked() {
			a.openPalette()
		}
		more := a.iconButton(c, "more", "ellipsis", "More", true)
		if more.Clicked() {
			a.menuOpen = !a.menuOpen
			a.menuAt = more.Bounds()
			a.popRef.Focus() // so that Escape closes it
		}
	})
}

// sideToggle is the button that hides and shows the sidebar: at the right
// end of the sidebar's top strip, or first in the header without it.
func (a *app) sideToggle(c *ui.Context) {
	if a.iconButton(c, "sidebar", "panel-left", pick((a.sideHidden || a.compactSplit) && !a.sideDrawer, "Show sidebar", "Hide sidebar"), true).Clicked() {
		a.toggleSidebar()
		c.Invalidate()
	}
}

// popover is the look of every menu and popover: raised,
// radius 12 and a soft shadow.
func (a *app) popover(el ui.Element) ui.Element {
	th := a.th
	return typed(el).Background(th.raised).Radius(12).Shadow(0, 6, 20, 0, th.shadow).
		Bind(&a.popRef).Focusable().FocusRing(false).Transition(popMotion)
}

// menuRow is a menu's row: a 16px icon and a label.
func (a *app) menuRow(c *ui.Context, key, name, label string) ui.Element {
	th := a.th
	r := ui.Row(c.Key(key)).Height(a.controlHeight(30)).Shrink(0).PaddingX(8).Gap(8).AlignItems(ui.Center).Radius(6).
		Label(label).Role(ui.RoleButton).Transition(hoverMotion)
	col, icol := th.text, th.text2
	if key == "delete" && a.deleteArmed {
		col, icol = th.danger(), th.danger()
	}
	r.Cursor(ui.CursorPointer)
	if r.Hovered() {
		r.Background(th.hover)
	}

	r.Children(func() {
		iconEl(c, name, icol)
		tsUI.on(ui.Text(c, label)).TextColor(col).NoWrap().Grow(1)
		if key == "settings" && !a.phone && !onIOS {
			tsCaption.on(ui.Text(c, "⌘,")).TextColor(th.text2)
		}
	})
	return r
}

// menuView is the "more" menu, under its button, when open: the page's
// own actions, then Keyboard shortcuts and Settings (DESIGN.md 0.9).
// Only offer actions that apply to the current destination.
func (a *app) menuView(c *ui.Context) {
	if !a.menuOpen {
		a.deleteArmed = false
		return
	}
	w, h := c.Size()
	closeMenu := func() {
		a.menuOpen, a.deleteArmed = false, false
		c.Invalidate()
	}
	ui.Overlay(c, func() {
		if ui.Box(c.Key("menu scrim")).Absolute().Left(0).Top(0).Size(w, h).Clicked() {
			closeMenu()
		}
		_, right, bottom, left := c.SafeArea()
		mw := min(float32(236), w-left-right-16)
		at := a.menuAt
		m := a.popover(ui.Column(c.Key("menu")).Absolute().Left(max(left+8, min(at.X+at.W-mw, w-right-mw-8))).Top(at.Y + at.H + 4).Width(mw).
			Padding(6).Label("More"))
		if m.Shortcut(0, ui.KeyEscape) {
			closeMenu()
			a.outline.Focus()
		}
		p := a.shown
		page := !a.offNote() && !a.journal && p != nil
		m.Children(func() {
			ui.Scroll(c.Key("actions")).MaxHeight(max(44, h-bottom-at.Y-at.H-24)).Gap(1).Children(func() {
				action := func(key, icon, label string) bool {
					if !a.menuRow(c, key, icon, label).Clicked() {
						return false
					}
					closeMenu()
					return true
				}
				if a.phone && len(a.fwd) > 0 && action("forward", "arrow-right", "Forward") {
					a.goForward()
				}
				if page {
					if action("tag page", "plus", "Add tag to page") {
						a.zoom = nil
						a.version++
						a.startPageTag(c, p)
					}
					if !p.journal() && action("supertag", "hashtag", "Configure supertag") {
						a.openSupertagDefinition(p)
					}
					if action("favorite", "star", pick(a.isFavorite(p.name), "Remove from favorites", "Add to favorites")) {
						a.toggleFavorite(p.name)
					}
					if !p.journal() && action("rename", "pencil", "Rename") {
						a.startRename()
					}
					if p.exists && action("publish", "link", "Publish…") {
						a.publishNote(p)
					}
					if action("copy", "copy", "Copy page as Markdown") {
						a.flushEditing()
						c.WriteClipboard(string(core.Serialize(p.doc)))
						a.notice = fmt.Sprintf("Copied %q as Markdown.", p.name)
					}
					if !a.phone && action("sidebar", "panel-right", "Open in sidebar") {
						a.pushPane(paneEntry{p: p})
					}
					if p.exists && a.menuRow(c, "delete", "trash-2", pick(a.deleteArmed, "Click again to delete", "Delete page")).Clicked() {
						switch {
						case !a.deleteArmed:
							a.deleteArmed, a.deleteArmedAt = true, a.now
							c.Invalidate()
						case a.now.Sub(a.deleteArmedAt) < 400*time.Millisecond:
							// A double click is one click: the confirmation is read first.
						default:
							closeMenu()
							a.deletePage(p)
						}
					}
					ui.Box(c.Key("menu gap")).Height(8).Shrink(0)
				}
				if action("shortcuts", "keyboard", "Keyboard shortcuts") {
					a.openSettingsAt("Shortcuts")
				}
				if action("settings", "settings", "Settings") {
					a.openSettings()
				}
			})

		})
	})
}

// --- Journal days ----------------------------------------------------------

// dayTitle is a day's title, the same in the journal and on the day's
// own page: Dec 4, 2026 (shownName), whatever the graph's date format,
// which still names the page and its file; in the title style and text
// color.
func (a *app) dayTitle(c *ui.Context, key string, p *pageState) ui.Element {
	return tsTitle.on(ui.Text(c.Key(key), p.shownName())).TextColor(a.th.headingColor())
}

// dayTitleRow is a day page's title, which opens the calendar, with the
// previous and next day beside it and Today.
func (a *app) dayTitleRow(c *ui.Context, p *pageState) {
	if a.journal && a.knowledge.wide && a.sheet == &a.note {
		ui.Row(c).Grow(1).Gap(10).AlignItems(ui.Center).Children(func() {
			t := todayHeading().on(ui.Text(c, "Today")).Font(serifFaces).Cursor(ui.CursorPointer)
			a.titleAt = t.Bounds()
			if t.Clicked() {
				a.openCalendar(t.Bounds())
			}
			tsBody.w(400).on(ui.Text(c.Key("journal date"), p.shownName())).Font(uiFace).SingleLine().Shrink(1).TextColor(a.th.text2).Padding(max(0, tsTitle.line-tsBody.line), 0, 0, 2)
			ui.Box(c).Grow(1)
			if a.iconButton(c, "prev day", "chevron-left", "Previous day", true).Clicked() {
				a.stepDay(-1)
			}
			if a.iconButton(c, "next day", "chevron-right", "Next day", true).Clicked() {
				a.stepDay(1)
			}
		})
		return
	}
	layout := ui.Column(c).Gap(4)
	if a.gut >= colLeft {
		layout.Row().AlignItems(ui.Center)
	}
	layout.Children(func() {
		t := a.dayTitle(c, "title", p).Cursor(ui.CursorPointer).Shrink(1)
		a.titleAt = t.Bounds()
		if t.Clicked() {
			b := t.Bounds()
			a.openCalendar(ui.Rect{X: b.X, Y: b.Y, W: 0, H: b.H})
		}
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			if a.iconButton(c, "prev day", "chevron-left", "Previous day", true).Clicked() {
				a.stepDay(-1)
			}
			if a.iconButton(c, "next day", "chevron-right", "Next day", true).Clicked() {
				a.stepDay(1)
			}
			today := a.clock().Format("2006-01-02")
			if a.button(c, "today", "Today", false).Clicked() {
				a.goDay(today)
			}
		})
	})
}

// shownDay is the day the note shows: a day page's date, else today's.
func (a *app) shownDay() string {
	if !a.journal && a.shown != nil && a.shown.date() != "" {
		return a.shown.date()
	}
	return a.clock().Format("2006-01-02")
}

// stepDay opens the day n days from the one shown (Logseq's g n / g p).
func (a *app) stepDay(n int) {
	t, err := time.Parse("2006-01-02", a.shownDay())
	if err != nil {
		return
	}
	a.goDay(t.AddDate(0, 0, n).Format("2006-01-02"))
}

// goDay opens the day of a "2006-01-02" date as a page; a day with no
// file opens empty and gets one only when written in.
func (a *app) goDay(date string) {
	a.calOpen = false
	if pick := a.calPick; pick != nil { // choosing a date field's value
		a.calPick = nil
		value := "" // Clear
		if date != "" {
			value = "[[" + a.g.dayName(date) + "]]" // a link to the day's journal, as /Today writes
		}
		a.writeCell(pick.cell, pick.before, value)
		return
	}
	a.navigate(place{p: a.g.page(a.g.dayName(date))})
}

// datePick is the calendar open to choose a date field's value.
type datePick struct {
	cell   supertagCell
	before string
	day    string // the value's day, "" when it has none
}

// --- The calendar ------------------------------------------------------------

// openCalendar opens the month of the day shown, hanging from at.
func (a *app) openCalendar(at ui.Rect) {
	t, _ := time.Parse("2006-01-02", a.shownDay())
	a.calMonth = time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	a.calAt = at
	a.calOpen = true
	a.calPick = nil
	a.menuOpen = false
	a.popRef.Focus()
}

// pickDate opens the calendar, hanging from at, to choose cell's date.
func (a *app) pickDate(cell supertagCell, value string, at ui.Rect) {
	day, _ := core.DateOf(value, a.g.dateFmt)
	t, err := time.Parse("2006-01-02", day)
	if err != nil {
		t = a.clock()
	}
	a.calMonth = time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	a.calAt = at
	a.calOpen = true
	a.calPick = &datePick{cell: cell, before: value, day: day}
	a.menuOpen = false
	a.popRef.Focus()
}

// noteDays is the dates of the journals that have files.
func (a *app) noteDays() map[string]bool {
	days := map[string]bool{}
	for _, p := range a.fileList() {
		if d := p.date(); d != "" && p.exists {
			days[d] = true
		}
	}
	return days
}

const calCell = 32

// calendarView is the month calendar, when open: weeks from Sunday, a
// dot under each day with notes, today in accent, the day shown on the
// selection wash; a day opens it, Today opens today.
func (a *app) calendarView(c *ui.Context) {
	if !a.calOpen {
		return
	}
	th := a.th
	w, h := c.Size()
	today := a.clock().Format("2006-01-02")
	shown := pick(a.journal, "", a.shownDay())
	if a.calPick != nil {
		shown = a.calPick.day
	}
	notes := a.noteDays()
	ui.Overlay(c, func() {
		if ui.Box(c.Key("cal scrim")).Absolute().Left(0).Top(0).Size(w, h).Clicked() {
			a.calOpen, a.calPick = false, nil
			c.Invalidate()
		}
		const pw = 7*calCell + 2*10
		at := a.calAt
		left := min(max(8, at.X+at.W-pw), w-pw-8)
		if at.W == 0 {
			left = min(at.X, w-pw-8)
		}
		top := at.Y + at.H + 6
		if tt := a.titleAt; !a.journal && a.shown.journal() && a.zoom == nil && tt.W > 0 &&
			left < tt.X+tt.W && left+pw > tt.X && top < tt.Y+tt.H {
			top = tt.Y + tt.H + 6 // under the title, never over it
		}
		// Reserve space for the month, weekdays and actions even in six-week months.
		safe, _, bottom, _ := c.SafeArea()
		h -= bottom
		cellH := min(float32(calCell), max(24, (h-top-8-118)/6))
		top = max(safe+4, min(top, h-8-118-6*cellH))
		panel := a.popover(ui.Column(c.Key("calendar")).Absolute().Left(left).Top(top).Width(pw).
			Padding(10).Gap(2).Label("Calendar"))
		if panel.Shortcut(0, ui.KeyEscape) {
			a.calOpen, a.calPick = false, nil
			a.outline.Focus()
			c.Invalidate()
		}
		panel.Children(func() {
			ui.Row(c).AlignItems(ui.Center).Padding(0, 0, 4, 6).Children(func() {
				tsUI.w(600).on(ui.Text(c, a.calMonth.Format("January 2006"))).TextColor(th.text).Grow(1)
				if a.iconButton(c, "prev month", "chevron-left", "Previous month", true).Clicked() {
					a.calMonth = a.calMonth.AddDate(0, -1, 0)
				}
				if a.iconButton(c, "next month", "chevron-right", "Next month", true).Clicked() {
					a.calMonth = a.calMonth.AddDate(0, 1, 0)
				}
			})
			ui.Row(c).Children(func() {
				for k, d := range []string{"S", "M", "T", "W", "T", "F", "S"} {
					tsCaption.on(ui.Text(c.Key(k), d)).TextColor(th.text2).Width(calCell).TextAlign(ui.Center)
				}
			})
			first := a.calMonth
			start := first.AddDate(0, 0, -int(first.Weekday()))
			for wk := 0; wk < 6; wk++ {
				if wk > 0 && start.AddDate(0, 0, 7*wk).Month() != first.Month() {
					break
				}
				ui.Row(c.Key(wk)).Children(func() {
					for k := 0; k < 7; k++ {
						d := start.AddDate(0, 0, 7*wk+k)
						if d.Month() != first.Month() {
							ui.Box(c.Key(k)).Size(calCell, cellH)
							continue
						}
						a.calDay(c, d.Format("2006-01-02"), d.Day(), today, shown, notes, cellH)
					}
				})
			}
			ui.Row(c).Padding(6, 0, 0, 0).Justify(ui.End).Gap(6).Children(func() {
				if a.calPick != nil && a.calPick.before != "" && a.button(c, "cal clear", "Clear", false).Clicked() {
					a.goDay("")
				}
				if a.button(c, "cal today", "Today", false).Clicked() {
					a.goDay(today)
				}
			})
		})
	})
}

// calDay is one day of the calendar.
func (a *app) calDay(c *ui.Context, date string, n int, today, shown string, notes map[string]bool, cellH float32) {
	th := a.th
	b := ui.Column(c.Key(date)).Size(calCell, cellH).Radius(8).AlignItems(ui.Center).Justify(ui.Center).
		Cursor(ui.CursorPointer).Label("Day " + date).Role(ui.RoleButton).Transition(hoverMotion)
	if notes[date] {
		b.Description("Has notes")
	}
	switch {
	case date == shown:
		b.Background(th.calendarDay)
	case b.Hovered():
		b.Background(th.hover)
	}
	weight := pick(date == today, 700, tsUI.weight)
	b.Children(func() {
		tsUI.w(weight).on(ui.Text(c, itoa(n))).TextColor(th.text)
		dot := ui.Box(c.Key("dot")).Size(4, 4).Radius(2)
		if notes[date] {
			dot.Background(pick(date == today, th.accent, th.text3))
		}
	})
	if b.Clicked() {
		a.goDay(date)
	}
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}
