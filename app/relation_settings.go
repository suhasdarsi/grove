package main

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

func (a *app) saveLinkSpec(p *pageState, f core.Field, s core.LinkSpec) {
	a.finishSupertagEdit(true)
	if err := a.open(p); err != nil {
		a.notice = err.Error()
		return
	}
	defer a.use(&a.note)()
	a.cur = p
	if a.change(func() error { return core.SetLinkSpec(p.doc, templateBlock(p), f.Name, s) }) {
		a.g.reindex(p)
	}
}

func (a *app) linkSettings(m *ui.Menu, p *pageState, f core.Field) {
	if f.Inverse {
		return
	}
	s := f.LinkSpec
	save := func() { a.saveLinkSpec(p, f, s) }
	if f.Type == core.TypeRelation {
		m.Submenu("Related tag", func(tags *ui.Menu) {
			for _, tag := range append([]string{""}, a.g.tagNames()...) {
				if tags.Item(pick(tag == "", "Any page or block", "#"+tag)).Checked(strings.EqualFold(tag, s.Target)).Chosen() {
					if !strings.EqualFold(tag, s.Target) {
						s.Target = tag
						s.Reverse = ""
						save()
					}
				}
			}
		}).Trailing(pick(s.Target == "", "Any", s.Target))
		if m.Item("Limit to one").Checked(s.Single).Chosen() {
			s.Single = !s.Single
			save()
		}
		reverse := p.name + " · " + f.Name
		item := m.Item("Show reverse links").Disabled(s.Target == "").Checked(s.Reverse != "")
		if s.Target == "" {
			item.Tooltip("Choose a related tag first")
		} else {
			item.Tooltip(reverse + " on #" + s.Target)
		}
		if item.Chosen() && s.Target != "" {
			if s.Reverse != "" {
				s.Reverse = ""
			} else {
				if a.tagDefines(s.Target, reverse) {
					a.notice = "A field with that name already exists."
					return
				}
				s.Reverse = reverse
			}
			save()
		}
	}
	if f.Type != core.TypeRollup {
		return
	}
	m.Submenu("Relation", func(via *ui.Menu) {
		found := false
		for _, rel := range a.viewFields(p.name) {
			if rel.Type != core.TypeRelation {
				continue
			}
			found = true
			if via.Item(rel.Name).Checked(s.Via == rel.Name).Chosen() && s.Via != rel.Name {
				s = core.LinkSpec{Via: rel.Name, Calculation: "Count"}
				save()
			}
		}
		if !found {
			via.Item("Add a Relation property first").Disabled(true)
		}
	}).Trailing(s.Via)
	via := a.fieldDefOf(p.name, s.Via)
	if via.Type != core.TypeRelation {
		return
	}
	if m.Item("Count").Checked(s.Calculation == "Count").Chosen() {
		s.Property = ""
		s.Calculation = "Count"
		save()
	}
	if via.Target == "" {
		m.Item("Set a related tag for more calculations").Disabled(true)
		return
	}
	for _, prop := range a.tagDefs(via.Target) {
		if prop.Type == core.TypeRollup {
			continue
		}
		m.Submenu(prop.Name, func(ops *ui.Menu) {
			choices := []string{"Show values"}
			switch prop.Type {
			case core.TypeNumber:
				choices = append(choices, "Sum", "Average")
			case core.TypeCheckbox:
				choices = append(choices, "Unchecked")
			case core.TypeDate:
				choices = append(choices, "Latest", "Earliest")
			}
			for _, op := range choices {
				if ops.Item(op).Checked(s.Property == prop.Name && s.Calculation == op).Chosen() {
					s.Property = prop.Name
					s.Calculation = op
					save()
				}
			}
		})
	}
}

func (a *app) linkConfigButton(c *ui.Context, p *pageState, f core.Field) {
	label := "Any page or block"
	if f.Type == core.TypeRelation {
		if f.Target != "" {
			label = "#" + f.Target
		}
		label += pick(f.Single, " · One", " · Many")
		if f.Reverse != "" {
			label += " · Two-way"
		}
	} else {
		label = "Choose relation…"
		if f.Via != "" {
			label = f.Via + " · " + f.Calculation + " " + f.Property
		}
	}
	b := tsCaption.on(ui.Text(c.Key("configure links"), label+"  ▾")).TextColor(a.th.text2).Background(a.th.hover).Padding(5, 9).Radius(6).SingleLine().MinWidth(0).Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable().Label("Configure " + f.Name).Tooltip(label)
	a.pickerMenu(c, b, func(m *ui.Menu) { a.linkSettings(m, p, f) })
}
