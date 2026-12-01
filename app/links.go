package main

import (
	"unicode/utf16"

	"github.com/egoist/mygo/ui"
)

// hoverLink is the link under the pointer as last drawn: the text it is
// in (by id) and the run.
type hoverLink struct {
	id  any
	run int
	in  *sheet // the same text can be in the note and the sidebar
}

// linkText draws runs as rich text in which links open: under the pointer
// a link is underlined and the pointer is a hand; a click on it, with or
// without Cmd, opens its page (or, for a block reference, its block).
// Each text is known by id across frames. It reports a click anywhere
// else and where: the source offset nearest the point.
func (a *app) linkText(c *ui.Context, key, id any, runs []run, size, lh float32) (el ui.Element, src int, clicked bool) {
	drawn := -1
	if a.hover.id == id && a.hover.in == a.sheet {
		drawn = a.hover.run
	}
	if drawn >= 0 && drawn < len(runs) {
		t := runs[drawn].target
		over := func(k int) { // a link darkens under the pointer (DESIGN.md section 0)
			runs[k].span.Underline = true
			if runs[k].kind == tokLink || runs[k].kind == tokAgent {
				runs[k].span.Color = a.th.linkHover
			}
		}
		for k := drawn; k >= 0 && runs[k].target == t; k-- {
			over(k)
		}
		for k := drawn + 1; k < len(runs) && runs[k].target == t; k++ {
			over(k)
		}
	}
	el = ui.RichText(c.Key(key), spansOf(runs)...).Font(fontText).FontSize(size).LineHeight(lh)
	a.codeRims(el, runs, size, lh)
	hit := textHit{run: -1}
	if x, y, over := el.PointerPosition(); over {
		hit = hitRuns(runs, size, lh, el.Bounds().W, x, y)
		a.hover = hoverLink{id, hit.run, a.sheet}
	} else if a.hover.id == id && a.hover.in == a.sheet {
		a.hover = hoverLink{}
	}
	if hit.run != drawn {
		c.Invalidate() // draw the underline where the pointer is now
	}
	el.Cursor(pick(hit.run >= 0, ui.CursorPointer, ui.CursorText))
	if el.Clicked() {
		if a.dragged { // the end of a drag choosing blocks
			a.dragged = false
			return el, 0, false
		}
		if hit.run >= 0 {
			if el.ClickModifiers()&ui.Shift != 0 && hit.kind != tokAgent { // beside the note
				a.openBeside(hit.target, hit.kind)
				c.Invalidate()
			} else {
				a.follow(c, hit.target, hit.kind)
			}
			return el, 0, false
		}
		return el, hit.src, true
	}
	return el, 0, false
}

// codeRims draws the rim of each code chip in runs (DESIGN.md 0.12), over
// the chip MyGo fills behind the span, which has no border of its own: in
// the same place, from the span's glyphs, padded as MyGo pads it.
func (a *app) codeRims(el ui.Element, runs []run, size, lh float32) {
	var code []ui.TextInputRange
	n := 0
	for _, r := range runs {
		k := len(utf16.Encode([]rune(r.span.Text)))
		if r.kind == tokCode && r.span.Background.A > 0 && k > 0 {
			code = append(code, ui.TextInputRange{Start: n, End: n + k})
		}
		n += k
	}
	if len(code) == 0 {
		return
	}
	rim := a.th.codeRim
	spans := spansOf(runs)
	el.DrawOver(func(p *ui.Painter, r ui.Rect) {
		f := textFont(size, wt(400))
		f.LineHeight = lh
		l := ui.ShapeRichText(spans, f, r.W)
		lines := l.Lines()
		for _, cr := range code {
			for _, ln := range lines {
				s, e := max(cr.Start, ln.Start), min(cr.End, ln.End)
				if s >= e {
					continue
				}
				for _, g := range l.SelectionRects(ui.TextInputRange{Start: s, End: e}) {
					if g.W <= 0 {
						continue
					}
					const px = 3 // the chip's PaddingX
					top := ln.Rect.Y + ln.Baseline - size*0.98
					if ln.Baseline > ln.Rect.H { // a baseline from the layout's top
						top = ln.Baseline - size*0.98
					}
					p.Stroke(ui.Rect{X: r.X + g.X - px, Y: r.Y + top, W: g.W + 2*px, H: size * 1.32}, rim, 3, 1)
				}
			}
		}
	})
}

// follow opens what a link names, next frame (a click comes while rows
// are being built): the page, made empty and without a file if there is
// none, or the block a reference names, zoomed in on its page.
func (a *app) follow(c *ui.Context, target string, kind tokKind) {
	if kind == tokAgent && a.daily != nil {
		profile, ok := a.daily.agentByHandle(target)
		if !ok {
			return
		}
		page, err := a.agentNote(profile)
		if err != nil {
			a.notice = err.Error()
			return
		}
		a.goTo = &place{p: page}
	} else if kind == tokBlockRef {
		p, b := a.g.block(target)
		if b == nil {
			a.notice = "No block has the id " + target + "."
			return
		}
		a.goTo = &place{p: p, zoom: p.doc.PathOf(b)}
	} else if kind == tokTag {
		to := a.supertagPlace(target)
		a.goTo = &to
	} else {
		a.goTo = &place{p: a.g.page(target)}
	}
	if c != nil {
		c.Invalidate()
	}
}

// fileList is the pages with files, as the sidebar lists them, sorted
// again only when a page gets or loses its file.
func (a *app) fileList() []*pageState {
	if a.files == nil || a.filesGen != a.g.filesGen {
		a.files, a.filesGen = a.g.files(), a.g.filesGen
	}
	return a.files
}

// writeError is the last failed write of the page shown or edited.
func (a *app) writeError() error {
	for _, p := range []*pageState{a.shown, a.cur} {
		if p != nil && p.st != nil {
			if err := p.st.lastWriteError(); err != nil {
				return err
			}
		}
	}
	return nil
}
