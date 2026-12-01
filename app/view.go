package main

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Row geometry (DESIGN.md sections 0, 3 and 4). Each item of the note is
// the content column, at most 820 wide, with a 64 gutter either side, and
// is centered in the note: a depth-0 bullet's slot starts at the column's
// left edge, its collapse arrow one step (24) into the gutter. Each level
// indents 24.
const (
	rowLeft   = 40 // where a depth-0 row's arrow slot starts
	arrowW    = 24
	bulletW   = 12               // the bullet's slot; the 6px dot is centered in it
	bulletGap = 8                // bullet to text
	colLeft   = rowLeft + arrowW // the gutter left of the content column (title, bullets, properties)
	rowRight  = colLeft          // and right of it: the column sits in the middle
	rowGap    = 6                // between rows, drawn as each row's bottom padding so the selection band is continuous
	lineH     = 24               // body text's line (tsBody)
	sidebarW  = 280
	colMax    = 820 // the content column's widest (Quiet's page width)
	itemMaxW  = colLeft + colMax + rowRight
	headerH   = 52                // the header row over the note, on the traffic lights' centre line
	stripH    = 52                // the sidebar's top strip: the traffic lights, then the sidebar toggle (DESIGN.md 0.10)
	lightsX   = 18                // the close button's top-left corner from the window's (TrafficLightPosition),
	lightsY   = (stripH - 16) / 2 // centring the 16-tall buttons on the strip
	lightsEnd = 80                // with the sidebar hidden, the header's controls start here, after the buttons
	pollEvery = time.Second       // how often the page's file is checked for outside changes
)

func (a *app) view(c *ui.Context) {
	a.updateClicks()
	a.building = true
	defer func() { a.building = false }()
	a.th = themeFor(a.dark(c.Theme().Dark))
	th := a.th
	now := c.Now()
	a.now = now
	a.applyToggle(c, now)
	if a.goTo != nil {
		to := *a.goTo
		a.goTo = nil
		switch to.back {
		case -1:
			a.goBack()
		case 1:
			a.goForward()
		default:
			a.navigate(to)
		}
	}
	a.supertagEditTick()
	a.closePane()
	a.titleCommit()
	a.propCommit()
	a.paletteCommit()
	a.navKeys(c)
	a.saveDue(c, now)
	a.updateTick(c, now)
	poll := !now.Before(a.nextPoll)
	if poll {
		a.poll(now)
		a.nextPoll = now.Add(pollEvery)
	}
	c.After(a.nextPoll.Sub(now))
	a.dailyTick(c, poll)
	a.projectFolderTick(c)
	a.groveTick(c)
	a.attachmentTick(c)
	a.avatarTick(c)
	a.syncBoardTaskPane()
	if a.journal {
		a.journalDays()
	} else if a.zoom == nil && a.refsGen != a.g.gen { // a page changed: its references may have
		a.version++
	}
	a.flatten()

	useType(a.prefs)
	typed(ui.Row(c).Fill().AlignItems(ui.Stretch).Background(th.background).TextColor(th.text)).Children(func() {
		a.sidebar(c)
		note := ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Background(th.surface). // never wider than the window
												Bind(&a.outline).Focusable().FocusRing(false)
		if a.editing == nil {
			done := a.use(a.selIn) // the chosen blocks' sheet
			if (!a.boardView || a.selIn != nil && a.selIn != &a.note) && !a.agentView && !a.supertagDirectory {
				a.selectionKeys(c, note)
			}
			a.chordKeys(c, note)
			done()
		}
		a.flatten() // again: the keys above may have changed the outline
		note.Children(func() {
			a.headerRow(c)
			if a.notice != "" {
				n := ui.Row(c).Padding(8, 64).Background(th.hover).Children(func() {
					tsUI.on(ui.Text(c, a.notice)).TextColor(th.text2).Grow(1)
				})
				if n.Clicked() {
					a.notice = ""
				}
			}
			if err := a.writeError(); err != nil {
				ui.Row(c).Padding(8, 64).Background(th.canceled.Alpha(0.12)).Children(func() {
					tsUI.on(ui.Text(c, "Could not save: "+err.Error())).TextColor(th.canceledText)
				})
			}
			if a.agentView {
				a.agentsView(c)
				return
			}
			if a.boardView {
				a.taskBoardScreen(c)
				return
			}
			if a.supertagDirectory {
				a.supertagsView(c)
				return
			}
			if a.supertagDetail {
				a.supertagDetailView(c)
				return
			}
			a.list.Key = func(i int) any { return a.itemKey(a.items[i]) }
			var l ui.Element
			// Another page fades in: the column is known by what it shows.
			ui.Column(c.Key(pageKey{a.shown, a.journal, a.zoom})).Grow(1).Transition(pageMotion).Children(func() {
				l = ui.List(c, &a.list, len(a.items), func(i int) {
					it := a.items[i]
					col := ui.Column(c).FillWidth().MaxWidth(itemMaxW).AlignSelf(ui.Center)
					a.rowMotion(col, it, now)
					col.Children(func() { a.itemView(c, i, it) })
				}).Grow(1).Padding(0, 0, 96, 0)
			})
			a.noteW = min(l.Bounds().W, itemMaxW)
			// The journal loads more days as its end comes into view.
			if _, last := a.list.Visible(); a.journal && a.zoom == nil && last >= len(a.items)-4 && a.moreDays() {
				a.dayCount += daysPerLoad
				c.Invalidate()
			}
		})
		ww, _ := c.Size()
		a.paneView(c, ww)
		a.paletteView(c)
		a.menuView(c)
		a.calendarView(c)
		a.settingsView(c)
		a.shortcutsView(c)
	})
}

// itemKey is what the list knows an item of the sheet by.
func (a *app) itemKey(it item) any {
	switch it.kind {
	case itemQueryResult:
		return [2]int{a.id(it.projection.b), a.id(it.query)}
	case itemQueryError, itemQueryEmpty:
		return [2]int{0, a.id(it.query)}
	case itemProjection:
		return [1]int{a.id(it.projection.b)}
	case itemRow:
		return a.id(a.rows[it.row].b)
	case itemDay:
		return "day " + it.p.rel
	case itemEmpty:
		return "empty " + it.p.rel
	case itemRefs:
		return "refs"
	case itemUnlinked:
		return "unlinked"
	case itemCatchUp:
		return "catch up " + it.p.rel
	case itemRefPage:
		return "refpage " + strconv.Itoa(it.row) + " " + it.p.rel
	}
	return "header"
}

// itemView draws one list item inside the capped content column.
func (a *app) itemView(c *ui.Context, i int, it item) {
	switch it.kind {
	case itemQueryResult:
		a.supertagQueryProjection(c, it.projection, it.agentItem, it.query)
	case itemQueryError, itemQueryEmpty:
		label, ink := "No matching blocks", a.th.text2
		if it.kind == itemQueryError {
			label, ink = "Use #tag | Field = value", a.th.canceledText
		}
		tsCaption.on(ui.Text(c, label)).TextColor(ink).Padding(0, a.gut, 6, a.gut+float32(it.projection.depth)*24)
	case itemProjection:
		a.rowView(c, it.projection, false)
	case itemHeader:
		a.header(c)
	case itemDay:
		a.dayHeading(c, it.p, i == 0)
	case itemCatchUp:
		a.catchUpView(c, it.p)
	case itemEmpty:
		a.emptyRow(c, it.p)
	case itemRefs, itemUnlinked:
		a.refsLabel(c, it)
	case itemRefPage:
		a.refPage(c, it.p)
	default:
		a.agentOutlineRow(c, a.rows[it.row], a.selected(it.row))
	}
}

// header is the page's title, or a day's with its arrows, and the
// page's properties (DESIGN.md sections 0 and 4). Zoomed in, the title is
// the block's row and the breadcrumb is in the header row.
func (a *app) header(c *ui.Context) {
	ui.Column(c).Padding(pick(a.zoom != nil, float32(8), 16), a.gut, pick(a.zoom != nil, float32(0), 12), a.gut).Children(func() {
		if a.zoom != nil {
			return
		}
		profile, typedAgent := agentProfile{}, false
		if a.daily != nil {
			profile, typedAgent = a.daily.agentProfileByID(agentNoteID(a.shown))
		}
		switch {
		case typedAgent:
			tsTitle.on(ui.Text(c, "@"+profile.Handle)).TextColor(a.th.text)
			a.agentNoteHeader(c, profile)
		case a.shown.journal():
			a.dayTitleRow(c, a.shown)
		default:
			a.title(c)
		}
		a.pageProps(c)
	})
}

// pageProps is the shown page's properties and the text before its
// first block, under its title.
func (a *app) pageProps(c *ui.Context) {
	th := a.th
	{
		pre := a.shown.doc.Pre()
		if pre == nil {
			return
		}
		var properties []int
		for i, kv := range pre.Properties {
			if agentNoteID(a.shown) != "" && (kv[0] == "type" || kv[0] == "agent-id" || kv[0] == "agent-items-version") {
				continue
			}
			properties = append(properties, i)
		}
		if len(properties) > 0 {
			ui.Column(c).Padding(8, 0).Gap(2).Children(func() {
				for _, i := range properties {
					a.propRow(c.Key(i), a.shown, pre, i, pre.Properties[i], false)
				}
			})
		}
		if strings.TrimSpace(pre.Content) != "" {
			tsUI.on(ui.Text(c, pre.Content)).TextColor(th.text2).Padding(8, 0, 0, 0)
		}
	}
}

// breadcrumb names the page and the blocks above the zoomed one, then the
// zoomed block in text color, in the header row; each goes back to it
// (Cmd+, goes back one), and a link in a crumb opens its page.
func (a *app) breadcrumb(c *ui.Context) {
	th := a.th
	p := a.path(a.zoom)
	back, went := (*core.Block)(nil), false
	defer func() { // after the row: the crumbs read a.zoom
		if went {
			a.zoom = back
			a.version++
		}
	}()
	ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(1).MinWidth(0).ClipX().Children(func() {
		crumb := func(key any, runs []run, to *core.Block, shrink float32) {
			label := plainRuns(runs)
			for k := range runs {
				if runs[k].kind != tokLink && runs[k].kind != tokTag {
					runs[k].span.Color = th.text2
				}
			}
			ui.Row(c.Key(key)).MaxWidth(240).Shrink(shrink).MinWidth(0).ClipX().Children(func() {
				if a.hover.id == (crumbID{to}) && a.hover.run < 0 { // over the crumb, not a link in it
					for k := range runs {
						if runs[k].kind != tokLink && runs[k].kind != tokTag {
							runs[k].span.Color = th.text
						}
					}
				}
				t, _, clicked := a.linkText(c, "crumb", crumbID{to}, runs, tsUI.size, tsUI.lh())
				t.SingleLine().Shrink(1).MinWidth(0).Label("Back to " + label).Cursor(ui.CursorPointer)
				if clicked { // not on a link: go back to it
					back, went = to, true
				}
			})
		}
		sep := func(k any) { tsUI.on(ui.Text(c.Key(k), "›")).TextColor(th.text3) }
		crumb("page", []run{{span: ui.Span{Text: a.shown.name}}}, nil, 0) // the middle and the shown block give way, not the page
		from := 1
		if len(p)+1 > maxCrumbs { // the middle collapses to one "…", back one level
			from = len(p)
			sep("more")
			t := tsUI.on(ui.Text(c.Key("hidden"), "…")).TextColor(th.text2).Cursor(ui.CursorPointer).Label("Hidden crumbs")
			if t.Hovered() {
				t.TextColor(th.text)
			}
			if t.Clicked() {
				back, went = a.shown.doc.At(p[:len(p)-1]), true
			}
		}
		for k := from; k < len(p); k++ {
			b := a.shown.doc.At(p[:k])
			sep(k)
			first, _, _ := strings.Cut(b.Content, "\n")
			runs := propRuns(first, th, a.g.resolve, a.g.supertagChip)
			if len(runs) == 0 {
				runs = []run{{span: ui.Span{Text: "(empty)"}}}
			}
			crumb(b, runs, b, 1)
		}
		sep("last")
		first, _, _ := strings.Cut(a.zoom.Content, "\n")
		tsCrumbHere.on(ui.Text(c.Key("here"), pick(first == "", "Untitled", plainRuns(propRuns(first, th, a.g.resolve, a.g.supertagChip))))).
			TextColor(th.text).SingleLine().MaxWidth(240).Shrink(1)
	})
}

// maxCrumbs is the most segments a breadcrumb shows: the page, "…" for
// the blocks between, and the one shown.
const maxCrumbs = 3

// tsCrumbHere is a breadcrumb's current segment, in text color.
var tsCrumbHere = tsUI.w(500)

// crumbID names a crumb's text, as linkText knows texts.
type crumbID struct{ b *core.Block }

// plainRuns is the text runs show.
func plainRuns(runs []run) string {
	var sb strings.Builder
	for _, r := range runs {
		sb.WriteString(r.span.Text)
	}
	return strings.TrimSpace(sb.String())
}

// dayHeading is a day of the journal: the day's title, in the same
// style as on the day's own page, 32 above it (DESIGN.md 0.12: the gaps
// shrank with the title). Clicking it opens the day as a page.
func (a *app) dayHeading(c *ui.Context, p *pageState, first bool) {
	top := float32(24)
	if !first {
		top = 32 - rowGap // the last row above ends in its gap
	}
	ui.Row(c).Padding(top, a.gut, 8, a.gut).Children(func() {
		h := a.dayTitle(c, "day title", p).Cursor(ui.CursorPointer)
		if h.Clicked() {
			a.goTo = &place{p: p}
			c.Invalidate()
		}
	})
}

// emptyRow invites writing on a page with no blocks; clicking it adds one.
func (a *app) emptyRow(c *ui.Context, p *pageState) {
	t := tsBody.on(ui.Text(c, "Click to start writing")).TextColor(a.th.text2).
		Padding(0, a.gut, 0, a.gut+bulletW+bulletGap)
	if t.Clicked() {
		a.cur = p
		a.change(func() error {
			return core.ApplyOps(a.cur.doc, []core.Op{{Op: "paste", Content: "- "}})
		})
		a.flatten()
		bs := p.doc.Blocks
		if len(bs) > 0 {
			a.edit(bs[len(bs)-1], 0)
		}
	}
}

// rowView draws one block (DESIGN.md section 3).
func (a *app) rowView(c *ui.Context, r row, chosen bool) {
	a.outlineRowView(c, r, chosen, nil, nil)
}

func (a *app) outlineRowView(c *ui.Context, r row, chosen bool, menu func(*ui.Menu), trailing func()) {
	th := a.th
	b := r.b
	editing := !r.projected && a.editing == b && a.editIn == a.sheet
	fs, lh := r.font()
	if r.title {
		if menu != nil || trailing != nil {
			title := ui.Column(c.Key("agent mention title"))
			a.attachmentDrop(title, r)
			if menu != nil {
				title.ContextMenu(menu)
			}
			title.Children(func() {
				a.titleRow(c, r, editing, chosen)
				if trailing != nil {
					ui.Column(c.Key("title action")).Padding(0, a.gut, 6, a.gut).Gap(4).AlignItems(ui.Start).Children(trailing)
				}
			})
		} else {
			a.titleRow(c, r, editing, chosen)
		}
		return
	}
	field, isField := a.outlineSupertagField(r)
	top, bottom := float32(0), float32(rowGap)
	if r.heading() { // the row above ends in its gap
		top, bottom = headAbove-rowGap, headBelow
	}
	line := ui.Row(c).AlignItems(ui.Start).
		Padding(top, a.gut, bottom, a.gut-arrowW+float32(24*r.depth))
	a.attachmentDrop(line, r)
	hovered := line.Hovered()
	if menu != nil {
		line.ContextMenu(menu)
	}
	byline, fresh := a.noteAuthorship(b)
	kind := a.ownedAgentQuery(r)
	if kind.tag != "" && !editing {
		line.ContextMenu(func(m *ui.Menu) {
			if m.Item("Add " + kind.singular).Chosen() {
				a.queueThreadAction(c, func() { a.addAgentItem(r) })
			}
		})
	}
	line.Draw(func(p *ui.Painter, rc ui.Rect) {
		if chosen { // one continuous band across the content width
			p.Fill(ui.Rect{X: rc.X + a.gut - 8, Y: rc.Y, W: rc.W - 2*a.gut + 16, H: rc.H}, th.selection, 0)
		}
		guide := th.divider.Alpha(0.4)
		mid := rc.Y + top + lh/2
		for k, g := range r.guides {
			x := rc.X + a.bulletAt(k)
			switch g {
			case guideFull:
				p.Fill(ui.Rect{X: x - 0.5, Y: rc.Y, W: 1, H: rc.H}, guide, 0)
			case guideEnd:
				p.Fill(ui.Rect{X: x - 0.5, Y: rc.Y, W: 1, H: mid - rc.Y - 5}, guide, 0)
			}
		}
		if r.open && !r.agentTurn {
			x := rc.X + a.bulletAt(r.depth)
			p.Fill(ui.Rect{X: x - 0.5, Y: mid + 6, W: 1, H: rc.Y + rc.H - mid - 6}, guide, 0)
		}
	})
	if !r.projected {
		a.boxes[b] = line.Bounds()
	}
	line.Children(func() {
		// The collapse arrow: shown on a collapsed block, and on an open
		// block with children while its row is hovered; never on a leaf.
		hasKids := (len(b.Children) > 0 || r.carryParent || r.queryBranch) && b != a.zoom && !r.queryResult
		showArrow := hasKids && (b.Collapsed || hovered)
		arrow := ui.Box(c.Key("arrow")).Size(arrowW, lh).Shrink(0)
		if hasKids {
			collapsed := b.Collapsed
			col := pick(arrow.Hovered(), th.text2, th.text3)
			arrow.Cursor(ui.CursorPointer).Label(pick(collapsed, "Expand", "Collapse")).Draw(func(p *ui.Painter, rc ui.Rect) {
				if !showArrow {
					return
				}
				drawIcon(p, rc, pick(collapsed, "chevron-right", "chevron-down"), 14, col)
			})
			if arrow.Clicked() {
				a.toggleLater(r.p, b, a.now, r.carryParent || r.queryBranch)
				c.Invalidate()
			}
		}
		// A live status row keeps its trailing " · 2 min · Stop" beside its words.
		_, statusLine := parseAgentStatus(b.Content)
		statusLine = statusLine && trailing != nil
		content := ui.Row(c.Key("content")).Grow(pick(statusLine, float32(0), 1)).Shrink(pick(statusLine, float32(0), 1)).AlignItems(ui.Start)
		if kind.section == "memory" || trailing != nil && !statusLine {
			content.MinWidth(0)
		}
		if !editing { // the hover wash eases in; the editing wash is there at once
			content.Transition(hoverMotion)
		}
		if editing { // a wash, no box, no border
			content.Background(th.hover)
		}
		content.Children(func() {
			bulletColor := th.text3
			switch {
			case editing:
				bulletColor = th.accent
			case fresh:
				bulletColor = th.link
			case hovered:
				bulletColor = th.text2
			}
			ringed := b.Collapsed && hasKids
			dot := ui.Box(c.Key("bullet")).Size(bulletW, lh).Shrink(0).Cursor(ui.CursorPointer).Label("Zoom in").
				Draw(func(p *ui.Painter, rc ui.Rect) {
					if isField {
						drawIcon(p, rc, field.icon(), 12, bulletColor)
						return
					}
					cx, cy := rc.X+bulletW/2, rc.Y+lh/2
					if ringed { // a folded block: a 1.5px divider ring
						p.Fill(ui.Rect{X: cx - 4.5, Y: cy - 4.5, W: 9, H: 9}, th.divider, 4.5)
					}
					p.Fill(ui.Rect{X: cx - 3, Y: cy - 3, W: 6, H: 6}, bulletColor, 3)
				})
			if byline != "" {
				dot.Label("Zoom in, " + byline).Tooltip(byline)
			}
			if r.queryResult {
				dot.Label("Open original block").Role(ui.RoleButton).Focusable().Tooltip("Open original block")
			}
			openFromKeyboard := r.queryResult && (dot.Shortcut(0, ui.KeyEnter) || dot.Shortcut(0, ui.KeySpace))
			if dot.Clicked() && dot.ClickModifiers()&ui.Shift != 0 {
				a.pushPane(paneEntry{p: r.p, path: a.pathIn(r.p, b)})
			} else if dot.Clicked() || openFromKeyboard {
				if r.p == a.shown && !a.journal && !r.queryResult {
					a.zoomTo(b)
				} else { // a day of the journal: open it, zoomed in
					a.openOutlineSource(c, r)
				}
			}
			ui.Box(c).Width(bulletGap).Shrink(0)
			if editing {
				a.input(c, b)
				return
			}
			if m := a.objectiveMarker(r.p, b); m != "" {
				a.objectiveCheckbox(c, r, m, lh)
			} else if m := marker(b.Content); m != "" {
				a.checkbox(c, r, m, lh)
			}
			a.replyAvatar(c, b, lh)
			drawText := func() {
				if isField {
					a.fieldText(c, r, field, fs, lh)
				} else if property(b, imageProperty) != "" {
					ui.Column(c.Key("image reference")).Grow(1).MinWidth(0).Gap(4).Children(func() {
						a.blockText(c, r, fs, lh)
						a.imagePreview(c, b)
					})
				} else {
					a.blockText(c, r, fs, lh)
				}
			}
			props := shownProps(b)
			if len(props) == 0 {
				drawText()
				return
			}
			ui.Column(c.Key("body")).Grow(1).Children(func() {
				drawText()
				ui.Column(c.Key("props")).Padding(2, 0, 2, 0).Gap(2).Children(func() {
					for _, i := range props {
						a.propRow(c.Key(i), r.p, b, i, b.Properties[i], r.projected)
					}
				})
			})
		})
		if byline != "" && hovered && !editing && trailing == nil {
			ui.Row(c.Key("row metadata")).MinHeight(lh).AlignItems(ui.Center).Shrink(0).Padding(0, 0, 0, 12).Children(func() {
				a.agentAuthorHint(c, byline)
			})
		}
		if kind.tag != "" && !editing || trailing != nil {
			ui.Row(c.Key("row metadata")).Gap(8).MinHeight(lh).AlignItems(ui.Center).Shrink(1).MinWidth(0).Children(func() {
				if kind.section == "memory" {
					a.agentMemoryCount(c, r.p)
				}
				if trailing != nil {
					trailing()
				}
			})
		}
	})
}

func (a *app) openOutlineSource(c *ui.Context, r row) {
	a.goTo = &place{p: r.p, zoom: a.pathIn(r.p, r.b)}
	c.Invalidate()
}

// blockText is a block's text at rest; a click edits it at the caret. A
// quote has a 2px divider bar at its left.
func (a *app) blockText(c *ui.Context, r row, fs, lh float32) {
	if _, _, ok := quoteAt(r.b.Content); ok {
		ui.Row(c.Key("quote")).Grow(1).Gap(10).AlignItems(ui.Stretch).Children(func() {
			ui.Box(c).Width(2).Shrink(0).Background(a.th.divider)
			a.restText(c, r, fs, lh)
		})
		return
	}
	a.restText(c, r, fs, lh)
}

func (a *app) restText(c *ui.Context, r row, fs, lh float32) {
	b := r.b
	activate := func(at int) {
		if r.projected {
			a.openOutlineSource(c, r)
		} else {
			a.edit(b, at)
		}
	}
	if r.table != nil {
		a.siblingTableText(c, r, fs, lh)
		return
	}
	runs := a.noteRuns(b)
	segs := codeSegments(runs)
	if segs == nil {
		if tables := parseTables(b.Content); tables != nil {
			a.tableText(c, r, tables, fs, lh, activate)
			return
		}
		text, at, clicked := a.linkText(c, "text", occurrence(b, r.projected), runs, fs, lh/fs)
		text.Grow(1)
		if run := a.poweredStatusRun(r); run != nil && liveAgentState(run.Job.State) {
			text.Grow(0).NoWrap() // one line, with " · 2 min · Stop" right after it
		}
		if tip := a.turnTooltip(b); tip != "" {
			text.Tooltip(tip)
		}
		if !r.projected {
			a.dragSelect(text, b)
		}
		if clicked {
			activate(at)
		}
		return
	}
	// A block with a ``` fence: its text, and each fence as one code
	// block on a chip-coloured panel, the fence lines hidden.
	var els []ui.Element
	ui.Column(c.Key("segments")).Grow(1).Gap(4).Children(func() {
		for i, sg := range segs {
			id := occurrence(segID{b, i}, r.projected)
			var text ui.Element
			var at int
			var clicked bool
			if sg.code {
				a.codePanel(c.Key(i), func() {
					text, at, clicked = a.linkText(c, "code", id, sg.runs, fs, lh/fs)
					text.Grow(1)
				})
			} else {
				text, at, clicked = a.linkText(c, i, id, sg.runs, fs, lh/fs)
			}
			els = append(els, text)
			if clicked {
				activate(at)
			}
		}
	})
	if r.projected {
		return
	}
	drag := els[0] // the part pressed, if any, chooses blocks as a single text does
	for _, el := range els {
		if _, _, ok := el.Dragged(); ok {
			drag = el
			break
		}
	}
	a.dragSelect(drag, b)
}

// The same source text can be visible in its original day and in Today.
func occurrence(id any, projected bool) any {
	if projected {
		return [1]any{id}
	}
	return id
}

// codePanel is the panel a fenced code block is drawn on: the inline
// code chip's colours and rim, radius 3, 8 inside.
func (a *app) codePanel(c *ui.Context, body func()) {
	ui.Column(c).Background(a.th.codeBg).Border(1, a.th.codeRim).Radius(3).Padding(8).Children(body)
}

// segID names one part of a block with a code fence, as linkText knows texts.
type segID struct {
	b *core.Block
	i int
}

// segment is a run of a block's text at rest: prose, or the inside of
// one ``` fence.
type segment struct {
	code bool
	runs []run
}

// codeSegments splits a block's runs at its ``` fences: the fence lines
// and the line breaks beside them go, and each fence's lines become one
// code segment (an empty fence keeps a blank line). nil when the block
// has no fence.
func codeSegments(runs []run) []segment {
	fenced := false
	for _, r := range runs {
		if r.kind == tokFenceMark || r.kind == tokFence {
			fenced = true
			break
		}
	}
	if !fenced {
		return nil
	}
	var out []segment
	cur := segment{}
	flush := func() {
		for len(cur.runs) > 0 && cur.runs[len(cur.runs)-1].span.Text == "\n" {
			cur.runs = cur.runs[:len(cur.runs)-1]
		}
		if cur.code && len(cur.runs) == 0 {
			cur.runs = []run{{span: ui.Span{Text: " ", Font: fontMono, Size: tsMono.size}}}
		}
		if len(cur.runs) > 0 {
			out = append(out, cur)
		}
	}
	in, mark := false, false
	for _, r := range runs {
		switch {
		case r.kind == tokFenceMark:
			flush()
			in, mark = !in, true
			cur = segment{code: in}
		case mark && r.span.Text == "\n": // the break after a fence line
			mark = false
		default:
			cur.runs = append(cur.runs, r)
			mark = false
		}
	}
	flush()
	return out
}

// hiddenProps are the properties Logseq keeps for itself and never shows.
var hiddenProps = map[string]bool{
	"id": true, "collapsed": true, "heading": true, "background-color": true,
	"created-at": true, "updated-at": true, "custom-id": true,
	"supertag-template":     true,
	"grove-kaneo":           true,
	"grove-mcp-task":        true,
	"grove-source-proposal": true,
	agentAuthorProperty:     true,
	"agent-items-version":   true,
	"agent-section":         true,
	objectiveProperty:       true,
	workOriginProperty:      true,
	imageProperty:           true,
	fileProperty:            true,
	taskAssignee:            true,
	taskNeeds:               true,
	taskHold:                true,
	taskCanceled:            true,
	taskReopened:            true,
}

// shownProps is the indexes of b's properties shown under it: all but
// the hidden ones and Logseq's own (logseq.*, hl-*).
func shownProps(b *core.Block) []int {
	var out []int
	for i, kv := range b.Properties {
		k := strings.ToLower(kv[0])
		if hiddenProps[k] || k == "grove-source-id" || strings.HasPrefix(k, "logseq.") || strings.HasPrefix(k, "hl-") {
			continue
		}
		out = append(out, i)
	}
	return out
}

// propRow is one property, page or block, at rest (DESIGN.md section 4:
// 13px, key text/secondary, the value as text without brackets); clicking the
// value edits its raw line.
func (a *app) propRow(c *ui.Context, p *pageState, b *core.Block, i int, kv [2]string, projected bool) {
	if !projected && a.propEdit == i && a.propBlock == b && a.propIn == a.sheet {
		a.propInput(c)
		return
	}
	ui.Row(c).Gap(8).Children(func() {
		tsUI.on(ui.Text(c, kv[0])).TextColor(a.th.text2)
		runs := propRuns(kv[1], a.th, a.g.resolve, a.g.supertagChip)
		if kv[0] == "remembered-from" && agentNoteID(p) != "" {
			for i := range runs {
				if runs[i].kind == tokBlockRef {
					runs[i].span.Color, runs[i].span.Underline = a.th.link, true
				}
			}
		}
		v, _, clicked := a.linkText(c, "value", occurrence(propID{b, i}, projected), runs, tsUI.size, tsUI.lh())
		v.Grow(1)
		if clicked && !projected {
			a.editProp(p, b, i, kv)
		}
	})
}

// titleRow is the zoomed-in block drawn as a title (DESIGN.md section 4):
// 20/600 at the content inset, no bullet, 32 above its children. It edits
// in place like any block.
func (a *app) titleRow(c *ui.Context, r row, editing, chosen bool) {
	th := a.th
	b := r.b
	fs, lh := r.font()
	var thread *dailyRecord
	if a.daily != nil && b.ID != "" {
		thread = a.enclosingAgentThread(r.p, b)
	}
	bottom := pick(thread != nil, float32(0), float32(32))
	line := ui.Row(c).AlignItems(ui.Start).Padding(0, a.gut, bottom, a.gut)
	a.boxes[b] = line.Bounds()
	line.Children(func() {
		wash := ui.Row(c.Key("content")).Grow(1).AlignItems(ui.Start)
		if editing {
			wash.Background(th.hover)
		} else if chosen {
			wash.Background(th.selection)
		}
		wash.Children(func() { a.zoomTitle(c, b, editing, fs, lh) })
	})
	if thread != nil {
		a.agentThreadActions(c, r, thread)
	}
}

// zoomTitle is the title's text, or its input while edited.
func (a *app) zoomTitle(c *ui.Context, b *core.Block, editing bool, fs, lh float32) {
	th := a.th
	{
		if editing {
			a.input(c, b)
			return
		}
		runs := a.noteRuns(b)
		for k := range runs {
			runs[k].span.Weight = max(runs[k].span.Weight, tsH1.weight)
		}
		if b.Content == "" {
			runs = []run{{span: ui.Span{Text: "Untitled", Color: th.text2, Weight: tsH1.weight}}}
		}
		text, at, clicked := a.linkText(c, "text", b, runs, fs, lh/fs)
		text.Grow(1)
		a.dragSelect(text, b)
		if clicked {
			a.edit(b, at)
		}
	}
}

// input is the edited block's text input: its Markdown, the punctuation
// dimmed (DESIGN.md section 3, Editing).
func (a *app) input(c *ui.Context, b *core.Block) {
	ui.Column(c.Key("block input")).Grow(1).MinWidth(0).Children(func() {
		a.blockInput(c, b)
	})
}

func (a *app) blockInput(c *ui.Context, b *core.Block) {
	th := a.th
	fs, lh := a.editFont()
	s := a.sheet // its keys act on the sheet it is in
	clipboard := c.Services()
	in := ui.TextAreaBase(c.Key("edit"), &a.text).Bind(a.ref(b)).Label("block").
		Lines(1, 1000).Grow(1).Font(fontText).FontSize(fs).LineHeight(lh / fs).FontWeight(wt(pick(b == a.zoom, tsH1.weight, tsBody.weight))).
		TextColor(th.text).CaretColor(th.accent).SelectionColor(th.textSel).FocusRingColor(th.accent).
		TrackLines(&a.lines).
		ObserveInput(func(ev ui.InputEvent) {
			if ev.Kind == ui.InputText && a.daily != nil && a.daily.input.block == b {
				a.daily.input.typed = true
			}
		}).
		OnTextKey(func(k ui.TextKey) bool { defer a.use(s)(); return a.onKey(k) }).
		OnPaste(func(t string) bool { defer a.use(s)(); return a.onPaste(t, clipboard) })
	if parent := a.parentOf(b); parent != nil && property(parent, "supertag-template") == "true" {
		in.Placeholder("Field name: default value").PlaceholderColor(th.text2)
	}
	a.syncText(a.text)
	in.TextRanges(editRanges(a.text, th)...)
	if a.wantCaret >= 0 {
		if a.selectPrefix > 0 {
			in.SetTextSelection(0, a.selectPrefix)
			a.anchor, a.caret = 0, a.selectPrefix
			a.selectPrefix = 0
		} else {
			in.SetTextSelection(a.wantCaret, a.wantCaret)
			a.anchor, a.caret = a.wantCaret, a.wantCaret
		}
		a.wantCaret = -1
	} else {
		a.anchor, a.caret = in.TextAnchorCaret()
	}
	a.caretText = a.text
	a.autoPair(c)
	a.updateCompletion()
	a.completionView(c, in)
	if i, ok := a.rowOf[b]; ok {
		r := a.rows[i]
		if menu, _ := a.agentMentionControls(c, r); menu != nil {
			in.ContextMenu(menu)
		}
		if in.Focused() {
			if hint := a.agentSendHint(r); hint != "" {
				tsCaption.on(ui.Text(c.Key("agent send hint"), hint)).TextColor(th.text2)
			}
		}
	}
	if in.Clicked() && c.Modifiers()&ui.Cmd != 0 { // Cmd+click on a link opens it
		if target, kind, ok := linkAt(a.text, a.caret); ok {
			a.follow(c, target, kind)
		}
	}
}

// propRuns is a property's value at rest: as a block's, without the
// brackets of its links (DESIGN.md section 4).
func propRuns(v string, th *theme, resolve func(string) string, tagChip ...func(string, *theme) ui.Span) []run {
	runs := restRuns(v, th, resolve, tagChip...)
	out := runs[:0]
	for _, r := range runs {
		if r.kind == tokPunct && (r.span.Text == "[[" || r.span.Text == "]]") {
			continue
		}
		out = append(out, r)
	}
	return out
}

// editProp starts editing property i of b, a block of p (its pre-block
// for a page property), as its raw line.
func (a *app) editProp(p *pageState, b *core.Block, i int, kv [2]string) {
	if a.editing != nil {
		a.stopEditing()
	}
	a.selAnchor, a.selHead = nil, nil
	a.propPage, a.propBlock, a.propIn = p, b, a.sheet
	a.propEdit, a.propText, a.propHad, a.propDone = i, kv[0]+":: "+kv[1], false, 0
	a.propRef.Focus()
}

// propInput is the property being edited: Enter or leaving it keeps the
// line (an empty one removes the property), Escape drops the change.
func (a *app) propInput(c *ui.Context) {
	th := a.th
	in := ui.TextInputBase(c.Key("prop edit"), &a.propText).Bind(&a.propRef).Label("property").
		Font(fontText).FontSize(tsUI.size).LineHeight(tsUI.lh()).
		TextColor(th.text).CaretColor(th.accent).SelectionColor(th.textSel).FocusRingColor(th.accent).
		OnTextKey(func(k ui.TextKey) bool {
			switch {
			case k.Key == ui.KeyEnter && k.Mods == 0:
				a.propText = k.Text()
				a.propDone = 1
			case k.Key == ui.KeyEscape && k.Mods == 0:
				a.propDone = -1
			default:
				return false
			}
			return true
		})
	in.TextRanges(editRanges(a.propText, th)...)
	switch {
	case a.propDone != 0:
	case in.Focused():
		a.propHad = true
	case a.propHad:
		a.propDone = 1
	}
	if a.propDone != 0 {
		c.Invalidate()
	}
}

// propCommit ends editing a property, between frames.
func (a *app) propCommit() {
	done, i := a.propDone, a.propEdit
	if done == 0 {
		return
	}
	p, b := a.propPage, a.propBlock
	a.propDone, a.propEdit, a.propPage, a.propBlock = 0, -1, nil, nil
	if done > 0 && p != nil && b != nil {
		at := a.pathIn(p, b)
		if b == p.doc.Pre() {
			at = []int{0}
		}
		if at != nil {
			a.cur = p
			a.do(core.Op{Op: "set_property", At: at, Offset: i, Content: strings.TrimSpace(a.propText)})
		}
	}
	if a.editing == nil {
		a.outline.Focus()
	}
}

// propID names a property's value, as linkText knows texts.
// taskBox is a task box's side.
const taskBox = 17

type propID struct {
	b *core.Block
	i int
}

// checkbox is Section 0's 17px task box, radius 5; clicking it marks the
// task done, or, done, back to TODO.
func (a *app) checkbox(c *ui.Context, r row, m string, lh float32) {
	b := r.b
	th := a.th
	box := ui.Box(c.Key("task")).Size(24, lh).Shrink(0).Cursor(ui.CursorPointer).Label(m).
		Draw(func(p *ui.Painter, rc ui.Rect) { drawTaskBox(p, rc, lh, m, th) })
	if box.Clicked() {
		if r.queryResult {
			a.openOutlineSource(c, r)
			return
		}
		if m != "DONE" && (property(b, taskNeeds) != "" || property(b, taskHold) != "" || property(b, taskCanceled) != "") {
			if reason := a.boardTaskGate(b); reason != "" {
				a.notice = reason
				return
			}
		}
		if r.projected && a.editing != nil {
			a.syncText(a.text)
			a.stopEditing()
		}
		a.cur = r.p
		next := "DONE"
		if m == "DONE" {
			next = "TODO"
		}
		a.do(core.Op{Op: "set_content", At: a.path(b), Content: next + strings.TrimPrefix(b.Content, m)})
	}
}

// drawTaskBox draws a task marker's box at the left of rc, in the middle
// of a line lh tall: the outline's, and the palette's and references'.
func drawTaskBox(p *ui.Painter, rc ui.Rect, lh float32, m string, th *theme) {
	r := ui.Rect{X: rc.X, Y: rc.Y + (lh-taskBox)/2, W: taskBox, H: taskBox}
	white := ui.RGB(255, 255, 255)
	switch m {
	case "DONE":
		p.Fill(r, th.done, 5)
		drawIcon(p, r, "check", 14, white)
	case "CANCELED":
		p.Fill(r, th.canceled, 5)
		drawIcon(p, r, "x", 14, white)
	case "DOING", "NOW":
		p.Stroke(r, th.doing, 5, 1.5)
	default:
		p.Stroke(r, th.taskRim, 5, 1.25)
	}
}

// dragSelect chooses blocks by dragging: a press on a block's text that
// moves onto other rows chooses the rows from it to the one under the
// pointer. A press that stays on its row is a click, which edits.
func (a *app) dragSelect(text ui.Element, b *core.Block) {
	_, dy, ok := text.Dragged() // while pressed, wherever the pointer is
	if !ok {
		if a.drag == b {
			a.drag = nil
		}
		return
	}
	if a.drag != b {
		_, y, _ := text.PointerPosition()
		a.drag, a.dragged, a.dragY = b, false, text.Bounds().Y+y
	}
	a.dragY += dy
	for _, r := range a.rows {
		box, ok := a.boxes[r.b]
		if !ok || a.dragY < box.Y || a.dragY >= box.Y+box.H {
			continue
		}
		if r.b != b || a.dragged {
			a.dragged = true
			if a.selAnchor != b || a.selHead != r.b {
				a.choose(b, r.b)
			}
		}
		break
	}
}

func (a *app) noteRuns(b *core.Block) []run {
	if a.daily != nil && b.ID != "" {
		if runs := a.attributedReplyRuns(b.ID, b.Content); runs != nil {
			return runs
		}
	}
	if runs := a.statusRuns(b); runs != nil {
		return runs
	}
	if a.workSummary(b) {
		return propRuns(b.Content, a.th, a.g.resolve, a.g.supertagChip)
	}
	runs := restRuns(b.Content, a.th, a.g.resolve, a.g.supertagChip)
	if a.daily == nil || len(runs) == 0 || runs[0].src0 != 0 || runs[0].kind != tokPlain {
		return runs
	}
	handle := a.requestHandle(b.Content)
	if handle == "" {
		return runs
	}
	raw := runs[0].span.Text
	width := len(handle) + 1
	if len(raw) < width || !strings.EqualFold(raw[:width], "@"+handle) {
		return runs
	}
	mention := runs[0]
	mention.span.Text, mention.span.Color, mention.span.Weight, mention.src1 = raw[:width], a.th.link, 500, width
	mention.kind, mention.target = tokAgent, handle
	if len(raw) == width {
		runs[0] = mention
		return runs
	}
	runs[0].span.Text, runs[0].src0 = raw[width:], width
	return append([]run{mention}, runs...)
}
