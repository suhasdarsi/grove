package main

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func sideLabels(h *harness) []string {
	var out []string
	for _, it := range h.a.sideItems() {
		switch {
		case it.kind == sideLabel:
			out = append(out, it.label)
		case it.p != nil:
			out = append(out, it.p.name)
		default:
			out = append(out, it.label)
		}
	}
	return out
}

func TestTheSidebarHasJournalsSupertagsFavoritesAndAllPages(t *testing.T) {
	h := open(t, "pages/a.md", map[string]string{
		"pages/a.md":             "- in a\n",
		"pages/b.md":             "- in b\n",
		"pages/c.md":             "- in c\n",
		"journals/2026_11_30.md": "- today\n",
		"logseq/config.edn":      "{:meta/version 1\n ;; mine\n :favorites [\"b\"]}\n",
	})
	h.a.navigate(place{p: h.a.g.find("c")})
	h.tt.Frame()
	if got := strings.Join(sideLabels(h), "|"); got != "Journals|Supertags|Agents|Board|Favorites|b|All pages|a|b|c" {
		t.Fatalf("sidebar %q", got)
	}
	h.shown("Journals", "Supertags", "Favorites", "All pages")
	if h.tt.HasText("Recent") {
		t.Fatal("the sidebar lists recently visited pages")
	}
}

func TestEmptySectionsAreLeftOut(t *testing.T) {
	h := open(t, "", map[string]string{"pages/a.md": "- in a\n"})
	h.tt.Frame()
	if got := strings.Join(sideLabels(h), "|"); got != "Journals|Supertags|Agents|Board|All pages|a" {
		t.Fatalf("sidebar %q", got)
	}
}

func TestTheStarMakesAFavoriteInConfigEdn(t *testing.T) {
	cfg := "{:meta/version 1\n ;; keep this comment\n :favorites []\n :other \"x\"}\n"
	h := open(t, "pages/a.md", map[string]string{
		"pages/a.md":        "- in a\n",
		"pages/b.md":        "- in b\n",
		"logseq/config.edn": cfg,
	})
	h.tt.Frame()
	if err := h.tt.Click("Add to favorites"); err != nil { // a's, the first page row's star
		t.Fatal(err)
	}
	h.tt.Frame()
	data, _ := os.ReadFile(filepath.Join(h.a.dir, "logseq", "config.edn"))
	want := strings.Replace(cfg, ":favorites []", `:favorites ["a"]`, 1)
	if string(data) != want {
		t.Fatalf("config.edn:\ngot:  %q\nwant: %q", data, want)
	}
	if got := strings.Join(sideLabels(h), "|"); got != "Journals|Supertags|Agents|Board|Favorites|a|All pages|a|b" {
		t.Fatalf("sidebar %q", sideLabels(h))
	}
	if err := h.tt.Click("Remove from favorites"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	data, _ = os.ReadFile(filepath.Join(h.a.dir, "logseq", "config.edn"))
	if string(data) != cfg {
		t.Fatalf("config.edn after removing: %q", data)
	}
	if got := strings.Join(sideLabels(h), "|"); got != "Journals|Supertags|Agents|Board|All pages|a|b" {
		t.Fatalf("sidebar after removing the favorite: %q", got)
	}
}

func TestPageKeepsItsLeadingIconWhenFavorited(t *testing.T) {
	h := open(t, "pages/a.md", map[string]string{
		"pages/a.md": "- in a\n",
		"pages/b.md": "- in b\n",
	})
	pageIcons := func() [][16 * 16]color.RGBA {
		h.tt.Frame()
		h.tt.Advance(300 * time.Millisecond)
		var icons [][16 * 16]color.RGBA
		img := h.tt.Image()
		for _, n := range h.tt.AccessAll() {
			if n.Name != "b" || n.Bounds.X >= sidebarW {
				continue
			}
			// The 16px icon precedes the label with an 8px gap.
			x0, y0 := int(n.Bounds.X)-24, int(n.Bounds.Y+n.Bounds.H/2)-8
			var pixels [16 * 16]color.RGBA
			for y := range 16 {
				for x := range 16 {
					pixels[y*16+x] = img.RGBAAt(x0+x, y0+y)
				}
			}
			if !slices.ContainsFunc(pixels[:], func(c color.RGBA) bool { return c != pixels[0] }) {
				t.Fatal("no leading page icon rendered")
			}
			icons = append(icons, pixels)
		}
		return icons
	}
	before := pageIcons()
	if len(before) != 1 {
		t.Fatalf("want one All pages row, got %d", len(before))
	}
	h.a.toggleFavorite("b")
	if pinned := pageIcons(); len(pinned) != 2 || pinned[0] != before[0] || pinned[1] != before[0] {
		t.Fatal("pinning changed the leading page icon in Favorites or All pages")
	}
	h.a.toggleFavorite("b")
	if unpinned := pageIcons(); len(unpinned) != 1 || unpinned[0] != before[0] {
		t.Fatal("unpinning changed the leading page icon in All pages")
	}
}

func TestRecentListsPagesShownNewestFirst(t *testing.T) {
	h := open(t, "pages/a.md", map[string]string{
		"pages/a.md": "- in a [[b]] [[c]]\n",
		"pages/b.md": "- in b\n",
		"pages/c.md": "- in c\n",
	})
	h.tt.Frame()
	for _, n := range []string{"b", "c", "a"} {
		h.a.navigate(place{p: h.a.g.find(n)})
		h.tt.Frame()
	}
	if got := strings.Join(h.a.recent, "|"); got != "a|c|b" {
		t.Fatalf("recent %q", got)
	}
	if h.a.recentFile != "" {
		t.Fatal("a test keeps recent pages in a file")
	}
}

func TestCmdBackslashAndTLToggleTheSidebar(t *testing.T) {
	h := openPage(t, "- a\n")
	h.tt.Frame()
	h.key(ui.Cmd, ui.KeyBackslash)
	h.tt.Frame()
	if !h.a.sideHidden || h.tt.HasText("All pages") {
		t.Fatal("Cmd+\\ did not hide the sidebar")
	}
	h.shown("Show sidebar")
	h.key(ui.Cmd, ui.KeyBackslash)
	h.tt.Frame()
	if h.a.sideHidden {
		t.Fatal("Cmd+\\ did not show it again")
	}
	h.key(0, ui.KeyT)
	h.key(0, ui.KeyL)
	h.tt.Frame()
	if !h.a.sideHidden {
		t.Fatal("t l did not hide the sidebar")
	}
	h.key(0, ui.KeyT)
	h.tt.Advance(2 * time.Second)
	h.key(0, ui.KeyL)
	h.tt.Frame()
	if !h.a.sideHidden {
		t.Fatal("t, a pause, l toggled it")
	}
	h.click("Show sidebar")
	if h.a.sideHidden {
		t.Fatal("the toggle did not show it")
	}
}

func TestTLWhileTypingIsText(t *testing.T) {
	h := openPage(t, "- a\n")
	h.editAt("a", 1)
	h.tt.Type("tl")
	h.tt.Frame()
	if h.a.sideHidden || h.input() != "atl" {
		t.Fatalf("hidden %v, input %q", h.a.sideHidden, h.input())
	}
}

// --- The palette -----------------------------------------------------------

func searching(t *testing.T) *harness {
	h := open(t, "pages/home.md", map[string]string{
		"pages/home.md":      "- start\n",
		"pages/apple.md":     "- a red fruit\n",
		"pages/pineapple.md": "- spiky\n",
		"pages/maple.md":     "- a tree, like apple wood\n",
	})
	h.tt.Frame()
	h.key(ui.Cmd, ui.KeyK)
	h.tt.Frame()
	return h
}

func palNames(h *harness) []string {
	var out []string
	for _, it := range h.a.pal.items {
		switch it.kind {
		case palCreate:
			out = append(out, "Create page "+it.name)
		case palBlock:
			out = append(out, it.name+" ("+it.p.name+")")
		default:
			out = append(out, it.name)
		}
	}
	return out
}

func TestCmdKOpensThePaletteFocused(t *testing.T) {
	h := searching(t)
	if h.a.pal == nil {
		t.Fatal("no palette")
	}
	if !h.tt.Focused("search") {
		t.Fatal("the input does not have the keyboard")
	}
	box, ok := h.tt.Find("search")
	if !ok {
		t.Fatal("no input")
	}
	_ = box
	h.shown("Search")
}

func TestThePaletteRanksPagesThenBlocksAndBoldsMatches(t *testing.T) {
	h := searching(t)
	h.tt.Type("apple")
	h.tt.Frame()
	got := strings.Join(palNames(h), "|")
	want := "Pages|apple|pineapple|Blocks|a tree, like apple wood (maple)"
	if got != want {
		t.Fatalf("items\ngot:  %q\nwant: %q", got, want)
	}
	// "apple" is an exact name: no Create row. Matched runes are marked.
	it := h.a.pal.items[2]
	if fmt.Sprint(it.match) != "[4 5 6 7 8]" {
		t.Fatalf("pineapple matches %v", it.match)
	}
	sp := matchSpans(it.name, it.match, h.a.th)
	if len(sp) != 2 || sp[1].Text != "apple" || sp[1].Color != h.a.th.accentText || sp[1].Weight != 600 {
		t.Fatalf("spans %+v", sp)
	}
}

func TestThePaletteMatchesCharactersInOrder(t *testing.T) {
	h := searching(t)
	h.tt.Type("pnp")
	h.tt.Frame()
	got := strings.Join(palNames(h), "|")
	if got != "Pages|pineapple|Create page pnp" {
		t.Fatalf("items %q", got)
	}
}

func TestEnterOpensTheChosenPage(t *testing.T) {
	h := searching(t)
	h.tt.Type("apple")
	h.tt.Frame()
	h.key(0, ui.KeyDown) // pineapple
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.tt.Frame()
	h.showing("pineapple")
	if h.a.pal != nil {
		t.Fatal("palette still open")
	}
}

func TestEnterOnABlockZoomsToIt(t *testing.T) {
	h := searching(t)
	h.tt.Type("spiky")
	h.tt.Frame()
	if got := strings.Join(palNames(h), "|"); got != "Pages|Create page spiky|Blocks|spiky (pineapple)" {
		t.Fatalf("items %q", got)
	}
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.tt.Frame()
	if h.a.shown.name != "pineapple" || h.a.zoom == nil || h.a.zoom.Content != "spiky" {
		t.Fatalf("showing %q zoom %v", h.a.shown.name, h.a.zoom)
	}
}

func TestCreatePageOpensANewPageWrittenOnFirstEdit(t *testing.T) {
	h := searching(t)
	h.tt.Type("Banana bread")
	h.tt.Frame()
	if got := strings.Join(palNames(h), "|"); got != "Pages|Create page Banana bread" {
		t.Fatalf("items %q", got)
	}
	h.shown("Create page ", "Banana bread")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.tt.Frame()
	h.showing("Banana bread")
	h.a.closeAll()
	h.noFile("pages/Banana bread.md")
}

func TestEscapeClosesThePalette(t *testing.T) {
	h := searching(t)
	h.tt.Type("ap")
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	h.tt.Frame()
	if h.a.pal != nil {
		t.Fatal("still open")
	}
	h.showing("home")
}

func TestThePaletteIs560WideAndCentered(t *testing.T) {
	h := searching(t)
	h.tt.Type("a")
	h.tt.Frame()
	h.tt.Advance(popMotion.Duration) // opened: no longer scaled
	in, ok := h.tt.Find("search")
	if !ok {
		t.Fatal("no input")
	}
	// The input sits in a 560 panel centered in the 1000 window, inset 16.
	w := float32(1000)
	if d := in.X + in.W/2 - w/2; d < -1 || d > 1 || in.W < palWidth-34 || in.W > palWidth-32 {
		t.Fatalf("input %v", in)
	}
}

// --- The whole graph is watched ---------------------------------------------

func TestPagesAddedChangedAndRemovedOutsideShowUp(t *testing.T) {
	h := open(t, "pages/a.md", map[string]string{
		"pages/a.md": "- see [[b]]\n",
		"pages/c.md": "- in c\n",
	})
	h.tt.Frame()
	write := func(rel, s string) {
		path := filepath.Join(h.a.dir, filepath.FromSlash(rel))
		if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		future := time.Now().Add(time.Minute) // a stamp the check cannot miss
		os.Chtimes(path, future, future)
	}
	write("pages/b.md", "- b came from elsewhere\n")
	write("pages/new one.md", "- brand new\n")
	write("pages/c.md", "- c changed, see [[a]]\n")
	if err := os.Remove(filepath.Join(h.a.dir, "pages", "a.md")); err != nil {
		t.Fatal(err)
	}
	h.tt.Advance(2 * pollEvery)
	h.tt.Frame()
	got := strings.Join(sideLabels(h), "|")
	if !strings.HasSuffix(got, "All pages|b|c|new one") {
		t.Fatalf("sidebar %q", got)
	}
	if b := h.a.g.find("b"); b == nil || !b.exists || b.doc.Blocks[0].Content != "b came from elsewhere" {
		t.Fatal("b not read")
	}
	if c := h.a.g.find("c"); c.doc.Blocks[0].Content != "c changed, see [[a]]" || len(h.a.g.linked["a"]) != 1 {
		t.Fatal("c not read again or not indexed")
	}
	h.shown("a was removed on disk.")
}

func TestAPageChangedOutsideWhileEditedKeepsTheEdits(t *testing.T) {
	h := open(t, "pages/a.md", map[string]string{"pages/a.md": "- one\n"})
	h.click("one")
	h.tt.Type(" mine")
	path := filepath.Join(h.a.dir, "pages", "a.md")
	os.WriteFile(path, []byte("- theirs\n"), 0o644)
	h.a.nextPoll = time.Time{}
	h.tt.Frame()
	if !strings.Contains(strings.Join(h.tt.Texts(), "\n"), "Kept your edits") {
		t.Fatalf("texts %q", h.tt.Texts())
	}
	h.wantFileOf("pages/a.md", "- one mine\n")
}

func TestConfigFavoritesChangedOutsideShowUp(t *testing.T) {
	h := open(t, "pages/a.md", map[string]string{"pages/a.md": "- one\n"})
	h.tt.Frame()
	path := filepath.Join(h.a.dir, "logseq", "config.edn")
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte("{:favorites [\"a\"]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Minute)
	os.Chtimes(path, future, future)
	h.tt.Advance(2 * pollEvery)
	h.tt.Frame()
	if got := strings.Join(sideLabels(h), "|"); !strings.Contains(got, "Favorites|a") {
		t.Fatalf("sidebar %q", got)
	}
}

// --- Thousands of pages -----------------------------------------------------

func TestTheSidebarBuildsOnlyTheRowsInView(t *testing.T) {
	files := map[string]string{}
	for i := 0; i < 2000; i++ {
		files[fmt.Sprintf("pages/page %04d.md", i)] = "- x\n"
	}
	h := open(t, "pages/page 0000.md", files)
	h.tt.Frame()
	if n := len(h.a.sideItems()); n != 2005 { // Journals, Supertags, Agents, Board, All pages and 2,000 pages
		t.Fatalf("%d items", n)
	}
	first, last := h.a.sideList.Visible()
	if last-first > 40 {
		t.Fatalf("rows %d..%d built", first, last)
	}
	if h.tt.HasText("page 1999") {
		t.Fatal("the last page is built")
	}
}
