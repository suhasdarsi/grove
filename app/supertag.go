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

func templateBlock(p *pageState) *core.Block {
	if p != nil {
		for _, b := range p.doc.Blocks {
			if core.IsTemplate(b) {
				return b
			}
		}
	}
	return nil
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

// tagLook is a tag's colour as every view draws it: its ink and the quiet
// tint behind a pill, from the tag's own colour (the sidebar's # and a
// pill, the All pages row and the editor all agree). The app sets it each
// frame (bindTagLook); nil, or a tag it does not know, is the theme's tag
// colour.
var tagLook func(name string) (ink, fill ui.Color, ok bool)

func (th *theme) tagFill(ink ui.Color) ui.Color {
	return ink.Alpha(pick[float32](th.dark, 0.16, 0.12))
}

// bindTagLook makes tagLook this frame's: a tag's colour name (its page's,
// else the one its name gives) in the theme's shade. Memoized for the frame.
func (a *app) bindTagLook() {
	th := a.th
	seen := map[string][3]ui.Color{}
	tagLook = func(name string) (ui.Color, ui.Color, bool) {
		key := strings.ToLower(name)
		if v, ok := seen[key]; ok {
			return v[0], v[1], v[2].A != 0
		}
		col := a.tagColorName(name)
		if col == core.NoColor { // no colour: the sidebar's quiet ink, on the quiet fill
			seen[key] = [3]ui.Color{th.text2, th.hover, {A: 255}}
			return th.text2, th.hover, true
		}
		ink := a.hueOf(col, th.text2)
		fill := th.tagFill(ink)
		seen[key] = [3]ui.Color{ink, fill, {A: 255}}
		return ink, fill, true
	}
}

// tagColors is the ink and fill of the pill of tag name.
func tagColors(name string, th *theme) (ink, fill ui.Color) {
	if tagLook != nil {
		if i, f, ok := tagLook(name); ok {
			return i, f
		}
	}
	return th.tag, th.tagBg
}

func supertagSpan(text string, th *theme) ui.Span {
	name := strings.TrimPrefix(strings.ReplaceAll(text, "\u00a0", " "), "#")
	ink, fill := tagColors(name, th)
	return ui.Span{Text: nbsp(text), Color: ink, Background: fill, Radius: 5, PaddingX: 5}
}

// Materialize a newly added tag's fields in the same undo step as typing it.
func (a *app) applySupertag(name string) {
	b := a.editing
	key := strings.ToLower(name)
	if b == nil || b.Pre || a.cur.doc.PathOf(b) == nil || a.editTags[key] || a.pickerType(name) {
		return
	}
	if _, query := parseSupertagQuery(b.Content); query {
		return
	}
	a.editTags[key] = true
	changed := false
	for _, field := range a.tagDefs(name) {
		if field.Type == core.TypeRollup {
			continue
		}
		if child, _ := findSupertagField(b, field.Name); child != nil {
			continue
		}
		for _, kv := range b.Properties {
			if kv[0] == strings.ToLower(field.Name) {
				field.Value = kv[1]
				break
			}
		}
		if !changed && !a.typing {
			a.pushUndo()
			a.typing = true
		}
		if err := core.AppendField(a.cur.doc, b, field); err != nil {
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
		a.finishTypeHashtags()
		supertagNames(a.editing.Content, a.applySupertag)
	}
}

func (a *app) outlineSupertagField(r row) (core.Field, bool) {
	field, ok := core.ReadField(firstLine(r.b.Content))
	if r.parent == nil || !ok {
		return core.Field{}, false
	}
	if core.IsTemplate(r.parent) {
		return field, true
	}
	matched := false
	blockSupertagNames(r.parent, func(name string) {
		for _, f := range a.tagDefs(name) {
			matched = matched || strings.EqualFold(field.Name, f.Name)
		}
	})
	return field, matched
}

func fieldIcon(f core.Field) string {
	switch strings.ToLower(f.Name) {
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
func (a *app) fieldText(c *ui.Context, r row, field core.Field, fs, lh float32) {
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
	cell := supertagCell{p: r.p, b: r.parent, field: field.Name, in: a.sheet}
	if core.IsTemplate(r.parent) {
		cell.def = true
	}
	def := a.cellDef(cell)
	typed := core.HasOptions(def.TypeOf()) || def.TypeOf() == core.TypeDate || def.TypeOf() == core.TypeCheckbox
	fieldRow := ui.Row(c.Key("field")).Grow(1).AlignItems(ui.Start).Gap(10)
	fieldRow.Children(func() {
		label := ui.Text(c.Key("label"), field.Name).Font(uiFace).FontSize(fs).FontWeight(wt(500)).
			Width(labelWidth).Shrink(0).LineHeight(lh / fs).SingleLine().TextColor(a.th.text2).Cursor(ui.CursorText)
		if label.Clicked() {
			if !a.dragged {
				activate(offset)
			}
			a.dragged = false
		}
		if def.Type == core.TypeRelation || def.Type == core.TypeRollup {
			a.propertyValue(c, cell, def, value, field.Name)
			return
		}
		if a.fieldControl(c, cell, def, value, field.Name, 0) {
			return
		}
		runs, _ := a.noteFieldRuns(def, value, true)
		text, at, clicked := a.linkText(c, "value", occurrence(b, r.projected), runs, textFace, fs, lh/fs)
		text.Grow(1)
		a.unfitMark(c, def, value)
		a.openValueButton(c, def, value)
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

// Keep source text offsets in the outline, where a click can place the caret.
func (a *app) noteFieldRuns(def core.Field, value string, outline bool) ([]run, bool) {
	if strings.TrimSpace(value) == "" {
		return []run{{span: ui.Span{Text: "Empty", Color: a.th.text3}}}, false
	}
	if t := def.TypeOf(); t == core.TypeURL || t == core.TypeEmail {
		if _, fits := def.Fit(value, a.g.dateFmt); fits {
			if !outline {
				value = strings.TrimSpace(value)
			}
			return []run{{span: ui.Span{Text: value, Color: a.th.link}}}, true
		}
	}
	if outline {
		runs := restRuns(value, a.th, a.g.resolve, a.g.supertagName)
		// Keep link and formatting hit targets intact in rich values.
		if core.HasOptions(def.TypeOf()) && len(runs) == 1 && runs[0].target == "" && runs[0].span.Text == value && runs[0].src0 == 0 {
			var out []run
			pos := 0
			for i, part := range strings.Split(value, ",") {
				if i > 0 {
					out = append(out, run{span: ui.Span{Text: ",", Color: a.th.text2}, src0: pos, src1: pos + 1})
					pos++
				}
				end := pos + runeLen(part)
				if end > pos {
					ink, fill := a.optionTint(def.OptionColor(part))
					out = append(out, run{span: ui.Span{Text: part, Color: ink, Background: fill, Radius: 4}, src0: pos, src1: end})
				}
				pos = end
			}
			return out, false
		}
		return runs, false
	}
	return propRuns(value, a.th, a.g.resolve, a.g.supertagName), false
}
