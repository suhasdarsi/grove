package main

import (
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Motion, DESIGN.md section 6. Typing, the caret, a task's color,
// resizing and scrolling are never animated: only the transitions below
// are set, and the rows' only while a block under them opens or closes.
const (
	collapseFor = 150 * time.Millisecond // height, ease-out
	fadeFor     = 100 * time.Millisecond // the rows' fade
)

// Each names Colors: a Transition naming nothing animates position and
// size too, and the page's height changes as blocks are typed, the
// autocomplete moves with the caret; those follow at once.
var (
	// Opening a page: the content column fades in. The page left goes at
	// once: an Exit would keep a live copy of it, its editor included,
	// under the new one for 120ms, and a click or typing then could land
	// in the copy.
	pageMotion = ui.ElementTransition{Duration: 120 * time.Millisecond, Ease: ui.EaseOut, Colors: true,
		Enter: &ui.Motion{}}
	// A popover, the autocomplete, the palette: in over 120ms from 0.98
	// with a fade, out with an 80ms fade and no scale.
	popMotion = ui.ElementTransition{Duration: 120 * time.Millisecond, Ease: ui.EaseOut, ExitDuration: 80 * time.Millisecond, Colors: true,
		Enter: &ui.Motion{Scale: 0.98}, Exit: &ui.Motion{}}
	// Keep interactive surfaces stationary. A partial fade leaves text
	// readable even when navigating quickly between views.
	surfaceMotion = ui.ElementTransition{Duration: 140 * time.Millisecond, Ease: ui.EaseOut, Colors: true, Enter: &ui.Motion{Opacity: .62}}
	drawerMotion  = ui.ElementTransition{Duration: 160 * time.Millisecond, Ease: ui.EaseOut, Colors: true, Enter: &ui.Motion{X: -14, Opacity: .6}}
	menuMotion    = ui.ElementTransition{Duration: 110 * time.Millisecond, Ease: ui.EaseOut, Colors: true, Enter: &ui.Motion{Y: -3, Opacity: .65, Flip: true}}
	// Row and bullet hover.
	hoverMotion = ui.ElementTransition{Duration: 80 * time.Millisecond, Ease: ui.EaseOut, Colors: true}
)

// Shrink only the glyph while held, leaving its full hit area in place.
func pressIcon(button, glyph ui.Element) {
	scale := button.AnimateWith("press", pick[float32](button.Pressed(), .87, 1), 85*time.Millisecond, ui.EaseOut)
	glyph.Scale(scale, scale)
}

func slideControl(el ui.Element, on bool) float32 {
	return el.AnimateWith("slide", pick[float32](on, 1, 0), 145*time.Millisecond, ui.EaseOut)
}

// A short accent on the selected row makes location independent of
// the contrast between the sidebar and the selection wash.
func (th *theme) navigationMark(row ui.Element, selected bool) {
	progress := row.AnimateWith("navigation mark", pick[float32](selected, 1, 0), 125*time.Millisecond, ui.EaseOut)
	if progress > 0 {
		row.Draw(func(p *ui.Painter, r ui.Rect) {
			h := min(16, r.H-8) * progress
			p.Fill(ui.Rect{X: r.X, Y: r.Y + (r.H-h)/2, W: 2, H: h}, th.accent.Alpha(progress), 1.5)
		})
	}
}

// Collapse and expand are animated here, not with a Transition: MyGo's
// virtual list lays its rows out at their end height and drops the copies
// of rows that leave. A closing block keeps its rows for 150ms, each
// clipped to a shrinking height and fading; the toggle goes through core
// at the end. An opening block's rows grow from nothing and fade in.
type rowAnim struct {
	start   time.Time
	closing bool
	h       float32 // the row's height: last drawn, or a guess
}

type toggle struct {
	p       *pageState
	b       *core.Block
	at      time.Time
	carried bool
}

// toggleLater opens or closes b, animating the rows under it.
func (a *app) toggleLater(p *pageState, b *core.Block, now time.Time, carried bool) {
	if a.toggle != nil { // one still closing: finish it first
		t := a.toggle
		t.at = now
		a.runToggle(now)
	}
	if a.instantMotion {
		a.toggle = &toggle{p, b, now, carried}
		a.runToggle(now)
		return
	}
	closing := !b.Collapsed
	if a.anims == nil {
		a.anims = map[*core.Block]rowAnim{}
	}
	var walk func([]*core.Block)
	walk = func(bs []*core.Block) {
		for _, k := range bs {
			if closing && !a.drawn(k) {
				continue
			}
			a.anims[k] = rowAnim{start: now, closing: closing, h: a.rowHeight(k)}
			if !k.Collapsed {
				walk(k.Children)
			}
		}
	}
	walk(b.Children)
	at := now
	if closing {
		at = now.Add(collapseFor)
	}
	a.toggle = &toggle{p, b, at, carried}
	a.runToggle(now)
}

func (a *app) drawn(b *core.Block) bool {
	_, ok := a.boxes[b]
	return ok
}

// rowHeight is b's row as last drawn, or a guess from its lines.
func (a *app) rowHeight(b *core.Block) float32 {
	if r, ok := a.boxes[b]; ok && r.H > 0 {
		return r.H
	}
	n := 1
	for i := 0; i < len(b.Content); i++ {
		if b.Content[i] == '\n' {
			n++
		}
	}
	return float32(n)*15*1.5 + rowGap + float32(len(b.Properties))*17
}

// runToggle applies a toggle that is due.
func (a *app) runToggle(now time.Time) {
	t := a.toggle
	if t == nil || now.Before(t.at) {
		return
	}
	a.toggle = nil
	if path := t.p.doc.PathOf(t.b); path != nil {
		if a.cur != t.p && a.editing != nil {
			a.syncText(a.text)
			a.stopEditing()
		}
		a.cur = t.p
		if t.carried && len(t.b.Children) == 0 {
			a.change(func() error {
				t.b.SetCollapsed(!t.b.Collapsed)
				return nil
			})
		} else {
			a.do(core.Op{Op: "toggle_collapse", At: path})
		}
	}
}

// applyToggle, each frame: the due toggle, and the animations' end.
func (a *app) applyToggle(c *ui.Context, now time.Time) {
	a.instantMotion = c.Instant()
	if a.instantMotion {
		clear(a.anims)
		if a.toggle != nil {
			a.toggle.at = now
		}
	}
	a.runToggle(now)
	for b, an := range a.anims {
		if now.Sub(an.start) >= collapseFor {
			delete(a.anims, b)
		}
	}
	next := 16 * time.Millisecond // a frame each display refresh while moving
	if a.toggle != nil {
		next = min(next, a.toggle.at.Sub(now)) // and one just as it is due
	}
	if len(a.anims) > 0 || a.toggle != nil {
		c.After(next)
	}
}

// rowMotion clips and fades a row's list item while its block opens or
// closes.
func (a *app) rowMotion(el ui.Element, it item, now time.Time) {
	if len(a.anims) == 0 || it.kind != itemRow {
		return
	}
	an, ok := a.anims[a.rows[it.row].b]
	if !ok {
		return
	}
	d := now.Sub(an.start)
	k := ui.EaseOut(min(1, float32(d)/float32(collapseFor)))
	f := min(1, float32(d)/float32(fadeFor))
	if an.closing {
		k, f = 1-k, 1-f
	}
	el.Opacity(f).Clip()
	if an.closing {
		el.Height(an.h * k)
	} else if k < 1 {
		el.MaxHeight(an.h * k)
	}
}

// pageKey names what the note shows, so that another page fades in.
type pageKey struct {
	p       *pageState
	journal bool
	zoom    *core.Block
}
