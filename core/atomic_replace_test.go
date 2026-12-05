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
