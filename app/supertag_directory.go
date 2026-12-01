package main

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Include tags used in the graph and templates that have never been used.
func (g *graph) eachSupertag(visit func(key, name string)) {
	builtIn := strings.ToLower(actionSupertag)
	visit(builtIn, actionSupertag)
	for key, p := range g.byName {
		if key != builtIn && (g.supertags[key] > 0 || templateBlock(p) != nil) {
			visit(key, p.name)
		}
	}
	for key := range g.supertags {
		if key != builtIn && g.byName[key] == nil {
			visit(key, key)
		}
	}
}

func (a *app) supertagsView(c *ui.Context) {
	th := a.th
	query := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(a.supertagQuery), "#"))
	query = strings.ToLower(query)
	var names []string
	a.g.eachSupertag(func(key, name string) {
		if strings.Contains(key, query) {
			names = append(names, name)
		}
	})
	slices.SortFunc(names, func(x, y string) int {
		return strings.Compare(strings.ToLower(x), strings.ToLower(y))
	})
	ui.Column(c.Key("supertag directory")).Width(itemMaxW).MaxWidthPercent(100).AlignSelf(ui.Center).Grow(1).
		Padding(16, a.gut, 0, a.gut).Gap(12).Children(func() {
		tsTitle.on(ui.Text(c, "Supertags")).TextColor(th.text)
		ui.Row(c.Key("supertag filter")).Height(34).PaddingX(10).Gap(8).AlignItems(ui.Center).
			Background(th.raised).Radius(6).Border(1, th.taskRim).Shrink(0).Children(func() {
			iconEl(c, "search", th.text2)
			ui.TextInputBase(c, &a.supertagQuery).Label("Filter supertags").Placeholder("Filter supertags").
				TextColor(th.text).PlaceholderColor(th.text2).Grow(1)
		})
		if len(names) == 0 {
			tsUI.on(ui.Text(c, "No matching supertags")).TextColor(th.text2)
			return
		}
		a.supertagList.Key = func(i int) any { return names[i] }
		ui.List(c, &a.supertagList, len(names), func(i int) {
			name := names[i]
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				open := a.menuRow(c, "open", "hashtag", name, true).Grow(1).Focusable()
				if open.Clicked() || open.Shortcut(0, ui.KeyEnter) {
					a.navigate(place{p: a.g.page(name), tagDetail: true})
				}
				if a.iconButton(c, "configure", "settings", "Configure "+name, true).Clicked() {
					p := a.g.page(name)
					a.navigate(place{p: p})
					a.configureSupertag(p)
				}
			})
		}).Grow(1)
	})
}
