package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestPhoneNavigationAndSearchAboveKeyboard(t *testing.T) {
	h := links(t, "- note\n", map[string]string{"pages/Orchard.md": "- Harvest\n"})
	h.tt.SetSize(390, 844)
	h.tt.SetInsets(54, 0, 34, 0)
	h.tt.Frame()
	h.tt.Frame()
	h.shown("note", "Show sidebar")
	h.notShown("All pages")
	h.click("Show sidebar")
	h.tt.Frame()
	h.click("Settings")
	h.tt.Frame()
	h.click("Appearance")
	h.tt.Frame()
	h.shown("Built-in theme", "‹ Settings")
	h.click("‹ Settings")
	h.tt.Frame()
	h.click("Library")
	h.tt.Frame()
	h.shown("Graph folder")
	h.click("Done")
	h.tt.Frame()
	h.click("Search")
	h.tt.Frame()
	h.tt.SetInsets(54, 0, 335, 0)
	h.tt.Type("Harvest")
	h.tt.Frame()
	h.tt.Advance(time.Second)
	var r ui.Rect
	for _, el := range h.tt.AccessAll() {
		if el.Name == "Search" && el.Bounds.W > r.W {
			r = el.Bounds
		}
	}
	if r.W < 300 || r.Y < 54 || r.X < 0 || r.X+r.W > 390 || r.Y+r.H > 509 {
		t.Fatalf("phone palette %v", r)
	}
	h.click("Harvest")
	h.tt.Frame()
	h.showing("Orchard")
}

func TestPhoneTouchToolsEditTheOriginalOutline(t *testing.T) {
	h := openPage(t, "- parent\n- child\n")
	h.tt.SetSize(375, 812)
	h.tt.SetInsets(44, 0, 310, 0)
	h.editAt("child", 5)
	h.tt.Frame()
	h.click("Indent")
	h.tt.Frame()
	h.click("Task")
	h.tt.Frame()
	h.click("Done")
	h.tt.Frame()
	h.wantFile("- parent\n\t- TODO child\n")
	h.notShown("Indent")
}

func TestTabletAndPhoneSheetTransition(t *testing.T) {
	h := links(t, "- first\n", map[string]string{"pages/Other.md": "- second\n"})
	h.tt.SetSize(834, 1194)
	h.tt.SetInsets(24, 0, 20, 0)
	h.tt.Frame()
	h.a.openBeside("Other", tokLink)
	h.tt.Frame()
	h.tt.Advance(time.Second)
	h.shown("first", "second")
	h.tt.SetSize(390, 844)
	h.tt.Frame()
	h.tt.Advance(time.Second)
	h.notShown("first")
	h.shown("second")
	h.click("Close sidebar")
	h.tt.Frame()
	h.tt.Advance(time.Second)
	h.shown("first")
	h.key(ui.Cmd, ui.KeyK)
	h.tt.Frame()
	h.shown("search")
}

func TestPhoneToolsEditOnlyTheOpenPane(t *testing.T) {
	h := links(t, "- first\n", map[string]string{"pages/Other.md": "- second\n"})
	h.tt.SetSize(390, 844)
	h.tt.Frame()
	h.a.openBeside("Other", tokLink)
	h.tt.Frame()
	h.tt.Advance(time.Second)
	h.click("second")
	h.tt.Frame()
	h.tt.SetInsets(54, 0, 320, 0)
	h.tt.Frame()
	h.click("Task")
	h.tt.Frame()
	h.click("Done")
	h.tt.Frame()
	h.wantFileOf("pages/Other.md", "- TODO second\n")
	h.wantFile("- first\n")
}

func TestPhoneMoreResumesForwardHistory(t *testing.T) {
	h := links(t, "- note\n", map[string]string{"pages/Orchard.md": "- Harvest\n"})
	h.tt.SetSize(390, 510)
	h.tt.SetInsets(54, 0, 34, 0)
	h.tt.Frame()
	h.a.navigate(place{p: h.a.g.find("Orchard")})
	h.tt.Frame()
	h.click("Back")
	h.tt.Frame()
	h.click("More")
	h.tt.Advance(time.Second)
	if b, ok := h.tt.Access("Forward"); !ok || b.Bounds.H < 44 {
		t.Fatalf("Forward missing or too small: %+v", b)
	}
	for _, b := range h.tt.AccessAll() {
		if b.Name == "More" && b.Bounds.H > 80 && b.Bounds.Y+b.Bounds.H > 476 {
			t.Fatalf("menu extends behind home indicator: %v", b.Bounds)
		}
	}
	h.click("Forward")
	h.tt.Frame()
	h.showing("Orchard")
}

func TestPhonePropertyEditPersistsOnlyThePickedOption(t *testing.T) {
	h := moreTypesGraph(t)
	h.tt.SetSize(390, 844)
	h.tt.SetInsets(54, 0, 34, 0)
	h.a.navigate(place{p: h.a.g.find("Full")})
	h.tt.Frame()
	before := h.fileOf("pages/Full.md")
	h.click("Published")
	h.tt.Frame()
	h.key(0, ui.KeyUp)
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.flushAll()
	h.shown("Draft", "AI", "Personal")
	if got := h.fileOf("pages/Full.md"); got != strings.Replace(before, "Status: Published", "Status: Draft", 1) {
		t.Fatalf("saved %q", got)
	}
}

func TestSettingsDestinationsFollowPlatform(t *testing.T) {
	for _, ios := range []bool{false, true} {
		seen := map[string]bool{}
		for _, page := range visibleSections(ios) {
			if seen[page.name] || page.draw == nil {
				t.Fatalf("invalid settings destination %s", page.name)
			}
			seen[page.name] = true
		}
		if seen["Agent"] == ios || !seen["About"] || !seen["Publish"] {
			t.Fatalf("wrong sections for ios=%t: %v", ios, seen)
		}
	}
}
