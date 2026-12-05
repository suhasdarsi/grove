package main

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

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
	line := headingFieldRow(c).PaddingX(a.gut)
	a.boxes[r.b] = line.Bounds()
	if chosen {
		line.Background(a.th.selection)
	}
	line.Children(func() {
		label := a.headingFieldLabel(c, cell.field).Cursor(ui.CursorText)
		a.dragSelect(label, r.b)
		if label.Clicked() {
			if !a.dragged {
				a.edit(r.b, runeLen(r.b.Content))
			}
			a.dragged = false
		}
		a.headingFieldValue(c, cell, field.Value)
	})
}
