package main

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// taggedBlock is a block that has a tag, or a page that has it (b is the
// page's header block, b.Pre).
type taggedBlock struct {
	p *pageState
	b *core.Block
}

// walkTagged visits each tag of each block, and of the page (its header
// block). The template is data for future instances, even if a default
// contains a tag.
func walkTagged(blocks []*core.Block, visit func(*core.Block, string)) {
	walkTaggedWith(blocks, supertagNames, visit)
}

// walkTaggedWith is walkTagged reading each text's names with names.
func walkTaggedWith(blocks []*core.Block, names func(string, func(string)), visit func(*core.Block, string)) {
	if len(blocks) == 0 {
		return
	}
	var cur *core.Block
	each := func(name string) { visit(cur, name) } // one closure, not one a block
	for _, b := range blocks {
		if b.Pre { // the page's own tags: its header's tag line, as core reads it
			for _, tag := range core.PreHeader(b, nil).Tags {
				visit(b, tag)
			}
			continue
		}
		if core.IsTemplate(b) {
			continue
		}
		cur = b
		blockSupertagNamesWith(b, names, each)
		walkTaggedWith(b.Children, names, visit)
	}
}

// tagged is g.taggedBlocks(name), collected once per change: kept until
// an edit or a change to the index, for up to taggedKeep tags (more than
// a window shows queries of); past that, one goes for each new one.
// Callers do not change the slice.
func (a *app) tagged(name string) []taggedBlock {
	at := [2]int{a.edits, a.g.gen}
	if a.taggedAt != at || a.taggedOf == nil {
		a.taggedOf, a.taggedAt = map[string][]taggedBlock{}, at
	}
	key := strings.ToLower(name)
	if t, ok := a.taggedOf[key]; ok {
		return t
	}
	if len(a.taggedOf) >= taggedKeep {
		for k := range a.taggedOf {
			delete(a.taggedOf, k)
			break
		}
	}
	taggedWalks++
	t := a.g.taggedBlocks(name)
	a.taggedOf[key] = t
	return t
}

const taggedKeep = 256

// taggedWalks counts the tagged blocks collected: tests hold it to once
// per change.
var taggedWalks int

func (g *graph) taggedBlocks(name string) []taggedBlock {
	var pages []*pageState
	key := strings.ToLower(name)
	for p := range g.supertags[key] {
		pages = append(pages, p)
	}
	sortPages(pages)
	var tagged []taggedBlock
	for _, p := range pages {
		var last *core.Block
		walkTagged(p.doc.Blocks, func(b *core.Block, name string) {
			if b != last && strings.ToLower(name) == key {
				tagged = append(tagged, taggedBlock{p, b})
				last = b
			}
		})
	}
	return tagged
}

func (a *app) supertagDetailView(c *ui.Context) {
	tag := a.shown
	name := a.g.supertagName(tag.name)
	view := a.tagView(name)
	all := a.tagged(name)
	arr := a.arrangement(name, a.filterResults(name, all), view)
	if len(all) == 0 && (!tag.exists || templateBlock(tag) == nil) && !tag.unsaved() && strings.ToLower(name) != actionKey {
		a.goTo = &place{pages: pagesAll} // the tag is gone: no use, no definition
		c.Invalidate()
	}
	rows, groups := arr.out, arr.groups
	fields := a.supertagFields(name)
	setView := func(v tableView) { a.setTagView(name, v) }
	th := a.th
	const (
		blockWidth, fieldWidth, pageWidth = 220, 110, 148
		blockGrow, fieldGrow, pageGrow    = 2.5, 1.3, 1.4
		columnGap, tablePad               = 8, 10
		rowHeight, rowGap                 = 34, 2
	)
	widths := make([]float32, len(fields)) // a date's column fits its longest day
	fieldsW := float32(0)
	for i, f := range fields {
		widths[i] = fieldWidth
		if a.fieldDefOf(name, f.name).TypeOf() == core.TypeDate {
			widths[i] = max(fieldWidth, a.dateColumnW(tableText()))
		}
		fieldsW += widths[i]
	}
	// A page result already links to its source in the title.
	showPage := arr.hasBlocks || view.Sort == columnPage
	minWidth := float32(blockWidth) + fieldsW + float32(columnGap*len(fields)+2*tablePad)
	if showPage {
		minWidth += pageWidth + columnGap
	}
	heading := func(col, label string, width, weight, pad float32) {
		ui.Column(c.Key("heading " + col)).Width(width).Grow(weight).Shrink(0).Children(func() {
			ui.Row(c).Height(pick[float32](a.phone || onIOS, 36, 28)).AlignItems(ui.Center).Children(func() {
				if col == columnTitle || col == columnPage {
					a.sortHeading(c, col, label, view, setView)
				} else {
					a.propertyHeading(c, tag, a.fieldDefOf(name, col), view, setView, pad)
				}
			})
		})
	}
	results := ui.Column(c.Key("supertag results")).MaxWidthPercent(100).AlignSelf(ui.Center).Grow(1)
	if view.Cards {
		results.Width(itemMaxW)
	} else {
		results.WidthPercent(100).MaxWidth(1540)
	}
	results.Padding(pick[float32](view.Cards, 28, 16), 14, 0, 14).Gap(pick[float32](view.Cards, 20, 12)).Children(func() {
		// No title: the sidebar's row and the breadcrumb name the tag. One
		// toolbar: New at the left; the view, sort, group, filter and the
		// tag's menu at the right, wrapping under at a narrow width.
		toolbar := ui.Row(c.Key("tag toolbar")).Wrap().AlignItems(ui.Center).Gap(8).Role(ui.RoleToolbar).Label("#" + name).Shrink(0)
		if view.Cards { // on the grid's edges: its inset, and the room kept for its scroll bar
			toolbar.Padding(0, cardsPadX+cardsBarW, 0, cardsPadX+2)
		}
		toolbar.Children(func() {
			a.cardsHeading(c, name, len(arr.out), len(all)) // the tag and its count lead the row, as the cards' do
			if !a.pickerType(name) && a.toolButton(c, "create", "plus", "New", "New", false).Clicked() {
				a.finishSupertagEdit(true)
				a.createTaggedBlock(tag)
				c.Invalidate()
			}
			ui.Box(c.Key("toolbar gap")).Grow(1).Shrink(1).MinWidth(0)
			ui.Row(c.Key("view controls")).Wrap().AlignItems(ui.Center).Gap(6).Shrink(1).MinWidth(0).Children(func() {
				var names []string
				for _, f := range fields {
					names = append(names, f.name)
				}
				a.viewSwitch(c, view, func(v tableView) { // the other layout opens on the same first result
					if v.Cards != view.Cards {
						if i := a.firstResultShown(arr, view.Cards); i < len(arr.out) {
							a.viewAnchor, a.anchorCards, a.anchorTries = arr.out[i].b, v.Cards, 0
						}
					}
					setView(v)
				})
				if !view.Cards {
					ui.Row(c.Key("fields toolbar")).Role(ui.RoleToolbar).Label("Fields on #" + name).AlignItems(ui.Center).Gap(4).Children(func() {
						a.supertagFieldAction(c, tag, nil)
					})
				}
				a.sortControl(c, names, view, setView)
				if len(fields) > 0 {
					a.groupControl(c, names, view, setView, false)
				}
				if a.tagFilterControl(c, name, true) {
					results := a.arrangement(name, a.filterResults(name, all), view).out
					if len(results) > 0 {
						a.openSource(c, results[0].p, results[0].b, false)
					}
				}
				a.toolButton(c, "tag options", "ellipsis", "Supertag options", "Supertag options", false).Menu(func(m *ui.Menu) {
					definition := a.supertagDefinitionSheet(tag)
					if m.Item(pick(definition == nil, "Edit definition", "Close definition")).Chosen() {
						a.finishSupertagEdit(true)
						if definition == nil {
							a.openSupertagDefinition(tag)
						} else {
							a.paneShut = definition
						}
						c.Invalidate()
					}
					if m.Item("Change icon and colour…").Chosen() {
						a.openIconPicker(name)
						c.Invalidate()
					}
					if m.Item("Reset view").Disabled(view == defaultTagView).Chosen() {
						setView(defaultTagView)
						c.Invalidate()
					}
					m.Separator()
					if m.Item("Delete tag…").Chosen() {
						a.askDeleteTag(name)
						c.Invalidate()
					}
				})
			})
		})
		if len(rows) == 0 && len(all) > 0 {
			tsUI.on(ui.Text(c, "No matches. Clear the filter to see all notes.")).TextColor(th.text2).PaddingX(10)
			return
		}
		if view.Cards {
			if len(rows) == 0 {
				tsUI.on(ui.Text(c, "Nothing has this tag yet")).TextColor(th.text2).PaddingX(10)
				return
			}
			a.cardGrid(c, name, arr)
			return
		}
		var head ui.Element
		ui.Column(c.Key("table header box")).Shrink(0).Children(func() {
			ui.Row(c.Key("table header")).AlignItems(ui.Center).Shrink(0).Children(func() {
				head = ui.Row(c.Key("tagged block headings")).Clip().Grow(1).MinWidth(0)
				head.Children(func() {
					ui.Row(c).MinWidth(minWidth).Grow(1).Gap(columnGap).Padding(3, tablePad).Children(func() {
						heading(columnTitle, "Title", blockWidth, blockGrow, 0)
						for i, field := range fields {
							heading(field.name, field.name, widths[i], fieldGrow, supertagCellPad)
						}
						if showPage {
							heading(columnPage, "From page", pageWidth, pageGrow, 0)
						}
					})
				})

			})
			ui.Box(c.Key("header rule")).FillWidth().Height(1).Shrink(0).Background(a.cardRim()) // a hairline, not a bar
		})
		count := max(1, arr.count())
		if a.viewAnchor != nil && !a.anchorCards { // from the cards: the same first result in view
			at := resultIndex(arr, a.viewAnchor)
			for i := 0; i < arr.count(); i++ {
				if at >= 0 && arr.line(i) == at {
					if i > 0 && arr.line(i-1) < 0 {
						i-- // the first of its group: from the heading
					}
					a.supertagNodes.ScrollTo(i, ui.Start)
					break
				}
			}
			a.viewAnchor = nil
		}
		a.supertagNodes.Key = func(i int) any {
			if len(rows) == 0 {
				return "empty"
			}
			if l := arr.line(i); l < 0 {
				return "group " + groups[-1-l].id
			}
			return a.id(rows[arr.line(i)].b)
		}
		list := ui.List(c, &a.supertagNodes, count).Grow(1).MinHeight(0).RowWidth(minWidth).
			MaxHeight(float32(count)*(rowHeight+rowGap) + 14).Gap(rowGap).
			TrackScroll(&a.supertagScroll).KeepScrollbars(false)
		list.Rows(func(rowUI ui.ListRow) {
			c, i := rowUI.Context, rowUI.Index
			if len(rows) == 0 {
				tsUI.on(ui.Text(c, "Nothing has this tag yet")).TextColor(th.text2).Height(rowHeight).PaddingX(tablePad)
				return
			}
			if l := arr.line(i); l < 0 {
				ui.Row(c).Height(rowHeight).PaddingX(tablePad).AlignItems(ui.End).Padding(0, tablePad, 4, tablePad).Children(func() {
					a.groupHeading(c, groups[-1-l])
				})
				return
			}
			entry := rows[arr.line(i)]
			r := ui.Row(c).Height(rowHeight).Gap(columnGap).PaddingX(tablePad).AlignItems(ui.Center).Radius(5)
			if i%2 == 1 {
				r.Background(th.hover.Alpha(0.36))
			}
			if r.Hovered() {
				r.Background(th.hover)
			}
			r.Children(func() {
				ui.Row(c).Width(blockWidth).Grow(blockGrow).Shrink(0).AlignItems(ui.Center).Gap(4).Children(func() {
					if entry.b.Pre { // a tagged page: its title, a link to it
						t := tableText().on(ui.Text(c.Key("source"), entry.p.name)).SingleLine().Grow(1).Shrink(1).MinWidth(0).
							TextColor(th.link).Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable().Tooltip(entry.p.name)
						a.sourceLink(c, t, entry.p, nil)
						return
					}
					if m := marker(entry.b.Content); m != "" {
						a.checkbox(c, row{p: entry.p, b: entry.b, projected: true}, m, 22)
					}
					runs := queryRuns(firstLine(entry.b.Content), name, th, a.g.resolve, a.g.supertagName)
					title := tableText().on(ui.RichText(c.Key("source"), spansOf(runs)...)).SingleLine().Grow(1).Shrink(1).MinWidth(0).
						Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable().Tooltip("Open original block")
					a.sourceLink(c, title, entry.p, entry.b)
				})
				for i, field := range fields {
					value := a.fieldValue(entry.b, field.name)
					ui.Row(c.Key(field.name)).Width(widths[i]).Grow(fieldGrow).Shrink(0).AlignItems(ui.Center).Children(func() {
						a.supertagValue(c, supertagCell{table: true, p: entry.p, b: entry.b, tag: name, field: field.name, in: a.sheet}, value, "Edit "+field.name)
					})
				}
				if !showPage {
					return
				}
				// The page, where it says more than the title does.
				pageName := entry.p.name
				if entry.b.Pre || strings.EqualFold(strings.TrimSpace(plainRuns(queryRuns(firstLine(entry.b.Content), name, th, a.g.resolve, a.g.supertagName))), pageName) {
					pageName = ""
				} else {
					pageName = entry.p.shownName() // a day as Dec 4, 2026
				}
				page := tsCaption.on(ui.Text(c.Key("page"), pageName)).SingleLine().TextColor(th.link).Width(pageWidth).Grow(pageGrow).Shrink(0)
				if pageName != "" {
					a.sourceLink(c, page.Role(ui.RoleButton).Focusable().Cursor(ui.CursorPointer).Tooltip("Open page · Shift-click to open beside"), entry.p, nil)
				}
			})
		})
		head.ScrollWith(list)
	})
}
