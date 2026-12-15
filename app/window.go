package main

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// The sidebar starts with Journals, then Favorites, then the notes by
// tag as in Bear: All pages and Untagged, which open a list of pages in
// the note's place, and every tag a page or block carries, by name, each
// opening its table. It is a virtualized list: a graph of thousands of
// tags builds only the rows in view.
const (
	sideLabel = iota
	sideJournal
	sideFavorite
	sideAllPages
	sideUntagged
	sideTag
	sideTags // the Tags heading: it opens the Supertags directory
	sideSettings
	sideKnowledge
)

type sideItem struct {
	kind  uint8
	label string     // sideLabel's text; a favorite's or a tag's name
	p     *pageState // unused; kept for tests that read a row's page
}

const maxRecent = 8

// sideItems lists the sidebar's rows, made again when what they show
// changes: the pages, the favorites or the index (a tag comes or goes).
func (a *app) sideItems() []sideItem {
	key := [3]int{a.g.filesGen, a.favGen, a.g.tagsGen} // not every edit: only one that adds or drops a tag
	if a.side != nil && key == a.sideKey {
		return a.side
	}
	a.sideKey = key
	items := []sideItem{{kind: sideJournal, label: "Journals"}}
	if len(a.favorites) > 0 {
		items = append(items, sideItem{kind: sideLabel, label: "Favorites"})
		for _, n := range a.favorites {
			items = append(items, sideItem{kind: sideFavorite, label: n})
		}
	}
	items = append(items, sideItem{kind: sideLabel, label: "Notes"},
		sideItem{kind: sideAllPages, label: "All pages"}, sideItem{kind: sideUntagged, label: "Untagged"})
	items = append(items, sideItem{kind: sideTags, label: "Tags"}) // always: the directory, even with no tags
	for _, name := range a.g.tagNames() {
		items = append(items, sideItem{kind: sideTag, label: name})
	}
	a.side = items
	return items
}

// tagNames are every tag a page or block carries, and every tag page
// with a definition, by name (case ignored): the sidebar's.
func (g *graph) tagNames() []string {
	var names []string
	g.eachSupertag(func(key, name string) {
		if key != actionKey || g.tagBlocks[key] > 0 || g.byName[key] != nil && templateBlock(g.byName[key]) != nil {
			names = append(names, name)
		}
	})
	slices.SortFunc(names, func(x, y string) int {
		return cmp.Or(strings.Compare(strings.ToLower(x), strings.ToLower(y)), strings.Compare(x, y))
	})
	return names
}

// sideCurrent is whether the row shows what the note shows.
func (a *app) sideCurrent(it sideItem) bool {
	switch it.kind {
	case sideLabel, sideSettings, sideKnowledge:
		return false
	case sideTags:
		return a.supertagDirectory
	case sideJournal:
		return a.journal && !a.offNote()
	case sideAllPages:
		return a.pageList == pagesAll
	case sideUntagged:
		return a.pageList == pagesUntagged
	case sideTag:
		return a.supertagDetail && a.shown != nil && strings.EqualFold(a.shown.name, it.label)
	}
	p := a.g.find(it.label)
	return !a.journal && !a.offNote() && p != nil && p == a.shown
}

// markIndex is the first sidebar row showing what the note shows, or -1:
// a page both a favorite and a tag is marked only once.
func (a *app) markIndex(items []sideItem) int {
	key := markKey{a.sideKey, a.shown, a.journal, a.supertagDirectory, a.supertagDetail, a.pageList}
	if a.markOK && key == a.markKey && len(items) > 0 && &items[0] == &a.side[0] {
		return a.mark
	}
	a.markKey, a.markOK, a.mark = key, true, a.findMark(items)
	return a.mark
}

// markKey is what the sidebar's mark depends on: its rows and the place.
type markKey struct {
	side              [3]int
	shown             *pageState
	journal, dir, tag bool
	pages             uint8
}

func (a *app) findMark(items []sideItem) int {
	markScans++
	for i, it := range items {
		if a.sideCurrent(it) {
			return i
		}
	}
	return -1
}

// offNote is whether the main pane shows a list (the tags' directory, a
// tag's table, a list of pages) rather than a note.
func (a *app) offNote() bool {
	return a.supertagDirectory || a.supertagDetail || a.pageList != 0
}

func (a *app) dismissNavigation() {
	a.menuOpen, a.deleteArmed, a.sideDrawer = false, false, false
	a.calOpen, a.calPick = false, nil
}

func (a *app) toggleSidebar() {
	if a.compactSplit {
		a.sideDrawer = !a.sideDrawer
	} else {
		a.sideHidden = !a.sideHidden
	}
}

func (a *app) drawerView(c *ui.Context) {
	if !a.sideDrawer {
		return
	}
	w, h := c.Size()
	ui.Overlay(c, func() {
		if ui.Box(c.Key("drawer scrim")).Absolute().Left(0).Top(0).Size(w, h).Background(ui.Hex("#000000").Alpha(0.20)).Clicked() {
			a.sideDrawer = false
			c.Invalidate()
		}
		top, _, bottom, left := c.SafeArea()
		typed(ui.Column(c.Key("drawer"))).Transition(drawerMotion).Absolute().Left(left).Top(top).Size(sidebarW, h-top-bottom).Background(a.th.background).Children(func() { a.sidebar(c) })
	})
}

func (a *app) sidebar(c *ui.Context) {
	items := a.sideItems()
	mark := a.markIndex(items)
	if a.knowledge.wide && !onIOS {
		k := &a.knowledge
		if k.rail == nil || k.railKey != a.sideKey {
			top := []sideItem{{kind: sideKnowledge, label: "Search"}, {kind: sideJournal, label: "Today"}, {kind: sideKnowledge, label: "Ask Grove"}, {kind: sideKnowledge, label: "Review"}, {kind: sideLabel, label: "Knowledge"}}
			for _, name := range collections {
				if name == "Tasks" {
					top = append(top, sideItem{kind: sideLabel, label: "Work"})
				}
				top = append(top, sideItem{kind: sideKnowledge, label: name})
			}
			top = append(top, sideItem{kind: sideKnowledge, label: "Activity"})
			for _, it := range items {
				switch it.kind {
				case sideFavorite:
					top = append(top, it)
				case sideLabel:
					if it.label == "Favorites" {
						top = append(top, it)
					}
				case sideTag:
					if !slices.ContainsFunc(collections, func(kind string) bool { return strings.EqualFold(it.label, a.predefined(kind)) }) {
						top = append(top, it)
					}
				}
			}
			k.rail = top
			k.railKey = a.sideKey
		}
		items = k.rail
		if mark == 0 {
			mark = 1
		} else if mark > 0 {
			mark = a.findMark(items)
		}
	}
	a.sideList.Key = func(i int) any {
		it := items[i]
		switch it.kind {
		case sideFavorite:
			return "favorite " + strings.ToLower(it.label)
		case sideTag:
			return "tag " + strings.ToLower(it.label)
		}
		return it.label
	}
	ui.Column(c.Key("navigation rail")).Transition(surfaceMotion).Width(sidebarW).FillHeight().Shrink(0).Children(func() {
		// The top strip (DESIGN.md 0.10): empty but for the traffic lights
		// at its left and the sidebar toggle at its right end, on the
		// header's centre line; it drags the window and zooms it on a
		// double click.
		ui.Row(c.Key("strip")).Height(stripH).Shrink(0).PaddingX(12).AlignItems(ui.Center).Justify(ui.End).DragWindow().Children(func() {
			if !onIOS {
				if bar := c.TitleBar(); bar.Height > 0 {
					ui.Box(c).Width(max(lightsEnd, bar.Left+8) - 12)
				} else {
					ui.Box(c).Width(9)
				}
				if a.knowledge.wide {
					brand := ui.Row(c.Key("brand")).AlignItems(ui.Center).Label("All pages").Role(ui.RoleButton).Focusable().Cursor(ui.CursorPointer).Tooltip("All pages")
					brand.Children(func() {
						ui.Icon(c, reiconSVG("leaf")).Size(22, 22).TextColor(a.th.tag)
						tsH1.on(ui.Text(c, "Grove")).Font(serifFaces).FontWeight(wt(500)).Padding(0, 7)
					})
					if brand.Clicked() || brand.Shortcut(0, ui.KeyEnter) || brand.Shortcut(0, ui.KeySpace) {
						a.navigate(place{pages: pagesAll})
						c.Invalidate()
					}
				}
				ui.Box(c).Grow(1)
			}
			a.sideToggle(c)
		})
		ui.List(c, &a.sideList, len(items), func(i int) {
			it := items[i]
			last := i == len(items)-1
			ui.Column(c).Padding(0, 8, pick(last, float32(14), 0), 8).Children(func() {
				if it.kind == sideLabel {
					tsUI.w(500).on(ui.Text(c, it.label)).TextColor(a.th.text2).Padding(18, 12, 4, 12)
					return
				}
				if it.kind == sideTags {
					a.tagsHeading(c, i == mark)
					return
				}
				if it.kind == sideKnowledge {
					a.knowledgeNav(c, it.label)
					return
				}
				a.sideRow(c, it, i == mark)
			})
		}).Grow(1)
		a.updateRow(c)
		ui.Column(c.Key("settings footer")).Shrink(0).Padding(4, 8, 8, 8).Children(func() {
			a.sideRow(c, sideItem{kind: sideSettings, label: "Settings"}, false)
		})
	})
}

func (a *app) navigationRow(c *ui.Context) ui.Element {
	return ui.Row(c).Height(a.controlHeight(28)).Shrink(0).PaddingX(12).AlignItems(ui.Center).Radius(8).Gap(8).Transition(hoverMotion)
}

// sideRow pairs a type tile with a list label, a
// hover wash, the row of what the note shows on a neutral wash with its
// label in text color at 500. A tag's row ends in how many pages and
// blocks have it (the index's count: no walk per frame); a favorite's
// shows, on hover, the star that takes it out. Only the marked row (the
// first showing it) gets the selection.
func (a *app) sideRow(c *ui.Context, it sideItem, marked bool) {
	th := a.th
	name := it.label
	current := a.sideCurrent(it) && marked
	r := a.navigationRow(c).Height(a.controlHeight(max(34, listText().line+10))).Gap(11).
		Cursor(ui.CursorPointer).Focusable().Role(ui.RoleListItem) // reached by Tab, opened by Enter or Space; its texts stay readable
	t, w := th.sideText, tsUI.weight

	hovered := r.Hovered()
	switch {
	case current:
		r.Background(th.sideChosen)
		t, w = th.text, 500
	case hovered:
		r.Background(th.hover)
	}
	if it.kind == sideTag {
		r.Label("Tag " + name).Tooltip(name)
	} else if it.kind == sideFavorite {
		r.Tooltip(name + " · Shift-click to open beside")
	} else if it.kind == sideSettings {
		r.Role(ui.RoleButton).Label(name).Cursor(ui.CursorPointer)
	}
	starClicked := false
	r.Children(func() {
		ink := pick(current, th.text, th.text2)
		var tile objectTile
		switch it.kind {
		case sideJournal:
			tile = a.tile(icon("calendar-days"), ink)
		case sideAllPages:
			tile = a.tile(icon("copy"), ink)
		case sideSettings:
			tile = a.tile(icon("settings"), ink)
		case sideTag:
			tile = a.tagTile(name, ink)
		case sideFavorite:
			tile = a.pageTile(a.g.find(name))
		}
		if tile.svg == nil {
			tile = a.tile(icon("file-text"), ink)
		}
		ui.Icon(c, tile.svg).Size(17, 17).Shrink(0).TextColor(tile.ink)
		listText().w(w).on(ui.Text(c, name)).TextColor(t).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		switch it.kind {
		case sideTag:
			n := a.g.tagBlocks[strings.ToLower(name)]
			tsCaption.on(ui.Text(c.Key("count"), strconv.Itoa(n))).TextColor(th.text3).Shrink(0).
				Label(strconv.Itoa(n) + pick(n == 1, " has it", " have it"))
			return
		case sideFavorite:
		default:
			return
		}
		fav := a.isFavorite(name)
		star := ui.Box(c.Key("star")).Size(16, 16).Shrink(0).Cursor(ui.CursorPointer).
			Label(pick(fav, "Remove from favorites", "Add to favorites"))
		col := pick(star.Hovered(), th.text2, th.text3)
		if fav {
			col = th.accent
		}
		show := hovered || fav && current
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
	switch it.kind {
	case sideFavorite:
		a.contextMenu(c, r, func(m *ui.Menu) { a.pageMenu(c, m, name) })
	case sideTag:
		a.contextMenu(c, r, func(m *ui.Menu) { a.tagMenu(c, m, name) })
	}
	activated := r.Clicked() || r.Shortcut(0, ui.KeyEnter) || r.Shortcut(0, ui.KeySpace) // as the page list's rows
	beside := it.kind == sideFavorite && openBesideRequested(r)
	if starClicked || (!activated && !beside) {
		return
	}
	a.sideDrawer = false
	c.Invalidate()
	if beside {
		a.pushPane(paneEntry{p: a.g.page(name)})
		return
	}
	if current && !(it.kind == sideFavorite && a.zoom != nil) {
		return
	}
	switch it.kind {
	case sideJournal:
		a.navigate(place{journal: true})
	case sideAllPages:
		a.navigate(place{pages: pagesAll})
	case sideUntagged:
		a.navigate(place{pages: pagesUntagged})
	case sideSettings:
		a.openSettings()
		c.Invalidate()
	case sideTag:
		a.navigate(a.supertagPlace(name))
	default:
		if err := a.openPage(a.g.page(name)); err != nil {
			a.notice = err.Error()
		}
	}
}

// tagsHeading is the Tags heading, a quiet button: it opens the
// Supertags directory (every tag, its fields and counts, and Action Item
// before it is used).
func (a *app) tagsHeading(c *ui.Context, current bool) {
	th := a.th
	h := a.navigationRow(c.Key("tags heading")).Margin(12, 0, 0, 0).
		Cursor(ui.CursorPointer).Focusable().Role(ui.RoleButton).Label("Supertags").Tooltip("All tags")
	switch {
	case current:
		h.Background(th.sideChosen)
	case h.Hovered():
		h.Background(th.hover)
	}
	h.Children(func() { tsUI.w(500).on(ui.Text(c, "Tags")).TextColor(th.text2) })
	if (h.Clicked() || h.Shortcut(0, ui.KeyEnter) || h.Shortcut(0, ui.KeySpace)) && !current {
		a.navigate(place{supertags: true})
	}
}

// tagMenu is a sidebar tag's context menu: the tag's own actions, then
// its page's (rename, favorites, delete and the rest).
func (a *app) tagMenu(c *ui.Context, m *ui.Menu, name string) {
	if m.Item("Open #" + name).Chosen() {
		a.navigate(a.supertagPlace(name))
	}
	if m.Item("Configure supertag").Chosen() {
		to := a.supertagPlace(name)
		a.navigate(to)
		a.openSupertagDefinition(to.p)
	}
	if m.Item("Change icon and colour…").Chosen() {
		a.openIconPicker(name)
	}
	if m.Item("Delete tag…").Disabled(strings.EqualFold(name, actionSupertag)).Chosen() {
		a.askDeleteTag(name)
	}
	m.Separator()
	a.pageMenu(c, m, a.g.supertagName(name))
}

// --- Favorites: grove/config.json's "favorites" -------------------------

func (a *app) configPath() string { return configPath(a.dir) }

func configPath(dir string) string { return filepath.Join(dir, filepath.FromSlash(core.ConfigFile)) }

// loadFavorites reads the favorites from the graph's config.
func (a *app) loadFavorites() {
	c, _ := core.ReadConfig(a.dir)
	a.favorites = c.Favorites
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
// only the config's favorites, atomically.
func (a *app) toggleFavorite(name string) {
	var next []string
	err := core.UpdateConfig(a.dir, func(c *core.Config) {
		found := false
		for _, f := range c.Favorites {
			if strings.EqualFold(f, name) {
				found = true
				continue
			}
			next = append(next, f)
		}
		if !found {
			next = append(next, name)
		}
		c.Favorites = next
	})
	if err != nil {
		a.notice = "Could not save the favorites: " + err.Error()
		return
	}
	a.favorites = next
	a.favGen++
	a.configStamp, _ = stampOf(a.configPath())
}

// Keep name-based shortcuts in sync with successful renames and deletions.
func (a *app) updateShortcuts(old, name string) {
	replace := func(names []string) ([]string, bool) {
		var next []string
		found, added := false, false
		for _, n := range names {
			if strings.EqualFold(n, old) {
				found = true
				n = name
			}
			if n == "" {
				continue
			}
			if strings.EqualFold(n, name) {
				if added {
					continue
				}
				added = true
			}
			next = append(next, n)
		}
		return next, found
	}
	if next, found := replace(a.recent); found {
		a.saveRecent(next)
	}
	if !a.isFavorite(old) {
		return
	}
	if err := core.UpdateConfig(a.dir, func(c *core.Config) {
		if next, found := replace(c.Favorites); found {
			c.Favorites = next
		}
	}); err != nil {
		a.notice += " Could not update favorites: " + err.Error()
		return
	}
	a.loadFavorites()
	a.configStamp, _ = stampOf(a.configPath())
}

// --- Recent: the pages last shown, newest first --------------------------

// visit puts p first among the recent pages. They are kept in recentFile
// when Grove has one (never in tests), one name a line.
func (a *app) visit(p *pageState) {
	if p.gone && !p.exists { // a deleted page opened again is not a recent page
		return
	}
	next := []string{p.name}
	for _, n := range a.recent {
		if !strings.EqualFold(n, p.name) && len(next) < maxRecent {
			next = append(next, n)
		}
	}
	if strings.Join(next, "\n") == strings.Join(a.recent, "\n") {
		return
	}
	a.saveRecent(next)
}

func (a *app) saveRecent(next []string) {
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
	// carried: the actions just before were Grove Undos or Redos and one
	// ran (menuUndo); any other command ends the run, and the next Undo is
	// decided by where the keyboard is.
	carried := false
	for _, id := range a.menuRan { // the menu bar's, since the last frame
		if id == undoBlockID || id == redoBlockID {
			carried = a.menuUndo(c, id, carried) || carried
			continue
		}
		carried = false
		a.runCommand(c, id)
	}
	a.menuRan = a.menuRan[:0]
	if a.sideDrawer && c.Shortcut(0, ui.KeyEscape) {
		a.sideDrawer = false
		c.Invalidate()
		return
	}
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
			a.toggleSidebar()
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
	if m.Item("Rename…").Disabled(journal).Chosen() && !journal {
		var back *place
		if a.supertagDetail && a.shown != nil && strings.EqualFold(a.shown.name, name) {
			back = &place{p: a.shown, tagDetail: true} // the tag's view: it comes back, renamed
		}
		if open() {
			a.startRename()
			a.renameBack = back
		}
	}
	if m.Item("Add tag…").Chosen() && open() {
		a.startPageTag(c, p)
	}
	if p != nil && p.exists && m.Item("Publish…").Chosen() {
		a.publishNote(p)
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
