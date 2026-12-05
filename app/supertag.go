package main

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

const (
	supertagTemplate = "Supertag fields"
	actionSupertag   = "Action Item"
)

type supertagField struct {
	name, value string
}

func readSupertagField(text string) (supertagField, bool) {
	name, value, ok := strings.Cut(text, ":")
	name = strings.TrimSpace(name)
	return supertagField{name: name, value: strings.TrimSpace(value)}, ok && name != ""
}

func templateBlock(p *pageState) *core.Block {
	if p != nil {
		for _, b := range p.doc.Blocks {
			if property(b, "supertag-template") == "true" {
				return b
			}
		}
	}
	return nil
}

// supertagFields are the fields the tag defines, with their defaults
// (core.TemplateFields).
func (a *app) supertagFields(name string) []supertagField {
	var doc *core.Document
	if p := a.g.find(name); p != nil {
		doc = p.doc
	}
	var fields []supertagField
	for _, f := range core.TemplateFields(name, doc) {
		fields = append(fields, supertagField{name: f.Name, value: f.Value})
	}
	return fields
}

// tagDefs gives the fields a tag defines, as core reads a page header.
// A frame asks for them once a cell: they are read once a frame (and
// again after any edit), from defsSeen.
func (a *app) tagDefs(tag string) []core.Field {
	if defs, ok := a.defsSeen[tag]; ok {
		return defs
	}
	var doc *core.Document
	if p := a.g.find(tag); p != nil {
		doc = p.doc
	}
	defs := core.TemplateFields(tag, doc)
	if a.defsSeen == nil {
		a.defsSeen = map[string][]core.Field{}
	}
	a.defsSeen[tag] = defs
	return defs
}

// forgetDefs drops the definitions read this frame, and counts an edit:
// it may change a definition, or a value results are arranged by.
func (a *app) forgetDefs() {
	clear(a.defsSeen)
	a.edits++
}

func supertagNames(content string, visit func(string)) {
	if strings.ContainsRune(content, '#') {
		scanTags(content, visit)
	}
}

func blockSupertagNames(b *core.Block, visit func(string)) {
	blockSupertagNamesWith(b, supertagNames, visit)
}

func blockSupertagNamesWith(b *core.Block, names func(string, func(string)), visit func(string)) {
	if strings.Contains(b.Content, "|") { // a query has one; most blocks don't
		if _, query := parseSupertagQuery(b.Content); query {
			return
		}
	}
	names(b.Content, visit)
	for _, field := range b.Properties {
		if !core.SupertagMarker(field[0]) { // as core.BlockTags
			names(field[1], visit)
		}
	}
}

func supertagSpan(text string, th *theme) ui.Span {
	return ui.Span{Text: nbsp(text), Color: th.tag, Background: th.tagBg, Radius: 5, PaddingX: 5}
}

// Materialize a newly added tag's fields in the same undo step as typing it.
func (a *app) applySupertag(name string) {
	b := a.editing
	key := strings.ToLower(name)
	if b == nil || b.Pre || a.cur.doc.PathOf(b) == nil || a.editTags[key] {
		return
	}
	if _, query := parseSupertagQuery(b.Content); query {
		return
	}
	a.editTags[key] = true
	changed := false
	for _, field := range a.supertagFields(name) {
		if child, _ := findSupertagField(b, field.name); child != nil {
			continue
		}
		for _, kv := range b.Properties {
			if kv[0] == strings.ToLower(field.name) {
				field.value = kv[1]
				break
			}
		}
		if !changed && !a.typing {
			a.pushUndo()
			a.typing = true
		}
		if err := appendSupertagField(a.cur.doc, b, field); err != nil {
			a.notice = err.Error()
			break
		}
		changed = true
	}
	if changed {
		a.touch()
	}
}

func (a *app) finishOutlineSupertags() {
	if a.editing != nil {
		defer a.use(a.editIn)()
		supertagNames(a.editing.Content, a.applySupertag)
	}
}

func (a *app) outlineSupertagField(r row) (supertagField, bool) {
	field, ok := readSupertagField(firstLine(r.b.Content))
	if r.parent == nil || !ok {
		return supertagField{}, false
	}
	if property(r.parent, "supertag-template") == "true" {
		return field, true
	}
	matched := false
	blockSupertagNames(r.parent, func(name string) {
		for _, f := range a.supertagFields(name) {
			matched = matched || strings.EqualFold(field.name, f.name)
		}
	})
	return field, matched
}

func (f supertagField) icon() string {
	switch strings.ToLower(f.name) {
	case "due", "captured":
		return "calendar"
	case "source":
		return "link"
	default:
		return "text"
	}
}

// fieldText keeps the property's name and value visually separate while
// preserving the source offsets of the underlying outline block.
func (a *app) fieldText(c *ui.Context, r row, field supertagField, fs, lh float32) {
	b := r.b
	labelWidth := min(156, max(76, a.textWidth(r.depth)*0.30))
	colon := strings.IndexByte(b.Content, ':')
	rawValue := b.Content[colon+1:]
	value := strings.TrimLeft(rawValue, " \t")
	offset := runeLen(b.Content[:colon+1]) + runeLen(rawValue) - runeLen(value)
	activate := func(at int) {
		if r.projected {
			a.openOutlineSource(c, r)
		} else {
			a.edit(b, at)
		}
	}
	// A typed field's value: its own editor (a box, the options, the
	// calendar); the label still edits the line as text.
	cell := supertagCell{p: r.p, b: r.parent, field: field.name, in: a.sheet}
	if property(r.parent, "supertag-template") == "true" {
		cell.def = true
	}
	def := a.cellDef(cell)
	typed := def.TypeOf() == core.TypeChoice || def.TypeOf() == core.TypeDate || def.TypeOf() == core.TypeCheckbox
	fieldRow := ui.Row(c.Key("field")).Grow(1).AlignItems(ui.Start).Gap(10)
	over := fieldRow.Hovered()
	fieldRow.Children(func() {
		label := ui.Text(c.Key("label"), field.name).Font(textFace).FontSize(fs).FontWeight(wt(500)).
			Width(labelWidth).Shrink(0).LineHeight(lh / fs).SingleLine().TextColor(a.th.text2).Cursor(ui.CursorText)
		if label.Clicked() {
			if !a.dragged {
				activate(offset)
			}
			a.dragged = false
		}
		if edit := a.supertagEdit; edit != nil && edit.supertagCell == cell {
			ui.Row(c.Key("value editor")).Grow(1).MinWidth(0).Children(func() { a.supertagInput(c, edit, field.name) })
			return
		}
		if typed && a.checkboxValue(c, cell, def, value, field.name) {
			return
		}
		runs := restRuns(value, a.th, a.g.resolve, a.g.supertagName)
		if strings.TrimSpace(value) == "" { // nothing at rest; the placeholder under the pointer
			runs = []run{{span: ui.Span{Text: pick(over, "Empty", ""), Color: a.th.text3}}}
		}
		text, at, clicked := a.linkText(c, "value", occurrence(b, r.projected), runs, textFace, fs, lh/fs)
		text.Grow(1)
		a.unfitMark(c, def, value)
		if typed && clicked {
			if _, fits := def.Fit(value, a.g.dateFmt); fits {
				a.openCell(c, cell, def, value, text.Bounds())
				return
			}
		}
		if !r.projected {
			drag := text
			if _, _, ok := label.Dragged(); ok {
				drag = label
			}
			a.dragSelect(drag, b)
		}
		if clicked {
			activate(offset + at)
		}
	})
}
