package core

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A write that lands while a replacement is being made wins: the
// replacement is not put in place, and the newer bytes stay.
func TestReplaceFileLosesNoConcurrentWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pages", "p.md")
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, []byte("- old\n"), 0o644)

	afterTemp = func() { os.WriteFile(path, []byte("- newer edit\n"), 0o644) }
	defer func() { afterTemp = nil }()
	bak, err := WriteBacked(dir, "pages/p.md", []byte("- old\n"), true, []byte("- converted\n"), time.Now())
	if !errors.Is(err, ErrChanged) {
		t.Fatalf("err %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != "- newer edit\n" {
		t.Fatalf("file %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, bak)); string(got) != "- old\n" {
		t.Fatalf("backup %q", got)
	}
	afterTemp = nil

	// Changed before the write began: nothing is backed up or written.
	if _, err := WriteBacked(dir, "pages/p.md", []byte("- old\n"), true, []byte("- x\n"), time.Now()); !errors.Is(err, ErrChanged) {
		t.Fatalf("stale read: %v", err)
	}
	// A new file that appeared meanwhile is not written over.
	afterTemp = func() { os.WriteFile(filepath.Join(dir, "pages", "q.md"), []byte("- theirs\n"), 0o644) }
	if _, err := WriteBacked(dir, "pages/q.md", nil, false, []byte("- mine\n"), time.Now()); !errors.Is(err, ErrChanged) {
		t.Fatalf("create race: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "pages", "q.md")); string(got) != "- theirs\n" {
		t.Fatalf("q %q", got)
	}
}

// Writing a page that is a symbolic link writes the file it points at and
// keeps the link.
func TestWriteThroughASymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "elsewhere.md")
	os.WriteFile(target, []byte("- a\n"), 0o644)
	os.MkdirAll(filepath.Join(dir, "pages"), 0o755)
	link := filepath.Join(dir, "pages", "p.md")
	if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}
	if _, err := WriteBacked(dir, "pages/p.md", []byte("- a\n"), true, []byte("- b\n"), time.Now()); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Lstat(link); st.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the link was replaced by a file")
	}
	if got, _ := os.ReadFile(target); string(got) != "- b\n" {
		t.Fatalf("target %q", got)
	}
	if err := WriteFileAtomic(link, []byte("- c\n")); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Lstat(link); st.Mode()&os.ModeSymlink == 0 {
		t.Fatal("WriteFileAtomic replaced the link")
	}
}

// A link that points elsewhere by the time the new bytes are in place is
// not written through: neither target changes.
func TestReplaceFileRefusesARetargetedLink(t *testing.T) {
	dir := t.TempDir()
	a, b, link := filepath.Join(dir, "a.md"), filepath.Join(dir, "b.md"), filepath.Join(dir, "link.md")
	os.WriteFile(a, []byte("a"), 0o644)
	os.WriteFile(b, []byte("a"), 0o644)
	if err := os.Symlink(a, link); err != nil {
		t.Skip(err)
	}
	afterTemp = func() { os.Remove(link); os.Symlink(b, link) }
	defer func() { afterTemp = nil }()
	if err := ReplaceFile(link, []byte("a"), true, []byte("new")); !errors.Is(err, ErrChanged) {
		t.Fatalf("err %v", err)
	}
	for _, p := range []string{a, b} {
		if data, _ := os.ReadFile(p); string(data) != "a" {
			t.Fatalf("%s: %q", p, data)
		}
	}
}

// The conversion leaves a page alone whose file is a link, or whose
// backups would go outside the graph.
func TestMigrationStaysInsideTheGraph(t *testing.T) {
	post := func(title string) string { return "- " + title + " #[[Blog Post]]\n\t- Status: Draft\n" }
	dir := writeTagGraph(t, map[string]string{"pages/Blog Post.md": blogDef, "pages/A.md": post("A")})
	other := writeTagGraph(t, map[string]string{"Outside.md": post("Outside")})
	if err := os.Symlink(filepath.Join(other, "Outside.md"), filepath.Join(dir, "pages", "Outside.md")); err != nil {
		t.Skip(err)
	}
	os.Symlink(other, filepath.Join(dir, "logseq"))
	plan, _ := PlanPageTags(dir)
	if len(plan.Convert) != 0 || len(plan.Skip) != 2 {
		t.Fatalf("plan %+v", plan)
	}
	if data, _ := os.ReadFile(filepath.Join(other, "Outside.md")); string(data) != post("Outside") {
		t.Fatalf("outside %q", data)
	}
}

// A graph given as "." or another relative path holds its own files.
func TestInsideWithARelativeGraph(t *testing.T) {
	dir := writeTagGraph(t, map[string]string{"pages/A.md": "- a\n"})
	t.Chdir(dir)
	for _, graph := range []string{".", "./", "../" + filepath.Base(dir)} {
		if err := Inside(graph, "pages/A.md"); err != nil {
			t.Fatalf("%q: %v", graph, err)
		}
	}
}

// A page folder swapped for a link to another folder during the backup
// stops the write: neither folder's page changes.
func TestWriteBackedRefusesAFolderSwappedDuringTheBackup(t *testing.T) {
	dir := writeTagGraph(t, map[string]string{"pages/A.md": "old"})
	other := writeTagGraph(t, map[string]string{"pages/A.md": "old"})
	afterBackup = func() {
		os.Rename(filepath.Join(dir, "pages"), filepath.Join(dir, "pages-aside"))
		os.Symlink(filepath.Join(other, "pages"), filepath.Join(dir, "pages"))
	}
	defer func() { afterBackup = nil }()
	if _, err := WriteBacked(dir, "pages/A.md", []byte("old"), true, []byte("new"), time.Now()); err == nil {
		t.Fatal("wrote through a swapped folder")
	}
	for _, p := range []string{filepath.Join(other, "pages", "A.md"), filepath.Join(dir, "pages-aside", "A.md")} {
		if data, _ := os.ReadFile(p); string(data) != "old" {
			t.Fatalf("%s: %q", p, data)
		}
	}
}
