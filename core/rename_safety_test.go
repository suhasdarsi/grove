package core

import (
	"os"
	"path/filepath"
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
