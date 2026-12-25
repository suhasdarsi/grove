package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"grove/core"

	"github.com/egoist/mygo/ui"
)

// Back to a zoom on a block deleted since shows the page, never the block
// that moved into its place.
func TestBackToADeletedBlockShowsThePage(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- one\n- two\n- three\n", "pages/q.md": "- q\n"})
	p := h.a.shown
	two := p.doc.At([]int{1})
	h.a.show(place{p: p, zoom: []int{1}})
	h.a.navigate(place{p: h.a.g.find("q")})
	h.a.cur = p
	h.a.do(core.Op{Op: "delete", At: p.doc.PathOf(two)})
	h.a.goBack()
	if h.a.shown != p || h.a.zoom != nil {
		t.Fatalf("back shows %s zoomed into %v", h.a.shown.name, h.a.zoom)
	}
}

// Back to where a reference was being edited, its page deleted since, does
// not edit a block the note no longer lists.
func TestBackNeverEditsABlockNotShown(t *testing.T) {
	h := open(t, "pages/a.md", map[string]string{"pages/a.md": "- a\n", "pages/b.md": "- ref [[a]]\n"})
	b := h.a.g.find("b")
	h.tt.Frame()
	h.editAt("ref [[a]]", 3)
	h.a.navigate(place{p: b})
	h.tt.Frame()
	h.a.deletePage(b)
	h.tt.Frame()
	h.a.goBack()
	h.tt.Frame()
	h.a.goBack()
	h.tt.Frame()
	if h.a.shown.name != "a" || h.a.editing != nil {
		t.Fatalf("shows %s, editing %v", h.a.shown.name, h.a.editing)
	}
}

// Choosing the folder already open stops another still loading.
func TestChoosingTheCurrentFolderStopsAnOpeningOne(t *testing.T) {
	h := openPage(t, "- first\n")
	other := t.TempDir()
	if err := os.MkdirAll(filepath.Join(other, "pages"), 0o755); err != nil {
		t.Fatal(err)
	}
	h.a.settingsFile = filepath.Join(t.TempDir(), "settings.json")
	s := &shell{a: h.a}
	tt := ui.NewTester(s.view, 1000, 700)
	t.Cleanup(func() { s.a.closeAll() })
	h.a.openSettings() // where a folder is chosen
	tt.Frame()
	slow := &graphLoad{dir: other, done: make(chan loadedGraph, 1)}
	s.loading = slow
	chosen := make(chan string, 1)
	chosen <- h.a.dir
	h.a.picking = chosen
	tt.Frame()
	slow.done <- loadedGraph{a: &app{g: &graph{byName: map[string]*pageState{}}}}
	tt.Advance(time.Second)
	if s.a != h.a || s.loading != nil {
		t.Fatal("switched after choosing to stay")
	}
}

// The More menu works from the keyboard.
func TestTheMoreMenuWorksFromTheKeyboard(t *testing.T) {
	h := openPage(t, "- one\n")
	h.tt.Frame()
	h.click("More")
	h.tt.Advance(300 * time.Millisecond)
	h.tt.Key(0, ui.KeyTab) // into the rows
	h.tt.Frame()
	h.tt.Key(0, ui.KeyEnd) // the last row: Settings
	h.tt.Frame()
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Advance(300 * time.Millisecond)
	if !h.a.settingsOpen {
		t.Fatal("Settings was not reached and chosen with the keyboard")
	}
}
