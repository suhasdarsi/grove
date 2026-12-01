package main

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

type taggedBlock struct {
	p *pageState
	b *core.Block
}

// The template is data for future instances, even if a default contains a tag.
func walkTagged(blocks []*core.Block, visit func(*core.Block, string)) {
	for _, b := range blocks {
		if b.Pre || property(b, "supertag-template") == "true" {
			continue
		}
		blockSupertagNames(b, func(name string) { visit(b, name) })
		walkTagged(b.Children, visit)
	}
}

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
	rows := a.g.taggedBlocks(name)
	fields := a.supertagFields(name)
	th := a.th
	heading := func(label string, weight float32) {
		tsCaption.on(ui.Text(c, label)).SingleLine().TextColor(th.text2).Width(0).Grow(weight).MinWidth(0)
	}
	ui.Column(c.Key("supertag results")).Width(itemMaxW).MaxWidthPercent(100).AlignSelf(ui.Center).Grow(1).
		Padding(16, min(a.gut, float32(24)), 0, min(a.gut, float32(24))).Gap(12).Children(func() {
		tsTitle.on(ui.RichText(c, supertagSpan("#"+name, th))).SingleLine().Shrink(1)
		ui.Row(c.Key("tag actions")).AlignItems(ui.Center).Gap(8).Children(func() {
			if a.tagButton(c, "create", "Create new", true) {
				a.finishSupertagEdit(true)
				a.createTaggedBlock(tag)
				c.Invalidate()
			}
			if a.tagButton(c, "configure", "Edit definition", false) {
				a.finishSupertagEdit(true)
				a.openSupertagDefinition(tag)
				c.Invalidate()
			}
		})
		a.supertagFieldAction(c, tag, nil)
		ui.Row(c.Key("tagged block headings")).Gap(12).Padding(7, 10).Background(th.hover).Radius(5).Children(func() {
			heading("Tagged block", 3)
			for _, field := range fields {
				heading(field.name, 1)
			}
			heading("Page", 1.4)
		})
		if len(rows) == 0 {
			tsUI.on(ui.Text(c, "No tagged blocks")).TextColor(th.text2)
			return
		}
		a.supertagNodes.Key = func(i int) any { return a.id(rows[i].b) }
		ui.List(c, &a.supertagNodes, len(rows), func(i int) {
			entry := rows[i]
			r := ui.Row(c).Height(34).Gap(12).PaddingX(10).AlignItems(ui.Center).Radius(5)
			if r.Hovered() {
				r.Background(th.hover)
			}
			r.Children(func() {
				ui.Row(c).Width(0).Grow(3).MinWidth(0).AlignItems(ui.Center).Gap(4).Children(func() {
					if m := marker(entry.b.Content); m != "" {
						a.checkbox(c, row{p: entry.p, b: entry.b, projected: true}, m, 22)
					}
					runs := restRuns(firstLine(entry.b.Content), th, a.g.resolve, a.g.supertagName)
					title := tsUI.on(ui.RichText(c.Key("source"), spansOf(runs)...)).SingleLine().Grow(1).Shrink(1).MinWidth(0).
						Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable().Tooltip("Open original block")
					if title.Clicked() || title.Shortcut(0, ui.KeyEnter) {
						a.finishSupertagEdit(true)
						a.goTo = &place{p: entry.p, zoom: entry.p.doc.PathOf(entry.b)}
						c.Invalidate()
					}
				})
				for _, field := range fields {
					value := valueOfSupertagField(entry.b, field.name)
					ui.Row(c.Key(field.name)).Width(0).Grow(1).MinWidth(0).AlignItems(ui.Center).Children(func() {
						a.supertagValue(c, supertagCell{p: entry.p, b: entry.b, field: field.name}, value, "Edit "+field.name)
					})
				}
				tsCaption.on(ui.Text(c, entry.p.name)).SingleLine().TextColor(th.text2).Width(0).Grow(1.4).MinWidth(0)
			})
		}).Gap(2).Grow(1)
	})
}
