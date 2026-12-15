package main

import (
	"cmp"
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
// colMax is the content column's widest (Quiet's page width), the
// theme's (useType sets it each frame).
var (
	colMax   float32 = 820
	itemMaxW         = colLeft + colMax + rowRight
)

const (
	rowLeft   = 40 // where a depth-0 row's arrow slot starts
	arrowW    = 24
	bulletW   = 12               // the bullet's slot; the 6px dot is centered in it
	bulletGap = 8                // bullet to text
	colLeft   = rowLeft + arrowW // the gutter left of the content column (title, bullets, properties)
	rowRight  = colLeft          // and right of it: the column sits in the middle
	rowGap    = 6                // between rows, drawn as each row's bottom padding so the selection band is continuous
	sidebarW  = 226
	headerH   = 52                // the header row over the note, on the traffic lights' centre line
	stripH    = 52                // the sidebar's top strip: the traffic lights, then the sidebar toggle (DESIGN.md 0.10)
	lightsX   = 18                // the close button's top-left corner from the window's (TrafficLightPosition),
	lightsY   = (stripH - 16) / 2 // centring the 16-tall buttons on the strip
	lightsEnd = 80                // with the sidebar hidden, the header's controls start here, after the buttons
	pollEvery = time.Second       // how often the page's file is checked for outside changes
)

func (a *app) view(c *ui.Context) {
	ww, _ := c.Size()
	_, right, _, left := c.SafeArea()
	ww -= left + right
	// Touch navigation needs more room in a narrow iPad split view.
	a.phone = ww < 540 || (onIOS && ww < 640)
	a.updateClicks()
	a.building = true
	defer func() { a.building = false }()
	useType(a.prefs) // the theme, its type and the families, before anything is drawn
	if a.prefs.NoMotion {
		c.DisableAnimations()
	}
	a.th = a.prefs.palette(a.dark(c.Theme().Dark)).colors
	k := &a.knowledge
	k.wide = !onIOS && (ww >= 1080 || k.Automatic || k.prepared || len(k.Sources) > 0)
	if k.wide && a.th == lightTheme {
		a.th = workspaceLight
	}
	if k.wide && !k.prepared && a.dir != "" && a.g.byName != nil {
		k.prepared = true
		for _, kind := range collections {
			if _, err := a.prepareTag(kind); err != nil {
				k.problem = err.Error()
				break
			}
		}
	}
	th := a.th
	now := c.Now()
	a.now = now
	a.flushKept()  // the last action's notice names the backups its pages kept
	defer func() { // said in this frame (a disk check's): dismissing it is final
		if len(a.keptLater) > 0 && strings.Contains(a.notice, keptMessage(a.keptLater)) {
			a.keptLater = nil
		}
	}()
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
	if zoom := a.zoomNext; zoom != nil {
		a.zoomNext = nil
		zoom()
	}
	clear(a.defsSeen) // read again each frame: a file may have changed one
	a.supertagEditTick()
	a.pruneBlockMaps()
	a.closePane()
	if a.tagConverting > 0 && !(a.settingsOpen && a.settingsTab == "Library") {
		a.tagConverting = 0 // left before it ran: it never runs later, unasked
	}
	a.blockFocused = a.editing != nil && c.Focused(*a.ref(a.editing)) // a block's commands act only while it has the keys
	a.outlineFocused = c.Focused(a.outline)                           // and chosen blocks' only while the outline has them
	a.titleCommit()
	a.propCommit()
	a.paletteCommit()
	a.iconPickerCommit()
	a.navKeys(c)
	a.saveDue(c, now)
	a.updateTick(c, now)
	a.publishTick(c)
	a.chat.tick(c)
	a.organizerTick(c, now)
	if !now.Before(a.nextPoll) {
		a.poll(now)
		a.nextPoll = now.Add(pollEvery)
	}
	c.After(a.nextPoll.Sub(now))
	a.dailyTick()
	if a.journal {
		if !a.rolloverWaits() || !a.dayChanged() {
			a.journalDays()
			if len(a.days) > 0 && a.sheet == &a.note && a.shown != a.days[0] {
				a.show(place{journal: true}) // past midnight: the note is today's, so Keep writing, Organize and Attach act on it
			}
		}
	} else if a.zoom == nil && a.refsGen != a.g.gen { // a page changed: its references may have
		a.version++
	}
	a.flatten()

	useType(a.prefs)
	if k.wide && a.journal && a.prefs.TextFont == "" && a.prefs.Look == "" {
		textFace = uiFace
	}
	a.bindTagLook()
	typed(ui.Row(c).Fill().AlignItems(ui.Stretch).Background(th.background).TextColor(th.text)).Children(func() {
		defer a.syncMenu(c) // Settings' frames too
		if a.settingsOpen { // Settings take the window's place
			a.settingsPage(c)
			return
		}
		chatOpen := a.chat.open
		panel := a.showKnowledgePanel(ww)
		panelW := min(float32(390), max(float32(300), ww*.245))
		if panel && ww < 760 {
			a.knowledgePanel(c, ww)
			a.paletteView(c) // Cmd+K still opens it over a full-window panel
			return
		}
		if panel {
			ww -= panelW
		}
		chatWidth := min(float32(560), max(float32(360), ww*0.37))
		if chatOpen {
			if ww < 740 || len(a.pane) > 0 && !a.focusMode {
				a.claudeView(c, ww)
				a.paletteView(c) // Cmd+K still opens it over a full-window panel
				return
			}
			ww -= chatWidth
		}
		a.fitSheets(ww)
		if (panel || chatOpen) && ww < sidebarW+340 {
			a.compactSplit = true
		}
		if !a.sideHidden && !a.compactSplit {
			a.sidebar(c)
		}
		if a.phone && len(a.pane) > 0 && !a.focusMode {
			a.paneView(c)
			a.paletteView(c)
			a.iconPickerView(c)
			a.calendarView(c)
			return
		}
		note := ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Background(th.surface). // never wider than the window
												Bind(&a.outline).Focusable().FocusRing(false)
		if a.editing == nil {
			done := a.use(a.selIn)                                                                     // the chosen blocks' sheet
			if !a.supertagDirectory && a.pageList == 0 && (a.selHead == nil || c.Focused(a.outline)) { // not keys meant for Find or another field inside the outline
				a.selectionKeys(c, note)
			} else if note.Shortcut(ui.Cmd, ui.KeyZ) { // no outline shown: undo and redo still work
				a.undoStep()
			} else if note.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ) {
				a.redoStep()
			}
			a.chordKeys(c, note)
			if a.focusMode && a.selHead == nil && a.find == nil && a.pal == nil && a.picker == nil && !a.menuOpen && c.Shortcut(0, ui.KeyEscape) {
				a.toggleFocusMode()
			}
			done()
		}
		note.HandleInput(a.zoomWheel)
		a.flatten() // again: the keys above may have changed the outline
		note.Children(func() {
			if a.focusMode {
				a.focusStrip(c)
			} else {
				a.headerRow(c)
			}
			if a.find != nil {
				a.findBar(c)
			}
			a.deleteBar(c)
			a.tagDeleteBar(c)
			a.noticeRow(c, "notice", &a.notice)
			a.noticeRow(c, "carry notice", &a.carryNotice)
			if a.drive.issue != "" {
				tsCaption.on(ui.Text(c, a.drive.issue)).TextColor(th.canceledText).Padding(6, 16)
			}
			a.saveBanner(c)
			if a.pageList == knowledgePage {
				a.knowledgeView(c)
				return
			}
			if a.supertagDirectory {
				a.supertagsView(c)
				return
			}
			if a.pageList == pagesTrash {
				a.trashView(c)
				return
			}
			if a.pageList != 0 {
				a.pageListView(c)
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
				}).Grow(1).Padding(pick(a.prefs.Typewriter, a.listH/2, 0), 0, pick(a.prefs.Typewriter, a.listH/2, 96), 0)
			})
			a.noteW = min(l.Bounds().W, itemMaxW)
			a.listH = l.Bounds().H
			a.typewriterScroll()
			if (a.phone || onIOS) && a.editing != nil && a.editIn == &a.note && a.pal == nil {
				a.editBar(c)
			}
		})
		if chatOpen {
			a.claudeView(c, chatWidth)
		}
		if panel {
			a.knowledgePanel(c, panelW)
		}
		if !a.focusMode {
			a.paneView(c)
			a.drawerView(c)
		}
		a.paletteView(c)
		a.iconPickerView(c)
		a.menuView(c)
		a.calendarView(c)
	})
}

// itemKey is what the list knows an item of the sheet by.
func (a *app) itemKey(it item) any {
	switch it.kind {
	case itemQueryResult:
		return [2]int{a.id(it.projection.b), a.id(it.query)}
	case itemQueryError, itemQueryEmpty:
		return [2]int{0, a.id(it.query)}
	case itemQueryHead:
		return [2]int{-1, a.id(it.query)}
	case itemQueryGroup:
		return "group " + strconv.Itoa(a.id(it.query)) + " " + it.group
	case itemProjection:
		return [1]int{a.id(it.projection.b)}
	case itemRow:
		return a.id(a.rows[it.row].b)
	case itemDay:
		return "day " + it.p.rel
	case itemEmpty:
		return "empty " + it.p.rel
	case itemZoomEmpty:
		return "zoom note"
	case itemRefs:
		return "refs " + it.p.rel
	case itemUnlinked:
		return "unlinked"
	case itemRefPage:
		return "refpage " + strconv.Itoa(it.row) + " " + it.p.rel + " " + it.group
	}
	return "header"
}

// itemView draws one list item inside the capped content column.
func (a *app) itemView(c *ui.Context, i int, it item) {
	switch it.kind {
	case itemQueryResult:
		a.supertagQueryProjection(c, it)
	case itemQueryHead:
		a.queryHeadView(c, it)
	case itemQueryGroup:
		ui.Row(c.Key("query group")).Padding(8, a.gut, 2, a.queryInset(it.projection.depth)).Children(func() {
			a.groupHeading(c, resultGroup{label: it.label, count: it.row})
		})
	case itemQueryError, itemQueryEmpty:
		label, ink := "Nothing matches", a.th.text2
		if it.kind == itemQueryError {
			label, ink = cmp.Or(it.label, "Use #tag | Field = value"), a.th.canceledText
		}
		tsCaption.on(ui.Text(c, label)).TextColor(ink).Padding(0, a.gut, 6, a.queryInset(it.projection.depth))
	case itemProjection:
		a.rowView(c, it.projection, false)
	case itemHeader:
		a.header(c)
	case itemDay:
		a.dayHeading(c, it.p)
	case itemEmpty:
		a.emptyRow(c, it.p)
	case itemZoomEmpty:
		a.emptyZoomNote(c, it.p)
	case itemRefs, itemUnlinked:
		a.refsLabel(c, it)
	case itemRefPage:
		a.refPage(c, it.p)
	default:
		a.rowView(c, a.rows[it.row], a.selected(it.row))
		if a.journal && a.knowledge.wide && a.sheet == &a.note && i+1 == len(a.items) {
			a.journalPrompt(c)
		}
	}
}

func (a *app) journalPrompt(c *ui.Context) {
	p := a.shown
	if p == nil || len(p.doc.Blocks) == 0 {
		return
	}
	last := p.doc.Blocks[len(p.doc.Blocks)-1]
	if last.Content == "" && (last == a.editing || onlyBlankBlock(row{p: p, b: last})) {
		return
	}
	blank := last.Content == "" && len(last.Children) == 0
	b := ui.Row(c).AlignItems(ui.Center).Gap(11).Padding(0, a.gut, 4, a.gut+3).Label("Keep writing").Role(ui.RoleButton).Cursor(ui.CursorPointer)
	b.Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(a.th.tag)
		tsBody.on(ui.Text(c, "Keep writing…")).TextColor(a.th.text2)
	})
	b.Tooltip("Enter for a new bullet · Tab to indent · Shift Tab to outdent")
	if b.Clicked() {
		a.finishPageEditors()
		a.cur = p
		if blank {
			a.edit(last, 0)
		} else {
			a.pasteAfter(last, "- ", false)
		}
		c.Invalidate()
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
		if a.shown.journal() {
			a.dayTitleRow(c, a.shown)
		} else {
			a.title(c)
		}
		a.pageProps(c)
	})
}

// breadcrumb names the page and the blocks above the zoomed one, then the
// zoomed block in text color, in the header row; each goes back to it
// (Cmd+, goes back one), and a link in a crumb opens its page.
func (a *app) breadcrumb(c *ui.Context) {
	th := a.th
	p := a.path(a.zoom)
	blockCrumb := func(b *core.Block) []run {
		first := firstLine(b.Content)
		if mermaidFence(first) {
			first = "Mermaid diagram"
		}
		return propRuns(first, th, a.g.resolve, a.g.supertagName)
	}
	back, went := (*core.Block)(nil), false
	defer func() { // after the row: the crumbs read a.zoom
		if went {
			a.zoomBack(back)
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
				t, _, clicked := a.linkText(c, "crumb", crumbID{to}, runs, uiFace, tsUI.size, tsUI.lh())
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
			runs := blockCrumb(b)
			if len(runs) == 0 {
				runs = []run{{span: ui.Span{Text: "(empty)"}}}
			}
			crumb(b, runs, b, 1)
		}
		sep("last")
		runs, _ := zoomTagRuns(a.zoom, blockCrumb(a.zoom))
		label := plainRuns(runs)
		tsCrumbHere.on(ui.Text(c.Key("here"), pick(strings.TrimSpace(label) == "", "Untitled", label))).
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

// dayHeading is the journal's day: today's title with the previous and
// next day, Today and the calendar beside it, as on a day's own page.
func (a *app) dayHeading(c *ui.Context, p *pageState) {
	ui.Row(c).Padding(24, a.gut, pick(a.knowledge.wide, float32(24), 8), a.gut).Children(func() {
		a.dayTitleRow(c, p)
	})
}

// emptyRow invites writing on a page with no blocks; clicking it adds one.
func (a *app) emptyRow(c *ui.Context, p *pageState) {
	var t ui.Element
	if a.journal && a.knowledge.wide && a.sheet == &a.note {
		t = ui.Row(c).AlignItems(ui.Center).Gap(11).Padding(0, a.gut, 8, a.gut+3).Role(ui.RoleButton).Label("Click to start writing").Cursor(ui.CursorText)
		t.Children(func() {
			ui.Box(c).Size(6, 6).Radius(3).Background(a.th.tag)
			tsBody.on(ui.Text(c, "Click to start writing")).TextColor(a.th.text2)
		})
	} else {
		t = tsBody.on(ui.Text(c, "Click to start writing")).TextColor(a.th.text2).Padding(0, a.gut, 0, a.gut+bulletW+bulletGap)
	}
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
	if r.afterFields {
		ui.Column(c).Padding(zoomNoteGap, 0, 0, 0).Children(func() {
			a.outlineRowView(c, r, chosen, nil)
		})
		return
	}
	a.outlineRowView(c, r, chosen, nil)
}

// outlineRowView is rowView with trailing drawn after the block's text,
// as a live query's result shows its page.
func (a *app) outlineRowView(c *ui.Context, r row, chosen bool, trailing func()) {
	th := a.th
	b := r.b
	editing := !r.projected && a.editing == b && a.editIn == a.sheet
	fs, lh := r.font()
	if r.title {
		a.titleRow(c, r, editing, chosen)
		return
	}
	if r.zoomField != "" && !editing {
		a.zoomFieldRow(c, r, chosen)
		return
	}
	field, isField := a.outlineSupertagField(r)
	top, bottom := float32(0), float32(rowGap)
	if r.heading() { // the row above ends in its gap
		top, bottom = headAbove-rowGap, headBelow
	}
	line := ui.Row(c).AlignItems(ui.Start).
		Padding(top, a.gut, bottom, a.gut-arrowW+float32(24*r.depth))
	hovered := line.Hovered()
	line.Draw(func(p *ui.Painter, rc ui.Rect) {
		if chosen { // one continuous band across the content width
			p.Fill(ui.Rect{X: rc.X + a.gut - 8, Y: rc.Y, W: rc.W - 2*a.gut + 16, H: rc.H}, th.selection, 0)
		}
		guide := th.guide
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
		if r.open {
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
		hasKids := (len(b.Children) > 0 || r.carryParent || r.queryBranch) && b != a.zoom && !r.queryResult && !r.noteLink
		showArrow := hasKids && (b.Collapsed || hovered || a.journal)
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
		content := ui.Row(c.Key("content")).Grow(1).MinWidth(0).AlignItems(ui.Start)
		if !editing { // the hover wash eases in; the editing wash is there at once
			content.Transition(hoverMotion)
		}
		if editing { // a wash, no box, no border
			content.Background(th.hover)
		}
		if !r.projected && a.sheet == &a.note {
			a.rowMarks(content, b, editing)
		}
		content.Children(func() {
			bulletColor := th.bullet
			switch {
			case editing:
				bulletColor = th.accent
			case hovered:
				bulletColor = th.text2
			}
			ringed := b.Collapsed && hasKids
			dot := ui.Box(c.Key("bullet")).Size(bulletW, lh).Shrink(0).Cursor(ui.CursorPointer).Label("Zoom in").
				Draw(func(p *ui.Painter, rc ui.Rect) {
					if isField {
						drawIcon(p, rc, fieldIcon(field), 12, bulletColor)
						return
					}
					cx, cy := rc.X+bulletW/2, rc.Y+lh/2
					if ringed { // a folded block: a 1.5px divider ring
						p.Fill(ui.Rect{X: cx - 4.5, Y: cy - 4.5, W: 9, H: 9}, th.divider, 4.5)
					}
					drawOutlineDot(p, cx, cy, bulletColor)
				})
			if r.queryResult {
				dot.Label("Open original block").Role(ui.RoleButton).Focusable().Tooltip("Open original block")
			} else if r.noteLink {
				dot.Label("Open note").Role(ui.RoleButton).Focusable().Tooltip("Open note")
			}
			openFromKeyboard := (r.queryResult || r.noteLink) && (dot.Shortcut(0, ui.KeyEnter) || dot.Shortcut(0, ui.KeySpace))
			if dot.Clicked() && dot.ClickModifiers()&ui.Shift != 0 {
				a.pushPane(paneEntry{p: r.p, path: a.pathIn(r.p, b)})
				c.Invalidate() // from the sidebar's own list it opens next frame
			} else if dot.Clicked() || openFromKeyboard {
				if r.p == a.shown && !a.journal && !r.queryResult {
					s := a.sheet
					a.zoomNext = func() {
						defer a.use(s)()
						a.zoomTo(b)
					}
					c.Invalidate()
				} else { // a day of the journal: open it, zoomed in
					a.openOutlineSource(c, r)
				}
			}
			ui.Box(c).Width(bulletGap).Shrink(0)
			if editing {
				a.input(c, b)
				return
			}
			if m := marker(b.Content); m != "" {
				a.checkbox(c, r, m, lh)
			}
			drawText := func() {
				if isField {
					a.fieldText(c, r, field, fs, lh)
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
		if trailing != nil {
			ui.Row(c.Key("row metadata")).Gap(8).MinHeight(lh).AlignItems(ui.Center).Shrink(1).MinWidth(0).Children(trailing)
		} else if a.journal && r.depth == 0 && a.knowledge.wide && !r.ref && !r.projected {
			if stamp := a.knowledge.stamps[b]; stamp != "" {
				tsCaption.w(400).on(ui.Text(c, stamp)).TextColor(th.text2).Padding(3, 0, 0, 8)
			}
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

// onlyBlankBlock reports whether r is the one block of a page, at rest
// and empty, as a new page is: it shows the same invitation as a page
// with no blocks (emptyRow) rather than a lone bullet.
func onlyBlankBlock(r row) bool {
	if r.b.Content != "" || r.projected || r.ref || r.title || r.p == nil || len(r.b.Children) > 0 || len(r.b.Properties) > 0 {
		return false
	}
	bs := r.p.doc.Blocks
	if len(bs) > 0 && bs[0].Pre {
		bs = bs[1:]
	}
	return len(bs) == 1 && bs[0] == r.b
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
	runs := restRuns(b.Content, a.th, a.g.resolve, a.g.supertagName)
	if r.noteLink {
		for i := range runs {
			if runs[i].kind == tokTag && a.pickerType(runs[i].target) {
				runs[i].span.Text = strings.TrimPrefix(runs[i].span.Text, "#")
			}
		}
	}
	blank := onlyBlankBlock(r)
	if blank {
		runs = []run{{span: ui.Span{Text: pick(a.knowledge.wide && a.journal, "Keep writing…", "Click to start writing"), Color: a.th.text2}}}
	}
	segs := codeSegments(runs)
	if segs == nil {
		text, at, clicked := a.linkText(c, "text", occurrence(b, r.projected), runs, textFace, fs, lh/fs)
		if blank {
			at = 0
		}
		text.Grow(1)
		if !r.projected {
			a.dragSelect(text, b)
		}
		if clicked {
			activate(at)
		}
		return
	}
	a.fencedText(c, r, segs, fs, lh, activate)
}

// fencedText draws the prose and the previews or code panels of one block.
func (a *app) fencedText(c *ui.Context, r row, segs []segment, fs, lh float32, activate func(int)) {
	b := r.b
	var els []ui.Element
	ui.Column(c.Key("segments")).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
		for i, sg := range segs {
			if sg.mermaid {
				if svg := a.mermaidPreview(sg); svg != nil {
					label := pick(r.projected, "Open Mermaid source", "Edit Mermaid diagram")
					img := a.diagramImage(c.Key(i), svg).Role(ui.RoleButton).Label(label).
						Cursor(ui.CursorPointer).Focusable().Tooltip(label)
					els = append(els, img)
					if img.Clicked() || img.Shortcut(0, ui.KeyEnter) || img.Shortcut(0, ui.KeySpace) {
						activate(sg.runs[0].src0)
					}
					continue
				}
			}
			id := occurrence(segID{b, i}, r.projected)
			var text ui.Element
			var at int
			var clicked bool
			if sg.code {
				a.codePanel(c.Key(i), func() {
					text, at, clicked = a.linkText(c, "code", id, sg.runs, textFace, fs, lh/fs)
					text.Grow(1)
				})
			} else {
				text, at, clicked = a.linkText(c, i, id, sg.runs, textFace, fs, lh/fs)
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
// code chip's background with rounded corners.
func (a *app) codePanel(c *ui.Context, body func()) {
	ui.Column(c).Background(a.th.codeBg).Radius(8).Padding(9).Children(body)
}

// segID names one part of a block with a code fence, as linkText knows texts.
type segID struct {
	b *core.Block
	i int
}

// segment is a run of a block's text at rest: prose, or the inside of
// one ``` fence.
type segment struct {
	code                 bool
	mermaid              bool // only a complete Mermaid fence can render
	fenceStart, fenceEnd int  // rune positions spanning the opening and closing lines
	runs                 []run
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
			cur.runs = []run{{span: ui.Span{Text: " ", Font: codeFace, Size: tsMono.size}}}
		}
		if len(cur.runs) > 0 {
			out = append(out, cur)
		}
	}
	in, mark := false, false
	for _, r := range runs {
		switch {
		case r.kind == tokFenceMark:
			if in {
				cur.fenceEnd = r.src1
			}
			flush()
			in, mark = !in, true
			cur = segment{code: in}
			if in {
				cur.mermaid = mermaidFence(r.span.Text)
				cur.fenceStart = r.src0
			}
		case mark && r.span.Text == "\n": // the break after a fence line
			mark = false
		default:
			cur.runs = append(cur.runs, r)
			mark = false
		}
	}
	cur.mermaid = false // an opening fence without a matching closer
	flush()
	return out
}

// shownProps is the indexes of b's properties shown under it: all but
// bookkeeping (core.HiddenProperty).
func shownProps(b *core.Block) []int {
	var out []int
	for i, kv := range b.Properties {
		if core.HiddenProperty(kv[0]) {
			continue
		}
		out = append(out, i)
	}
	return out
}

// propRow is one property, page or block, at rest (DESIGN.md section 4:
// 13px, key text/secondary, the value as text without brackets); clicking the
// value edits it, beside its key as at rest; never a raw "key::" line.
func (a *app) propRow(c *ui.Context, p *pageState, b *core.Block, i int, kv [2]string, projected bool) {
	editing := !projected && a.propEdit == i && a.propBlock == b && a.propIn == a.sheet
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		key := tsUI.on(ui.Text(c, kv[0])).TextColor(a.th.text2)
		if look.propTable {
			key.Width(look.propKeyW).Shrink(0)
		}
		if editing {
			a.propInput(c)
			return
		}
		v, _, clicked := a.linkText(c, "value", occurrence(propID{b, i}, projected), propRuns(kv[1], a.th, a.g.resolve, a.g.supertagName), uiFace, tsUI.size, tsUI.lh())
		v.Grow(1)
		if clicked && !projected {
			a.editProp(p, b, i, kv)
		}
	})
}

// titleRow draws the zoomed-in block with its own tags under its title.
// The title editor still edits the original block text.
func (a *app) titleRow(c *ui.Context, r row, editing, chosen bool) {
	th := a.th
	b := r.b
	fs, lh := r.font()
	weight := pick(r.taggedTitle, tsTitle.weight, tsH1.weight)
	runs, tags := zoomTagRuns(b, restRuns(b.Content, th, a.g.resolve, a.g.supertagName))
	line := ui.Column(c).Padding(0, a.gut, pick(len(tags) > 0, float32(6), 32), a.gut)
	a.boxes[b] = line.Bounds()
	line.Children(func() {
		wash := ui.Row(c.Key("content")).FillWidth().AlignItems(ui.Start)
		if editing {
			wash.Background(th.hover)
		} else if chosen {
			wash.Background(th.selection)
		}
		wash.Children(func() {
			if editing {
				a.input(c, b)
				return
			}
			if m := marker(b.Content); m != "" {
				a.checkbox(c, r, m, lh)
			}
			for k := range runs {
				runs[k].span.Weight = max(runs[k].span.Weight, weight)
			}
			if b.Content == "" || len(runs) == 0 {
				runs = []run{{span: ui.Span{Text: "Untitled", Color: th.text2, Weight: weight}}}
			}
			segs := codeSegments(runs)
			for _, sg := range segs {
				if sg.mermaid {
					a.fencedText(c, r, segs, fs, lh, func(at int) { a.edit(b, at) })
					return
				}
			}
			text, at, clicked := a.linkText(c, "text", b, runs, textFace, fs, lh/fs)
			text.Grow(1)
			a.dragSelect(text, b)
			if clicked {
				a.edit(b, at)
			}
		})
		if len(tags) > 0 {
			ui.Row(c.Key("block tags")).Wrap().Gap(6).AlignItems(ui.Center).MinHeight(24).Margin(8, 0, 0, 0).Children(func() {
				for _, tag := range tags {
					a.tagChip(c, tag, nil)
				}
			})
			a.virtualLinkRows(c, r, tags)
		}
	})
}

// input is the edited block's text input: its Markdown, the punctuation
// dimmed (DESIGN.md section 3, Editing).
func (a *app) input(c *ui.Context, b *core.Block) {
	th := a.th
	fs, lh := a.editFont()
	weight := tsBody.weight
	if b == a.zoom {
		weight = pick(len(core.BlockTags(b)) > 0, tsTitle.weight, tsH1.weight)
	} else if lv, _, _ := headingAt(b.Content); lv > 0 {
		weight = headingStyle(lv).weight
	}
	s := a.sheet // its keys act on the sheet it is in
	in := ui.TextAreaBase(c.Key("edit"), &a.text).Bind(a.ref(b)).Label("block").
		Lines(1, 1000).Grow(1).Font(textFace).FontSize(fs).LineHeight(lh / fs).FontWeight(wt(weight)).
		TextColor(th.text).CaretColor(th.accent).SelectionColor(th.textSel).FocusRingColor(th.accent).
		TrackLines(&a.lines).
		OnTextKey(func(k ui.TextKey) bool { defer a.use(s)(); return a.onKey(k) }).
		OnPaste(func(t string) bool { defer a.use(s)(); return a.onPaste(t) })
	if parent := a.parentOf(b); parent != nil && core.IsTemplate(parent) {
		in.Placeholder("Field name: default value").PlaceholderColor(th.text2)
	}
	a.syncText(a.text)
	if a.journal && a.sheet == &a.note && a.knowledge.wide {
		if a.text == "" {
			in.Placeholder("Keep writing…").PlaceholderColor(th.text2)
		}
		if a.text != "" && a.knowledge.stamps[b] == "" {
			a.knowledge.stamps[b] = a.clock().Format("3:04 PM")
		}
	}
	usedAnchor, usedCaret := a.anchor, a.caret
	in.TextRanges(editRanges(a.text, th, usedAnchor, usedCaret)...)
	if a.wantCaret >= 0 {
		if a.selectPrefix > 0 {
			in.SetTextSelection(0, a.selectPrefix)
			a.anchor, a.caret = 0, a.selectPrefix
			a.selectPrefix = 0
		} else if a.wantAnchor >= 0 {
			in.SetTextSelection(a.wantAnchor, a.wantCaret)
			a.anchor, a.caret = a.wantAnchor, a.wantCaret
			a.wantAnchor = -1
		} else {
			in.SetTextSelection(a.wantCaret, a.wantCaret)
			a.anchor, a.caret = a.wantCaret, a.wantCaret
		}
		a.wantCaret = -1
	} else {
		a.anchor, a.caret = in.TextAnchorCaret()
	}
	if (a.anchor != usedAnchor || a.caret != usedCaret) && !linkBrackets && strings.Contains(a.text, "[[") {
		c.Invalidate() // the brackets follow the caret
	}
	a.caretText = a.text
	a.autoPair(c)
	a.updateCompletion()
	a.completionView(c, in)
	if in.Clicked() && c.Modifiers()&ui.Cmd != 0 { // Cmd+click on a link opens it
		if target, kind, ok := linkAt(a.text, a.caret); ok {
			a.follow(c, target, kind)
		}
	}
}

// propRuns is a property's value at rest: as a block's, without the
// brackets of its links (DESIGN.md section 4).
func propRuns(v string, th *theme, resolve func(string) string, tagName ...func(string) string) []run {
	runs := restRuns(v, th, resolve, tagName...)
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
// for a page property): its value, under its key.
func (a *app) editProp(p *pageState, b *core.Block, i int, kv [2]string) {
	if a.editing != nil {
		a.stopEditing()
	}
	a.selAnchor, a.selHead = nil, nil
	a.propPage, a.propBlock, a.propIn = p, b, a.sheet
	a.propEdit, a.propKey, a.propText, a.propHad, a.propDone = i, kv[0], kv[1], false, 0
	a.propRef.Focus()
}

// propInput is the property's value being edited: Enter or leaving it
// keeps it (an empty value removes the property), Escape drops the change.
func (a *app) propInput(c *ui.Context) {
	th := a.th
	in := ui.TextInputBase(c.Key("prop edit"), &a.propText).Bind(&a.propRef).Label("property").Grow(1).MinWidth(0).
		Font(uiFace).FontSize(tsUI.size).LineHeight(tsUI.lh()).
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
	if a.propLost != "" {
		a.notice, a.propLost = a.propLost, ""
	}
	p, b := a.propPage, a.propBlock
	a.propDone, a.propEdit, a.propPage, a.propBlock = 0, -1, nil, nil
	if done > 0 && p != nil && b != nil {
		at := a.pathIn(p, b)
		if b == p.doc.Pre() {
			at = []int{0}
		}
		unchanged := i < len(b.Properties) && strings.TrimSpace(b.Properties[i][1]) == strings.TrimSpace(a.propText)
		if at == nil && !unchanged { // deleted, here or on disk, while the value was edited
			a.notice = "The block was deleted, so the value was not saved."
		}
		if at != nil && !unchanged { // committing the value it has writes nothing
			a.cur = p
			line := "" // an empty value removes the property
			if v := strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(a.propText)); v != "" {
				existing := map[string]bool{}
				if i < len(b.Properties) {
					supertagNames(b.Properties[i][1], func(name string) {
						existing[strings.ToLower(name)] = true
					})
				}
				v, _ = a.escapeTypeHashtags(v, existing)
				line = a.propKey + ":: " + v
			}
			a.do(core.Op{Op: "set_property", At: at, Offset: i, Content: line})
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
	switch m {
	case "DONE":
		p.Fill(r, th.done, 5)
		drawIcon(p, r, "check", 14, th.checkInk)
	case "CANCELED": // muted grey, like its text: never the loudest thing on the page
		p.Fill(r, th.taskRim, 5)
		drawIcon(p, r, "x", 14, th.checkInk)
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

func (a *app) saveBanner(c *ui.Context) {
	th := a.th
	if p, err := a.failedWrite(); err != nil {
		ui.Row(c).Padding(8, 16).Gap(8).AlignItems(ui.Center).Background(th.canceled.Alpha(0.12)).Children(func() {
			tsUI.on(ui.Text(c, "Could not save "+p.name)).TextColor(th.canceledText).SingleLine().Grow(1).Shrink(1).MinWidth(0).Tooltip(err.Error())
			if a.button(c, "copy draft", "Copy", false).Tooltip("Copy unsaved Markdown").Clicked() {
				c.WriteClipboard(string(core.Serialize(p.doc)))
				a.notice = "Copied unsaved Markdown for " + p.name + "."
			}
			if a.button(c, "retry save", "Retry save", false).Clicked() {
				p.dirty = true
				a.save(p)
				c.Invalidate()
			}
		})
	}
}

// The software keyboard has no Tab or Command key.
func (a *app) editBar(c *ui.Context) {
	b := a.editing
	ui.Row(c.Key("editing tools")).Height(48).Shrink(0).AlignItems(ui.Center).Justify(ui.Center).PaddingX(4).Gap(2).Background(a.th.background).Role(ui.RoleToolbar).Label("Outline tools").Children(func() {
		for _, label := range []string{"Outdent", "Indent", "Task", "Link", "Done"} {
			item := ui.Box(c.Key(label)).Height(44).Grow(1).MaxWidth(94).Center().Radius(8).Role(ui.RoleButton).Label(label)
			if item.Pressed() {
				item.Background(a.th.hover)
			}
			item.Children(func() { tsUI.w(500).on(ui.Text(c, label)).TextColor(pick(label == "Done", a.th.accentText, a.th.text)) })
			if !item.Clicked() {
				continue
			}
			a.syncText(a.text)
			switch label {
			case "Done":
				a.ac = nil
				a.stopEditing()
			case "Task":
				a.cycleTask()
			case "Indent", "Outdent":
				if i, ok := a.rowOf[b]; ok {
					a.moveLevel(a.rows[i], a.caret, label == "Outdent")
				}
			case "Link":
				text := []rune(a.text)
				lo, hi := min(a.anchor, a.caret), max(a.anchor, a.caret)
				if lo >= 0 && hi <= len(text) {
					a.putText(string(text[:lo])+"[["+string(text[lo:hi])+"]]"+string(text[hi:]), hi+2)
					a.acShut = ""
				}
			}
			if a.editing != nil {
				a.ref(a.editing).Focus()
			}
			c.Invalidate()
			return
		}
	})
}

func (a *app) noticeRow(c *ui.Context, key string, message *string) {
	if *message == "" {
		return
	}
	n := ui.Row(c.Key(key)).Transition(surfaceMotion).Padding(8, a.gut).Gap(8).AlignItems(ui.Center).Background(a.th.hover).Children(func() {
		tsUI.on(ui.Text(c, *message)).TextColor(a.th.text2).Grow(1).Shrink(1).MinWidth(0)
		if a.iconButton(c, "dismiss", "x", "Dismiss message", true).Clicked() {
			*message = ""
			c.Invalidate()
		}
	})
	if n.Clicked() {
		*message = ""
		c.Invalidate()
	}
}
