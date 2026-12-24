package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The sidebar moves around Grove by tag, as Bear does: every tag a page
// or block carries, by name, with how many have it; All pages opens the
// list of pages, which its Untagged filter narrows.

// tagsHarness is a small notes folder of tagged and untagged pages.
func tagsHarness(t *testing.T) *harness {
	h := open(t, "journals/2026_12_01.md", map[string]string{
		"journals/2026_12_01.md": "- Ship it #project\n- read #[[reading list]]\n",
		"pages/Garden.md":        "- beds #project\n- seeds #project #Ideas\n",
		"pages/Novel.md":         "#[[Reading List]]\n\n- chapter one\n",
		"pages/Plain.md":         "- no tag here\n",
		"pages/Other plain.md":   "- see [[Plain]]\n",
		"pages/project.md":       "- Supertag fields\n  supertag-template:: true\n\t- Owner:\n",
	})
	h.a.clock = func() time.Time { return time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local) }
	h.tt.SetSize(1200, 800)
	h.tt.Frame()
	return h
}

func TestTheSidebarListsEveryTagWithItsCount(t *testing.T) {
	h := tagsHarness(t)
	var tags []string
	for _, it := range h.a.sideItems() {
		if it.kind == sideTag {
			tags = append(tags, it.label+" "+itoa(h.a.g.tagBlocks[strings.ToLower(it.label)]))
		}
	}
	// By name, case ignored; a tag written two ways is one; the count is
	// the blocks and pages that have it.
	if got := strings.Join(tags, ", "); got != "Ideas 1, project 3, Reading List 2" {
		t.Fatalf("tags %q", got)
	}
	if _, ok := h.tt.Access("3 have it"); !ok {
		t.Fatal("no count on the project row")
	}
	// A tag added in a note shows up once it is indexed.
	h.a.do(setContent(h.a.cur, 0, "Ship it #project #urgent"))
	h.flushAll()
	h.tt.Frame()
	h.shown("urgent")

	// A click opens the tag's table, and marks its row.
	h.click("Tag project")
	h.tt.Frame()
	if !h.a.supertagDetail || !strings.EqualFold(h.a.shown.name, "project") {
		t.Fatal("the tag's table is not open")
	}
	h.shown("Ship it", "beds", "seeds")
	items := h.a.sideItems()
	if m := h.a.markIndex(items); m < 0 || items[m].kind != sideTag || items[m].label != "project" {
		t.Fatalf("marked %d", m)
	}
}

func TestAllPagesAndUntaggedListPages(t *testing.T) {
	h := tagsHarness(t)
	names := func(which uint8) string {
		var out []string
		for _, p := range h.a.pageListPages(which) {
			out = append(out, p.name)
		}
		return strings.Join(out, ", ")
	}
	if got := names(pagesAll); got != "Garden, Novel, Other plain, Plain, project" {
		t.Fatalf("All pages %q", got)
	}
	// Untagged: no tag on the page or any of its blocks.
	if got := names(pagesUntagged); got != "Other plain, Plain, project" {
		t.Fatalf("Untagged %q", got)
	}
	h.click("All pages")
	h.tt.Frame()
	if h.a.pageList != pagesAll {
		t.Fatal("All pages did not open")
	}
	for _, it := range h.a.sideItems() {
		if it.label == "Untagged" {
			t.Fatal("Untagged is still in the sidebar")
		}
	}
	h.shown("5 pages", "Garden", "Novel", "Plain")
	h.shown("Changed " + shownDay(time.Now().Format("2006-01-02"))) // the files were written now
	h.click("Untagged")
	h.tt.Frame()
	h.shown("3 pages", "Other plain")
	h.notShown("Garden")
	h.click("Plain")
	h.tt.Frame()
	if h.a.pageList != 0 || h.a.shown != h.a.g.find("Plain") {
		t.Fatal("the page did not open")
	}
	h.shown("no tag here")
	h.click("Back")
	h.tt.Frame()
	if h.a.pageList != pagesUntagged {
		t.Fatal("Back did not return to Untagged")
	}
	if items := h.a.sideItems(); items[h.a.markIndex(items)].kind != sideAllPages {
		t.Fatal("All pages is not marked while filtered")
	}
	h.click("All") // back to every page
	h.tt.Frame()
	if h.a.pageList != pagesAll {
		t.Fatal("the filter did not clear")
	}
	h.shown("5 pages", "Garden")
}

// TestRenderSidebarTags writes the sidebar with tags beside a tag's
// table and All pages, light and dark, to $GROVE_RENDER_DIR.
func TestRenderSidebarTags(t *testing.T) {
	if os.Getenv("GROVE_RENDER_DIR") == "" {
		t.Skip("GROVE_RENDER_DIR not set")
	}
	for _, dark := range []bool{false, true} {
		h := tagsHarness(t)
		h.tt.SetDark(dark)
		h.tt.SetTitleBar(lightsBar)
		h.click("Tag project")
		renderTo(t, h, "sidebar-tags"+pick(dark, "-dark", "-light")+".png")
		h.click("All pages")
		renderTo(t, h, "all-pages"+pick(dark, "-dark", "-light")+".png")
	}
}

// Renaming a tag from its sidebar row, while its table is shown, keeps the
// table on the renamed tag.
func TestRenamingATagFromItsRowKeepsItsView(t *testing.T) {
	h := tagsHarness(t)
	h.click("Tag project")
	h.tt.Frame()
	h.rightClickSide("Tag project")
	h.choose("Rename…")
	for range "project" {
		h.tt.Key(0, ui.KeyBackspace)
	}
	h.tt.Type("venture")
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Frame()
	h.tt.Frame()
	if !h.a.supertagDetail || h.a.shown == nil || h.a.shown.name != "venture" {
		t.Fatalf("not on the renamed tag's view (detail %v)", h.a.supertagDetail)
	}
	items := h.a.sideItems()
	if m := h.a.markIndex(items); m < 0 || items[m].label != "venture" {
		t.Fatal("its row is not chosen")
	}
}

// A tag's table closes when the last use and the definition go, from
// outside Grove.
func TestARemovedTagsViewCloses(t *testing.T) {
	h := open(t, "pages/Notes.md", map[string]string{
		"pages/Notes.md": "- Ship #gone\n",
		"pages/gone.md":  "- Supertag fields\n  supertag-template:: true\n",
		"pages/Keep.md":  "- stays\n",
	})
	h.tt.SetSize(1200, 800)
	h.tt.Frame()
	h.openTagTable("gone")
	os.WriteFile(filepath.Join(h.a.dir, "pages", "Notes.md"), []byte("- Ship\n"), 0o644)
	os.Remove(filepath.Join(h.a.dir, "pages", "gone.md"))
	h.tt.Advance(2 * pollEvery)
	h.tt.Frame()
	h.tt.Frame()
	if h.a.supertagDetail || h.a.pageList != pagesAll {
		t.Fatal("still showing the removed tag")
	}
}

func TestPageListRowsHaveThePageMenu(t *testing.T) {
	h := tagsHarness(t)
	h.click("All pages")
	h.tt.Frame()
	n, ok := h.tt.Access("Garden")
	if !ok {
		t.Fatal("no Garden row")
	}
	h.tt.RightClickAt(n.Bounds.X+n.Bounds.W/2, n.Bounds.Y+n.Bounds.H/2)
	h.tt.Frame()
	h.choose("Open in sidebar")
	h.tt.Advance(300 * time.Millisecond)
	if len(h.a.pane) != 1 || h.a.pane[0].p != h.a.g.find("Garden") {
		t.Fatal("not opened in the right sidebar")
	}
}
