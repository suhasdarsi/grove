package main

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

const zoomNoteGap = 16

// A block with a field template opens as a note. Plain tags and tasks
// still annotate ordinary outline branches.
func (a *app) isSupertagNote(b *core.Block) bool {
	if b.Marker != nil {
		return false
	}
	// PageRefs already includes tags. Skip parsing the text on rows
	// that don't reference a supertag with a field template.
	for _, ref := range b.PageRefs {
		if a.hasNoteFields(ref) {
			for _, tag := range core.BlockTags(b) {
				if a.hasNoteFields(tag) {
					return true
				}
			}
			break
		}
	}
	return false
}

func (a *app) hasNoteFields(name string) bool {
	return !strings.EqualFold(name, actionSupertag) && len(a.viewFields(name)) > 0
}

// Outline edits use the same neighbor rules as a folded branch without
// storing a collapsed property on the note.
func (a *app) withNoteFolded(b *core.Block, fn func() error) error {
	if b == a.zoom || b.Collapsed || !a.isSupertagNote(b) {
		return fn()
	}
	b.Collapsed = true
	defer func() { b.Collapsed = false }()
	return fn()
}

// emptyZoomNote is a focusable writing target, without a stored blank
// block until the user starts writing.
func (a *app) emptyZoomNote(c *ui.Context, p *pageState) {
	prompt := ui.Row(c).Padding(zoomNoteGap, a.gut, 0, a.gut).Gap(bulletGap).AlignItems(ui.Center).
		Cursor(ui.CursorText).Role(ui.RoleButton).Focusable().Label("Start writing")
	prompt.Children(func() {
		ui.Box(c.Key("bullet")).Size(bulletW, tsBody.line).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
			drawOutlineDot(p, r.X+r.W/2, r.Y+r.H/2, a.th.bullet)
		})
		tsBody.on(ui.Text(c, "Start writing")).TextColor(a.th.text2)
	})
	if prompt.Clicked() || prompt.Shortcut(0, ui.KeyEnter) || prompt.Shortcut(0, ui.KeySpace) {
		a.startZoomNote(p)
		c.Invalidate()
	}
}

func drawOutlineDot(p *ui.Painter, x, y float32, color ui.Color) {
	d := look.bulletD
	p.Fill(ui.Rect{X: x - d/2, Y: y - d/2, W: d, H: d}, color, d/2)
}

func (a *app) startZoomNote(p *pageState) {
	a.finishSupertagEdit(true)
	a.cur = p
	var note *core.Block
	if a.change(func() error {
		note = core.AppendBlock(p.doc, a.zoom, "")
		return nil
	}) {
		a.flatten()
		a.edit(note, 0)
	}
}

// zoomTagRuns moves the title's rendered tag tokens into chips. The
// remaining runs still point into the original text for caret placement.
func zoomTagRuns(b *core.Block, runs []run) ([]run, []string) {
	if core.IsTemplate(b) || core.IsQuery(b.Content) {
		return runs, nil
	}
	kept := runs[:0]
	titleEnd := runeLen(firstLine(b.Content))
	var tags []string
	seen := map[string]bool{}
	for _, r := range runs {
		if r.kind != tokTag || r.target == "" || r.src1 > titleEnd {
			kept = append(kept, r)
			continue
		}
		key := strings.ToLower(r.target)
		if !seen[key] {
			seen[key] = true
			tags = append(tags, r.target)
		}
	}
	if len(tags) == 0 {
		return runs, nil
	}
	for len(kept) > 0 && kept[0].kind == tokPlain {
		r := &kept[0]
		trim := strings.TrimLeft(r.span.Text, " \t")
		r.src0 += runeLen(r.span.Text) - runeLen(trim)
		r.span.Text = trim
		if trim != "" {
			break
		}
		kept = kept[1:]
	}
	for len(kept) > 0 && kept[len(kept)-1].kind == tokPlain {
		r := &kept[len(kept)-1]
		trim := strings.TrimRight(r.span.Text, " \t")
		r.src1 -= runeLen(r.span.Text) - runeLen(trim)
		r.span.Text = trim
		if trim != "" {
			break
		}
		kept = kept[:len(kept)-1]
	}
	return kept, tags
}

// zoomFields finds the direct children that can use the compact field
// editor. A duplicate, continuation, property or subtree needs the full
// outline row so all of its source remains accessible.
func (a *app) zoomFields(b *core.Block) map[*core.Block]string {
	defined := map[string]string{}
	for _, tag := range core.BlockTags(b) {
		for _, field := range a.tagDefs(tag) {
			key := strings.ToLower(field.Name)
			if _, exists := defined[key]; !exists {
				defined[key] = field.Name
			}
		}
	}
	if len(defined) == 0 {
		return nil
	}
	found := map[string]*core.Block{}
	fields := map[*core.Block]string{}
	for _, child := range b.Children {
		field, ok := core.ReadField(firstLine(child.Content))
		key := strings.ToLower(field.Name)
		name := defined[key]
		if !ok || name == "" {
			continue
		}
		if prior, duplicate := found[key]; duplicate {
			delete(fields, prior)
			continue
		}
		found[key] = child
		if len(child.Children) == 0 && len(child.Properties) == 0 && !strings.ContainsRune(child.Content, '\n') {
			fields[child] = name
		}
	}
	return fields
}

func (a *app) zoomFieldRow(c *ui.Context, r row, chosen bool) {
	cell := supertagCell{p: r.p, b: r.parent, field: r.zoomField, in: a.sheet}
	field, _ := core.ReadField(r.b.Content) // already classified by zoomFields
	line := a.headingFieldRow(c).PaddingX(a.gut)
	a.boxes[r.b] = line.Bounds()
	if chosen {
		line.Background(a.th.selection)
	}
	line.Children(func() {
		def := a.cellDef(cell)
		label := a.headingFieldLabel(c, cell.field, def.TypeOf(), tsBody).Cursor(ui.CursorText)
		a.dragSelect(label, r.b)
		if label.Clicked() {
			if !a.dragged {
				a.edit(r.b, runeLen(r.b.Content))
			}
			a.dragged = false
		}
		a.headingFieldValue(c, cell, def, field.Value)
	})
}
