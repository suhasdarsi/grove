package main

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

const (
	supertagTemplate = "Supertag fields"
	actionSupertag   = "Action Item"
	actionTagSuffix  = " #[[" + actionSupertag + "]]"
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

func (a *app) supertagFields(name string) []supertagField {
	var fields []supertagField
	if template := templateBlock(a.g.find(name)); template != nil {
		for _, row := range template.Children {
			if field, ok := readSupertagField(firstLine(row.Content)); ok {
				fields = append(fields, field)
			}
		}
	}
	if strings.EqualFold(name, actionSupertag) {
		fields = append(fields, supertagField{name: "Due"}, supertagField{name: "Captured"}, supertagField{name: "Source"})
	}
	return fields
}

func supertagNames(content string, visit func(string)) {
	if strings.ContainsRune(content, '#') {
		for _, token := range tokenize(content) {
			if token.kind == tokTag {
				visit(token.target)
			}
		}
	}
}

func supertagSpan(text string, th *theme) ui.Span {
	background := pick(th.dark, ui.Hex("#26392F"), ui.Hex("#D9E5D9"))
	return ui.Span{Text: text, Color: th.tag, Weight: 500, Background: background, Radius: 5, PaddingX: 5}
}

func addActionSupertag(text string) string {
	tagged := false
	supertagNames(text, func(name string) { tagged = tagged || strings.EqualFold(name, actionSupertag) })
	if tagged {
		return text
	}
	line, rest, multiline := strings.Cut(text, "\n")
	line = strings.TrimRight(line, " \t") + actionTagSuffix
	if multiline {
		line += "\n" + rest
	}
	return line
}

// Materialize the chosen template in the same undo step as typing the tag.
func (a *app) applySupertag(name string) {
	b := a.editing
	if b == nil || b.Pre {
		return
	}
	fields := a.supertagFields(name)
	if len(fields) == 0 {
		return
	}
	existing := make(map[string]bool, len(b.Children))
	changed := false
	for _, child := range b.Children {
		if field, ok := readSupertagField(firstLine(child.Content)); ok {
			existing[strings.ToLower(field.name)] = true
		}
	}
	for _, field := range fields {
		key := strings.ToLower(field.name)
		if !existing[key] {
			if !changed && !a.typing {
				a.pushUndo()
				a.typing = true
			}
			if field.value == "" && strings.EqualFold(name, actionSupertag) {
				field.value = property(b, key)
			}
			core.AppendBlock(a.cur.doc, b, field.name+": "+field.value)
			existing[key] = true
			changed = true
		}
	}
	if changed {
		a.touch()
	}
}

func (a *app) configureSupertag(p *pageState) {
	a.stopEditing()
	a.cur = p
	template := templateBlock(p)
	if template == nil || len(template.Children) == 0 {
		if !a.change(func() error {
			if template == nil {
				template = core.AppendBlock(p.doc, nil, supertagTemplate, [2]string{"supertag-template", "true"})
			}
			core.AppendBlock(p.doc, template, "")
			return nil
		}) {
			return
		}
	}
	a.zoomTo(template)
	field := template.Children[0]
	a.edit(field, runeLen(field.Content))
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
	supertagNames(r.parent.Content, func(name string) {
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
	ui.Row(c.Key("field")).Grow(1).AlignItems(ui.Start).Gap(10).Children(func() {
		label := ui.Text(c.Key("label"), field.name).Font(fontText).FontSize(fs).FontWeight(wt(500)).
			Width(labelWidth).Shrink(0).LineHeight(lh / fs).SingleLine().TextColor(a.th.text2).Cursor(ui.CursorText)
		if label.Clicked() {
			if !a.dragged {
				activate(offset)
			}
			a.dragged = false
		}
		runs := restRuns(value, a.th, a.g.resolve)
		if strings.TrimSpace(value) == "" {
			runs = []run{{span: ui.Span{Text: "Empty", Color: a.th.text2}}}
		}
		text, at, clicked := a.linkText(c, "value", occurrence(b, r.projected), runs, fs, lh/fs)
		text.Grow(1)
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
