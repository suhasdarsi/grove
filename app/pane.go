package main

import (
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// The right sidebar (DESIGN.md section 5 and 0.12): a stack of pages and
// blocks opened with Shift+click beside the note, the newest on top. At
// least 420 wide, resizable from its left edge, set apart from the note as
// the note is from the sidebar. Each entry is a sheet, drawn and edited by
// the same code as the note: title, blocks, properties and references,
// with 24 either side instead of the centred column, and a close button
// by its title. A block entry shows the block zoomed in.

const (
	paneMinW = 420
	paneGrip = 6  // the resize handle, at the left edge
	paneGut  = 24 // the side padding of an entry's column
)

// paneEntry is one item of the stack: a page, or a block of it (at path,
// looked up each frame, as blocks are replaced on reload and undo), and
// the sheet it is drawn on.
type paneEntry struct {
	p    *pageState
	path []int // nil for the whole page
	s    *sheet
}

func (e paneEntry) block() *core.Block {
	if e.path == nil {
		return nil
	}
	return e.p.doc.At(e.path)
}

// sync points the entry's sheet at what it shows: a zoom made in the
// sheet moves the entry; a block replaced (reload, undo) is found again
// at the entry's path.
func (e *paneEntry) sync() {
	s := e.s
	s.shown = e.p
	switch {
	case s.zoom == nil:
		e.path = nil
	case e.p.doc.PathOf(s.zoom) != nil:
		e.path = e.p.doc.PathOf(s.zoom)
	default:
		s.zoom = e.p.doc.At(e.path)
		if s.zoom == nil {
			e.path = nil
		}
		s.rowsVersion = -1
	}
}

// sheets is every sheet on screen: the note's, then the stack's.
func (a *app) sheets() []*sheet {
	out := []*sheet{&a.note}
	for _, e := range a.pane {
		out = append(out, e.s)
	}
	return out
}

// live reports whether s is still on screen.
func (a *app) live(s *sheet) bool {
	for _, o := range a.sheets() {
		if o == s {
			return true
		}
	}
	return false
}

// openBeside puts what a link names on top of the stack.
func (a *app) openBeside(target string, kind tokKind) {
	var e paneEntry
	if kind == tokBlockRef {
		p, b := a.g.block(target)
		if b == nil {
			a.notice = "No block has the id " + target + "."
			return
		}
		e = paneEntry{p: p, path: p.doc.PathOf(b)}
	} else {
		e = paneEntry{p: a.g.page(target)}
	}
	a.pushPane(e)
}

func (a *app) pushPane(e paneEntry) {
	for i, o := range a.pane { // already there: it moves to the top
		if o.p == e.p && equalPath(o.path, e.path) {
			e.s = o.s
			a.pane = append(a.pane[:i], a.pane[i+1:]...)
			break
		}
	}
	if err := a.open(e.p); err != nil { // read again if changed, and watched, as in the note
		a.notice = err.Error()
	}
	if e.s == nil {
		sh := newSheet(paneGut)
		sh.shown, sh.zoom = e.p, e.block()
		e.s = &sh
	}
	a.pane = append([]paneEntry{e}, a.pane...)
	if a.paneW < paneMinW {
		a.paneW = paneMinW
	}
}

func equalPath(x, y []int) bool {
	if len(x) != len(y) || (x == nil) != (y == nil) {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}

// paneItem is one item of the stack's list: item i of entry e's sheet.
type paneItem struct{ e, i int }

// paneView draws the stack, when it holds anything.
func (a *app) paneView(c *ui.Context, winW float32) {
	th := a.th
	if a.paneShut != nil {
		for i := range a.pane {
			if a.pane[i].s == a.paneShut {
				a.pane = append(a.pane[:i:i], a.pane[i+1:]...)
				break
			}
		}
		if a.editIn == a.paneShut && a.editing != nil {
			a.syncText(a.text)
			a.stopEditing()
		}
		if a.selIn == a.paneShut {
			a.selAnchor, a.selHead = nil, nil
		}
		a.paneShut = nil
	}
	if len(a.pane) == 0 {
		return
	}
	a.paneW = max(paneMinW, min(a.paneW, winW-240-360)) // the note keeps 360
	var items []paneItem
	for k := range a.pane {
		e := &a.pane[k]
		e.sync()
		done := a.use(e.s)
		a.flatten()
		for i := range a.items {
			items = append(items, paneItem{k, i})
		}
		done()
	}
	tr := ui.ElementTransition{Width: true, Duration: 200 * time.Millisecond, Ease: ui.EaseInOut,
		Enter: &ui.Motion{Collapse: true}, Exit: &ui.Motion{Collapse: true}}
	if a.paneDrag { // resizing is never animated
		tr = ui.ElementTransition{Duration: -1}
	}
	box := ui.Row(c.Key("pane")).Width(a.paneW).Shrink(0).AlignItems(ui.Stretch).Background(th.surface).
		Label("Right sidebar").Transition(tr)
	{
		box.DrawOver(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: 1, H: r.H}, th.divider, 0)
		})
	}
	box.Children(func() {
		grip := ui.Box(c.Key("grip")).Width(paneGrip).Shrink(0).Cursor(ui.CursorResizeEW).Label("Resize sidebar")
		if dx, _, ok := grip.Dragged(); ok {
			a.paneDrag = true
			if dx != 0 {
				a.paneW -= dx
				c.Invalidate()
			}
		} else if a.paneDrag && !grip.Pressed() {
			a.paneDrag = false
		}
		a.paneList.Key = func(i int) any {
			e := a.pane[items[i].e]
			defer a.use(e.s)()
			return [2]any{e.s, a.itemKey(a.items[items[i].i])}
		}
		l := ui.List(c, &a.paneList, len(items), func(i int) {
			e := &a.pane[items[i].e]
			defer a.use(e.s)()
			it := a.items[items[i].i]
			col := ui.Column(c).FillWidth()
			a.rowMotion(col, it, a.now)
			col.Children(func() {
				if it.kind == itemHeader {
					a.paneHeader(c, e, items[i].e == 0)
					return
				}
				a.itemView(c, items[i].i, it)
			})
		}).Grow(1).Padding(headerH, 0, 48, 0) // the first title level with the note's
		for _, e := range a.pane {
			e.s.noteW = l.Bounds().W
		}
	})
}

// paneHeader is an entry's title, as the note's (a block entry's is the
// block's row under it, the page named above it), with the entry's close
// button, shown while the title is hovered, and the page's properties.
func (a *app) paneHeader(c *ui.Context, e *paneEntry, first bool) {
	th := a.th
	zoomed := a.zoom != nil
	ui.Column(c).Padding(pick(first, float32(16), 40), a.gut, pick(zoomed, float32(8), 12), a.gut).Children(func() {
		row := ui.Row(c.Key("head")).Gap(8).AlignItems(ui.Center)
		hovered := row.Hovered()
		row.Children(func() {
			ui.Row(c.Key("name")).Grow(1).Shrink(1).MinWidth(0).Children(func() {
				switch {
				case zoomed: // the page, which opens in the note
					t := tsUI.on(ui.Text(c, e.p.name)).TextColor(pick(hovered, th.text2, th.text3)).
						SingleLine().Cursor(ui.CursorPointer).Label("Open " + e.p.name)
					if t.Clicked() {
						a.goTo = &place{p: e.p, zoom: e.path}
						c.Invalidate()
					}
				case e.p.journal():
					t := a.dayTitle(c, "title", e.p).Cursor(ui.CursorPointer)
					if t.Clicked() { // a day opens in the note
						a.goTo = &place{p: e.p}
						c.Invalidate()
					}
				default:
					a.title(c)
				}
			})
			x := ui.Box(c.Key("close")).Size(16, 16).Shrink(0).Cursor(ui.CursorPointer).Label("Close " + e.p.name)
			xcol := pick(x.Hovered(), th.text2, th.text3)
			x.Draw(func(p *ui.Painter, r ui.Rect) {
				if !hovered {
					return
				}
				line(p, r.X+4, r.Y+4, r.X+12, r.Y+12, 1.25, xcol)
				line(p, r.X+12, r.Y+4, r.X+4, r.Y+12, 1.25, xcol)
			})
			if x.Clicked() { // next frame: the stack is being drawn
				a.paneShut = e.s
				c.Invalidate()
			}
		})
		if !zoomed {
			a.pageProps(c)
		}
	})
}

func firstLine(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			return s[:i]
		}
	}
	return s
}
