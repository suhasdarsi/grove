package main

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

// The same tile is drawn in the navigation, on a page and inside a line of text.
type objectTile struct {
	svg       *ui.SVG
	ink, fill ui.Color
}

func (a *app) tile(svg *ui.SVG, ink ui.Color) objectTile {
	return objectTile{svg, ink.Mix(a.th.text, .20), ink.Alpha(pick[float32](a.th.dark, .21, .12))}
}

func (a *app) tagTile(tag string, ink ui.Color) objectTile {
	svg := reiconSVG(a.tagIconName(tag))
	if svg == nil {
		svg = icon("hashtag")
	}
	return a.tile(svg, a.tagInk(tag, ink))
}

func (a *app) pageTile(p *pageState) objectTile {
	if p == nil || p.doc == nil {
		return objectTile{}
	}
	if p.journal() {
		return a.tile(icon("calendar-days"), a.th.text2)
	}
	if len(p.supertags) > 0 && p.doc.Pre() != nil {
		if tags := core.ReadHeader(p.doc, nil).Tags; len(tags) > 0 {
			if typ := a.pageType(tags); typ != "" {
				return a.tagTile(typ, a.th.text2)
			}
			return a.tagTile(tags[0], a.th.text2)
		}
	}
	if a.g.templates[p] {
		return a.tagTile(p.name, a.th.text2)
	}
	return objectTile{}
}

func (t objectTile) draw(p *ui.Painter, r ui.Rect) {
	size := r.H
	r.W = size
	p.Fill(r, t.fill, size*.26)
	pad := size * .16
	p.Icon(t.svg, ui.Rect{X: r.X + pad, Y: r.Y + pad, W: size - 2*pad, H: size - 2*pad}, t.ink)
}

func (t objectTile) element(c *ui.Context, size float32) ui.Element {
	return ui.Box(c).Size(size, size).Shrink(0).Draw(t.draw)
}

func (a *app) pageIcon(c *ui.Context, p *pageState, ink ui.Color) {
	if tile := a.pageTile(p); tile.svg != nil {
		tile.element(c, 19)
	} else {
		iconEl(c, "file-text", ink)
	}
}

type inlineTiles map[int]objectTile

func (tiles inlineTiles) paint(p *ui.Painter, at int, r ui.Rect) {
	if t, ok := tiles[at]; ok {
		t.draw(p, r)
	}
}

// Replace the displayed # with an object of the same character length.
// A page link gets a zero-source-length object. Hit testing uses these
// same runs, while the editor and the Markdown keep the original text.
func (a *app) mentionRuns(runs []run, size float32) ([]run, inlineTiles) {
	var out []run
	var tiles inlineTiles
	pos := 0
	for i, r := range runs {
		var tile objectTile
		switch r.kind {
		case tokTag:
			if strings.HasPrefix(r.span.Text, "#") && r.target != "" {
				tile = a.tagTile(r.target, a.th.text2)
			}
		case tokLink:
			tile = a.pageTile(a.g.find(r.target))
		}
		if tile.svg != nil {
			if out == nil {
				out = make([]run, 0, len(runs)+2)
				out = append(out, runs[:i]...)
				tiles = inlineTiles{}
			}
			tiles[pos] = tile
			side := size * 1.18
			obj := run{kind: r.kind, target: r.target, src0: r.src0, src1: r.src0, span: ui.Span{Text: "\ufffc", ObjectWidth: side + size*.3, ObjectHeight: side * .81, ObjectDescent: side * .19}}
			if r.kind == tokTag {
				obj.span.Text = "#"
				obj.src1++
				r.src0++
				r.span.Text = r.span.Text[1:]
				r.span.Background = ui.Color{}
				r.span.Radius, r.span.PaddingX, r.span.PaddingY = 0, 0, 0
			} else {
				r.span.Underline = true
			}
			r.span.Color = a.th.text
			out = append(out, obj)
			pos++
		}
		if out != nil {
			out = append(out, r)
		}
		pos += utf8.RuneCountInString(r.span.Text)
	}
	if out == nil {
		return runs, nil
	}
	return out, tiles
}

// Non-editable previews use the same objects without taking over the
// parent row's click handler.
func (a *app) mentionText(c *ui.Context, runs []run, size float32) ui.Element {
	displayed, tiles := a.mentionRuns(runs, size)
	el := ui.RichText(c, spansOf(displayed)...)
	if len(tiles) > 0 {
		el.DrawObjects(tiles.paint).Label(plainRuns(runs))
	}
	return el
}

func (a *app) tagLabel(c *ui.Context, name string, size float32) ui.Element {
	return a.mentionText(c, []run{{kind: tokTag, target: name, span: ui.Span{Text: "#" + nbsp(name)}}}, size)
}
