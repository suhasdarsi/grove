package main

import (
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// The right sidebar (DESIGN.md section 5): a stack of pages and blocks
// opened with Shift+click beside the note, the newest on top. At least
// 420 wide, resizable from its left edge, set apart from the note as the
// note is from the sidebar. Its blocks show at rest; a link in them opens
// in the note (Shift+click: on the stack), and a click on a block's text
// edits it in the note.

const (
	paneMinW = 420
	paneGrip = 6 // the resize handle, at the left edge
)

// paneEntry is one item of the stack: a page, or a block of it (at path,
// looked up each frame, as blocks are replaced on reload and undo).
type paneEntry struct {
	p    *pageState
	path []int // nil for the whole page
}

func (e paneEntry) block() *core.Block {
	if e.path == nil {
		return nil
	}
	return e.p.doc.At(e.path)
}

// paneLine is one row of the stack's list.
type paneLine struct {
	head  bool // the entry's breadcrumb header
	e     int
	b     *core.Block
	depth int
}

// paneID names a block's text in the stack, as linkText knows texts.
type paneID struct {
	e int
	b *core.Block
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
			a.pane = append(a.pane[:i], a.pane[i+1:]...)
			break
		}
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

// paneLines flattens the stack: each entry's header, then its blocks
// (open ones' children too), depth from the entry's top.
func (a *app) paneLines() []paneLine {
	var out []paneLine
	for i, e := range a.pane {
		out = append(out, paneLine{head: true, e: i})
		var walk func(bs []*core.Block, d int)
		walk = func(bs []*core.Block, d int) {
			for _, b := range bs {
				out = append(out, paneLine{e: i, b: b, depth: d})
				if !b.Collapsed {
					walk(b.Children, d+1)
				}
			}
		}
		if b := e.block(); b != nil {
			walk([]*core.Block{b}, 0)
		} else if e.path == nil {
			var top []*core.Block
			for _, b := range e.p.doc.Blocks {
				if !b.Pre {
					top = append(top, b)
				}
			}
			walk(top, 0)
		}
	}
	return out
}

// paneView draws the stack, when it holds anything.
func (a *app) paneView(c *ui.Context, winW float32) {
	th := a.th
	if a.paneShut != nil {
		for i := range a.pane {
			if &a.pane[i] == a.paneShut {
				a.pane = append(a.pane[:i:i], a.pane[i+1:]...)
				break
			}
		}
		a.paneShut = nil
	}
	if len(a.pane) == 0 {
		return
	}
	a.paneW = max(paneMinW, min(a.paneW, winW-240-360)) // the note keeps 360
	lines := a.paneLines()
	tr := ui.ElementTransition{Width: true, Duration: 200 * time.Millisecond, Ease: ui.EaseInOut,
		Enter: &ui.Motion{Collapse: true}, Exit: &ui.Motion{Collapse: true}}
	if a.paneDrag { // resizing is never animated
		tr = ui.ElementTransition{Duration: -1}
	}
	box := ui.Row(c.Key("pane")).Width(a.paneW).Shrink(0).AlignItems(ui.Stretch).Background(th.surface).
		Shadow(-6, 0, 12, 0, th.noteShadow).Label("Right sidebar").Transition(tr)
	if th.dark {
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
		ui.List(c, &a.paneList, len(lines), func(i int) { a.paneLine(c, lines[i]) }).Grow(1).Padding(36, 0, 48, 0)
	})
}

// paneLine draws one row of the stack.
func (a *app) paneLine(c *ui.Context, l paneLine) {
	th := a.th
	e := a.pane[l.e]
	if l.head { // a 12px text3 breadcrumb, a close button on hover
		row := ui.Row(c.Key(paneID{l.e, nil})).Padding(pick(l.e == 0, float32(0), 24), 16, 8, 18).Gap(8).AlignItems(ui.Center)
		hovered := row.Hovered()
		row.Children(func() {
			crumb := e.p.name
			if b := e.block(); b != nil {
				crumb += "  ›  " + plainRuns(propRuns(firstLine(b.Content), th, a.g.resolve))
			}
			t := ui.Text(c, crumb).FontSize(12).LineHeight(1.3).TextColor(pick(hovered, th.text2, th.text3)).
				NoWrap().Ellipsis("…").Grow(1).Cursor(ui.CursorPointer)
			if t.Clicked() { // opens it in the note
				a.goTo = &place{p: e.p, zoom: e.path}
				c.Invalidate()
			}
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
				a.paneShut = &a.pane[l.e]
				c.Invalidate()
			}
		})
		return
	}
	b := l.b
	const fs, lh = 14, 21
	ui.Row(c.Key(paneID{l.e, b})).Padding(0, 16, 6, float32(18+24*l.depth)).AlignItems(ui.Start).Children(func() {
		ringed := b.Collapsed && len(b.Children) > 0
		dot := ui.Box(c.Key("bullet")).Size(bulletW, lh).Shrink(0).Draw(func(p *ui.Painter, rc ui.Rect) {
			cx, cy := rc.X+bulletW/2, rc.Y+lh/2
			if ringed {
				p.Fill(ui.Rect{X: cx - 4.5, Y: cy - 4.5, W: 9, H: 9}, th.divider, 4.5)
			}
			p.Fill(ui.Rect{X: cx - 3, Y: cy - 3, W: 6, H: 6}, th.text3, 3)
		})
		_ = dot
		ui.Box(c).Width(bulletGap).Shrink(0)
		ui.Column(c.Key("body")).Grow(1).Children(func() {
			if m := marker(b.Content); m != "" {
				ui.Text(c, m).Font(fontMono).FontSize(11).TextColor(th.text3)
			}
			_, at, clicked := a.linkText(c, "text", paneID{l.e, b}, restRuns(b.Content, th, a.g.resolve), fs, lh/fs)
			if clicked { // edits it in the note
				a.goTo = &place{p: e.p, focus: e.p.doc.PathOf(b), caret: at}
				c.Invalidate()
			}
			for _, i := range shownProps(b) {
				kv := b.Properties[i]
				ui.Row(c.Key([2]any{"prop", i})).Gap(8).Children(func() {
					ui.Text(c, kv[0]).FontSize(12).LineHeight(1.3).TextColor(th.text3)
					ui.RichText(c, spansOf(propRuns(kv[1], th, a.g.resolve))...).FontSize(12).LineHeight(1.3)
				})
			}
		})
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
