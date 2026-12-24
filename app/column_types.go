package main

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Consider the entire tag, including rows hidden by the current filter.
// Never guess a type from the first visible row or rewrite existing values.
func (a *app) columnOptions(rows []taggedBlock, f core.Field, typ string) ([]string, string) {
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
			switch {
			case len(options) >= 32:
				return nil, "More than 32 distinct values."
			case len(part) > 100:
				return nil, "A value exceeds 100 bytes."
			case core.CheckOption(part) != nil:
				return nil, "A value contains a comma, vertical bar or line break."
			}
			seen[key] = true
			options = append(options, part)
		}
	}
	return options, ""
}

func (a *app) propertyHeading(c *ui.Context, p *pageState, def core.Field, v tableView, set func(tableView), pad float32) {
	th := a.th
	typ := fieldLabel(def)
	sorted := strings.EqualFold(v.Sort, def.Name)
	b := ui.Row(c.Key("property " + def.Name)).Grow(1).MinWidth(0).HeightPercent(100).AlignItems(ui.Center).PaddingX(pad).Gap(5).Radius(5).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable().Label("Property " + def.Name).Description(typ + sortArrow(v, def.Name)).Tooltip(def.Name + " · " + typ)
	b.Transition(hoverMotion)
	if b.Hovered() || b.Focused() {
		b.Background(th.hover)
	}
	b.Children(func() {
		propertyIcon(c, def.TypeOf(), th.text3)
		label := def.Name + sortArrow(v, def.Name)
		tsCaption.on(ui.Text(c, label)).SingleLine().TextColor(pick(sorted, th.text, th.text2)).Shrink(1).MinWidth(0)
		// Omit the disclosure arrow when it would truncate the heading.
		if (b.Hovered() || b.Focused()) && b.Bounds().W-2*pad >= a.textW(c, label, tsCaption)+40 {
			ui.Box(c).Grow(1)
			iconEl(c, "chevron-down", th.text2).Size(13, 13)
		}
	})
	a.pickerMenu(c, b, func(m *ui.Menu) {
		const typeLabel = "Property type"
		types := m.Submenu(typeLabel, func(types *ui.Menu) { a.fieldTypeItems(c, types, p, def, true) })
		types.Trailing(typ).Content(propertyAction(typeLabel, def.TypeOf()))
		const manage = "Fields and options…"
		if a.supertagDefinitionSheet(p) == nil && m.Item(manage).Content(propertyAction(manage, "settings")).Chosen() {
			a.finishSupertagEdit(true)
			a.openSupertagDefinition(p)
			c.Invalidate()
		}
		m.Separator()
		for _, desc := range []bool{false, true} {
			label := pick(desc, "Sort descending", "Sort ascending")
			item := m.Item(label).Content(propertyAction(label, pick(desc, "desc", "asc")))
			if sorted {
				item.Checked(v.Desc == desc)
			}
			if item.Chosen() {
				v.Sort, v.Desc = def.Name, desc
				set(v)
				c.Invalidate()
			}
		}
		if sorted && m.Item("Clear sort").Content(propertyAction("Clear sort", "x")).Chosen() {
			v.Sort, v.Desc = "", false
			set(v)
			c.Invalidate()
		}
	})
}

func (a *app) fieldTypeItems(c *ui.Context, m *ui.Menu, p *pageState, def core.Field, table bool) {
	for _, t := range core.FieldTypes {
		if t == core.TypeRef { // which type: a submenu
			a.refTypeItems(c, m, p, def)
			continue
		}
		label := fieldTypeName(t)
		if !m.Item(label).Content(propertyAction(label, t)).Checked(t == def.TypeOf()).Chosen() || t == def.TypeOf() {
			continue
		}
		a.finishSupertagEdit(true)
		var options []string
		var reason string
		addChoices := table && core.HasOptions(t) && len(def.Options) == 0
		if addChoices {
			options, reason = a.columnOptions(a.tagged(p.name), def, t)
		}
		if a.setFieldType(p, def, t, options, "") && addChoices && len(options) == 0 {
			if a.supertagDefinitionSheet(p) == nil {
				a.openSupertagDefinition(p)
			}
			if reason != "" {
				a.notice = def.Name + ": " + reason + " Add options manually in Fields and options. Existing values are unchanged."
			}
		}
		c.Invalidate()
	}
}

// Type and any initial options, or the type a reference takes, share one
// undo step in the definition.
func (a *app) setFieldType(p *pageState, def core.Field, typ string, options []string, from string) bool {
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
		if from != "" {
			return core.SetFieldFrom(p.doc, template, def.Name, from)
		}
		if len(options) > 0 {
			return core.SetFieldOptions(p.doc, template, def.Name, options)
		}
		return nil
	})
}
