package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestCompactSplitKeepsTwoReadableSheetsAndNavigation(t *testing.T) {
	h := links(t, "- main note\n", map[string]string{"pages/Other.md": "- other body\n", "pages/Third.md": "- last\n"})
	h.tt.SetSize(640, 400)
	h.a.toggleFavorite("Other")
	h.a.toggleFavorite("Third")
	h.tt.Frame()
	if err := h.tt.ClickWith(ui.Shift, "Other"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	h.tt.Advance(time.Second)
	h.shown("main note", "other body", "Show sidebar")
	h.notShown("All pages")
	if h.a.note.noteW < 315 || h.a.paneW < 315 || h.a.note.gut > 30 {
		t.Fatalf("widths %v %v, gutter %v", h.a.note.noteW, h.a.paneW, h.a.note.gut)
	}
	h.click("Show sidebar")
	h.tt.Frame()
	h.click("Third")
	h.tt.Frame()
	h.shown("last", "other body")
	h.notShown("All pages")
	h.click("Close sidebar")
	h.tt.Advance(time.Second)
	h.shown("All pages", "last")
}

func TestKeyboardSearchRevealsResultAndOpensMatchingLineBesideNote(t *testing.T) {
	var source strings.Builder
	for i := range 15 {
		fmt.Fprintf(&source, "- Start %d\n  Æble result %02d\n", i, i)
	}
	h := links(t, "- main note\n", map[string]string{"pages/Other.md": source.String()})
	h.tt.SetSize(760, 400)
	h.key(ui.Cmd, ui.KeyK)
	h.tt.Frame()
	h.tt.Type("æble")
	h.tt.Frame()
	for range 14 {
		h.key(0, ui.KeyDown)
	}
	h.tt.Frame()
	h.tt.Advance(time.Second)
	p := h.a.pal
	it := p.items[p.chosen]
	if it.b == nil || it.name != "Æble result 14" {
		t.Fatalf("selection %+v", it)
	}
	panel := paletteRect(t, h)
	r, ok := h.tt.Find(it.name)
	if !ok || r.Y+r.H > panel.Y+panel.H-32 || r.Y < panel.Y+palInput {
		t.Fatalf("result %v outside %v", r, panel)
	}
	h.key(ui.Shift, ui.KeyEnter)
	h.tt.Frame()
	h.tt.Advance(time.Second)
	if h.a.pal != nil || h.a.shown.name != "p" || len(h.a.pane) != 1 || h.a.pane[0].block() != it.b {
		t.Fatalf("did not open matching block beside note")
	}
}

func TestShortWindowRevealsLastCommandWithPointerOverMenu(t *testing.T) {
	h := links(t, "- test\n", nil)
	h.tt.SetSize(640, 400)
	h.editAt("test", 4)
	h.typeEach(" /")
	h.tt.Advance(time.Second)
	panel, ok := h.tt.Find("Suggestions")
	if !ok || panel.Y+panel.H > 400 {
		t.Fatalf("panel %v", panel)
	}
	h.tt.Move(panel.X+30, panel.Y+60)
	h.key(0, ui.KeyUp)
	h.tt.Frame()
	h.tt.Advance(time.Second)
	row, ok := h.tt.Find("Yesterday")
	if !ok || row.Y+row.H > panel.Y+panel.H || row.Y < panel.Y {
		t.Fatalf("last command %v outside %v", row, panel)
	}
	h.key(0, ui.KeyEnter)
	if !strings.Contains(h.input(), "[[") {
		t.Fatalf("last command skipped: %s", h.input())
	}
}

func TestZoomedTaskCanBeCheckedAndUndone(t *testing.T) {
	h := links(t, "- TODO Send it #launch\n  - Notes\n", nil)
	h.a.navigate(place{p: h.a.shown, zoom: []int{0}})
	h.tt.Frame()
	h.click("TODO")
	h.tt.Frame()
	h.shown("DONE", "Notes")
	h.key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	h.shown("TODO", "Notes")
	h.wantFile("- TODO Send it #launch\n  - Notes\n")
}

func TestShortWindowFitsSixWeekCalendar(t *testing.T) {
	h := openDay(t, "2026-08-01", map[string]string{"journals/2026_08_01.md": "- start\n"})
	h.tt.SetSize(640, 400)
	h.tt.Frame()
	h.tt.Frame()
	h.click("Calendar")
	h.tt.Advance(time.Second)
	if b := calendarRect(t, h); b.Y+b.H > 400 {
		t.Fatalf("calendar %v", b)
	}
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
}
func TestCardAndListSourceNavigation(t *testing.T) {
	h := links(t, "- One #launch\n", map[string]string{"pages/Schedule.md": "- Three #launch\n"})
	h.tt.Frame()
	h.click("Supertags")
	h.tt.Frame()
	h.click("Filter supertags")
	h.tt.Type("oops")
	h.tt.Frame()
	h.shown("No matching tags")
	h.click("Clear supertags filter")
	h.tt.Frame()
	h.click("Filter supertags")
	h.tt.Type("#laun")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.click("Cards view")
	h.tt.Frame()
	h.shown("Open Three")
	if err := h.tt.ClickWith(ui.Shift, "Open Three"); err != nil {
		t.Fatal(err)
	}
	h.tt.Advance(time.Second)
	if len(h.a.pane) != 1 || h.a.pane[0].block() != h.a.g.find("Schedule").doc.Blocks[0] || !h.a.supertagDetail {
		t.Fatal("expected the original block beside the cards")
	}
	h.click("Close sidebar")
	h.tt.Advance(time.Second)
	h.click("Table view")
	h.tt.Frame()
	h.click("Schedule")
	h.tt.Frame()
	h.showing("Schedule")
	if h.a.zoom != nil || h.a.supertagDetail {
		t.Fatal("From page must open the full note")
	}
}

func TestCardFilterClearsAndOpensFirstMatch(t *testing.T) {
	h := links(t, "- Start\n", map[string]string{"pages/Orchard.md": "#launch\n\n- Autumn apples\n", "pages/Ferry.md": "#launch\n\n- Sunset\n"})
	h.a.navigate(h.a.supertagPlace("launch"))
	h.tt.Frame()
	h.click("Cards view")
	h.tt.Frame()
	h.click("Filter")
	h.tt.Frame()
	h.tt.Type("oops")
	h.tt.Frame()
	h.tt.Frame()
	h.shown("Clear filter")
	h.notShown("Nothing has this tag yet", "Open Ferry")
	h.click("Clear filter")
	h.tt.Frame()
	h.shown("Open Ferry")
	h.click("Filter #launch")
	h.tt.Type("apples")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.showing("Orchard")
	if h.a.zoom != nil {
		t.Fatal("a tagged page should open in full")
	}
}

func TestCompactSettingsAndShortcutSearch(t *testing.T) {
	h := openPage(t, "- note\n")
	h.tt.SetSize(640, 400)
	h.a.openSettingsAt("Appearance")
	h.tt.Frame()
	h.tt.Advance(time.Second)
	for _, name := range []string{"Built-in theme", "Reading"} {
		r, ok := h.tt.Find(name)
		if !ok || r.X+r.W > 640 || r.Y+r.H > 400 || r.H > 35 {
			t.Fatalf("control %s %v", name, r)
		}
	}
	h.click("Shortcuts")
	h.tt.Frame()
	h.click("Search shortcuts")
	h.tt.Type("zzz")
	h.tt.Frame()
	h.shown("No matching shortcuts")
	h.notShown("Restore default shortcuts")
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	if !h.a.settingsOpen || h.a.keySearch != "" {
		t.Fatalf("Escape should clear before closing Settings: open=%v query=%q", h.a.settingsOpen, h.a.keySearch)
	}
	h.shown("Restore default shortcuts")
}

func TestAllPagesOpensBesideThenResizes(t *testing.T) {
	h := links(t, "- note\n", map[string]string{"pages/Other.md": "- editable\n"})
	h.tt.Frame()
	h.click("All pages")
	h.tt.Frame()
	if err := h.tt.ClickWith(ui.Shift, "Other"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	h.tt.Advance(time.Second)
	h.shown("editable", "Close sidebar")
	if h.a.pageList != pagesAll {
		t.Fatal("lost the page list")
	}
	h.a.panePreferred = 500
	h.tt.SetSize(640, 400)
	h.tt.Frame()
	h.tt.Advance(time.Second)
	if h.a.paneW != 320 {
		t.Fatal(h.a.paneW)
	}
	h.tt.SetSize(1340, 720)
	h.tt.Frame()
	h.tt.Advance(time.Second)
	if h.a.paneW != 500 || h.a.sideHidden || h.a.compactSplit {
		t.Fatal("lost preferred layout")
	}
}
