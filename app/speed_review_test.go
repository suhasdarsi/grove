package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Review findings on speed and keys.

// Cards neither sorted nor grouped keep one arrangement across frames,
// so their grid lines are not made again each frame.
func TestUnsortedCardsKeepTheirArrangement(t *testing.T) {
	h := cardsHarness(t, 1300)
	first := h.a.cardsOf
	lines := h.a.cardsLines
	h.tt.Move(400, 300)
	h.tt.Frame()
	h.tt.Move(420, 320)
	h.tt.Frame()
	if h.a.cardsOf != first || &h.a.cardsLines[0] != &lines[0] {
		t.Fatal("the cards were arranged again with nothing changed")
	}
}

// An edit that adds or drops no tag keeps the sidebar's rows; one that
// does makes them again.
func TestTheSidebarIsKeptAcrossEditsThatKeepTheTags(t *testing.T) {
	h := tagsHarness(t)
	items := h.a.sideItems()
	gen := h.a.g.gen
	h.a.do(setContent(h.a.cur, 0, "Ship it soon #project"))
	h.tt.Frame()
	h.flushAll()
	h.tt.Frame()
	if h.a.g.gen == gen {
		t.Fatal("the edit was not indexed")
	}
	if again := h.a.sideItems(); &again[0] != &items[0] {
		t.Fatal("the sidebar's rows were made again for an edit that kept the tags")
	}
	h.a.do(setContent(h.a.cur, 0, "Ship it #project #fresh"))
	h.tt.Frame()
	h.shown("fresh")
}

// The mark and an empty page list are found once, not each frame.
func TestTheMarkAndAnEmptyListAreKept(t *testing.T) {
	h := open(t, "pages/a.md", map[string]string{"pages/a.md": "- in a #t\n"})
	h.tt.Frame()
	h.click("Untagged")
	h.tt.Frame()
	h.shown("Every page has a tag")
	builds, scans := listBuilds, markScans
	for i := 0; i < 3; i++ {
		h.tt.Move(300, float32(200+i*10))
		h.tt.Frame()
	}
	if listBuilds != builds || markScans != scans {
		t.Fatalf("made again: %d lists, %d marks", listBuilds-builds, markScans-scans)
	}
}

// Sidebar rows open with Enter or Space when focused.
func TestSidebarRowsOpenFromTheKeyboard(t *testing.T) {
	h := tagsHarness(t)
	focus := func(name string) {
		t.Helper()
		for i := 0; i < 40 && !h.tt.Focused(name); i++ {
			h.key(0, ui.KeyTab)
			h.tt.Frame()
		}
		if !h.tt.Focused(name) {
			t.Fatalf("Tab never reached %q", name)
		}
	}
	focus("All pages")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if h.a.pageList != pagesAll {
		t.Fatal("Enter did not open All pages")
	}
	focus("Tag project")
	h.key(0, ui.KeySpace)
	h.tt.Frame()
	if !h.a.supertagDetail {
		t.Fatal("Space did not open the tag")
	}
}
