package main

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Consider the entire tag, including rows hidden by the current filter.
// Never guess a type from the first visible row or rewrite existing values.
func (a *app) columnOptions(rows []taggedBlock, f core.Field, typ string) []string {
	var options []string
	seen := map[string]bool{}
	for i := -1; i < len(rows); i++ {
		value := f.Value
		if i >= 0 {
			value = a.fieldValue(rows[i].b, f.Name)
		}
		if strings.TrimSpace(value) == "" {
			continue
		}
		parts := []string{value}
		if typ == core.TypeMulti {
			parts = core.MultiValues(value)
		}
		for _, part := range parts {
			part = strings.TrimSpace(part)
			key := strings.ToLower(part)
			if seen[key] {
				continue
			}
			if len(options) >= 32 || len(part) > 100 || core.CheckOption(part) != nil {
				return nil
			}
			seen[key] = true
			options = append(options, part)
		}
	}
	return options
}

func (a *app) propertyHeading(c *ui.Context, p *pageState, def core.Field, v tableView, set func(tableView), pad float32) {
	th := a.th
	typ := fieldTypeName(def.TypeOf())
	sorted := strings.EqualFold(v.Sort, def.Name)
	b := ui.Row(c.Key("property " + def.Name)).Grow(1).MinWidth(0).HeightPercent(100).AlignItems(ui.Center).PaddingX(pad).Gap(5).Radius(5).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable().Label("Property " + def.Name).Description(typ + sortArrow(v, def.Name)).Tooltip(def.Name + " · " + typ)
	if b.Hovered() || b.Focused() {
		b.Background(th.hover)
	}
	b.Children(func() {
		switch def.TypeOf() {
		case core.TypeText, core.TypeEmail:
			tsCaption.on(ui.Text(c, pick(def.TypeOf() == core.TypeText, "Aa", "@"))).SingleLine().TextColor(th.text3).Shrink(0)
		default:
			glyph := map[string]string{core.TypeChoice: "circle-arrow-down", core.TypeMulti: "text", core.TypeCheckbox: "square-check-big", core.TypeDate: "calendar", core.TypeURL: "link", core.TypeNumber: "hashtag"}[def.TypeOf()]
			iconEl(c, glyph, th.text3).Size(14, 14)
		}
		tsCaption.on(ui.Text(c, def.Name+sortArrow(v, def.Name))).SingleLine().TextColor(pick(sorted, th.text, th.text2)).Shrink(1).MinWidth(0)
	})
	b.Menu(func(m *ui.Menu) {
		m.Submenu("Property type", func(types *ui.Menu) { a.fieldTypeItems(c, types, p, def, true) }).Trailing(typ)
		if a.supertagDefinitionSheet(p) == nil && m.Item("Manage fields and options…").Chosen() {
			a.finishSupertagEdit(true)
			a.openSupertagDefinition(p)
			c.Invalidate()
		}
		m.Separator()
		for _, desc := range []bool{false, true} {
			if m.Item(pick(desc, "Sort descending", "Sort ascending")).Checked(sorted && v.Desc == desc).Chosen() {
				v.Sort, v.Desc = def.Name, desc
				set(v)
				c.Invalidate()
			}
		}
		if sorted && m.Item("Clear sort").Chosen() {
			v.Sort, v.Desc = "", false
			set(v)
			c.Invalidate()
		}
	})
}
func (a *app) fieldTypeItems(c *ui.Context, m *ui.Menu, p *pageState, def core.Field, table bool) {
	for _, t := range core.FieldTypes {
		if !m.Item(fieldTypeName(t)).Checked(t == def.TypeOf()).Chosen() || t == def.TypeOf() {
			continue
		}
		a.finishSupertagEdit(true)
		var options []string
		addChoices := table && core.HasOptions(t) && len(def.Options) == 0
		if addChoices {
			options = a.columnOptions(a.tagged(p.name), def, t)
		}
		if a.setFieldType(p, def, t, options) && addChoices && len(options) == 0 && a.supertagDefinitionSheet(p) == nil {
			a.openSupertagDefinition(p)
		}
		c.Invalidate()
	}
}

// Type and any initial options share one undo step in the definition.
func (a *app) setFieldType(p *pageState, def core.Field, typ string, options []string) bool {
	if err := a.open(p); err != nil {
		a.notice = err.Error()
		return false
	}
	defer a.use(&a.note)()
	a.cur = p
	return a.change(func() error {
		template, err := ensureSupertagTemplate(p)
		if err != nil {
			return err
		}
		if core.FieldRow(template, def.Name) == nil {
			if err := core.AppendField(p.doc, template, def); err != nil {
				return err
			}
		}
		if err := core.SetFieldType(p.doc, template, def.Name, typ); err != nil {
			return err
		}
		if len(options) > 0 {
			return core.SetFieldOptions(p.doc, template, def.Name, options)
		}
		return nil
	})
}
