package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// A page's own tags and fields, under its title (core/supertag.go has the
// file form: a tag line, then "Name: value" lines, before the first
// bullet). The fields are the ones its tags define, then any older
// page property, each as a name and an editable value; the page's other
// text before its first bullet follows, as it was.

// pageField is one field shown under a page's title.
type pageField struct {
	name, value string
}

// pageFields are the page's fields: those its tags define (written or
// not), then its other properties; and its own text, which is everything
// before its first bullet after the header.
func (a *app) pageFields(pre *core.Block) (fields []pageField, text string) {
	if pre == nil {
		return nil, ""
	}
	h := core.PreHeader(pre, a.tagDefs)
	seen := map[string]bool{}
	for _, tag := range h.Tags {
		for _, f := range a.tagDefs(tag) {
			key := strings.ToLower(f.Name)
			if seen[key] {
				continue
			}
			seen[key] = true
			v, _ := core.PreField(pre, f.Name, a.tagDefs)
			fields = append(fields, pageField{f.Name, v})
		}
	}
	for _, i := range shownProps(pre) {
		kv := pre.Properties[i]
		if key := strings.ToLower(kv[0]); !seen[key] {
			seen[key] = true
			fields = append(fields, pageField{kv[0], kv[1]})
		}
	}
	return fields, core.HeaderText(pre, h)
}

// pageProps is the shown page's tags, fields and the text before its
// first block, under its title.
func (a *app) pageProps(c *ui.Context) {
	th := a.th
	p := a.shown
	pre := p.doc.Pre()
	tags := core.PreHeader(pre, a.tagDefs).Tags
	fields, text := a.pageFields(pre)
	adding := a.supertagEdit != nil && a.supertagEdit.p == p && a.supertagEdit.addTag
	showType := !adding && !p.journal() && !p.template && a.pageType(tags) == ""
	head := ui.Column(c.Key("page header")).Gap(4)
	if len(tags) > 0 || len(fields) > 0 || text != "" || adding || showType {
		head.Padding(12, 0, 10, 0)
	}
	head.Children(func() {
		if len(tags) > 0 || adding || showType {
			ui.Row(c.Key("page tags")).Wrap().Gap(6).AlignItems(ui.Center).MinHeight(24).Children(func() {
				if showType {
					a.pageTypePicker(c, p)
				}
				for _, tag := range tags {
					a.tagChip(c, tag, p)
				}
				if len(tags) > 0 || adding {
					a.pageTagAdd(c, p, len(tags) == 0)
				}
			})
		}
		if len(fields) > 0 {
			ui.Column(c.Key("page fields")).Gap(0).Children(func() {
				drawn, empty := a.foldFields(p, pre, fields)
				for _, f := range drawn {
					a.headingFieldRow(c.Key(strings.ToLower(f.name))).Children(func() {
						cell := supertagCell{p: p, b: pre, field: f.name, in: a.sheet}
						def := a.cellDef(cell)
						a.headingFieldLabel(c, f.name, def.TypeOf(), listText())
						a.headingFieldValue(c, cell, def, f.value)
					})
				}
				if empty > 0 {
					a.emptyFieldsRow(c, p, empty)
				}
			})
		}
		if strings.TrimSpace(text) != "" && !a.mermaidPageText(c, text) {
			tsBody.on(ui.Text(c.Key("page text"), text)).TextColor(th.text).Padding(4, 0, 0, 0)
		}
	})
}

func (a *app) headingFieldRow(c *ui.Context) ui.Element {
	return ui.Row(c).MinHeight(a.controlHeight(28)).AlignItems(ui.Center).Gap(10)
}

func (a *app) headingFieldLabel(c *ui.Context, name, kind string, style textStyle) ui.Element {
	th := a.th
	label := ui.Row(c.Key("property label")).Width(130).MaxWidthPercent(36).Shrink(0).AlignItems(ui.Center).Gap(8).Tooltip(name + " · " + fieldTypeName(kind))
	label.Children(func() {
		ui.Box(c).Label(name+" property type").Description(fieldTypeName(kind)).Size(20, 20).Shrink(0).Radius(5).Background(th.hover).Center().Children(func() { propertyIcon(c, kind, th.text2) })
		style.on(ui.Text(c, name)).TextColor(th.text2).SingleLine().Grow(1).Shrink(1).MinWidth(0)
	})
	return label
}

// headingFieldValue keeps links live; a click away from a link edits
// the value on the page or block that owns it.
func (a *app) headingFieldValue(c *ui.Context, cell supertagCell, def core.Field, value string) {
	if core.HasOptions(def.TypeOf()) || def.TypeOf() == core.TypeDate {
		// Keep invalid input in the text row so its warning stays separately accessible.
		if _, fits := def.Fit(value, a.g.dateFmt); fits || def.TypeOf() == core.TypeMulti {
			a.propertyValue(c, cell, def, value, cell.field)
			return
		}
	}
	if a.fieldControl(c, cell, def, value, cell.field, supertagCellPad) {
		return
	}
	th := a.th
	runs, address := a.noteFieldRuns(def, value, false)
	box := ui.Row(c.Key("value")).Grow(1).Shrink(1).MinWidth(0).PaddingX(supertagCellPad).Radius(4).Cursor(ui.CursorText).Transition(hoverMotion)
	if box.Hovered() {
		box.Background(th.hover)
	}
	clicked := false
	box.Children(func() {
		style := cell.textStyle()
		family := pick(style.face == faceText, textFace, uiFace)
		t, _, onText := a.linkText(c, "text", cell, runs, family, style.size, style.lh())
		clicked = onText
		a.unfitMark(c, def, value)
		if address {
			a.openValueButton(c, def, value) // beside the address; the space after it still edits
			if rest := ui.Box(c.Key("rest")).Grow(1).Height(style.line).Cursor(ui.CursorText); rest.Clicked() {
				clicked = true
			}
		} else {
			t.Grow(1)
		}
	})
	if clicked {
		a.openCell(c, cell, def, value, box.Bounds())
	}
}

// tagChip opens the tag's results. When p is set it also has the
// page-header removal controls. Block tags are edited in the block text.
func (a *app) tagChip(c *ui.Context, tag string, p *pageState) {
	th := a.th
	name := a.g.supertagName(tag)
	in := a.sheet // the sheet the chip is on: its undo step belongs there

	chip := ui.Row(c.Key("tag "+strings.ToLower(tag))).AlignItems(ui.Center).Gap(2).Padding(2, 6).Radius(5).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable().Label("#" + name)
	over := chip.Hovered()
	if over || chip.Focused() {
		chip.Background(th.hover)
	}
	chip.Children(func() {
		a.tagIcon(c, name, 19, th.text2).Margin(0, 2, 0, 0) // its icon, or #, in its colour
		style := listText()
		if p == nil {
			style.face = faceText
		}
		style.on(ui.Text(c, nbsp(name))).Label("#" + nbsp(name)).TextColor(th.text).SingleLine()
		if p != nil && over {
			x := tsUI.on(ui.Text(c.Key("remove"), "×")).TextColor(th.text2).Label("Remove #"+name+" from this page").
				Role(ui.RoleButton).Cursor(ui.CursorPointer).Padding(0, 0, 0, 2)
			if x.Clicked() {
				a.removePageTag(in, p, tag)
				c.Invalidate()
				return
			}
		}
	})
	chip.ContextMenu(func(m *ui.Menu) {
		if m.Item("Open #" + name).Chosen() {
			a.follow(c, name, tokTag)
		}
		if p != nil && m.Item("Remove from page").Chosen() {
			a.removePageTag(in, p, tag)
			c.Invalidate()
		}
	})
	if p == nil && chip.Clicked() && chip.ClickModifiers()&ui.Shift != 0 {
		a.openBeside(name, tokTag)
		c.Invalidate()
	} else if chip.Clicked() || chip.Shortcut(0, ui.KeyEnter) {
		a.follow(c, name, tokTag)
	}
}

func (a *app) pageTypePicker(c *ui.Context, p *pageState) {
	th := a.th
	b := ui.Row(c.Key("assign type")).Label("Add type").Role(ui.RoleButton).Focusable().Cursor(ui.CursorPointer).MinHeight(a.controlHeight(28)).AlignItems(ui.Center).Gap(5).PaddingX(6).Radius(6)
	if b.Hovered() || b.Focused() {
		b.Background(th.hover)
	}
	b.Children(func() { iconEl(c, "plus", th.text2); tsUI.w(500).on(ui.Text(c, "Add type")).TextColor(th.text2) })
	a.pickerMenu(c, b, func(m *ui.Menu) {
		types := a.noteTypes()
		for _, it := range types {
			if m.Item(it.name).Content(func(x ui.MenuItemContent) {
				ui.Row(x.Context).AlignItems(ui.Center).Gap(8).Children(func() {
					a.tagIcon(x.Context, it.name, 19, x.Muted)
					tsUI.on(ui.Text(x.Context, it.name)).TextColor(x.Text).SingleLine()
				})
			}).Chosen() {
				a.finishPageEditors()
				a.addPageTag(p, it.name)
				c.Invalidate()
				return
			}
		}
		if len(types) > 0 {
			m.Separator()
		}
		if m.Item("New type…").Chosen() {
			a.startSupertagEdit(c, supertagCell{p: p, addTag: true, newType: true, in: a.sheet}, "")
		}
	})
}

// pageTagAdd is the input for a new tag on the page, or the button that
// opens it.
func (a *app) pageTagAdd(c *ui.Context, p *pageState, first bool) {
	th := a.th
	cell := supertagCell{p: p, addTag: true, in: a.sheet}
	if edit := a.supertagEdit; edit != nil {
		cell.newType = edit.newType // the input takes a tag's name or a new type's
		if edit.supertagCell == cell {
			ui.Row(c.Key("tag name")).Width(180).Children(func() { a.supertagInput(c, edit, pick(edit.newType, "Type name", "Tag name")) })
			return
		}
		cell.newType = false
	}
	add := ui.Row(c.Key("add page tag")).AlignItems(ui.Center).Padding(2, 6).Radius(5).Cursor(ui.CursorPointer).
		Role(ui.RoleButton).Focusable().Label("Add tag to page")
	if add.Hovered() {
		add.Background(th.hover)
	}
	add.Children(func() {
		tsUI.on(ui.Text(c, pick(first, "+ Add tag", "+"))).TextColor(th.text3).SingleLine()
	})
	if add.Clicked() || add.Shortcut(0, ui.KeyEnter) {
		a.startPageTag(c, p)
	}
}

func (a *app) startPageTag(c *ui.Context, p *pageState) {
	a.startSupertagEdit(c, supertagCell{p: p, addTag: true, in: a.sheet}, "")
}

// tagName reads a tag as typed: "Blog Post", "#idea" or "#[[Blog Post]]".
func tagName(s string) string {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "#"))
	if strings.HasPrefix(s, "[[") && strings.HasSuffix(s, "]]") {
		s = strings.TrimSpace(s[2 : len(s)-2])
	}
	return s
}

// addPageTag tags the page, writing its fields with their defaults.
func (a *app) addPageTag(p *pageState, typed string) {
	name := tagName(typed)
	if name == "" || strings.ContainsAny(name, "[]#\r\n") {
		a.notice = "Use a tag name without brackets, # or line breaks."
		return
	}
	if known := a.g.supertagName(name); strings.EqualFold(known, name) {
		name = known
	}
	if a.pickerType(name) && (p.journal() || p.template) {
		a.notice = "Only regular notes can be assigned a type."
		return
	}
	a.cur = p
	if a.change(func() error {
		added, adopted, err := core.AddPageTagAdopting(p.doc, name, a.tagDefs)
		if err == nil && added {
			core.AddStarter(p.doc, nil, a.starter(name))
		}
		if err == nil && !added {
			a.notice = "This page has that tag already."
		}
		if len(adopted) > 0 { // the rule made existing lines its fields: say which
			a.notice = fmt.Sprintf("#%s made these lines its fields: %s", name, strings.Join(adopted, "; "))
		}
		return err
	}) {
		a.g.reindex(p)
		a.showEmptyFields(p, true) // just given: what it asks for is in view
	}
}

// removePageTag takes the tag off the page; its field lines stay.
func (a *app) removePageTag(in *sheet, p *pageState, tag string) {
	if err := a.open(p); err != nil {
		a.notice = err.Error()
		return
	}
	if !a.live(in) {
		in = &a.note
	}
	defer a.use(in)()
	a.cur = p
	if a.change(func() error {
		_, err := core.RemovePageTag(p.doc, tag, a.tagDefs)
		return err
	}) {
		a.g.reindex(p)
	}
}

// nbsp keeps a tag's words together on one line.
func nbsp(s string) string { return strings.ReplaceAll(s, " ", " ") }
