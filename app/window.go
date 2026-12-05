package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// The sidebar starts with Journals and Supertags, then
// Favorites and All pages, each under a caption label. It is a
// virtualized list: a graph of thousands of pages builds only the rows
// in view.
const (
	sideLabel = iota
	sideJournal
	sideSupertags
	sideFavorite
	sidePage
)

type sideItem struct {
	kind  uint8
	label string     // sideLabel's text; a favorite's name
	p     *pageState // sidePage
}

const maxRecent = 8

// sideItems lists the sidebar's rows, made again when what they show
// changes.
func (a *app) sideItems() []sideItem {
	key := [2]int{a.g.filesGen, a.favGen}
	if a.side != nil && key == a.sideKey {
		return a.side
	}
	a.sideKey = key
	items := []sideItem{{kind: sideJournal, label: "Journals"}, {kind: sideSupertags, label: "Supertags"}}
	if len(a.favorites) > 0 {
		items = append(items, sideItem{kind: sideLabel, label: "Favorites"})
		for _, n := range a.favorites {
			items = append(items, sideItem{kind: sideFavorite, label: n})
		}
	}
	items = append(items, sideItem{kind: sideLabel, label: "All pages"})
	for _, p := range a.fileList() {
		if !p.journal() {
			items = append(items, sideItem{kind: sidePage, p: p})
		}
	}
	a.side = items
	return items
}

// markIndex is the first sidebar row showing what the note shows, or -1:
// a page in both Favorites and All pages is marked only once.
func (a *app) markIndex(items []sideItem) int {
	if a.supertagDirectory || a.supertagDetail {
		for i, item := range items {
			if item.kind == sideSupertags {
				return i
			}
		}
		return -1
	}
	for i, it := range items {
		switch it.kind {
		case sideLabel, sideSupertags:
			continue
		case sideJournal:
			if a.journal {
				return i
			}
			continue
		}
		p := it.p
		if p == nil {
			p = a.g.find(it.label)
		}
		if !a.journal && p != nil && p == a.shown {
			return i
		}
	}
	return -1
}

func (a *app) sidebar(c *ui.Context) {
	if a.sideHidden {
		return
	}
	items := a.sideItems()
	a.sideList.Key = func(i int) any {
		it := items[i]
		switch it.kind {
		case sidePage:
			return "page " + it.p.rel
		case sideFavorite:
			return "favorite " + strings.ToLower(it.label)
		}
		return it.label
	}
	mark := a.markIndex(items)
	ui.Column(c).Width(sidebarW).Shrink(0).Children(func() {
		// The top strip (DESIGN.md 0.10): empty but for the traffic lights
		// at its left and the sidebar toggle at its right end, on the
		// header's centre line; it drags the window and zooms it on a
		// double click.
		ui.Row(c.Key("strip")).Height(stripH).Shrink(0).PaddingX(12).AlignItems(ui.Center).Justify(ui.End).DragWindow().Children(func() {
			a.sideToggle(c)
		})
		ui.List(c, &a.sideList, len(items), func(i int) {
			it := items[i]
			last := i == len(items)-1
			ui.Column(c).Padding(0, 12, pick(last, float32(24), 0), 12).Children(func() {
				if it.kind == sideLabel {
					labelText(c, it.label).TextColor(a.th.text2).Padding(18, 10, 6, 10)
					return
				}
				a.sideRow(c, it, i == mark)
			})
		}).Grow(1)
		a.updateRow(c)
	})
}

// sideRow is one row: 28 tall, a 16px icon and the label in ui type, a
// hover wash, the page shown on a neutral wash with its label in text
// color at 500. A page row shows, on hover, the star that
// makes it a favorite or not. Only the marked row (the first showing the
// page) gets the selection; a repeat of it lower down looks like any row.
func (a *app) sideRow(c *ui.Context, it sideItem, marked bool) {
	th := a.th
	name := it.label
	var p *pageState
	current := false
	switch it.kind {
	case sideJournal:
		current = a.journal && !a.supertagDirectory && !a.supertagDetail
	case sideSupertags:
		current = a.supertagDirectory || a.supertagDetail
	case sidePage:
		p, name = it.p, it.p.name
		fallthrough
	default:
		if p == nil {
			p = a.g.find(name)
		}
		current = !a.journal && !a.supertagDirectory && !a.supertagDetail && p != nil && p == a.shown
	}
	r := ui.Row(c).Height(28).PaddingX(10).AlignItems(ui.Center).Radius(6).Gap(8).Transition(hoverMotion)
	t, w := th.sideText, tsUI.weight
	hovered := r.Hovered()
	switch {
	case current && marked:
		r.Background(th.sideChosen)
		t, w = th.text, 500
	case hovered:
		r.Background(th.hover)
	}
	starClicked := false
	r.Children(func() {
		icon := "file-text"
		switch it.kind {
		case sideJournal:
			icon = "calendar-days"
		case sideSupertags:
			icon = "hashtag"
		}
		iconEl(c, icon, pick(current && marked, th.text, th.text2))
		tsUI.w(w).on(ui.Text(c, name)).TextColor(t).SingleLine().Grow(1)
		if it.kind == sideJournal || it.kind == sideSupertags {
			return
		}
		fav := a.isFavorite(name)
		star := ui.Box(c.Key("star")).Size(16, 16).Shrink(0).Cursor(ui.CursorPointer).
			Label(pick(fav, "Remove from favorites", "Add to favorites"))
		col := pick(star.Hovered(), th.text2, th.text3)
		if fav {
			col = th.accent
		}
		show := hovered || it.kind == sideFavorite && fav && current && marked
		star.Draw(func(pt *ui.Painter, rc ui.Rect) {
			if show {
				drawIcon(pt, rc, pick(fav, "star-filled", "star"), 16, col)
			}
		})
		if star.Clicked() {
			starClicked = true
			a.toggleFavorite(name)
		}
	})
	if it.kind != sideJournal && it.kind != sideSupertags {
		r.ContextMenu(func(m *ui.Menu) { a.pageMenu(c, m, name) })
	}
	if !r.Clicked() || starClicked || current && !(it.kind == sideSupertags && a.supertagDetail) {
		return
	}
	switch it.kind {
	case sideJournal:
		a.navigate(place{journal: true})
	case sideSupertags:
		a.navigate(place{supertags: true})
	default:
		if p == nil {
			p = a.g.page(name)
		}
		if err := a.openPage(p); err != nil {
			a.notice = err.Error()
		}
	}
}

// --- Favorites: logseq/config.edn's :favorites, as Logseq keeps them ----

func (a *app) configPath() string { return configPath(a.dir) }

func configPath(dir string) string { return filepath.Join(dir, "logseq", "config.edn") }

// loadFavorites reads the favorites from the graph's config.
func (a *app) loadFavorites() {
	data, _ := os.ReadFile(a.configPath())
	a.favorites = core.Favorites(string(data))
	a.favGen++
}

func (a *app) isFavorite(name string) bool {
	for _, f := range a.favorites {
		if strings.EqualFold(f, name) {
			return true
		}
	}
	return false
}

// toggleFavorite adds name to the favorites or takes it out, writing
// only the :favorites entry of the config, atomically.
func (a *app) toggleFavorite(name string) {
	data, err := os.ReadFile(a.configPath())
	if err != nil && !os.IsNotExist(err) {
		a.notice = "Could not read the config: " + err.Error()
		return
	}
	favs := core.Favorites(string(data))
	var next []string
	found := false
	for _, f := range favs {
		if strings.EqualFold(f, name) {
			found = true
			continue
		}
		next = append(next, f)
	}
	if !found {
		next = append(next, name)
	}
	if err := os.MkdirAll(filepath.Dir(a.configPath()), 0o755); err != nil {
		a.notice = "Could not save the favorites: " + err.Error()
		return
	}
	if err := core.WriteFileAtomic(a.configPath(), []byte(core.SetFavorites(string(data), next))); err != nil {
		a.notice = "Could not save the favorites: " + err.Error()
		return
	}
	a.favorites = next
	a.favGen++
	a.configStamp, _ = stampOf(a.configPath())
}

// --- Recent: the pages last shown, newest first --------------------------

// visit puts p first among the recent pages. They are kept in recentFile
// when Grove has one (never in tests), one name a line.
func (a *app) visit(p *pageState) {
	next := []string{p.name}
	for _, n := range a.recent {
		if !strings.EqualFold(n, p.name) && len(next) < maxRecent {
			next = append(next, n)
		}
	}
	if strings.Join(next, "\n") == strings.Join(a.recent, "\n") {
		return
	}
	a.recent = next
	if a.recentFile != "" {
		_ = os.MkdirAll(filepath.Dir(a.recentFile), 0o755)
		_ = core.WriteFileAtomic(a.recentFile, []byte(strings.Join(next, "\n")+"\n"))
	}
}

// openStart shows what Settings says opens at start: today's journal (as
// newApp has it), or the page shown last, when it is still there.
func (a *app) openStart() {
	if a.prefs.Start != "last" || len(a.recent) == 0 {
		return
	}
	if p := a.g.find(a.recent[0]); p != nil {
		a.show(place{p: p})
	}
}

func (a *app) loadRecent() {
	if a.recentFile == "" {
		return
	}
	data, err := os.ReadFile(a.recentFile)
	if err != nil {
		return
	}
	a.recent = nil
	for _, n := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if n = strings.TrimSpace(n); n != "" && len(a.recent) < maxRecent {
			a.recent = append(a.recent, n)
		}
	}
}

// --- The window's keys and standing controls -----------------------------

// chordWindow is how soon the second key of a chord ("t l") must follow.
const chordWindow = time.Second

// navKeys are the keys that work anywhere: back and forward, the
// sidebar (Cmd+\) and search (Cmd+K).
func (a *app) navKeys(c *ui.Context) {
	for _, id := range a.menuRan { // the menu bar's, since the last frame
		a.runCommand(c, id)
	}
	a.menuRan = a.menuRan[:0]
	a.windowKeys(c)
}

// chordKeys are the keys that work while no text has the keyboard,
// Logseq's: "t l" toggles the sidebar, "g j" opens the journal, "g p"
// and "g n" the day before and after the one shown (today's, off a day).
func (a *app) chordKeys(c *ui.Context, el ui.Element) {
	now := c.Now()
	soon := func(t time.Time) bool { return !t.IsZero() && now.Sub(t) <= chordWindow }
	switch {
	case el.Shortcut(0, ui.KeyT):
		a.chordT, a.chordG = now, time.Time{}
	case el.Shortcut(0, ui.KeyG):
		a.chordG, a.chordT = now, time.Time{}
	case el.Shortcut(0, ui.KeyL):
		if soon(a.chordT) {
			a.sideHidden = !a.sideHidden
		}
		a.chordT, a.chordG = time.Time{}, time.Time{}
	default:
		var step int
		switch {
		case el.Shortcut(0, ui.KeyJ):
			step = 2
		case el.Shortcut(0, ui.KeyP):
			step = -1
		case el.Shortcut(0, ui.KeyN):
			step = 1
		default:
			return
		}
		if soon(a.chordG) {
			if step == 2 {
				a.navigate(place{journal: true})
			} else {
				a.stepDay(step)
			}
		}
		a.chordT, a.chordG = time.Time{}, time.Time{}
	}
}

// pageMenu is a sidebar page's context menu (a right-click or a
// Control-click): what the page's More menu does, for any page listed.
// Delete asks first, in the bar under the header.
func (a *app) pageMenu(c *ui.Context, m *ui.Menu, name string) {
	p := a.g.find(name)
	open := func() bool {
		if p == nil {
			p = a.g.page(name)
		}
		if err := a.openPage(p); err != nil {
			a.notice = err.Error()
			return false
		}
		return true
	}
	if m.Item("Open").Chosen() {
		open()
	}
	if m.Item("Open in sidebar").Chosen() {
		if p == nil {
			p = a.g.page(name)
		}
		a.pushPane(paneEntry{p: p})
	}
	m.Separator()
	if m.Item(pick(a.isFavorite(name), "Remove from favorites", "Add to favorites")).Chosen() {
		a.toggleFavorite(name)
	}
	journal := p != nil && p.journal()
	if m.Item("Rename…").Disabled(journal).Chosen() && !journal && open() {
		a.startRename()
	}
	if m.Item("Add tag…").Chosen() && open() {
		a.startPageTag(c, p)
	}
	if m.Item("Copy page as Markdown").Disabled(p == nil).Chosen() && p != nil {
		a.flushEditing()
		c.WriteClipboard(string(core.Serialize(p.doc)))
		a.notice = fmt.Sprintf("Copied %q as Markdown.", p.name)
	}
	m.Separator()
	gone := p == nil || !p.exists
	if m.Item("Delete page…").Disabled(gone).Chosen() && !gone {
		a.deleteAsk = p
	}
}

// deleteBar asks before a page chosen in the sidebar's menu is deleted:
// its file goes to the graph's recycle folder, as Delete page does.
func (a *app) deleteBar(c *ui.Context) {
	p := a.deleteAsk
	if p != nil && !p.exists { // gone by other means
		a.deleteAsk, p = nil, nil
	}
	if p == nil {
		return
	}
	th := a.th
	ui.Row(c.Key("delete bar")).Padding(8, 64).Gap(8).AlignItems(ui.Center).Background(th.canceled.Alpha(0.12)).Label("Delete page").Children(func() {
		tsUI.on(ui.Text(c, fmt.Sprintf("Delete %q? Its file moves to the graph's recycle folder.", p.name))).TextColor(th.text).Grow(1)
		if a.button(c, "confirm delete", "Delete", true).Clicked() {
			a.deleteAsk = nil
			a.deletePage(p)
			c.Invalidate()
		}
		if a.button(c, "cancel delete", "Cancel", false).Clicked() {
			a.deleteAsk = nil
			c.Invalidate()
		}
	})
}
