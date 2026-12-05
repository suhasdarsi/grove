package main

import (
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

// pageFields are the page's fields, and the header lines that are not
// fields (its own text).
func (a *app) pageFields(pre *core.Block) (fields []pageField, text string) {
	if pre == nil {
		return nil, ""
	}
	h := core.PreHeader(pre)
	seen := map[string]bool{}
	for _, tag := range h.Tags {
		for _, f := range a.supertagFields(tag) {
			key := strings.ToLower(f.name)
			if seen[key] {
				continue
			}
			seen[key] = true
			v, _ := core.PreField(pre, f.name)
			fields = append(fields, pageField{f.name, v})
		}
	}
	for _, i := range shownProps(pre) {
		kv := pre.Properties[i]
		if key := strings.ToLower(kv[0]); !seen[key] {
			seen[key] = true
			fields = append(fields, pageField{kv[0], kv[1]})
		}
	}
	var rest []string
	for _, line := range h.Lines {
		if f, ok := core.ReadField(line); ok && seen[strings.ToLower(f.Name)] {
			continue
		}
		rest = append(rest, line)
	}
	if h.Rest != "" {
		if len(rest) > 0 {
			rest = append(rest, "")
		}
		rest = append(rest, h.Rest)
	}
	return fields, strings.Join(rest, "\n")
}

// pageProps is the shown page's tags, fields and the text before its
// first block, under its title.
func (a *app) pageProps(c *ui.Context) {
	th := a.th
	p := a.shown
	pre := p.doc.Pre()
	tags := core.PreHeader(pre).Tags
	fields, text := a.pageFields(pre)
	adding := a.supertagEdit != nil && a.supertagEdit.p == p && a.supertagEdit.addTag
	head := ui.Column(c.Key("page header")).Gap(4)
	if len(tags) > 0 || len(fields) > 0 || text != "" || adding {
		head.Padding(10, 0, 4, 0)
	}
	head.Children(func() {
		if len(tags) > 0 || adding { // a page without tags gets one from its menu or the palette
			ui.Row(c.Key("page tags")).Wrap().Gap(6).AlignItems(ui.Center).MinHeight(24).Children(func() {
				for _, tag := range tags {
					a.pageTagChip(c, p, tag)
				}
				a.pageTagAdd(c, p, len(tags) == 0)
			})
		}
		if len(fields) > 0 {
			const labelW = 120 // the same in the note and the sidebar
			ui.Column(c.Key("page fields")).Gap(0).Children(func() {
				for _, f := range fields {
					ui.Row(c.Key(strings.ToLower(f.name))).MinHeight(28).AlignItems(ui.Center).Gap(10).Children(func() {
						tsUI.on(ui.Text(c, f.name)).TextColor(th.text2).Width(labelW).Shrink(0).SingleLine()
						a.pageFieldValue(c, supertagCell{p: p, b: pre, field: f.name, in: a.sheet}, f.value)
					})
				}
			})
		}
		if strings.TrimSpace(text) != "" {
			tsUI.on(ui.Text(c.Key("page text"), text)).TextColor(th.text2).Padding(4, 0, 0, 0)
		}
	})
}

// pageFieldID names a page field's value for link hover.
type pageFieldID struct {
	p    *pageState
	name string
}

// pageFieldValue is a page field's value with its links live; a click
// away from a link edits the value.
func (a *app) pageFieldValue(c *ui.Context, cell supertagCell, value string) {
	if edit := a.supertagEdit; edit != nil && edit.supertagCell == cell {
		ui.Row(c.Key("value editor")).PaddingX(supertagCellPad).Grow(1).MinWidth(0).Children(func() {
			a.supertagInput(c, edit, cell.field)
		})
		return
	}
	th := a.th
	runs := propRuns(value, th, a.g.resolve, a.g.supertagName)
	if strings.TrimSpace(value) == "" {
		runs = []run{{span: ui.Span{Text: "Empty", Color: th.text3}}}
	}
	box := ui.Row(c.Key("value")).Grow(1).Shrink(1).MinWidth(0).PaddingX(supertagCellPad).Radius(4).Cursor(ui.CursorText)
	if box.Hovered() {
		box.Background(th.hover)
	}
	clicked := false
	box.Children(func() {
		t, _, onText := a.linkText(c, "text", pageFieldID{cell.p, cell.field}, runs, uiFace, tsUI.size, tsUI.lh())
		t.Grow(1)
		clicked = onText
	})
	if clicked {
		a.startSupertagEdit(c, cell, value)
	}
}

// pageTagChip is one of the page's tags: it opens the tag; its menu, or
// the × that shows over it, removes it from the page.
func (a *app) pageTagChip(c *ui.Context, p *pageState, tag string) {
	th := a.th
	name := a.g.supertagName(tag)
	chip := ui.Row(c.Key("tag "+strings.ToLower(tag))).AlignItems(ui.Center).Gap(2).Padding(2, 6).Radius(5).
		Background(th.tagBg).Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable().Label("#" + name)
	over := chip.Hovered()
	chip.Children(func() {
		tsUI.on(ui.Text(c, "#"+nbsp(name))).TextColor(th.tag).SingleLine()
		if over {
			x := tsUI.on(ui.Text(c.Key("remove"), "×")).TextColor(th.tag).Label("Remove #"+name+" from this page").
				Role(ui.RoleButton).Cursor(ui.CursorPointer).Padding(0, 0, 0, 2)
			if x.Clicked() {
				a.removePageTag(p, tag)
				c.Invalidate()
				return
			}
		}
	})
	chip.ContextMenu(func(m *ui.Menu) {
		if m.Item("Open #" + name).Chosen() {
			a.follow(c, name, tokTag)
		}
		if m.Item("Remove from page").Chosen() {
			a.removePageTag(p, tag)
			c.Invalidate()
		}
	})
	if chip.Clicked() || chip.Shortcut(0, ui.KeyEnter) {
		a.follow(c, name, tokTag)
	}
}

// pageTagAdd is the input for a new tag on the page, or the button that
// opens it.
func (a *app) pageTagAdd(c *ui.Context, p *pageState, first bool) {
	th := a.th
	cell := supertagCell{p: p, addTag: true, in: a.sheet}
	if edit := a.supertagEdit; edit != nil && edit.supertagCell == cell {
		ui.Row(c.Key("tag name")).Width(180).Children(func() { a.supertagInput(c, edit, "Tag name") })
		return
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
	var fields []core.Field
	for _, f := range a.supertagFields(name) {
		fields = append(fields, core.Field{Name: f.name, Value: f.value})
	}
	a.cur = p
	if a.change(func() error {
		if !core.AddPageTag(p.doc, name, fields) {
			a.notice = "This page has that tag already."
		}
		return nil
	}) {
		a.g.reindex(p)
	}
}

// removePageTag takes the tag off the page; its field lines stay.
func (a *app) removePageTag(p *pageState, tag string) {
	if err := a.open(p); err != nil {
		a.notice = err.Error()
		return
	}
	defer a.use(&a.note)()
	a.cur = p
	if a.change(func() error {
		core.RemovePageTag(p.doc, tag)
		return nil
	}) {
		a.g.reindex(p)
	}
}

// nbsp keeps a tag's words together on one line.
func nbsp(s string) string { return strings.ReplaceAll(s, " ", " ") }
