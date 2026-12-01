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

func (g *graph) taggedBlocks(name string) []taggedBlock {
	var pages []*pageState
	for p := range g.linked[strings.ToLower(name)] {
		pages = append(pages, p)
	}
	sortPages(pages)
	var tagged []taggedBlock
	for _, p := range pages {
		var collect func([]*core.Block)
		collect = func(blocks []*core.Block) {
			for _, b := range blocks {
				if b.Pre || property(b, "supertag-template") == "true" {
					continue
				}
				hasTag := false
				match := func(target string) { hasTag = hasTag || strings.EqualFold(target, name) }
				supertagNames(b.Content, match)
				for _, field := range b.Properties {
					supertagNames(field[1], match)
				}
				if hasTag {
					tagged = append(tagged, taggedBlock{p, b})
				}
				collect(b.Children)
			}
		}
		collect(p.doc.Blocks)
	}
	return tagged
}

func (a *app) supertagDetailView(c *ui.Context) {
	tag := a.shown
	rows := a.g.taggedBlocks(tag.name)
	var fields []string
	seen := map[string]bool{}
	for _, field := range a.supertagFields(tag.name) {
		key := strings.ToLower(field.name)
		if !seen[key] {
			fields = append(fields, field.name)
			seen[key] = true
		}
	}
	th := a.th
	heading := func(label string, weight float32) {
		tsCaption.on(ui.Text(c, label)).SingleLine().TextColor(th.text2).Width(0).Grow(weight).MinWidth(0)
	}
	ui.Column(c.Key("supertag results")).Width(itemMaxW).MaxWidthPercent(100).AlignSelf(ui.Center).Grow(1).
		Padding(16, a.gut, 0, a.gut).Gap(12).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			tsTitle.on(ui.Text(c, "#"+tag.name)).TextColor(th.text).SingleLine().Grow(1).Shrink(1).MinWidth(0)
			configure := a.button(c, "configure tag", "Edit fields", false).Focusable()
			if configure.Clicked() || configure.Shortcut(0, ui.KeyEnter) {
				a.navigate(place{p: tag})
				a.configureSupertag(tag)
			}
		})
		if len(rows) == 0 {
			tsUI.on(ui.Text(c, "No tagged blocks")).TextColor(th.text2)
			return
		}
		ui.Row(c.Key("tagged block headings")).Gap(12).Padding(7, 10).Background(th.hover).Radius(5).Children(func() {
			heading("Tagged block", 3)
			for _, field := range fields {
				heading(field, 1)
			}
			heading("Page", 1.4)
		})
		a.supertagNodes.Key = func(i int) any { return a.id(rows[i].b) }
		ui.List(c, &a.supertagNodes, len(rows), func(i int) {
			entry := rows[i]
			r := ui.Row(c).Height(34).Gap(12).PaddingX(10).AlignItems(ui.Center).Cursor(ui.CursorPointer).Focusable().Radius(5)
			if r.Hovered() {
				r.Background(th.hover)
			}
			r.Children(func() {
				ui.Row(c).Width(0).Grow(3).MinWidth(0).AlignItems(ui.Center).Gap(4).Children(func() {
					m := marker(entry.b.Content)
					if m != "" {
						a.checkbox(c, row{p: entry.p, b: entry.b, projected: true}, m, 22)
					}
					spans := restSpans(firstLine(entry.b.Content), th, a.g.resolve)
					ui.RichText(c, atWeight(spans)...).FontSize(tsUI.size).LineHeight(tsUI.lh()).SingleLine().Grow(1).Shrink(1).MinWidth(0)
				})
				for _, field := range fields {
					value := property(entry.b, strings.ToLower(field))
					for _, child := range entry.b.Children {
						if f, ok := readSupertagField(firstLine(child.Content)); ok && strings.EqualFold(f.name, field) {
							value = f.value
							break
						}
					}
					tsUI.on(ui.Text(c, value)).SingleLine().TextColor(th.text).Width(0).Grow(1).MinWidth(0)
				}
				tsCaption.on(ui.Text(c, entry.p.name)).SingleLine().TextColor(th.text2).Width(0).Grow(1.4).MinWidth(0)
			})
			if r.Clicked() || r.Shortcut(0, ui.KeyEnter) {
				a.goTo = &place{p: entry.p, zoom: entry.p.doc.PathOf(entry.b)}
				c.Invalidate()
			}
		}).Gap(2).Grow(1)
	})
}
