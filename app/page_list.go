package main

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// collectionWidth is the Trash screen's widest, its rows needing room for
// their metadata; listInset is an All pages row's side padding.
const (
	collectionWidth = 1120
	listInset       = 10
)

// The lists of pages the sidebar's Notes rows open in the note's place:
// every page (journals have their own row), or those that carry no tag
// at all. A row is the page's title, its tags and the day its file last
// changed; a click opens the page.
const (
	pagesAll      = 1
	pagesUntagged = 2
	pagesTrash    = 3 // the deleted pages: trash.go
)

// pageListTitle names a list: Untagged is a filter of All pages, not a
// list of its own.
func pageListTitle(which uint8) string {
	if which == pagesTrash {
		return "Trash"
	}
	return "All pages"
}

// pageListPages are the pages a list shows, by name, made again when the
// files or the index change.
func (a *app) pageListPages(which uint8) []*pageState {
	key := [2]int{a.g.filesGen, a.g.tagsGen}                // each list its own: going between them makes none again
	if a.pageRowsOK[which] && key == a.pageRowsKey[which] { // an empty list is kept too
		return a.pageRows[which]
	}
	listBuilds++
	var out []*pageState
	for _, p := range a.fileList() {
		if p.journal() || which == pagesUntagged && len(p.supertags) > 0 {
			continue
		}
		out = append(out, p)
	}
	a.pageRows[which], a.pageRowsKey[which], a.pageRowsOK[which] = out, key, true
	return out
}

// listBuilds and markScans count page lists made and sidebar marks
// looked for: tests hold them to once per change.
var listBuilds, markScans int

// pageTags are the tags a page carries, on itself or its blocks, by name.
func (a *app) pageTags(p *pageState) []string {
	var names []string
	for key := range p.supertags {
		names = append(names, a.g.supertagName(key))
	}
	slices.SortFunc(names, func(x, y string) int { return strings.Compare(strings.ToLower(x), strings.ToLower(y)) })
	return names
}

// lastChanged is when the page's file last changed, as Grove last read
// or wrote it; zero for a page without a file.
func lastChanged(p *pageState) time.Time {
	// A write holds the lock (a slow iCloud or network save, with its
	// retries): the window never waits for it, and shows the time last read.
	if p.st == nil {
		return p.stamp.mod
	}
	if p.st.mu.TryLock() {
		p.listedMod = p.st.stamp.mod
		p.st.mu.Unlock()
	} else if p.listedMod.IsZero() {
		return p.stamp.mod // not read from the store yet: the time it was loaded with
	}
	return p.listedMod
}

func (a *app) pageListView(c *ui.Context) {
	th := a.th
	pages := a.pageListPages(a.pageList)
	title := pageListTitle(a.pageList)
	// The note's column, so the title stays put from a page to the list; a
	// row's own 10 of padding reaches into the gutter, its icon on the edge.
	ui.Column(c.Key(a.pageList)).Transition(surfaceMotion).Width(itemMaxW).MaxWidthPercent(100).AlignSelf(ui.Center).Grow(1).
		Padding(16, a.gut-listInset, 0, a.gut-listInset).Gap(12).Children(func() {
		ui.Row(c.Key("title")).AlignItems(ui.Baseline).Gap(10).PaddingX(listInset).Children(func() {
			tsTitle.on(ui.Text(c, title)).TextColor(th.text)
			tsCaption.on(ui.Text(c.Key("count"), plural(len(pages), "page"))).TextColor(th.text2)
		})
		a.pageListFilter(c)
		if len(pages) == 0 {
			a.emptyResult(c, "file-text", pick(a.pageList == pagesAll, "No pages yet", "Every page has a tag"))
			return
		}
		a.pageListState.Key = func(i int) any { return pages[i].rel }
		ui.List(c, &a.pageListState, len(pages), func(i int) {
			p := pages[i]
			r := ui.Row(c).Height(a.controlHeight(34)).PaddingX(listInset).Gap(10).AlignItems(ui.Center).Radius(6).
				Cursor(ui.CursorPointer).Focusable().Role(ui.RoleButton).Label(p.name)
			r.Transition(hoverMotion)
			if r.Hovered() || r.Focused() {
				r.Background(th.hover)
			}
			r.Children(func() {
				a.pageIcon(c, p, th.text2)
				listText().on(ui.Text(c.Key("name"), p.name)).TextColor(th.text).SingleLine().Shrink(1).MinWidth(0)
				ui.Row(c.Key("tags")).Grow(1).Shrink(1).MinWidth(0).ClipX().Gap(10).Children(func() {
					for _, tag := range a.pageTags(p) {
						tsCaption.on(ui.Text(c.Key(tag), tag)).TextColor(th.text2).SingleLine().Shrink(0)
					}
				})
				if t := lastChanged(p); !t.IsZero() {
					day := shownDay(t.Format("2006-01-02"))
					tsCaption.on(ui.Text(c.Key("changed"), day)).TextColor(th.text2).SingleLine().Shrink(0).
						Label("Changed " + day)
				}
			})
			r.ContextMenu(func(m *ui.Menu) { a.pageMenu(c, m, p.name) }) // as the sidebar's pages had
			a.sourceLink(c, r, p, nil)
		}).Grow(1)
	})
}

// pageListFilter narrows All pages to the ones with no tag.
func (a *app) pageListFilter(c *ui.Context) {
	ui.Row(c.Key("page filter")).Shrink(0).PaddingX(listInset).Children(func() {
		settingsTrack(c.Key("track"), a.th).Role(ui.RoleRadioGroup).Label("Show").Children(func() {
			for _, o := range []struct {
				which uint8
				label string
			}{{pagesAll, "All"}, {pagesUntagged, "Untagged"}} {
				b := a.settingsSegment(c, o.label, a.pageList == o.which).Role(ui.RoleRadio).AccessSelected(a.pageList == o.which)
				if b.Clicked() && a.pageList != o.which {
					a.goTo = &place{pages: o.which}
					c.Invalidate()
				}
			}
		})
	})
}

// Keep empty collections aligned with the first result, including in split panes.
func (a *app) emptyResult(c *ui.Context, glyph, message string) {
	th := a.th
	ui.Row(c.Key("empty result")).Transition(surfaceMotion).AlignItems(ui.Center).Gap(12).Padding(14, 12).Children(func() {
		ui.Row(c.Key("symbol")).Padding(8).Radius(9).Background(th.accent.Alpha(.09)).Shrink(0).Children(func() {
			iconEl(c, glyph, th.accent)
		})
		tsUI.on(ui.Text(c.Key("message"), message)).TextColor(th.text2).Shrink(1).MinWidth(0)
	})
}

// Collection filters share keyboard handling and the same clear affordance.
func (a *app) filterInput(c *ui.Context, query *string, label, placeholder, clearLabel string) bool {
	th := a.th
	submit := false
	bar := ui.Row(c.Key(label)).Height(a.controlHeight(36)).Padding(0, 4, 0, 10).Gap(8).AlignItems(ui.Center).Background(th.panelFill()).Radius(8).Shrink(0)
	bar.Children(func() {
		iconEl(c, "search", th.text2)
		input := tsUI.on(ui.TextInputBase(c.Key("filter"), query).Label(label).Placeholder(placeholder)).
			TextColor(th.text).PlaceholderColor(th.text2).CaretColor(th.accent).SelectionColor(th.textSel).Grow(1).MinWidth(0).FocusRing(false).
			OnTextKey(func(k ui.TextKey) bool {
				if k.Mods != 0 || k.Key != ui.KeyEscape || *query == "" {
					return false
				}
				k.SetText("")
				*query = ""
				c.Invalidate()
				return true
			})
		submit = input.Submitted()
		if submit {
			c.Invalidate()
		}
		if input.Focused() {
			bar.Border(1, th.accent)
		}
		if *query != "" && a.iconButton(c, "clear", "x", clearLabel, true).Clicked() {
			*query = ""
			c.Invalidate()
		}
	})
	return submit
}
