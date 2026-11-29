package main

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Row geometry (DESIGN.md sections 3 and 4). The content column stands 64
// from the note's left: a depth-0 bullet's slot starts there, its collapse
// arrow one step (24) to its left. Each level indents 24.
const (
	rowLeft   = 40 // where a depth-0 row's arrow slot starts
	arrowW    = 24
	bulletW   = 12 // the bullet's slot; the 6px dot is centered in it
	bulletGap = 8  // bullet to text
	rowRight  = 48
	rowGap    = 6    // between rows, drawn as each row's bottom padding so the selection band is continuous
	lineH     = 22.5 // 15pt text at 1.5
	sidebarW  = 240
	pollEvery = time.Second // how often the page's file is checked for outside changes
)

// bulletX is the x of the bullet's center at depth d, from the row's left.
func bulletX(d int) float32 { return float32(rowLeft + arrowW + 24*d + bulletW/2) }

func (a *app) view(c *ui.Context) {
	a.th = themeFor(c.Theme().Dark)
	th := a.th
	now := c.Now()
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
	a.navKeys(c)
	a.saveDue(c, now)
	if !now.Before(a.nextPoll) {
		a.poll(now)
		a.nextPoll = now.Add(pollEvery)
	}
	c.After(a.nextPoll.Sub(now))
	if a.journal {
		a.journalDays()
	} else if a.zoom == nil && a.refsGen != a.g.gen { // a page changed: its references may have
		a.version++
	}
	a.flatten()

	ui.Row(c).Fill().AlignItems(ui.Stretch).Background(th.background).Font(fontText).Children(func() {
		a.sidebar(c)
		note := ui.Column(c).Grow(1).Background(th.surface).Shadow(-6, 0, 12, 0, th.noteShadow).
			Bind(&a.outline).Focusable().FocusRing(false)
		if th.dark { // a black shadow does not read on dark: a hairline too
			note.DrawOver(func(p *ui.Painter, r ui.Rect) {
				p.Fill(ui.Rect{X: r.X, Y: r.Y, W: 1, H: r.H}, th.divider, 0)
			})
		}
		if a.editing == nil {
			a.selectionKeys(c, note)
		}
		a.flatten() // again: the keys above may have changed the outline
		note.Children(func() {
			if a.notice != "" {
				n := ui.Row(c).Padding(8, 64).Background(th.hover).Children(func() {
					ui.Text(c, a.notice).FontSize(12).TextColor(th.text2).Grow(1)
				})
				if n.Clicked() {
					a.notice = ""
				}
			}
			if err := a.writeError(); err != nil {
				ui.Row(c).Padding(8, 64).Background(th.canceled.Alpha(0.12)).Children(func() {
					ui.Text(c, "Could not save: "+err.Error()).FontSize(12).TextColor(th.canceled)
				})
			}
			a.list.Key = func(i int) any {
				it := a.items[i]
				switch it.kind {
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
				case itemRefPage:
					return "refpage " + strconv.Itoa(it.row) + " " + it.p.rel
				}
				return "header"
			}
			l := ui.List(c, &a.list, len(a.items), func(i int) {
				it := a.items[i]
				switch it.kind {
				case itemHeader:
					a.header(c)
				case itemDay:
					a.dayHeading(c, it.p, i == 0)
				case itemEmpty:
					a.emptyRow(c, it.p)
				case itemRefs, itemUnlinked:
					a.refsLabel(c, it)
				case itemRefPage:
					a.refPage(c, it.p)
				default:
					a.rowView(c, it.row)
				}
			}).Grow(1).Padding(0, 0, 96, 0)
			a.noteW = l.Bounds().W
			// The journal loads more days as its end comes into view.
			if _, last := a.list.Visible(); a.journal && a.zoom == nil && last >= len(a.items)-4 && a.moreDays() {
				a.dayCount += daysPerLoad
				c.Invalidate()
			}
		})
	})
}

// sidebar is DESIGN.md section 5's sidebar, minimal for M2: the graph's
// pages under one label, the page shown in accent on a selection wash.
func (a *app) sidebar(c *ui.Context) {
	th := a.th
	ui.Scroll(c).Width(sidebarW).Shrink(0).Children(func() {
		ui.Column(c).Padding(48, 12, 24, 12).Children(func() {
			j := ui.Row(c.Key("journal")).Height(28).PaddingX(12).AlignItems(ui.Center).Radius(8).Margin(0, 0, 16, 0)
			jt, jw := th.text2, 400
			switch {
			case a.journal:
				j.Background(th.selection)
				jt, jw = th.accent, 500
			case j.Hovered():
				j.Background(th.hover)
			}
			j.Children(func() {
				ui.Text(c, "Journal").FontSize(13).FontWeight(jw).TextColor(jt)
			})
			if j.Clicked() && !a.journal {
				a.navigate(place{journal: true})
			}
			ui.Text(c, "PAGES").FontSize(11).FontWeight(500).LetterSpacing(0.44).
				TextColor(th.text3).Padding(0, 12, 8, 12)
			for _, p := range a.fileList() {
				current := p == a.shown && !a.journal
				r := ui.Row(c.Key(p.rel)).Height(28).PaddingX(12).AlignItems(ui.Center).Radius(8)
				t := th.text2
				w := 400
				switch {
				case current:
					r.Background(th.selection)
					t, w = th.accent, 500
				case r.Hovered():
					r.Background(th.hover)
				}
				r.Children(func() {
					ui.Text(c, p.name).FontSize(13).FontWeight(w).TextColor(t).NoWrap().Ellipsis("…")
				})
				if r.Clicked() && !current {
					if err := a.openPage(p); err != nil {
						a.notice = err.Error()
					}
				}
			}
		})
	})
}

// header is the page title (or, zoomed in, the breadcrumb back) and the
// page's properties (DESIGN.md section 4).
func (a *app) header(c *ui.Context) {
	th := a.th
	ui.Column(c).Padding(48, rowRight, 16, 64).Children(func() {
		if a.zoom != nil {
			a.breadcrumb(c)
			return
		}
		ui.Text(c, a.shown.name).FontSize(28).FontWeight(600).LineHeight(1.25).TextColor(th.text)
		pre := a.shown.doc.Pre()
		if pre == nil {
			return
		}
		if len(pre.Properties) > 0 {
			ui.Column(c).Padding(8, 0).Gap(2).Children(func() {
				for i, kv := range pre.Properties {
					ui.Row(c.Key(i)).Gap(8).Children(func() {
						ui.Text(c, kv[0]+"::").FontSize(13).LineHeight(1.3).TextColor(th.text3)
						v, _, _ := a.linkText(c, "value", propID{a.shown, i}, restRuns(kv[1], th, a.g.resolve), 13, 1.3)
						v.Grow(1)
					})
				}
			})
		}
		if strings.TrimSpace(pre.Content) != "" {
			ui.Text(c, pre.Content).FontSize(13).LineHeight(1.4).TextColor(th.text2).Padding(8, 0, 0, 0)
		}
	})
}

// breadcrumb names the page and the blocks above the zoomed one; each goes
// back to it (Cmd+, goes back one).
func (a *app) breadcrumb(c *ui.Context) {
	th := a.th
	p := a.path(a.zoom)
	ui.Row(c).Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
		crumb := func(key any, label string, to *core.Block) {
			t := ui.Text(c.Key(key), label).FontSize(13).LineHeight(1.3).TextColor(th.text2).NoWrap().Ellipsis("…").MaxWidth(240).
				Label("Back to " + label).Cursor(ui.CursorPointer)
			if t.Hovered() {
				t.TextColor(th.text)
			}
			if t.Clicked() {
				a.zoom = to
				a.version++
			}
		}
		crumb("page", a.shown.name, nil)
		for k := 1; k < len(p); k++ {
			b := a.shown.doc.At(p[:k])
			ui.Text(c.Key(k), "›").FontSize(13).TextColor(th.text3)
			first, _, _ := strings.Cut(b.Content, "\n")
			crumb(b, plainText(first), b)
		}
	})
}

// plainText is a block's first line without its Markdown, for crumbs.
func plainText(s string) string {
	var sb strings.Builder
	for _, sp := range restSpans(s, lightTheme, nil) {
		sb.WriteString(sp.Text)
	}
	if t := strings.TrimSpace(sb.String()); t != "" {
		return t
	}
	return "(empty)"
}

// dayHeading is a day of the journal (DESIGN.md section 4): an 18/600
// heading, the weekday in text/secondary and the date in text/primary, 48
// above it. Clicking it opens the day as a page.
func (a *app) dayHeading(c *ui.Context, p *pageState, first bool) {
	th := a.th
	t, _ := time.Parse("2006-01-02", p.date())
	top := float32(48)
	if !first {
		top -= rowGap // the last row above ends in its gap
	}
	h := ui.RichText(c,
		ui.Span{Text: t.Weekday().String() + " ", Color: th.text2},
		ui.Span{Text: p.name, Color: th.text},
	).FontSize(18).FontWeight(600).LineHeight(1.3).Padding(top, rowRight, 8, 64).
		Cursor(ui.CursorPointer)
	if h.Clicked() {
		a.goTo = &place{p: p}
		c.Invalidate()
	}
}

// emptyRow invites writing on a page with no blocks; clicking it adds one.
func (a *app) emptyRow(c *ui.Context, p *pageState) {
	t := ui.Text(c, "Click to start writing").FontSize(15).LineHeight(1.5).TextColor(a.th.text3).
		Padding(0, rowRight, 0, rowLeft+arrowW+bulletW+bulletGap)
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
func (a *app) rowView(c *ui.Context, i int) {
	th := a.th
	r := a.rows[i]
	b := r.b
	editing := a.editing == b
	chosen := a.selected(i)
	fs, lh := r.font()
	line := ui.Row(c).AlignItems(ui.Start).
		Padding(0, rowRight, rowGap, float32(rowLeft+24*r.depth))
	hovered := line.Hovered()
	line.Draw(func(p *ui.Painter, rc ui.Rect) {
		if chosen { // one continuous band across the content width
			p.Fill(ui.Rect{X: rc.X + rowLeft + arrowW - 8, Y: rc.Y, W: rc.W - rowLeft - arrowW + 8 - rowRight + 8, H: rc.H}, th.selection, 0)
		}
		guide := th.divider.Alpha(0.4)
		mid := rc.Y + lh/2
		for k, g := range r.guides {
			x := rc.X + bulletX(k)
			switch g {
			case guideFull:
				p.Fill(ui.Rect{X: x - 0.5, Y: rc.Y, W: 1, H: rc.H}, guide, 0)
			case guideEnd:
				p.Fill(ui.Rect{X: x - 0.5, Y: rc.Y, W: 1, H: mid - rc.Y - 5}, guide, 0)
			}
		}
		if r.open {
			x := rc.X + bulletX(r.depth)
			p.Fill(ui.Rect{X: x - 0.5, Y: mid + 6, W: 1, H: rc.Y + rc.H - mid - 6}, guide, 0)
		}
	})
	a.boxes[b] = line.Bounds()
	line.Children(func() {
		// The collapse arrow: shown on a collapsed block, and on an open
		// block with children while its row is hovered; never on a leaf.
		hasKids := len(b.Children) > 0 && b != a.zoom
		showArrow := hasKids && (b.Collapsed || hovered)
		arrow := ui.Box(c.Key("arrow")).Size(arrowW, lh).Shrink(0)
		if hasKids {
			collapsed := b.Collapsed
			col := pick(arrow.Hovered(), th.text2, th.text3)
			arrow.Cursor(ui.CursorPointer).Label(pick(collapsed, "Expand", "Collapse")).Draw(func(p *ui.Painter, rc ui.Rect) {
				if !showArrow {
					return
				}
				cx, cy := rc.X+arrowW/2, rc.Y+lh/2
				path := &ui.Path{}
				if collapsed { // pointing right
					path.MoveTo(cx-3, cy-5).LineTo(cx+4, cy).LineTo(cx-3, cy+5).Close()
				} else { // pointing down
					path.MoveTo(cx-5, cy-3).LineTo(cx+5, cy-3).LineTo(cx, cy+4).Close()
				}
				p.FillPath(path, col)
			})
			if arrow.Clicked() {
				a.cur = r.p
				a.do(core.Op{Op: "toggle_collapse", At: a.path(b)})
			}
		}
		content := ui.Row(c.Key("content")).Grow(1).AlignItems(ui.Start).Radius(4)
		if editing { // a wash, no box, no border
			content.Background(th.hover)
		}
		content.Children(func() {
			bulletColor := th.text3
			switch {
			case editing:
				bulletColor = th.accent
			case hovered:
				bulletColor = th.text2
			}
			ringed := b.Collapsed && len(b.Children) > 0 && b != a.zoom
			dot := ui.Box(c.Key("bullet")).Size(bulletW, lh).Shrink(0).Cursor(ui.CursorPointer).Label("Zoom in").
				Draw(func(p *ui.Painter, rc ui.Rect) {
					cx, cy := rc.X+bulletW/2, rc.Y+lh/2
					if ringed { // a folded block: a 1.5px divider ring
						p.Fill(ui.Rect{X: cx - 4.5, Y: cy - 4.5, W: 9, H: 9}, th.divider, 4.5)
					}
					p.Fill(ui.Rect{X: cx - 3, Y: cy - 3, W: 6, H: 6}, bulletColor, 3)
				})
			if dot.Clicked() {
				if r.p == a.shown && !a.journal {
					a.zoomTo(b)
				} else { // a day of the journal: open it, zoomed in
					a.goTo = &place{p: r.p, zoom: a.pathIn(r.p, b)}
					c.Invalidate()
				}
			}
			ui.Box(c).Width(bulletGap).Shrink(0)
			if editing {
				a.input(c, b)
				return
			}
			if m := marker(b.Content); m != "" {
				a.checkbox(c, b, m, lh)
			}
			text, at, clicked := a.linkText(c, "text", b, restRuns(b.Content, th, a.g.resolve), fs, 1.5)
			text.Grow(1)
			a.dragSelect(text, b)
			if clicked {
				a.edit(b, at)
			}
		})
	})
}

// input is the edited block's text input: its Markdown, the punctuation
// dimmed (DESIGN.md section 3, Editing).
func (a *app) input(c *ui.Context, b *core.Block) {
	th := a.th
	fs, _ := a.editFont()
	in := ui.TextAreaBase(c.Key("edit"), &a.text).Bind(a.ref(b)).Label("block").
		Lines(1, 1000).Grow(1).Font(fontText).FontSize(fs).LineHeight(1.5).
		TextColor(th.text).CaretColor(th.accent).SelectionColor(th.selection).
		TrackLines(&a.lines).OnTextKey(a.onKey).OnPaste(a.onPaste)
	a.syncText(a.text)
	in.TextRanges(editRanges(a.text, th)...)
	if a.wantCaret >= 0 {
		in.SetTextSelection(a.wantCaret, a.wantCaret)
		a.anchor, a.caret = a.wantCaret, a.wantCaret
		a.wantCaret = -1
	} else {
		a.anchor, a.caret = in.TextAnchorCaret()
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

// propID names a page property's value, as linkText knows texts.
type propID struct {
	p *pageState
	i int
}

// checkbox is DESIGN.md's 14px task box, radius 4; clicking it marks the
// task done, or, done, back to TODO.
func (a *app) checkbox(c *ui.Context, b *core.Block, m string, lh float32) {
	th := a.th
	box := ui.Box(c.Key("task")).Size(20, lh).Shrink(0).Cursor(ui.CursorPointer).Label(m).
		Draw(func(p *ui.Painter, rc ui.Rect) {
			r := ui.Rect{X: rc.X, Y: rc.Y + (lh-14)/2, W: 14, H: 14}
			white := ui.RGB(255, 255, 255)
			switch m {
			case "DONE":
				p.Fill(r, th.done, 4)
				p.StrokePath((&ui.Path{}).MoveTo(r.X+3.5, r.Y+7).LineTo(r.X+6, r.Y+9.75).LineTo(r.X+10.5, r.Y+4.25), 1.75, white)
			case "CANCELED":
				p.Fill(r, th.canceled, 4)
				p.Line(r.X+4, r.Y+4, r.X+10, r.Y+10, 1.75, white)
				p.Line(r.X+10, r.Y+4, r.X+4, r.Y+10, 1.75, white)
			case "DOING", "NOW":
				p.Stroke(r, th.doing, 4, 1.5)
			default:
				p.Stroke(r, th.text3, 4, 1.5)
			}
		})
	if box.Clicked() {
		if p := a.pageOf(b); p != nil {
			a.cur = p
		}
		next := "DONE"
		if m == "DONE" {
			next = "TODO"
		}
		a.do(core.Op{Op: "set_content", At: a.path(b), Content: next + strings.TrimPrefix(b.Content, m)})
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
