package main

import (
	"os"
	"path/filepath"
	"runtime"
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

// Tear reduced the stale-page failures to replacing a file with its mtime
// intact, or replacing it while another file is offline.
func TestSharedRefreshWithOfflineSettingsAndNotes(t *testing.T) {
	h := links(t, "- red\n", map[string]string{"pages/q.md": "- second\n"})
	a := h.a
	a.prefs.Shared = true
	a.toggleFavorite("q")
	p := a.shown.st.path
	cfg := configPath(a.dir)
	q := filepath.Join(a.dir, "pages", "q.md")
	evict := func(path string) string {
		t.Helper()
		stub := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".icloud")
		if err := os.Rename(path, stub); err != nil {
			t.Fatal(err)
		}
		return stub
	}
	qStub, cfgStub := evict(q), evict(cfg)
	a.poll(time.Now())
	a.toggleFavorite("p")
	if _, err := os.Stat(cfg); !os.IsNotExist(err) || !a.isFavorite("q") || a.isFavorite("p") {
		t.Fatal("changed offline settings", err)
	}
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	replacement := p + ".new"
	if err = os.WriteFile(replacement, []byte("- sky\n"), 0600); err != nil {
		t.Fatal(err)
	}
	mod := info.ModTime()
	if runtime.GOOS != "darwin" && runtime.GOOS != "ios" && runtime.GOOS != "linux" && runtime.GOOS != "android" {
		mod = mod.Add(time.Minute)
	}
	if err = os.Chtimes(replacement, mod, mod); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(replacement, p); err != nil {
		t.Fatal(err)
	}
	a.poll(time.Now())
	if a.shown.doc.Blocks[0].Content != "sky" || !a.g.find("q").exists || a.drive.issue == "" {
		t.Fatal("missed replacement or dropped offline page")
	}
	if err = os.Rename(qStub, q); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(cfgStub, cfg); err != nil {
		t.Fatal(err)
	}
	a.poll(time.Now())
	a.toggleFavorite("p")
	if !a.isFavorite("q") || !a.isFavorite("p") || a.drive.issue != "" {
		t.Fatal("settings did not recover")
	}
}

// A copy that fails part way takes itself back out: the destination is
// empty again, so the same folder can be chosen once the cause is fixed.
func TestAFailedCopyLeavesTheFolderEmpty(t *testing.T) {
	h := openPage(t, "- keep\n")
	os.MkdirAll(filepath.Join(h.a.dir, "assets", "deep"), 0o755)
	os.WriteFile(filepath.Join(h.a.dir, "assets", "deep", "a.png"), []byte("png"), 0o644)
	locked := filepath.Join(h.a.dir, "pages", "zz Locked.md")
	if err := os.WriteFile(locked, []byte("- secret\n"), 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o644) })
	dst := t.TempDir()
	if err := copyGraph(h.a.dir, dst); err == nil {
		t.Fatal("copied an unreadable file")
	}
	if entries, _ := os.ReadDir(dst); len(entries) != 0 {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("left %v", names)
	}
	os.Chmod(locked, 0o644)
	if err := copyGraph(h.a.dir, dst); err != nil {
		t.Fatalf("the same folder again: %v", err)
	}
}

// Taking a failed copy back removes only the files it wrote: one put in
// a copied file's place since stays, and so does the marker.
func TestUndoingACopyLeavesAFileItDidNotWrite(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	os.WriteFile(filepath.Join(dir, copyMarker), nil, 0o600)
	os.MkdirAll(filepath.Join(dir, "pages"), 0o755)
	os.WriteFile(filepath.Join(dir, "pages", "a.md"), []byte("copied"), 0o644)
	os.WriteFile(filepath.Join(dir, "pages", "b.md"), []byte("copied"), 0o644)
	a, _ := root.Lstat("pages/a.md")
	b, _ := root.Lstat("pages/b.md")
	os.Remove(filepath.Join(dir, "pages", "b.md")) // iCloud puts its own b.md there
	os.WriteFile(filepath.Join(dir, "pages", "b.md"), []byte("someone else's"), 0o644)
	os.WriteFile(filepath.Join(dir, "journals"), []byte("a file, not the folder"), 0o644)
	undoCopy(root, []madeFile{{"pages/a.md", a}, {"pages/b.md", b}}, false)
	if _, err := os.Stat(filepath.Join(dir, "journals")); err != nil {
		t.Error("removed a file by a folder's name")
	}
	if _, err := os.Stat(filepath.Join(dir, "pages", "a.md")); !os.IsNotExist(err) {
		t.Error("the copied file stayed")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "pages", "b.md")); string(got) != "someone else's" {
		t.Errorf("b.md %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, copyMarker)); err != nil {
		t.Error("the marker went with a copy not taken back whole")
	}
}

// Opening a shared folder names every file still in the cloud at once.
func TestCheckSharedNamesEveryEvictedFile(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "pages"), 0o755)
	os.MkdirAll(filepath.Join(dir, "journals"), 0o755)
	for _, n := range []string{".a.md.icloud", ".b.md.icloud", ".c.md.icloud", ".d.md.icloud"} {
		os.WriteFile(filepath.Join(dir, "pages", n), nil, 0o644)
	}
	err := checkShared(dir)
	if err == nil || !strings.Contains(err.Error(), "download 4 files") || !strings.Contains(err.Error(), "pages/a.md, pages/b.md, pages/c.md and pages/d.md") {
		t.Fatalf("err %v", err)
	}
}

// Taking a copy back never writes over a file by the name it moves to,
// and never removes a folder outside the destination through a link.
func TestUndoingACopyStaysInItsFolder(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	os.WriteFile(filepath.Join(dir, copyMarker), nil, 0o600)
	os.MkdirAll(filepath.Join(dir, "pages"), 0o755)
	os.WriteFile(filepath.Join(dir, "pages", "a.md"), []byte("copied"), 0o644)
	a, _ := root.Lstat("pages/a.md")
	os.WriteFile(filepath.Join(dir, "pages", "a.md.grove-undo-0"), []byte("someone's"), 0o644)
	os.Mkdir(filepath.Join(outside, "deep"), 0o755)
	os.Symlink(outside, filepath.Join(dir, "assets"))
	undoCopy(root, []madeFile{{"pages/a.md", a}, {"assets/deep/x.png", a}}, false)
	if got, _ := os.ReadFile(filepath.Join(dir, "pages", "a.md.grove-undo-0")); string(got) != "someone's" {
		t.Errorf("a file by an aside name was written over: %q", got)
	}
	if _, err := os.Stat(filepath.Join(outside, "deep")); err != nil {
		t.Error("removed a folder outside the destination")
	}
	if _, err := os.Stat(filepath.Join(dir, "pages", "a.md")); !os.IsNotExist(err) {
		t.Error("the copied file stayed")
	}
}

// A link inside the destination to another of its folders is not
// followed either; and a copied file that can't be found (a sync app
// renamed it) leaves the copy marked unfinished.
func TestUndoingACopyNeverFollowsAnInnerLink(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	os.WriteFile(filepath.Join(dir, copyMarker), nil, 0o600)
	os.MkdirAll(filepath.Join(dir, "pages"), 0o755)
	os.MkdirAll(filepath.Join(dir, "other", "deep"), 0o755)
	os.Symlink("other", filepath.Join(dir, "assets"))
	os.WriteFile(filepath.Join(dir, "pages", "a.md"), []byte("copied"), 0o644)
	a, _ := root.Lstat("pages/a.md")
	os.WriteFile(filepath.Join(dir, "pages", "gone.md"), []byte("copied"), 0o644)
	gone, _ := root.Lstat("pages/gone.md")
	os.Rename(filepath.Join(dir, "pages", "gone.md"), filepath.Join(dir, "pages", "gone 2.md"))
	undoCopy(root, []madeFile{{"pages/a.md", a}, {"pages/gone.md", gone}, {"assets/deep/x.png", a}}, false)
	if _, err := os.Stat(filepath.Join(dir, "other", "deep")); err != nil {
		t.Error("removed a folder through a link inside the destination")
	}
	if _, err := os.Stat(filepath.Join(dir, copyMarker)); err != nil {
		t.Error("the marker went while a copied file was left")
	}
	if _, err := os.Stat(filepath.Join(dir, "pages", "a.md")); !os.IsNotExist(err) {
		t.Error("the copied file stayed")
	}
}
