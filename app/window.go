package main

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// The sidebar's sections (DESIGN.md section 5): Journal, Favorites,
// Recent and All pages, each under an 11px uppercase label. It is a
// virtualized list: a graph of thousands of pages builds only the rows
// in view.
const (
	sideLabel = iota
	sideJournal
	sideFavorite
	sideRecent
	sidePage
)

type sideItem struct {
	kind  uint8
	label string     // sideLabel's text; a favorite's or recent page's name
	p     *pageState // sidePage
}

const maxRecent = 8

// sideItems lists the sidebar's rows, made again when what they show
// changes.
func (a *app) sideItems() []sideItem {
	key := [3]int{a.g.filesGen, a.favGen, a.recentGen}
	if a.side != nil && key == a.sideKey {
		return a.side
	}
	a.sideKey = key
	items := []sideItem{{kind: sideLabel, label: "JOURNAL"}, {kind: sideJournal, label: "Today"}}
	if len(a.favorites) > 0 {
		items = append(items, sideItem{kind: sideLabel, label: "FAVORITES"})
		for _, n := range a.favorites {
			items = append(items, sideItem{kind: sideFavorite, label: n})
		}
	}
	if len(a.recent) > 0 {
		items = append(items, sideItem{kind: sideLabel, label: "RECENT"})
		for _, n := range a.recent {
			items = append(items, sideItem{kind: sideRecent, label: n})
		}
	}
	items = append(items, sideItem{kind: sideLabel, label: "ALL PAGES"})
	for _, p := range a.fileList() {
		if !p.journal() {
			items = append(items, sideItem{kind: sidePage, p: p})
		}
	}
	a.side = items
	return items
}

// markIndex is the first sidebar row showing what the note shows, or -1:
// a page in Favorites, Recent and All pages at once is marked only once.
func (a *app) markIndex(items []sideItem) int {
	for i, it := range items {
		switch it.kind {
		case sideLabel:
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
		case sideFavorite, sideRecent:
			return string(rune('0'+it.kind)) + " " + strings.ToLower(it.label)
		}
		return it.label
	}
	mark := a.markIndex(items)
	ui.Column(c).Width(sidebarW).Shrink(0).Children(func() {
		ui.List(c, &a.sideList, len(items), func(i int) {
			it := items[i]
			first := i == 0
			last := i == len(items)-1
			ui.Column(c).Padding(pick(first, float32(48), 0), 12, pick(last, float32(24), 0), 12).Children(func() {
				if it.kind == sideLabel {
					ui.Text(c, it.label).FontSize(11).FontWeight(500).LetterSpacing(0.44).LineHeight(1.4).
						TextColor(a.th.text3).Padding(pick(first, float32(0), 16), 12, 6, 12)
					return
				}
				a.sideRow(c, it, i == mark)
			})
		}).Grow(1)
	})
}

// sideRow is one row: 28 tall at 13px, a hover wash, the page shown in
// accent on a selection wash. A page row shows, on hover, the star that
// makes it a favorite or not. Only the marked row (the first showing the
// page) gets the selection; a repeat of it lower down looks like any row.
func (a *app) sideRow(c *ui.Context, it sideItem, marked bool) {
	th := a.th
	name := it.label
	var p *pageState
	current := false
	switch it.kind {
	case sideJournal:
		current = a.journal
	case sidePage:
		p, name = it.p, it.p.name
		fallthrough
	default:
		if p == nil {
			p = a.g.find(name)
		}
		current = !a.journal && p != nil && p == a.shown
	}
	r := ui.Row(c).Height(28).PaddingX(12).AlignItems(ui.Center).Radius(8).Gap(6).Transition(hoverMotion)
	t, w := th.text2, 400
	hovered := r.Hovered()
	switch {
	case current && marked:
		r.Background(th.selection)
		t, w = th.accent, 500
	case hovered:
		r.Background(th.hover)
	}
	starClicked := false
	r.Children(func() {
		ui.Text(c, name).FontSize(13).FontWeight(w).LineHeight(1.4).TextColor(t).NoWrap().Ellipsis("…").Grow(1)
		if it.kind == sideJournal {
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
				drawStar(pt, rc, col, fav)
			}
		})
		if star.Clicked() {
			starClicked = true
			a.toggleFavorite(name)
		}
	})
	if !r.Clicked() || starClicked || current {
		return
	}
	switch it.kind {
	case sideJournal:
		a.navigate(place{journal: true})
	default:
		if p == nil {
			p = a.g.page(name)
		}
		if err := a.openPage(p); err != nil {
			a.notice = err.Error()
		}
	}
}

// drawStar draws a five-pointed star in rc, filled or as an outline.
func drawStar(p *ui.Painter, rc ui.Rect, col ui.Color, filled bool) {
	cx, cy := rc.X+rc.W/2, rc.Y+rc.H/2+0.5
	outer, inner := float32(6.5), float32(2.8)
	path := &ui.Path{}
	for k := 0; k < 10; k++ {
		r := pick(k%2 == 0, outer, inner)
		x, y := starPoint(k, r)
		if k == 0 {
			path.MoveTo(cx+x, cy+y)
		} else {
			path.LineTo(cx+x, cy+y)
		}
	}
	path.Close()
	if filled {
		p.FillPath(path, col)
	} else {
		p.StrokePath(path, 1.2, col)
	}
}

// starPoint is the k-th of a star's ten points at radius r, the first at
// the top.
func starPoint(k int, r float32) (x, y float32) {
	// sin and cos of 36° steps from the top, to avoid math for ten values.
	sins := [10]float32{0, 0.5878, 0.9511, 0.9511, 0.5878, 0, -0.5878, -0.9511, -0.9511, -0.5878}
	coss := [10]float32{1, 0.8090, 0.3090, -0.3090, -0.8090, -1, -0.8090, -0.3090, 0.3090, 0.8090}
	return r * sins[k], -r * coss[k]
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
	a.recentGen++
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
	a.recentGen++
}

// --- The window's keys and standing controls -----------------------------

// chordWindow is how soon the second key of a chord ("t l") must follow.
const chordWindow = time.Second

// navKeys are the keys that work anywhere: back and forward, the
// sidebar (Cmd+\) and search (Cmd+K).
func (a *app) navKeys(c *ui.Context) {
	switch {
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

// chordKeys are the keys that work while no text has the keyboard:
// Logseq's "t l" toggles the sidebar.
func (a *app) chordKeys(c *ui.Context, el ui.Element) {
	now := c.Now()
	switch {
	case el.Shortcut(0, ui.KeyT):
		a.chordT = now
	case el.Shortcut(0, ui.KeyL):
		if !a.chordT.IsZero() && now.Sub(a.chordT) <= chordWindow {
			a.sideHidden = !a.sideHidden
		}
		a.chordT = time.Time{}
	}
}

// controls are the window's standing controls, text only, over the
// note: the sidebar toggle at its top left, "Search ⌘K" and "Settings"
// at the top right.
func (a *app) controls(c *ui.Context) {
	th := a.th
	ui.Overlay(c, func() {
		ghost := func(key, label string) ui.Element {
			t := ui.Text(c.Key(key), label).FontSize(12).LineHeight(1.4).Padding(4, 8).Radius(6).
				Cursor(ui.CursorPointer)
			if t.Hovered() {
				t.TextColor(th.text2).Background(th.hover)
			} else {
				t.TextColor(th.text3)
			}
			return t
		}
		ui.Row(c).Absolute().Top(10).Right(16).Gap(2).Children(func() {
			if ghost("search", "Search ⌘K").Clicked() {
				a.openPalette()
			}
			if ghost("settings", "Settings").Clicked() {
				a.settingsOpen = !a.settingsOpen
			}
		})
		side := ghost("sidebar", pick(a.sideHidden, "Show sidebar", "Hide sidebar")).Absolute().Top(10).
			Left(pick(a.sideHidden, float32(12), sidebarW+12))
		if side.Clicked() {
			a.sideHidden = !a.sideHidden
		}
	})
}
