package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// Renaming onto the name of another page that has a file would write
// over that page: it is refused, and nothing changes.
func TestRenameOntoAnExistingPageIsRefused(t *testing.T) {
	dir := writeGraph(t, map[string]string{
		"pages/a.md": "- a's notes, see [[b]]\n",
		"pages/b.md": "- b's only copy\n",
	})
	g, err := LoadGraph(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Rename("a", "B"); err == nil {
		t.Fatal("renaming a onto b succeeded")
	}
	for rel, want := range map[string]string{"pages/a.md": "- a's notes, see [[b]]\n", "pages/b.md": "- b's only copy\n"} {
		if data, _ := os.ReadFile(filepath.Join(dir, rel)); string(data) != want {
			t.Fatalf("%s is %q", rel, data)
		}
	}
}

// Every file a rename rewrites is replaced whole (a new file renamed over
// it), never truncated and written in place, so a crash halfway leaves
// the old file or the new one.
func TestRenameReplacesRewrittenFilesWhole(t *testing.T) {
	dir := writeGraph(t, map[string]string{
		"pages/a.md":   "- a\n",
		"pages/ref.md": "- see [[a]]\n",
	})
	ino := func(rel string) uint64 {
		st, err := os.Stat(filepath.Join(dir, rel))
		if err != nil {
			t.Fatal(err)
		}
		return st.Sys().(*syscall.Stat_t).Ino
	}
	before := ino("pages/ref.md")
	g, err := LoadGraph(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Rename("a", "c"); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "pages/ref.md")); string(data) != "- see [[c]]\n" {
		t.Fatalf("ref.md is %q", data)
	}
	if ino("pages/ref.md") == before {
		t.Fatal("ref.md was rewritten in place")
	}
}

func writeGraph(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// A rename that fails part way undoes itself: the new page is gone, the
// old one is there, and the rename can be tried again.
func TestFailedRenameKeepsTheOldPage(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "pages"), 0o755)
	os.WriteFile(filepath.Join(dir, "pages", "A.md"), []byte("- a\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "pages", "Z.md"), []byte("- see [[A]]\n"), 0o644)
	g, err := LoadGraph(dir)
	if err != nil {
		t.Fatal(err)
	}
	err = g.RenameKeeping("A", "New", func(rel string, _ []byte) error {
		if rel == "pages/Z.md" {
			return errors.New("backup blocked")
		}
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "nothing was renamed") {
		t.Fatalf("err %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "pages", "A.md")); err != nil {
		t.Fatal("the old page was removed before the links were rewritten")
	}
	if _, err := os.Stat(filepath.Join(dir, "pages", "New.md")); err == nil {
		t.Fatal("the new page was left behind")
	}
	if g, err = LoadGraph(dir); err == nil {
		err = g.Rename("A", "New")
	}
	if err != nil {
		t.Fatalf("trying again: %v", err)
	}
}

// The new file removed by another program before the old one goes: the
// old one stays, and the rename says so.
func TestRenameKeepsTheOldFileWhenTheNewOneGoes(t *testing.T) {
	dir := writeGraph(t, map[string]string{
		"pages/Old.md": "- body\n",
		"pages/Zed.md": "- see [[Old]]\n",
	})
	g, err := LoadGraph(dir)
	if err != nil {
		t.Fatal(err)
	}
	// Runs as each file is written: it finds the new one once it is made.
	afterTemp = func() { os.Remove(filepath.Join(dir, "pages", "New.md")) }
	t.Cleanup(func() { afterTemp = nil })
	if err := g.Rename("Old", "New"); err == nil {
		t.Fatal("reported success with the new file gone")
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "pages", "Old.md")); string(data) != "- body\n" {
		t.Fatalf("the old page is %q", data)
	}
}

// A page another program saves while a rename rewrites it stays as they
// saved it: the rename stops there and keeps the old page.
func TestRenameKeepsAFileSavedMeanwhile(t *testing.T) {
	dir := writeGraph(t, map[string]string{
		"pages/Old.md": "- body\n",
		"pages/Zed.md": "- see [[Old]]\n",
	})
	g, err := LoadGraph(dir)
	if err != nil {
		t.Fatal(err)
	}
	ref := filepath.Join(dir, "pages", "Zed.md")
	n := 0
	afterTemp = func() {
		if n++; n == 2 { // the first write makes New.md, the second rewrites Zed.md
			os.WriteFile(ref, []byte("- see [[Old]] and theirs\n"), 0o644)
		}
	}
	t.Cleanup(func() { afterTemp = nil })
	if err := g.Rename("Old", "New"); !errors.Is(err, ErrChanged) {
		t.Fatalf("renamed over an outside change: %v", err)
	}
	if data, _ := os.ReadFile(ref); string(data) != "- see [[Old]] and theirs\n" {
		t.Fatalf("their save was lost: %q", data)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "pages", "Old.md")); string(data) != "- body\n" {
		t.Fatalf("the old page is %q", data)
	}
}
