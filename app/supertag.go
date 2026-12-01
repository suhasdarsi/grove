package main

import (
	"slices"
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
	add := func(f supertagField) {
		for _, old := range fields {
			if strings.EqualFold(old.name, f.name) {
				return
			}
		}
		fields = append(fields, f)
	}
	addTemplate := func(name string) {
		if template := templateBlock(a.g.find(name)); template != nil {
			for _, row := range template.Children {
				if field, ok := readSupertagField(firstLine(row.Content)); ok {
					add(field)
				}
			}
		}
	}
	addTemplate(name)
	if kind := agentItemTag(name); kind.tag != "" {
		addTemplate(kind.tag)
		addTemplate(kind.legacy)
	}
	if strings.EqualFold(name, actionSupertag) {
		for _, name := range []string{"Due", "Captured", "Source"} {
			add(supertagField{name: name})
		}
	}
	if agentItemTag(name).tag != "" {
		add(supertagField{name: agentField})
	}
	return fields
}

func supertagNames(content string, visit func(string)) {
	if strings.ContainsRune(content, '#') {
		for _, token := range tokenize(content) {
			if token.kind == tokTag && token.target != "" {
				visit(token.target)
			}
		}
	}
}

func blockSupertagNames(b *core.Block, visit func(string)) {
	if isSupertagQuerySource(b.Content) {
		return
	}
	supertagNames(b.Content, visit)
	for _, field := range b.Properties {
		supertagNames(field[1], visit)
	}
}

func supertagSpan(text string, th *theme) ui.Span {
	background := pick(th.dark, ui.Hex("#26392F"), ui.Hex("#D9E5D9"))
	return ui.Span{Text: text, Color: th.tag, Weight: 500, Background: background, Radius: 5, PaddingX: 5}
}

const supertagColorProperty = "supertag-color"

// supertagColor is the palette name saved on p's definition, or "" for the
// default green (an unknown name reads as the default).
func supertagColor(p *pageState) string {
	template := templateBlock(p)
	if template == nil {
		return ""
	}
	name := strings.ToLower(strings.TrimSpace(property(template, supertagColorProperty)))
	if !slices.Contains(tagPalette, name) {
		return ""
	}
	return name
}

func (g *graph) supertagChip(name string, th *theme) ui.Span {
	name = g.supertagName(name)
	span := supertagSpan("#"+name, th)
	if color, ok := th.tagColors[supertagColor(g.find(name))]; ok {
		span.Color, span.Background = color.fg, color.bg
	}
	return span
}

func addActionSupertag(text string) string { return addSupertag(text, actionSupertag) }

func addSupertag(text, tag string) string {
	tagged := false
	supertagNames(text, func(name string) { tagged = tagged || strings.EqualFold(name, tag) })
	if tagged {
		return text
	}
	line, rest, multiline := strings.Cut(text, "\n")
	line = strings.TrimRight(line, " \t") + " #[[" + tag + "]]"
	if multiline {
		line += "\n" + rest
	}
	return line
}

// Materialize a newly added tag's fields in the same undo step as typing it.
func (a *app) applySupertag(name string) {
	b := a.editing
	key := strings.ToLower(name)
	if b == nil || b.Pre || a.cur.doc.PathOf(b) == nil || a.editTags[key] {
		return
	}
	if isSupertagQuerySource(b.Content) {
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
	ui.Row(c.Key("field")).Grow(1).AlignItems(ui.Start).Gap(10).Children(func() {
		label := ui.Text(c.Key("label"), field.name).Font(fontText).FontSize(fs).FontWeight(wt(500)).
			Width(labelWidth).Shrink(0).LineHeight(lh / fs).SingleLine().TextColor(a.th.text2).Cursor(ui.CursorText)
		if label.Clicked() {
			if !a.dragged {
				activate(offset)
			}
			a.dragged = false
		}
		runs := restRuns(value, a.th, a.g.resolve, a.g.supertagChip)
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
