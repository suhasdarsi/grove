package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

type relationChoice struct {
	node   taggedBlock
	link   string
	create string
}
type relationPicker struct {
	def     core.Field
	links   []string
	rows    map[string]relationChoice
	query   string
	changed bool
	pending map[string]taggedBlock
}

func (a *app) relationChoices(e *supertagEdit) {
	r := e.relation
	if r.rows != nil && r.query == e.text {
		return
	}
	r.query = e.text
	q := strings.TrimSpace(e.text)
	r.rows = map[string]relationChoice{}
	e.choices = []string{}
	add := func(title string, it relationChoice) {
		label := title
		for i := 2; ; i++ {
			if _, used := r.rows[label]; !used {
				break
			}
			label = fmt.Sprintf("%s (%d)", title, i)
		}
		r.rows[label] = it
		e.choices = append(e.choices, label)
	}
	seen := map[taggedBlock]bool{}
	for _, link := range r.links {
		n := a.linkedNode(link)
		if pending, ok := r.pending[link]; ok {
			n = pending
		}
		title := link
		if n.p != nil {
			title = a.nodeTitle(n, r.def.Target)
			seen[n] = true
		}
		if strings.Contains(strings.ToLower(title), strings.ToLower(q)) {
			add(title, relationChoice{node: n, link: link})
		}
	}
	offer := func(n taggedBlock) {
		if n.p == nil || n.b != nil && core.IsTemplate(n.b) || seen[n] || n.b == e.b && n.p == e.p {
			return
		}
		title := a.nodeTitle(n, r.def.Target)
		if n.b != nil && !n.b.Pre {
			title += " · " + n.p.name
		}
		if strings.Contains(strings.ToLower(title), strings.ToLower(q)) {
			add(title, relationChoice{node: n})
		}
	}
	if r.def.Target != "" {
		for _, n := range a.tagged(r.def.Target) {
			offer(n)
			if len(e.choices) >= 64 {
				break
			}
		}
	} else {
		for _, it := range a.findPages(q) {
			if p := a.g.find(it.name); !it.create && p != nil && p.exists {
				offer(taggedBlock{p, p.doc.Pre()})
			}
		}
		for _, it := range a.findBlocks(q) {
			offer(taggedBlock{it.p, it.b})
		}
	}
	if a.newLinkTarget(q) {
		add("Create “"+q+"”", relationChoice{create: q})
	}
}

func (a *app) chooseRelation(e *supertagEdit, label string) {
	r := e.relation
	it, ok := r.rows[label]
	if !ok {
		return
	}
	if it.link != "" {
		r.links = slices.DeleteFunc(r.links, func(x string) bool { return x == it.link })
	} else {
		n := it.node
		if it.create != "" {
			name := it.create
			if !a.newLinkTarget(name) {
				return
			}
			var err error
			if r.def.Target != "" {
				var rel string
				var doc *core.Document
				rel, doc, err = a.typedLinkDoc(name, r.def.Target)
				if err == nil {
					err = a.writeTypedLink(name, r.def.Target, rel, doc)
				}
			} else {
				var rel string
				rel, err = a.tagPageFile(name, a.g.find(name))
				if err == nil {
					err = a.writeNewLinkPage(name, rel, core.ParseBytes([]byte("- \n")))
				}
			}
			if err != nil {
				a.notice = err.Error()
				return
			}
			n = taggedBlock{p: a.g.find(name)}
		} else if !matchesTarget(n, r.def.Target) || n.b != nil && n.p.doc.PathOf(n.b) == nil {
			a.notice = "That target changed. Reopen the relation."
			return
		}
		if n.p == nil {
			return
		}
		link := "[[" + n.p.name + "]]"
		if n.b != nil && !n.b.Pre {
			link = "((" + n.b.ID + "))"
			if n.b.ID == "" {
				link = "((" + newUUID() + "))"
				if r.pending == nil {
					r.pending = map[string]taggedBlock{}
				}
				r.pending[link] = n
			}
		}
		if r.def.Single {
			r.links = nil
		}
		r.links = append(r.links, link)
	}
	r.rows = nil
	r.changed = true
	e.text, e.hi, e.moved, e.toEnd = "", -1, false, true
	if r.def.Single || it.create != "" {
		e.done = 1
	}
}

func (a *app) linkProperty(c *ui.Context, cell supertagCell, f core.Field, value, label string) {
	tag := cell.tag
	if tag == "" {
		_, tag = a.cellDefinition(cell)
	}
	if f.Type == core.TypeRollup {
		text := "Choose a relation"
		if f.Via != "" && a.fieldDefOf(tag, f.Via).Type == core.TypeRelation {
			text = f.Calculation + " · " + f.Via
			if !cell.def && cell.b != nil {
				text = a.viewValue(tag, cell.b, f)
				if text == "" {
					text = "—"
				}
			}
		}
		result := tsUI.on(ui.Text(c, text)).SingleLine().MinWidth(0).Shrink(1).TextColor(a.th.text2).Tooltip(text).Label(f.Name + " " + text)
		if text == "Choose a relation" && !cell.def {
			if p := a.g.find(tag); p != nil {
				result.Role(ui.RoleButton).Focusable().Cursor(ui.CursorPointer).TextColor(a.th.link)
				a.pickerMenu(c, result, func(m *ui.Menu) { a.linkSettings(m, p, f) })
			}
		}
		return
	}
	links, ok := core.RelationLinks(value)
	var nodes []taggedBlock
	if f.Inverse {
		nodes = a.related(cell.b, f)
	} else if ok {
		for _, link := range links {
			nodes = append(nodes, a.linkedNode(link))
		}
	}
	row := ui.Row(c.Key("linked")).Grow(1).MinWidth(0).Gap(4).AlignItems(ui.Center)
	row.Children(func() {
		if len(nodes) > 0 {
			titles := make([]string, len(nodes))
			tiles := make([]objectTile, len(nodes))
			var needed float32
			for i, n := range nodes {
				if n.p == nil {
					titles[i] = links[i]
				} else {
					titles[i] = a.nodeTitle(n, f.Target)
					if f.Target != "" && matchesTarget(n, f.Target) {
						tiles[i] = a.tagTile(f.Target, a.th.text2)
					} else if n.b == nil || n.b.Pre {
						tiles[i] = a.pageTile(n.p)
					}
					if tiles[i].svg != nil {
						needed += 22
					}
				}
				if cell.table {
					needed += a.textW(c, titles[i], tsUI) + 14
				}
			}
			needed += 4 * float32(len(nodes)-1)
			if !f.Inverse {
				needed += 28
			}
			compact := cell.table && needed > row.Bounds().W
			items := ui.Row(c.Key("links")).Gap(4).Shrink(1).MinWidth(0)
			if cell.table {
				items.ClipX()
			} else {
				items.Wrap()
			}
			items.Children(func() {
				for i, n := range nodes {
					if compact && i > 0 {
						break
					}
					k := c.Key(i)
					if n.p == nil {
						missing := tsCaption.on(ui.Text(k, titles[i])).TextColor(a.th.text2).SingleLine().Shrink(1).MinWidth(0)
						if !compact {
							missing.Tooltip("Missing link")
						}
						continue
					}
					title := titles[i]
					ink := a.th.link
					tip := title + " · Shift-click to open beside"
					if !matchesTarget(n, f.Target) {
						tip = "Outside #" + f.Target + " · Excluded from rollups"
						ink = a.th.text2
					}
					chip := ui.Row(k).AlignItems(ui.Center).Gap(5).Padding(3, 7).Radius(6).Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable().Label("Open " + title).Description(tip)
					if !compact {
						chip.Tooltip(tip)
					} else {
						chip.Shrink(1).MinWidth(0)
					}
					if chip.Hovered() || chip.Focused() {
						chip.Background(ink.Alpha(.22))
					}
					chip.Children(func() { relationLabel(c, tiles[i], title, ink) })
					a.sourceLink(c, chip, n.p, n.b)
				}
			})
			if compact {
				a.relationOverflow(c, row, nodes, titles, tiles, f)
			}
		}
		if f.Inverse {
			if len(nodes) == 0 {
				tsUI.on(ui.Text(c, "—")).TextColor(a.th.text3)
			}
			return
		}
		title := "+"
		if len(nodes) == 0 {
			title = pick(value == "", "Link…", value)
		}
		edit := tsUI.on(ui.Text(c.Key("edit relation"), title)).SingleLine().MinWidth(24).Grow(1).MinHeight(a.controlHeight(24)).Padding(3, 5).Radius(5).TextColor(a.th.text2).Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable().Label(label).Tooltip("Edit " + f.Name)
		if edit.Hovered() || edit.Focused() {
			edit.Background(a.th.hover)
		} else if cell.table && (value == "" || len(nodes) > 0) && !a.phone && !onIOS {
			edit.TextColor(a.th.text2.Alpha(0))
		}
		if edit.Clicked() || edit.Shortcut(0, ui.KeyEnter) {
			a.startSupertagEdit(c, cell, value)
		}
	})
}

// Assign IDs only after confirmation. Escape must not dirty other notes.
func (a *app) prepareLinks(e *supertagEdit) bool {
	r := e.relation
	if e.b == nil || e.p.doc.PathOf(e.b) == nil || a.fieldValue(e.b, e.field) != e.before || a.cellDef(e.supertagCell).LinkSpec != r.def.LinkSpec || a.cellDef(e.supertagCell).Type != core.TypeRelation {
		a.notice = "This relation changed. Reopen it to edit."
		return false
	}
	for i, link := range r.links {
		n, ok := r.pending[link]
		if !ok {
			continue
		}
		if err := a.openQuiet(n.p); err != nil {
			a.notice = err.Error()
			return false
		}
		if n.p.doc.PathOf(n.b) == nil || !matchesTarget(n, r.def.Target) {
			a.notice = "This block changed. Reopen the relation."
			return false
		}
		id := a.blockID(acItem{p: n.p, b: n.b})
		if id == "" {
			return false
		}
		r.links[i] = "((" + id + "))"
	}
	return true
}

// A computed field or an incoming link has no child block to render.
func (a *app) virtualLinkRows(c *ui.Context, r row, tags []string) {
	seen := map[string]bool{}
	for _, tag := range tags {
		for _, f := range a.viewFields(tag) {
			key := strings.ToLower(f.Name)
			if seen[key] {
				continue
			}
			seen[key] = true
			if f.Type != core.TypeRelation && f.Type != core.TypeRollup {
				continue
			}
			if child, _ := findSupertagField(r.b, f.Name); child != nil {
				continue
			}
			a.headingFieldRow(c.Key("link " + key)).Children(func() {
				a.headingFieldLabel(c, f.Name, f.TypeOf(), tsBody)
				a.propertyValue(c, supertagCell{p: r.p, b: r.b, tag: tag, field: f.Name, in: a.sheet}, f, a.fieldValue(r.b, f.Name), f.Name)
			})
		}
	}
}

func (a *app) relationOverflow(c *ui.Context, row ui.Element, nodes []taggedBlock, titles []string, tiles []objectTile, f core.Field) {
	if len(nodes) > 1 {
		more := tsCaption.w(500).on(ui.Text(c.Key("more links"), "+"+itoa(len(nodes)-1))).Padding(4, 3).Radius(5).Shrink(0).TextColor(a.th.text2).Label("All " + f.Name + " links").Role(ui.RoleButton).Focusable().Cursor(ui.CursorPointer)
		if more.Hovered() || more.Focused() {
			more.Background(a.th.raised)
		}
		a.pickerMenu(c, more, func(m *ui.Menu) {
			for i, n := range nodes {
				if m.Item(titles[i]).Disabled(n.p == nil).Chosen() && n.p != nil {
					a.openSource(c, n.p, n.b, false)
				}
			}
		})
	}
	row.Description(strings.Join(titles, ", "))
	ui.TooltipBase(c, row, func(tip ui.Element) {
		w, h := c.Size()
		width := min(float32(340), w-24)
		tip.MaxWidth(width).MaxHeight(h*.5).Clip().Padding(6).Radius(9).Background(a.th.raised).Shadow(0, 3, 14, 0, a.th.shadow).Children(func() {
			ui.Column(c).Gap(4).MaxWidth(width - 12).AlignItems(ui.Start).Children(func() {
				for i, title := range titles {
					ink := a.th.link
					if nodes[i].p == nil || !matchesTarget(nodes[i], f.Target) {
						ink = a.th.text2
					}
					ui.Row(c.Key(i)).MaxWidth(width-12).AlignItems(ui.Center).Gap(5).Padding(3, 7).Children(func() { relationLabel(c, tiles[i], title, ink) })
				}
			})
		})
	})
}

func relationLabel(c *ui.Context, tile objectTile, title string, ink ui.Color) {
	if tile.svg != nil {
		tile.element(c, 17)
	}
	tsUI.on(ui.Text(c, title)).TextColor(ink).SingleLine().Shrink(1).MinWidth(0)
}
