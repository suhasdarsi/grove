package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestDriveCopyAndReopen(t *testing.T) {
	h := links(t, "- original\n", map[string]string{"journals/2026_12_10.md": "- journal\n", "assets/a.txt": "attachment", "grove/bak/old.md": "private", "grove/.recycle/gone.md": "deleted", "unrelated": "other"})
	a := h.a
	a.toggleFavorite("p")
	a.settingsFile = filepath.Join(t.TempDir(), "settings.json")
	target := t.TempDir()
	a.drive.pick = func(string) (folderGrant, error) { return folderGrant{Path: target, Bookmark: "mock-grant"}, nil }
	s := &shell{a: a}
	h.tt = ui.NewTester(s.view, 1100, 950)
	t.Cleanup(func() { s.a.closeAll() })
	h.tt.Frame()
	h.editAt("original", 8)
	h.tt.Type(" draft")
	h.tt.Frame()
	a.openSettingsAt("Library")
	h.tt.Frame()
	h.click("Copy to iCloud…")
	wait := func(done func() bool) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for !done() {
			if time.Now().After(deadline) {
				t.Fatalf("stalled %s %q", s.a.notice, h.tt.Texts())
			}
			time.Sleep(time.Millisecond)
			h.tt.Advance(60 * time.Millisecond)
		}
	}
	wait(func() bool { return a.drive.confirm != nil })
	h.tt.Frame()
	if entries, _ := os.ReadDir(target); len(entries) != 0 {
		t.Fatal("copy began without confirmation")
	}
	h.click("Copy and switch")
	wait(func() bool { return s.a != a })
	h.tt.Frame()
	cfg := readSettings(a.settingsFile)
	if !cfg.Shared || cfg.Graph != target || cfg.Bookmark != "mock-grant" || !s.a.isFavorite("p") {
		t.Fatalf("shared settings %+v", cfg)
	}
	check := func(path, want string) {
		t.Helper()
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("%s got %q %v", path, got, err)
		}
	}
	check(filepath.Join(target, "pages/p.md"), "- original draft\n")
	check(filepath.Join(target, "journals/2026_12_10.md"), "- journal\n")
	check(filepath.Join(target, "assets/a.txt"), "attachment")
	for _, name := range []string{"unrelated", "grove/bak", "grove/.recycle", copyMarker} {
		if _, err := os.Stat(filepath.Join(target, name)); !os.IsNotExist(err) {
			t.Fatal(name)
		}
	}
	// A change received from the provider is reflected in the open graph.
	s.a.navigate(place{p: s.a.g.find("p")})
	if err := os.WriteFile(filepath.Join(target, "pages/p.md"), []byte("- edited on tablet\n"), 0600); err != nil {
		t.Fatal(err)
	}
	h.tt.Advance(2 * time.Second)
	h.tt.Frame()
	h.shown("edited on tablet")
	check(filepath.Join(a.dir, "pages/p.md"), "- original draft\n")
}

func TestDriveUnavailableDoesNotStartEmptyGraph(t *testing.T) {
	target := t.TempDir()
	old := &app{g: &graph{}, note: newSheet(colLeft), propEdit: -1, prefs: settings{Graph: target, Shared: true}}
	old.sheet = &old.note
	old.drive.pick = drivePicker
	old.requestDrive(false, true)
	s := &shell{a: old}
	tt := ui.NewTester(s.view, 390, 844)
	tt.Frame()
	for i := 0; i < 30 && old.drive.pending != nil; i++ {
		time.Sleep(time.Millisecond)
		tt.Advance(80 * time.Millisecond)
	}
	tt.Frame()
	if s.a != old || !tt.HasText("Reconnect your folder") {
		t.Fatal(tt.Texts())
	}
	if entries, _ := os.ReadDir(target); len(entries) != 0 {
		t.Fatal("seeded missing library")
	}
	for _, sub := range []string{"pages", "journals"} {
		if err := os.Mkdir(filepath.Join(target, sub), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(target, "pages/n.md"), []byte("- now online\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Try again"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 30 && s.a == old; i++ {
		time.Sleep(time.Millisecond)
		tt.Advance(80 * time.Millisecond)
	}
	if s.a == old || s.a.g.find("n") == nil {
		t.Fatalf("could not reopen: %q", tt.Texts())
	}
	s.a.closeAll()
}

func TestDriveNeverMergesOrCopiesLinks(t *testing.T) {
	h := openPage(t, "- keep\n")
	dst := t.TempDir()
	name := filepath.Join(dst, "existing")
	if err := os.WriteFile(name, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := copyGraph(h.a.dir, dst); err == nil {
		t.Fatal("merged graphs")
	}
	if got, _ := os.ReadFile(name); string(got) != "private" {
		t.Fatal("changed destination")
	}
	if err := os.Symlink(name, filepath.Join(h.a.dir, "pages/Link.md")); err != nil {
		t.Fatal(err)
	}
	blank := t.TempDir()
	if err := copyGraph(h.a.dir, blank); err == nil || !strings.Contains(err.Error(), "link") {
		t.Fatalf("symlink %v", err)
	}
	if entries, _ := os.ReadDir(blank); len(entries) != 0 {
		t.Fatal("wrote before validation")
	}
}

func TestCloudPlaceholderPreservesOpenPage(t *testing.T) {
	h := openPage(t, "- first\n")
	a, p := h.a, h.a.shown
	a.prefs.Shared = true
	path := p.st.path
	stub := filepath.Join(filepath.Dir(path), ".p.md.icloud")
	if err := os.Rename(path, stub); err != nil {
		t.Fatal(err)
	}
	a.poll(time.Now())
	if !p.exists || a.drive.issue == "" || p.doc.Blocks[0].Content != "first" {
		t.Fatal("eviction treated as deletion")
	}
	p.st.save([]byte("- mine\n"))
	p.st.flush()
	if !p.st.writeFailed() {
		t.Fatal("wrote over a placeholder")
	}
	if err := os.Rename(stub, path); err != nil {
		t.Fatal(err)
	}
	p.st.save([]byte("- first\n"))
	a.poll(time.Now())
	if a.drive.issue != "" {
		t.Fatal(a.drive.issue)
	}
}
