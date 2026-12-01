package main

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

type supertagCell struct {
	p     *pageState
	b     *core.Block // nil when adding a field to the definition
	field string
	in    *sheet // nil in tag results
}

type supertagEdit struct {
	supertagCell
	text, before string
	ref          ui.Ref
	focused      bool
	seen         bool
	done         int // Enter or blur commits, Escape cancels
}

const supertagCellPad = 4

func findSupertagField(b *core.Block, name string) (*core.Block, string) {
	for _, child := range b.Children {
		if f, ok := readSupertagField(firstLine(child.Content)); ok && strings.EqualFold(f.name, name) {
			return child, f.value
		}
	}
	return nil, ""
}

func valueOfSupertagField(b *core.Block, name string) string {
	if child, value := findSupertagField(b, name); child != nil {
		return value
	}
	return property(b, strings.ToLower(name))
}

func (a *app) tagButton(c *ui.Context, key, label string, primary bool) bool {
	b := a.button(c, key, label, primary).Role(ui.RoleButton).Focusable()
	return b.Clicked() || b.Shortcut(0, ui.KeyEnter)
}

func (a *app) startSupertagEdit(c *ui.Context, cell supertagCell, value string) {
	a.finishSupertagEdit(true)
	if a.editing != nil {
		defer a.use(a.editIn)()
		a.syncText(a.text)
		a.stopEditing()
	}
	edit := &supertagEdit{supertagCell: cell, text: value, before: value}
	a.supertagEdit = edit
	edit.ref.Focus()
	c.Invalidate()
}

func (a *app) supertagInput(c *ui.Context, edit *supertagEdit, label string) {
	th := a.th
	edit.seen = true
	input := tsUI.on(ui.TextInputBase(c.Key("input"), &edit.text).Bind(&edit.ref).Label(label)).
		Placeholder(label).TextColor(th.text).PlaceholderColor(th.text2).CaretColor(th.accent).
		SelectionColor(th.textSel).FocusRingColor(th.accent).Grow(1).MinWidth(0).
		OnTextKey(func(k ui.TextKey) bool {
			switch {
			case k.Key == ui.KeyEnter && k.Mods == 0:
				edit.text, edit.done = k.Text(), 1
			case k.Key == ui.KeyEscape && k.Mods == 0:
				edit.done = -1
			default:
				return false
			}
			return true
		})
	if input.Focused() && !edit.focused {
		input.SetTextSelection(0, runeLen(edit.text))
		edit.focused = true
	} else if !input.Focused() && edit.focused && edit.done == 0 {
		edit.done = 1
		c.Invalidate()
	}
}

func (a *app) supertagValue(c *ui.Context, cell supertagCell, value, label string) {
	if edit := a.supertagEdit; edit != nil && edit.supertagCell == cell {
		ui.Row(c.Key("value editor")).PaddingX(supertagCellPad).Grow(1).MinWidth(0).Children(func() {
			a.supertagInput(c, edit, label)
		})
		return
	}
	if cell.in == nil && cell.b != nil && strings.EqualFold(cell.field, agentField) && agentItemTarget(cell.b) != "" {
		if owner := a.queryAgent(value); owner != nil {
			a.supertagAgentCell(c, cell, owner, value)
			return
		}
	}
	th := a.th
	v := ui.Row(c.Key("value")).Label(label).Role(ui.RoleButton).Tooltip(label).Focusable().
		Cursor(ui.CursorText).Grow(1).Shrink(1).MinWidth(0).PaddingX(supertagCellPad).Radius(4)
	if v.Hovered() {
		v.Background(th.raised)
	}
	v.Children(func() {
		tsUI.on(ui.Text(c, pick(value == "", "Empty", value))).SingleLine().Shrink(1).MinWidth(0).
			TextColor(pick(value == "", th.text2, th.text))
	})
	if v.Clicked() || v.Shortcut(0, ui.KeyEnter) {
		a.startSupertagEdit(c, cell, value)
	}
}

func (a *app) supertagAgentCell(c *ui.Context, cell supertagCell, owner *pageState, value string) {
	profile, _ := a.daily.agentProfileByID(agentNoteID(owner))
	link := tsUI.on(ui.Text(c.Key("agent link"), "@"+profile.Handle)).SingleLine().Grow(1).Shrink(1).MinWidth(0).
		TextColor(a.th.link).Role(ui.RoleButton).Focusable().Label("Open agent @" + profile.Handle).
		Tooltip("Open agent @" + profile.Handle).Cursor(ui.CursorPointer)
	if link.Clicked() || link.Shortcut(0, ui.KeyEnter) {
		a.finishSupertagEdit(true)
		a.goTo = &place{p: owner}
		c.Invalidate()
	}
	edit := a.iconButton(c, "edit agent", "pencil", "Edit Agent", true).Focusable().Tooltip("Edit Agent")
	if edit.Clicked() || edit.Shortcut(0, ui.KeyEnter) || edit.Shortcut(0, ui.KeySpace) {
		a.startSupertagEdit(c, cell, value)
	}
}

func (a *app) supertagFieldAction(c *ui.Context, p *pageState, in *sheet) {
	cell := supertagCell{p: p, in: in}
	ui.Row(c.Key("add tag field")).AlignItems(ui.Center).Justify(pick(in == nil, ui.End, ui.Start)).
		Gap(8).Shrink(0).Children(func() {
		if edit := a.supertagEdit; edit != nil && edit.supertagCell == cell {
			ui.Row(c.Key("field name")).Width(pick(in == nil, float32(110), 0)).Grow(pick(in == nil, float32(0), 1)).
				MinWidth(0).Children(func() { a.supertagInput(c, edit, "Field name") })
			if in != nil && a.tagButton(c, "save field", "Add", true) {
				edit.done = 1
				c.Invalidate()
			}
		} else if in == nil {
			add := a.iconButton(c, "add field", "plus", "Add field", true).Focusable().Tooltip("Add field")
			if add.Clicked() || add.Shortcut(0, ui.KeyEnter) || add.Shortcut(0, ui.KeySpace) {
				a.startSupertagEdit(c, cell, "")
			}
		} else if a.tagButton(c, "add field", "Add field", false) {
			a.startSupertagEdit(c, cell, "")
		}
	})
}

// Commit between frames so row lists don't change while they are drawn.
func (a *app) supertagEditTick() {
	if edit := a.supertagEdit; edit != nil {
		switch {
		case edit.done != 0:
			a.finishSupertagEdit(edit.done > 0)
		case edit.focused && !edit.seen:
			a.finishSupertagEdit(true)
		default:
			edit.seen = false
		}
	}
}

func (a *app) finishSupertagEdit(save bool) {
	edit := a.supertagEdit
	if edit == nil {
		return
	}
	a.supertagEdit = nil
	if edit.done != 0 {
		save = edit.done > 0
	}
	if a.editing == nil {
		a.outline.Focus()
	}
	value := strings.TrimSpace(edit.text)
	if !save || value == edit.before {
		return
	}
	if err := a.open(edit.p); err != nil {
		a.notice = err.Error()
		return
	}
	defer a.use(&a.note)()
	if edit.field == "" {
		a.addSupertagField(edit.p, value)
		return
	}
	if edit.in != nil {
		template := templateBlock(edit.p)
		if template != edit.b || template != nil && valueOfSupertagField(template, edit.field) != edit.before {
			a.notice = "This default changed while you were editing it."
			return
		}
		a.cur = edit.p
		a.change(func() error {
			template, err := ensureSupertagTemplate(edit.p)
			if err != nil {
				return err
			}
			return setSupertagField(edit.p.doc, template, edit.field, value)
		})
		return
	}
	if edit.p.doc.PathOf(edit.b) == nil || valueOfSupertagField(edit.b, edit.field) != edit.before {
		a.notice = "This field changed while you were editing it."
		return
	}
	a.cur = edit.p
	if a.change(func() error {
		return setSupertagField(edit.p.doc, edit.b, edit.field, value)
	}) {
		a.g.reindex(edit.p)
	}
}

func setSupertagField(doc *core.Document, b *core.Block, name, value string) error {
	if child, _ := findSupertagField(b, name); child != nil {
		line, tail, multiline := strings.Cut(child.Content, "\n")
		label, _, _ := strings.Cut(line, ":")
		content := label + ":"
		if value != "" {
			content += " " + value
		}
		if multiline {
			content += "\n" + tail
		}
		return core.ApplyOps(doc, []core.Op{{Op: "set_content", At: doc.PathOf(child), Content: content}})
	}
	for i, kv := range b.Properties {
		if kv[0] == strings.ToLower(name) {
			return core.ApplyOps(doc, []core.Op{{Op: "set_property", At: doc.PathOf(b), Offset: i, Content: kv[0] + ":: " + value}})
		}
	}
	return appendSupertagField(doc, b, supertagField{name: name, value: value})
}

func appendSupertagField(doc *core.Document, parent *core.Block, field supertagField) error {
	b := core.AppendBlock(doc, parent, field.name+":")
	if field.value == "" && b.Content == field.name+":" {
		return nil
	}
	content := field.name + ":"
	if field.value != "" {
		content += " " + field.value
	}
	return core.ApplyOps(doc, []core.Op{{Op: "set_content", At: doc.PathOf(b), Content: content}})
}

func (a *app) addSupertagField(p *pageState, name string) {
	if strings.ContainsAny(name, ":\r\n") {
		a.notice = "Use a field name without colons or line breaks."
		return
	}
	for _, f := range a.supertagFields(p.name) {
		if strings.EqualFold(f.name, name) {
			a.notice = "That field already exists."
			return
		}
	}
	a.cur = p
	a.change(func() error {
		template, err := ensureSupertagTemplate(p)
		if err != nil {
			return err
		}
		return appendSupertagField(p.doc, template, supertagField{name: name})
	})
}

func ensureSupertagTemplate(p *pageState) (*core.Block, error) {
	if template := templateBlock(p); template != nil {
		return template, nil
	}
	return appendSupertagRoot(p, supertagTemplate, [2]string{"supertag-template", "true"})
}

func appendSupertagRoot(p *pageState, content string, props ...[2]string) (*core.Block, error) {
	blocks := p.doc.Blocks
	if !p.exists && len(blocks) == 1 && blocks[0].Content == "" && len(blocks[0].Properties) == 0 && len(blocks[0].Children) == 0 {
		if err := core.ApplyOps(p.doc, []core.Op{{Op: "delete", At: []int{0}}}); err != nil {
			return nil, err
		}
	}
	return core.AppendBlock(p.doc, nil, content, props...), nil
}

func (a *app) openSupertagDefinition(p *pageState) {
	a.pushPane(paneEntry{p: p, definition: true})
}

func (a *app) supertagDefinitionSheet(p *pageState) *sheet {
	for _, entry := range a.pane {
		if entry.definition && entry.p == p {
			return entry.s
		}
	}
	return nil
}

// setSupertagColor saves color, a tagPalette name, on p's definition, or
// clears it for "".
func (a *app) setSupertagColor(p *pageState, color string) {
	a.finishSupertagEdit(true)
	if a.editing != nil {
		restore := a.use(a.editIn)
		a.syncText(a.text)
		a.stopEditing()
		restore()
	}
	if err := a.open(p); err != nil {
		a.notice = err.Error()
		return
	}
	defer a.use(&a.note)()
	a.cur = p
	a.change(func() error {
		template := templateBlock(p)
		if color != "" {
			var err error
			template, err = ensureSupertagTemplate(p)
			if err != nil {
				return err
			}
		}
		if template == nil {
			return nil
		}
		i := len(template.Properties)
		for j, kv := range template.Properties {
			if kv[0] == supertagColorProperty {
				i = j
				break
			}
		}
		if color == "" && i == len(template.Properties) {
			return nil
		}
		content := pick(color != "", supertagColorProperty+":: "+color, "")
		return core.ApplyOps(p.doc, []core.Op{{Op: "set_property", At: p.doc.PathOf(template), Offset: i, Content: content}})
	})
}

func (a *app) supertagDefinition(c *ui.Context, e paneEntry) {
	th := a.th
	name := a.g.supertagName(e.p.name)
	ui.Column(c.Key("tag definition")).Padding(16, paneGut, 20, paneGut).Gap(12).Children(func() {
		ui.Row(c.Key("title")).AlignItems(ui.Center).Gap(8).Children(func() {
			tsUI.on(ui.Text(c, "Definition")).TextColor(th.text2).Grow(1)
			if len(a.pane) > 1 {
				close := a.iconButton(c, "close definition", "x", "Close definition", true).
					Tooltip("Close definition").Focusable()
				if close.Clicked() || close.Shortcut(0, ui.KeyEnter) {
					a.paneShut = e.s
					c.Invalidate()
				}
			}
		})
		tsTitle.on(ui.Text(c, "#"+name)).TextColor(th.text).SingleLine().Shrink(1)
		ui.Row(c.Key("tag color")).AlignItems(ui.Center).Gap(8).Wrap().Children(func() {
			tsUI.on(ui.Text(c, "Color")).TextColor(th.text2)
			current := supertagColor(e.p)
			for _, name := range append([]string{""}, tagPalette...) {
				label := tagColorLabel(name)
				if a.tagButton(c, "color "+label, label, current == name) && current != name {
					a.setSupertagColor(e.p, name)
					c.Invalidate()
				}
			}
		})
		tsCaption.on(ui.Text(c, "Defaults apply when this tag is added to a block. Existing blocks keep their values.")).TextColor(th.text2)
		ui.Row(c.Key("definition headings")).Padding(6, 8).Background(th.hover).Radius(5).Gap(12).Children(func() {
			tsCaption.on(ui.Text(c, "Field")).TextColor(th.text2).Width(0).Grow(1).MinWidth(0).SingleLine()
			ui.Row(c).Width(0).Grow(1).MinWidth(0).Children(func() {
				ui.Row(c).Grow(1).MinWidth(0).PaddingX(supertagCellPad).Children(func() {
					tsCaption.on(ui.Text(c, "Default value")).TextColor(th.text2).MinWidth(0).Shrink(1).SingleLine()
				})
			})
		})
		template := templateBlock(e.p)
		for _, field := range a.supertagFields(name) {
			ui.Row(c.Key(field.name)).PaddingX(8).MinHeight(30).AlignItems(ui.Center).Gap(12).Children(func() {
				tsUI.on(ui.Text(c, field.name)).TextColor(th.text).SingleLine().Width(0).Grow(1).MinWidth(0)
				ui.Row(c).Width(0).Grow(1).MinWidth(0).Children(func() {
					a.supertagValue(c, supertagCell{p: e.p, b: template, field: field.name, in: e.s}, field.value, "Default for "+field.name)
				})
			})
		}
		a.supertagFieldAction(c, e.p, e.s)
	})
}

func (a *app) createTaggedBlock(tag *pageState) {
	name := a.g.supertagName(tag.name)
	const title = "Untitled"
	p := a.g.page(a.g.dayName(a.clock().Format("2006-01-02")))
	if err := a.open(p); err != nil {
		a.notice = err.Error()
		return
	}
	a.cur = p
	var b *core.Block
	if !a.change(func() error {
		var err error
		b, err = appendSupertagRoot(p, title+" "+supertagMarkdown(name))
		if err != nil {
			return err
		}
		for _, field := range a.supertagFields(name) {
			if err := appendSupertagField(p.doc, b, field); err != nil {
				return err
			}
		}
		return nil
	}) {
		return
	}
	a.g.reindex(p)
	path := p.doc.PathOf(b)
	a.goTo = &place{p: p, zoom: path, focus: path, selectPrefix: runeLen(title)}
}

func supertagMarkdown(name string) string {
	if strings.ContainsFunc(name, func(r rune) bool { return !isTagChar(r) }) {
		return "#[[" + name + "]]"
	}
	return "#" + name
}

// tagColorLabel is a palette name as the picker shows it: "Default" for "".
func tagColorLabel(name string) string {
	if name == "" {
		return "Default"
	}
	return strings.ToUpper(name[:1]) + name[1:]
}
