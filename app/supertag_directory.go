package main

import (
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Include tags used in the graph and templates that have never been used.
func (g *graph) eachSupertag(visit func(key, name string)) {
	builtIn := strings.ToLower(actionSupertag)
	visit(builtIn, actionSupertag)
	for key, p := range g.byName {
		if key != builtIn && templateBlock(p) != nil && len(g.supertags[key]) == 0 {
			visit(key, p.name)
		}
	}
	for key := range g.supertags {
		if key != builtIn {
			visit(key, g.supertagName(key))
		}
	}
}

// actionKey is the built-in supertag's key.
var actionKey = strings.ToLower(actionSupertag)

func (g *graph) supertagName(name string) string {
	key := strings.ToLower(name)
	if key == actionKey {
		return actionSupertag
	}
	if p := g.byName[key]; p != nil && (p.exists || templateBlock(p) != nil) {
		return p.name
	}
	spelling, ok := g.spelling[key]
	if !ok {
		for _, n := range g.supertags[key] {
			if spelling == "" || n < spelling {
				spelling = n
			}
		}
		if g.spelling == nil {
			g.spelling = map[string]string{}
		}
		g.spelling[key] = spelling // bounded by the tags supertagName is asked about
	}
	if spelling != "" {
		return spelling
	}
	return name
}

func (a *app) supertagPlace(name string) place {
	return place{p: a.g.page(a.g.supertagName(name)), tagDetail: true}
}

func (a *app) supertagsView(c *ui.Context) {
	th := a.th
	ui.Column(c.Key("supertag directory")).Transition(surfaceMotion).Width(itemMaxW).MaxWidthPercent(100).AlignSelf(ui.Center).Grow(1).
		Padding(16, a.gut, 0, a.gut).Gap(12).Children(func() {
		sectionTitle().on(ui.Text(c, "Tags")).TextColor(th.headingColor())
		submit := a.directoryFilter(c)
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
		if len(names) == 0 {
			a.emptyResult(c, "search", "No matching tags")
			return
		}
		if submit {
			a.navigate(a.supertagPlace(names[0]))
			return
		}
		a.supertagList.Key = func(i int) any { return names[i] }
		ui.List(c, &a.supertagList, len(names), func(i int) {
			name := names[i]
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				open := ui.Row(c.Key("open")).Grow(1).MinWidth(0).Height(34).PaddingX(10).Gap(8).AlignItems(ui.Center).
					Radius(6).Cursor(ui.CursorPointer).Focusable().Role(ui.RoleButton).Label(name)
				open.Transition(hoverMotion)
				if open.Hovered() || open.Focused() {
					open.Background(th.hover)
				}
				open.Children(func() { // the tag, its fields, and how many pages and blocks have it
					listText().on(ui.RichText(c, supertagSpan("#"+name, th))).SingleLine().Shrink(1).MinWidth(0).MaxWidthPercent(75).Tooltip(name)
					var fields []string
					for _, f := range a.supertagFields(name) {
						fields = append(fields, f.name)
					}
					tsCaption.on(ui.Text(c.Key("fields"), strings.Join(fields, " · "))).TextColor(th.text2).
						SingleLine().Grow(1).Shrink(1).MinWidth(0).Tooltip(strings.Join(fields, " · "))
					n := a.g.tagBlocks[strings.ToLower(name)] // the index's count: no walk per frame
					tsCaption.on(ui.Text(c.Key("count"), strconv.Itoa(n))).TextColor(th.text2).Padding(2, 7).Radius(6).Background(th.hover).Shrink(0).
						Label(strconv.Itoa(n) + pick(n == 1, " has it", " have it"))
				})
				if open.Clicked() || open.Shortcut(0, ui.KeyEnter) {
					a.navigate(a.supertagPlace(name))
				}
				label := "Edit definition for " + name
				configure := a.iconButton(c, "configure", "settings", label, true).Tooltip(label).Focusable()
				if configure.Clicked() || configure.Shortcut(0, ui.KeyEnter) {
					to := a.supertagPlace(name)
					a.navigate(to)
					a.openSupertagDefinition(to.p)
				}
				del := a.iconButton(c, "delete", "trash-2", "Delete #"+name, true).Tooltip("Delete tag").Focusable()
				if del.Clicked() || del.Shortcut(0, ui.KeyEnter) {
					a.askDeleteTag(name)
				}
			})
		}).Grow(1)
	})
}

func (a *app) directoryFilter(c *ui.Context) bool {
	query := &a.supertagQuery
	th := a.th
	before := *query
	open := false
	label := "Filter supertags"
	bar := ui.Row(c.Key(label)).Height(36).Padding(0, 4, 0, 10).Gap(8).AlignItems(ui.Center).
		Background(th.raised).Radius(7).Border(1, th.taskRim).Shrink(0)
	bar.Children(func() {
		iconEl(c, "search", th.text2)
		input := tsUI.on(ui.TextInputBase(c.Key("filter"), query).Label(label).Placeholder("Filter tags")).
			TextColor(th.text).PlaceholderColor(th.text2).CaretColor(th.accent).SelectionColor(th.textSel).Grow(1).MinWidth(0).FocusRing(false).
			OnTextKey(func(k ui.TextKey) bool {
				if k.Mods != 0 || k.Key != ui.KeyEscape {
					return false
				}
				k.SetText("")
				*query = ""
				return true
			})
		open = input.Submitted()
		if open {
			c.Invalidate()
		}
		if input.Focused() {
			bar.Border(1, th.accent)
		}
		if *query != "" {
			if a.iconButton(c, "clear", "x", "Clear supertags filter", true).Clicked() {
				*query = ""
				c.Invalidate()
			}
		}
	})
	if before != *query {
		a.supertagList.ScrollTo(0, ui.Start)
	}
	return open
}
