package main

import (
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
	sideAgents
	sideBoard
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
	items := []sideItem{{kind: sideJournal, label: "Journals"}, {kind: sideSupertags, label: "Supertags"},
		{kind: sideAgents, label: "Agents"}, {kind: sideBoard, label: "Board"}}
	if len(a.favorites) > 0 {
		items = append(items, sideItem{kind: sideLabel, label: "Favorites"})
		for _, n := range a.favorites {
			items = append(items, sideItem{kind: sideFavorite, label: n})
		}
	}
	items = append(items, sideItem{kind: sideLabel, label: "All pages"})
	for _, p := range a.fileList() {
		// Work notes stay reachable from their task and from search.
		if _, origin := a.workOrigin(p); !p.journal() && agentNoteID(p) == "" && origin == nil {
			items = append(items, sideItem{kind: sidePage, p: p})
		}
	}
	a.side = items
	return items
}

// markIndex is the first sidebar row showing what the note shows, or -1:
// a page in both Favorites and All pages is marked only once.
func (a *app) markIndex(items []sideItem) int {
	if a.boardView {
		for i, item := range items {
			if item.kind == sideBoard {
				return i
			}
		}
		return -1
	}
	onAgent := a.agentView || !a.journal && !a.supertagDirectory && !a.supertagDetail && agentNoteID(a.shown) != ""
	if onAgent || a.supertagDirectory || a.supertagDetail {
		for i, item := range items {
			if item.kind == pick(onAgent, uint8(sideAgents), uint8(sideSupertags)) {
				return i
			}
		}
		return -1
	}
	for i, it := range items {
		switch it.kind {
		case sideLabel, sideSupertags, sideAgents, sideBoard:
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
					tsCaption.on(ui.Text(c, it.label)).TextColor(a.th.text2).Padding(18, 10, 6, 10)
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
		current = a.journal && !a.boardView && !a.agentView && !a.supertagDirectory && !a.supertagDetail
	case sideSupertags:
		current = a.supertagDirectory || a.supertagDetail
	case sideAgents:
		current = a.agentView || !a.boardView && !a.journal && !a.supertagDirectory && !a.supertagDetail && agentNoteID(a.shown) != ""
	case sideBoard:
		current = a.boardView
	case sidePage:
		p, name = it.p, it.p.name
		fallthrough
	default:
		if p == nil {
			p = a.g.find(name)
		}
		current = !a.boardView && !a.journal && !a.agentView && !a.supertagDirectory && !a.supertagDetail && p != nil && p == a.shown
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
		case sideAgents:
			icon = "code"
		case sideBoard:
			icon = "square-check-big"
		}
		iconEl(c, icon, pick(current && marked, th.text, th.text2))
		tsUI.w(w).on(ui.Text(c, name)).TextColor(t).SingleLine().Grow(1)
		if it.kind == sideJournal || it.kind == sideSupertags || it.kind == sideAgents || it.kind == sideBoard {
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
	if it.kind == sideAgents || it.kind == sideBoard {
		r.Role(ui.RoleButton).Label(name).Focusable()
	}
	openDirectory := it.kind == sideSupertags && a.supertagDetail || it.kind == sideAgents && (a.agentID != "" || !a.agentView)
	if !(r.Clicked() || (it.kind == sideAgents || it.kind == sideBoard) && r.Shortcut(0, ui.KeyEnter)) || starClicked || current && !openDirectory {
		return
	}
	switch it.kind {
	case sideJournal:
		a.navigate(place{journal: true})
	case sideSupertags:
		a.navigate(place{supertags: true})
	case sideAgents:
		a.navigate(place{agents: true})
	case sideBoard:
		a.navigate(place{board: true})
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

func (a *app) configPath() string { return filepath.Join(a.dir, "logseq", "config.edn") }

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
	if err := writeAtomic(a.configPath(), []byte(core.SetFavorites(string(data), next))); err != nil {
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
		_ = writeAtomic(a.recentFile, []byte(strings.Join(next, "\n")+"\n"))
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
	switch {
	case c.Shortcut(ui.Cmd, ui.KeyComma):
		a.openSettings()
	case c.Shortcut(ui.Cmd, ui.KeyBracketLeft):
		a.goBack()
	case c.Shortcut(ui.Cmd, ui.KeyBracketRight):
		a.goForward()
	case c.Shortcut(ui.Cmd, ui.KeyBackslash):
		a.sideHidden = !a.sideHidden
	case c.Shortcut(ui.Cmd, ui.KeyK):
		a.openPalette()
	}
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
