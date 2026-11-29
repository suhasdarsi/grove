package main

import "github.com/egoist/mygo/ui"

// hoverLink is the link under the pointer as last drawn: the text it is
// in (by id) and the run.
type hoverLink struct {
	id  any
	run int
}

// linkText draws runs as rich text in which links open: under the pointer
// a link is underlined and the pointer is a hand; a click on it, with or
// without Cmd, opens its page (or, for a block reference, its block).
// Each text is known by id across frames. It reports a click anywhere
// else and where: the source offset nearest the point.
func (a *app) linkText(c *ui.Context, key, id any, runs []run, size, lh float32) (el ui.Element, src int, clicked bool) {
	drawn := -1
	if a.hover.id == id {
		drawn = a.hover.run
	}
	if drawn >= 0 && drawn < len(runs) {
		t := runs[drawn].target
		over := func(k int) { // a link darkens under the pointer (DESIGN.md section 0)
			runs[k].span.Underline = true
			if runs[k].kind == tokLink {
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
	hit := textHit{run: -1}
	if x, y, over := el.PointerPosition(); over {
		hit = hitRuns(runs, size, lh, el.Bounds().W, x, y)
		a.hover = hoverLink{id, hit.run}
	} else if a.hover.id == id {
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
			if el.ClickModifiers()&ui.Shift != 0 { // beside the note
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

// follow opens what a link names, next frame (a click comes while rows
// are being built): the page, made empty and without a file if there is
// none, or the block a reference names, zoomed in on its page.
func (a *app) follow(c *ui.Context, target string, kind tokKind) {
	if kind == tokBlockRef {
		p, b := a.g.block(target)
		if b == nil {
			a.notice = "No block has the id " + target + "."
			return
		}
		a.goTo = &place{p: p, zoom: p.doc.PathOf(b)}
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
