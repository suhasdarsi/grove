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
	if len(all) == 0 && templateBlock(tag) == nil && !tag.unsaved() {
		a.goTo = &place{pages: pagesAll} // the tag is gone: no use, no definition
		c.Invalidate()
	}
	rows, groups := arr.out, arr.groups
	fields := a.tagDefs(name)
	setView := func(v tableView) {
		delete(a.viewsBefore, tagViewKey(a.dir, name)) // the person's own choice: an undone field delete no longer brings the old one back
		a.setTagView(name, v)
	}
	th := a.th
	const (
		titleLeast, titleWidth         = 220, 360
		fieldWidth, pageWidth          = 110, 148
		blockGrow, fieldGrow, pageGrow = 2.5, 1.3, 1.4
	)
	rule := th.divider.Alpha(0.62)
	rowHeight := a.controlHeight(37)
	cols, hidden := a.tableColumns(name, all, fields, view)
	widths := make([]float32, len(cols)) // a date's column fits its longest day
	fieldsW := float32(0)
	for i, f := range cols {
		widths[i] = fieldWidth
		if f.TypeOf() == core.TypeDate {
			widths[i] = max(fieldWidth, a.dateColumnW(listText()))
		}
		fieldsW += widths[i]
	}
	// A page result already links to its source in the title.
	showPage := arr.hasBlocks || view.Sort == columnPage
	addWidth := float32(38)
	if edit := a.supertagEdit; edit != nil && edit.supertagCell == (supertagCell{p: tag}) {
		addWidth = 118
	}
	others := addWidth + fieldsW
	if showPage {
		others += pageWidth
	}
	var blockWidth, blockWeight, minWidth float32 // known with the view's width, below
	heading := func(col, label string, width, weight, pad float32) {
		ui.Column(c.Key("heading " + col)).Width(width).Grow(weight).Shrink(0).PaddingX(5).Children(func() {
			ui.Row(c).Height(a.controlHeight(32)).Gap(6).AlignItems(ui.Center).Children(func() {
				if col == columnTitle || col == columnPage {
					propertyIcon(c, pick(col == columnTitle, core.TypeText, core.TypeURL), th.text3)
					a.sortHeading(c, col, label, view, setView)
				} else {
					a.propertyHeading(c, tag, a.fieldDefOf(name, col), view, setView, pad)
				}
			})
		})
	}
	results := ui.Column(c.Key("supertag results " + name)).MaxWidthPercent(100).AlignSelf(ui.Center).Grow(1)
	inset := pick[float32](a.phone || results.Bounds().W < 600, 12, 26)
	// The title has titleWidth where the columns leave it that much, and
	// gives way down to titleLeast rather than scroll them out of sight.
	room := results.Bounds().W - 2*inset - others
	grows := float32(blockGrow + fieldGrow*float32(len(cols)))
	if showPage {
		grows += pageGrow
	}
	blockWidth, blockWeight = titleLeast, blockGrow
	if least := min(titleWidth, room); titleLeast+(room-titleLeast)*blockGrow/grows < least {
		blockWidth, blockWeight = least, 0 // the columns share what is left
	}
	minWidth = blockWidth + others
	results.WidthPercent(100).MaxWidth(max(1720, minWidth+2*inset)).Padding(20, inset, 0, inset).Children(func() {
		a.tagPageTitle(c, name, len(arr.out), len(all))
		toolbar := ui.Row(c.Key("tag toolbar")).Transition(surfaceMotion).Wrap().AlignItems(ui.Center).Gap(6).Role(ui.RoleToolbar).Label("#"+name).Shrink(0).BorderWidth(0, 0, 1, 0).BorderColor(rule)
		toolbar.Children(func() {
			ui.Box(c.Key("toolbar gap")).Grow(1).Shrink(1).MinWidth(0)
			var names []string
			for _, f := range fields {
				names = append(names, f.Name)
			}
			if hidden > 0 {
				a.emptyColumnsButton(c, name, hidden)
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
			options := a.toolButton(c, "tag options", "ellipsis", "Supertag options", "Supertag options", false)
			a.pickerMenu(c, options, func(m *ui.Menu) {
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
				if m.Item("Rename…").Chosen() {
					back := &place{p: tag, tagDetail: true}
					if err := a.openPage(tag); err != nil {
						a.notice = err.Error()
					} else { // the title, and back to the table once it is named
						a.startRename()
						a.renameBack = back
					}
					c.Invalidate()
				}
				m.Submenu("Colour", func(colors *ui.Menu) { a.tagColorItems(colors, name) })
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
			a.tagNewButton(c, tag)
		})
		a.tagNewInput(c, tag)
		if len(rows) == 0 && len(all) > 0 {
			a.emptyResult(c, "search", "No matches. Clear the filter to see all notes.")
			return
		}
		empty := func() {
			if e := a.supertagEdit; e == nil || !e.newNote {
				a.emptyResult(c, "file-text", "Nothing has this tag yet")
			}
		}
		var head ui.Element
		ui.Column(c.Key("table header box")).Shrink(0).Children(func() {
			ui.Row(c.Key("table header")).BorderWidth(0, 0, 1, 0).BorderColor(rule).AlignItems(ui.Center).Shrink(0).Children(func() {
				head = ui.Row(c.Key("tagged block headings")).Clip().Grow(1).MinWidth(0)
				head.Children(func() {
					ui.Row(c).MinWidth(minWidth - addWidth).Grow(1).Children(func() {
						heading(columnTitle, "Title", blockWidth, blockWeight, 0)
						for i, field := range cols {
							heading(field.Name, field.Name, widths[i], fieldGrow, supertagCellPad)
						}
						if showPage {
							heading(columnPage, "From page", pageWidth, pageGrow, 0)
						}

					})
				})
				ui.Row(c.Key("fields toolbar")).Role(ui.RoleToolbar).Label("Fields on #" + name).Width(addWidth).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
					a.supertagFieldAction(c, tag, nil)
				})
			})
		})
		if len(rows) == 0 {
			empty()
			return
		}
		count := arr.count()
		a.supertagNodes.Key = func(i int) any {

			if l := arr.line(i); l < 0 {
				return "group " + groups[-1-l].id
			}
			return a.id(rows[arr.line(i)].b)
		}
		list := ui.List(c.Key("table results"), &a.supertagNodes, count).Grow(1).MinHeight(0).RowWidth(minWidth).
			MaxHeight(float32(count)*rowHeight + 14).
			TrackScroll(&a.supertagScroll).KeepScrollbars(false)
		list.Rows(func(rowUI ui.ListRow) {
			c, i := rowUI.Context, rowUI.Index

			if l := arr.line(i); l < 0 {
				ui.Row(c).Height(rowHeight).AlignItems(ui.End).Padding(0, 6, 4, 6).Children(func() {
					a.groupHeading(c, groups[-1-l])
				})
				return
			}
			entry := rows[arr.line(i)]
			// Track the pointer immediately, even as the list recycles rows.
			r := ui.Row(c).Height(rowHeight).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(rule)

			if r.Hovered() {
				r.Background(th.hover)
			}
			r.Children(func() {
				ui.Row(c).Width(blockWidth).Grow(blockWeight).Shrink(0).AlignItems(ui.Center).PaddingX(6).Gap(7).Children(func() {
					if entry.b.Pre { // a tagged page: its title, a link to it
						a.pageIcon(c, entry.p, th.text3)
						t := listText().w(500).on(ui.Text(c.Key("source"), entry.p.name)).SingleLine().Grow(1).Shrink(1).MinWidth(0).
							TextColor(th.text).Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable()
						if a.textW(c, entry.p.name, listText().w(500)) > t.Bounds().W {
							a.tablePreview(c, t, entry.p.name, core.Field{})
						}
						a.sourceLink(c, t, entry.p, nil)
						return
					}
					if m := marker(entry.b.Content); m != "" {
						a.checkbox(c, row{p: entry.p, b: entry.b, projected: true}, m, 22)
					}
					runs := queryRuns(firstLine(entry.b.Content), name, th, a.g.resolve, a.g.supertagName)
					// Its links open; anywhere else opens the block.
					st := listText()
					title, _, onText := a.linkText(c, "source", entry.b, runs, uiFace, st.size, st.lh())
					title.SingleLine().Grow(1).Shrink(1).MinWidth(0).
						Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable().Tooltip("Open original block")
					if onText {
						a.openSource(c, entry.p, entry.b, openBesideRequested(title))
					} else if title.Shortcut(0, ui.KeyEnter) || title.Shortcut(ui.Shift, ui.KeyEnter) {
						a.openSource(c, entry.p, entry.b, title.Shortcut(ui.Shift, ui.KeyEnter))
					}
				})
				for i, field := range cols {
					value := a.fieldValue(entry.b, field.Name)
					ui.Row(c.Key(field.Name)).Width(widths[i]).Grow(fieldGrow).Shrink(0).HeightPercent(100).PaddingX(5).AlignItems(ui.Center).Children(func() {
						a.propertyValue(c, supertagCell{table: true, p: entry.p, b: entry.b, tag: name, field: field.Name, in: a.sheet}, field, value, "Edit "+field.Name)
					})
				}
				if !showPage {
					ui.Box(c).Width(addWidth).Shrink(0)
					return
				}
				// The page, where it says more than the title does.
				pageName := entry.p.name
				if entry.b.Pre || strings.EqualFold(strings.TrimSpace(plainRuns(queryRuns(firstLine(entry.b.Content), name, th, a.g.resolve, a.g.supertagName))), pageName) {
					pageName = ""
				} else {
					pageName = entry.p.shownName() // a day as Dec 4, 2026
				}
				page := tsCaption.on(ui.Text(c.Key("page"), pageName)).SingleLine().TextColor(th.link).Width(pageWidth).Grow(pageGrow).Shrink(0).PaddingX(6)
				if pageName != "" {
					a.sourceLink(c, page.Role(ui.RoleButton).Focusable().Cursor(ui.CursorPointer).Tooltip("Open page · Shift-click to open beside"), entry.p, nil)
				}
				ui.Box(c).Width(addWidth).Shrink(0)
			})
		})
		head.ScrollWith(list)
	})
}
