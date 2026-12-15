package main

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// The right sidebar (DESIGN.md section 5 and 0.12): a stack of pages and
// blocks opened with Shift+click beside the note, the newest on top. At
// least 420 wide when room allows, resizable from its left edge and
// divided from the note. Each entry is a sheet, drawn and edited by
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
	p          *pageState
	path       []int // nil for the whole page
	s          *sheet
	definition bool
	id, text   string // the zoomed block's id:: and text, last seen: found again by them, not by path alone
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
		e.id, e.text = property(s.zoom, "id"), s.zoom.Content
	default:
		s.zoom = e.find()
		e.path = e.p.doc.PathOf(s.zoom)
		s.rowsVersion = -1
	}
}

// find is the entry's block in a replaced document: the block with its
// id, else the one at its path if its text is the same, else one with
// that text, else whatever is at its path now (edited on disk).
func (e *paneEntry) find() *core.Block {
	var byID, byText *core.Block
	var walk func(bs []*core.Block)
	walk = func(bs []*core.Block) {
		for _, b := range bs {
			if e.id != "" && byID == nil && property(b, "id") == e.id {
				byID = b
			}
			if byText == nil && e.text != "" && b.Content == e.text {
				byText = b
			}
			walk(b.Children)
		}
	}
	walk(e.p.doc.Blocks)
	at := e.p.doc.At(e.path)
	switch {
	case byID != nil:
		return byID
	case at != nil && (e.text == "" || at.Content == e.text):
		return at
	case byText != nil:
		return byText
	}
	return at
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
		e = paneEntry{p: p, path: p.doc.PathOf(b), id: target, text: b.Content}
	} else {
		e = paneEntry{p: a.g.page(target)}
	}
	a.pushPane(e)
}

func (a *app) pushPane(e paneEntry) {
	if a.paneBuilding { // mid-build of the stack's list: its indexes stay as they are until the next frame
		a.panePushes = append(a.panePushes, e)
		return
	}
	// Opening a second sheet explicitly leaves single-note focus mode.
	if a.focusMode {
		a.toggleFocusMode()
	}
	for i, o := range a.pane { // already there: it moves to the top
		if o.p == e.p && o.definition == e.definition && equalPath(o.path, e.path) {
			e.s = o.s
			a.pane = append(a.pane[:i], a.pane[i+1:]...)
			break
		}
	}
	if !e.definition {
		if err := a.open(e.p); err != nil { // read again if changed, and watched, as in the note
			a.notice = err.Error()
		}
		if e.path != nil { // the file may have changed under the path: the block, by its id and text
			if b := e.find(); b != nil {
				e.path = e.p.doc.PathOf(b)
			}
		}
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
type paneItem struct{ e, i int } // i == -1 draws a supertag definition

// closePane applies the previous frame's dismissal while the sheets are
// still live, so their editors can finish as they do on blur.
func (a *app) closePane() {
	defer func() { // then the entries pushed while the stack was drawn
		pushes := a.panePushes
		a.panePushes = nil
		for _, e := range pushes {
			a.pushPane(e)
		}
	}()
	entry, all, gone := a.paneShut, a.paneCloseAll, a.paneGone
	if entry == nil && !all && len(gone) == 0 {
		return
	}
	a.paneShut, a.paneCloseAll, a.paneGone = nil, false, nil
	shut := func(e paneEntry) bool { return all || e.s == entry || gone[e.p] }
	closing := func(s *sheet) bool {
		if s == nil || s == &a.note {
			return false
		}
		return slices.ContainsFunc(a.pane, func(e paneEntry) bool { return e.s == s && shut(e) })
	}
	if a.editing != nil && closing(a.editIn) {
		done := a.use(a.editIn)
		a.syncText(a.text)
		done()
		a.stopEditing()
		a.editIn = nil
	}
	if a.titleEdit && closing(a.titleIn) {
		if a.titleDone == 0 {
			a.titleDone = 1
		}
		a.titleCommit()
		a.titleIn = nil
	}
	if a.propEdit >= 0 && closing(a.propIn) {
		if a.propDone == 0 {
			a.propDone = 1
		}
		a.propCommit()
		a.propIn = nil
	}
	if closing(a.selIn) {
		a.selAnchor, a.selHead, a.selIn = nil, nil, nil
	}
	if a.supertagEdit != nil && a.supertagEdit.in != nil && closing(a.supertagEdit.in) {
		a.finishSupertagEdit(true)
	}
	a.pane = slices.DeleteFunc(a.pane, shut)
	if len(a.pane) == 0 {
		a.paneDrag = false
		a.paneList = ui.ListState{}
	}
}

// Fit both sheets before laying out either one. At the minimum window
// width this leaves 320 points per sheet. Resizing the window does not
// discard the width chosen with the drag handle.
func (a *app) fitSheets(winW float32) {
	const readable = 340
	hasPane := !a.focusMode && len(a.pane) > 0
	a.compactSplit = !a.focusMode && (a.phone || hasPane && winW < sidebarW+2*readable)
	if !a.compactSplit {
		a.sideDrawer = false
	}
	available := winW
	if !a.sideHidden && !a.compactSplit {
		available -= sidebarW
	}
	if a.phone {
		a.paneW = winW
		a.note.gut = paneGut
		return
	}
	if hasPane {
		limit := available - min(360, available/2)
		if a.panePreferred == 0 {
			a.panePreferred = max(paneMinW, a.paneW)
		}
		a.paneW = min(a.panePreferred, limit)
		available -= a.paneW
	}
	a.note.gut = min(colLeft, max(paneGut, (available-280)/4))
}

// paneView draws the stack, when it holds anything.
func (a *app) paneView(c *ui.Context) {
	th := a.th
	if len(a.pane) == 0 {
		return
	}
	a.paneBuilding = true
	defer func() { a.paneBuilding = false }()
	var items []paneItem
	for k := range a.pane {
		e := &a.pane[k]
		if e.definition {
			items = append(items, paneItem{k, -1})
			continue
		}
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
	if a.paneDrag || a.phone { // resizing is never animated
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
		if !a.phone {
			grip := ui.Box(c.Key("grip")).Width(paneGrip).Shrink(0).Cursor(ui.CursorResizeEW).Label("Resize sidebar")
			if dx, _, ok := grip.Dragged(); ok {
				a.paneDrag = true
				if dx != 0 {
					a.panePreferred = max(paneMinW, a.paneW-dx)
					c.Invalidate()
				}
			} else if a.paneDrag && !grip.Pressed() {
				a.paneDrag = false
			}
		}
		ui.Column(c.Key("pane content")).Grow(1).MinWidth(0).Children(func() {
			ui.Row(c.Key("pane toolbar")).Height(headerH).Shrink(0).PaddingX(paneGut).
				AlignItems(ui.Center).Justify(ui.End).Children(func() {
				soloDefinition := len(a.pane) == 1 && a.pane[0].definition
				label := pick(soloDefinition, "Close definition", "Close sidebar")
				close := a.button(c, "close sidebar", label, false).Role(ui.RoleButton).Focusable()
				if close.Clicked() || close.Shortcut(0, ui.KeyEnter) {
					if soloDefinition {
						a.paneShut = a.pane[0].s
					} else {
						a.paneCloseAll = true
					}
					c.Invalidate()
				}
			})
			a.paneList.Key = func(i int) any {
				e := a.pane[items[i].e]
				if items[i].i < 0 {
					return e.s
				}
				defer a.use(e.s)()
				return [2]any{e.s, a.itemKey(a.items[items[i].i])}
			}
			l := ui.List(c, &a.paneList, len(items), func(i int) {
				e := &a.pane[items[i].e]
				if items[i].i < 0 {
					a.supertagDefinition(c, *e)
					return
				}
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
			}).Grow(1).Padding(0, 0, 48, 0)
			for _, e := range a.pane {
				e.s.noteW = l.Bounds().W
			}
			if (a.phone || onIOS) && a.editing != nil && a.editIn != nil && a.editIn != &a.note && a.pal == nil {
				defer a.use(a.editIn)()
				a.editBar(c)
			}
		})
	})
}

// paneHeader is an entry's title, as the note's (a block entry's is the
// block's row under it, the page named above it), with the entry's close
// button and the page's properties.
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
					t := tsUI.on(ui.Text(c, e.p.shownName())).TextColor(pick(hovered, th.text, th.text2)).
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
			x := ui.Box(c.Key("close")).Size(28, 24).Shrink(0).Radius(6).Cursor(ui.CursorPointer).
				Label("Close " + e.p.name).Role(ui.RoleButton).Transition(hoverMotion)
			xcol := th.text2
			if x.Hovered() {
				x.Background(th.hover)
				xcol = th.text
			}
			x.Draw(func(p *ui.Painter, r ui.Rect) {
				drawIcon(p, r, "x", 14, xcol)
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
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
