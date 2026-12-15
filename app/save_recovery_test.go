package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

func TestRenameUndoDeleteKeepShortcutsInSync(t *testing.T) {
	h := renaming(t)
	a := h.a
	a.recentFile = filepath.Join(t.TempDir(), "recent")
	a.toggleFavorite("a")
	a.toggleFavorite("Old name")
	a.toggleFavorite("b")
	check := func(want []string, stale string) {
		t.Helper()
		a.loadFavorites()
		a.loadRecent()
		if !slices.Equal(a.favorites, want) || slices.Contains(a.recent, stale) {
			t.Fatalf("favorites %q, recent %q", a.favorites, a.recent)
		}
	}
	h.retitle("Old name", "Project", ui.KeyEnter)
	check([]string{"a", "Project", "b"}, "Old name")
	if !a.undoRename() {
		t.Fatal(a.notice)
	}
	check([]string{"a", "Old name", "b"}, "Project")
	a.deletePage(a.shown)
	check([]string{"a", "b"}, "Old name")
}

func TestDeleteConfirmationCannotFollowHistory(t *testing.T) {
	h := renaming(t)
	h.a.navigate(place{p: h.a.g.find("a")})
	h.tt.Frame()
	h.more("Delete page")
	if !h.a.deleteArmed {
		t.Fatal("confirmation missing")
	}
	h.key(ui.Cmd, ui.KeyBracketLeft)
	h.tt.Frame()
	if h.a.menuOpen || h.a.deleteArmed {
		t.Fatal("confirmation survived navigation")
	}
}

func TestFailedSaveStaysReachableAfterNavigationAndBlocksRelaunch(t *testing.T) {
	h := links(t, "- keep\n", nil)
	p := h.a.shown
	restore := failSave(t, h, p, "keep this draft")
	h.tt.Frame()
	h.a.navigate(place{journal: true})
	h.a.upd = &updates{start: true, relaunch: func(string) error { t.Fatal("relaunch lost draft"); return nil }}
	h.a.updateClicks()
	h.a.upd = nil
	h.tt.Frame()
	h.click("Copy")
	if got := h.tt.Clipboard(); got != "- keep this draft\n" {
		t.Fatalf("copy %q", got)
	}
	restore()
	h.click("Retry save")
	p.st.flush()
	h.tt.Frame()
	h.notShown("Retry save")
	h.wantFileOf("pages/p.md", "- keep this draft\n")
}

func TestUndoAfterDequeueKeepsOriginalBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.md")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	st, original, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.close()
	started, resume := make(chan struct{}), make(chan struct{})
	writerHook = func(s *store) {
		if s == st {
			close(started)
			<-resume
		}
	}
	defer func() { writerHook = nil }()
	st.save([]byte("intermediate"))
	<-started
	st.save(original)
	close(resume)
	st.flush()
	if data, err := os.ReadFile(path); err != nil || string(data) != "original" || st.writing() {
		t.Fatalf("disk holds %q (%v)", data, err)
	}
}

// The store itself can fail to open, before the asynchronous writer exists.
func TestUnopenedDraftBlocksFolderSwitchBeforeDestinationSetup(t *testing.T) {
	h := openPage(t, "- start\n")
	p := h.a.g.page("Later")
	p.doc = core.ParseBytes([]byte("- start\n"))
	h.a.markDirty(p)
	path := filepath.Join(h.a.dir, p.rel)
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	s := shell{a: h.a}
	h.tt = ui.NewTester(s.view, 720, 480)
	target := t.TempDir()
	h.a.switchTo = target
	h.tt.Frame()
	h.tt.Frame()
	if s.a != h.a || !p.unsaved() || p.openErr == nil {
		t.Fatal("lost draft after file open failed")
	}
	if entries, err := os.ReadDir(target); err != nil || len(entries) != 0 {
		t.Fatalf("new folder touched: %v %v", entries, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	h.click("Retry save")
	h.wantFileOf("pages/Later.md", "- start\n")
}

func TestSettingsHeaderKeepsSaveRecoveryAboveControls(t *testing.T) {
	h := openPage(t, "- first\n")
	h.tt.SetSize(640, 400)
	h.a.openSettingsAt("General")
	h.tt.Frame()
	before, ok := h.tt.Find("On launch")
	if !ok {
		t.Fatal("missing settings row")
	}
	h.a.closeSettings()
	h.tt.Frame()
	p := h.a.shown
	restore := failSave(t, h, p, "first draft")
	h.a.openSettingsAt("General")
	h.tt.Frame()
	after, _ := h.tt.Find("On launch")
	if before.Y != after.Y || h.a.notice != "" {
		t.Fatalf("save banner moved settings from %v to %v, notice %q", before, after, h.a.notice)
	}
	restore()
	h.click("Retry save")
	p.st.flush()
	h.tt.Frame()
	h.notShown("Retry save")
	h.wantFile("- first draft\n")
}
