package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Where a disk other than FAT and exFAT cannot swap (Linux overlay or
// network file systems), ReplaceFile checks, then renames: a match is written, a changed
// file is left as the other program wrote it, and no temporary file stays
// behind. A real failure is not taken for a missing swap.
func TestReplaceFileWithoutASwap(t *testing.T) {
	t.Cleanup(func() { swapFiles = swapFilesOS })
	for _, refusal := range []error{syscall.EINVAL, syscall.EXDEV, syscall.EPERM, errors.ErrUnsupported} {
		swapFiles = func(a, b string) error { return &os.LinkError{Op: "swap", Old: a, New: b, Err: refusal} }
		dir := t.TempDir()
		path := filepath.Join(dir, "p.md")
		os.WriteFile(path, []byte("- read\n"), 0o644)
		if err := ReplaceFile(path, []byte("- read\n"), true, []byte("- ours\n")); err != nil {
			t.Fatalf("%v: %v", refusal, err)
		}
		if got, _ := os.ReadFile(path); string(got) != "- ours\n" {
			t.Fatalf("%v: got %q", refusal, got)
		}
		afterTemp = func() { os.WriteFile(path, []byte("- theirs\n"), 0o644) }
		err := ReplaceFile(path, []byte("- ours\n"), true, []byte("- again\n"))
		afterTemp = nil
		if !errors.Is(err, ErrChanged) {
			t.Fatalf("%v: wrote over their save: %v", refusal, err)
		}
		if got, _ := os.ReadFile(path); string(got) != "- theirs\n" {
			t.Fatalf("%v: their save was lost: %q", refusal, got)
		}
		if entries, _ := os.ReadDir(dir); len(noSidecars(entries)) != 1 {
			t.Fatalf("%v: left %d files", refusal, len(entries))
		}
	}
	swapFiles = func(a, b string) error { return &os.LinkError{Op: "swap", Old: a, New: b, Err: syscall.EIO} }
	path := filepath.Join(t.TempDir(), "p.md")
	os.WriteFile(path, []byte("- read\n"), 0o644)
	if err := ReplaceFile(path, []byte("- read\n"), true, []byte("- ours\n")); err == nil || errors.Is(err, ErrChanged) {
		t.Fatalf("an I/O error was not reported: %v", err)
	}
}

// With the swap, a save that lands after the new bytes are written is
// swapped back in place and the replacement reports ErrChanged.
func TestReplaceFileSwapsBackALateSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "p.md")
	os.WriteFile(path, []byte("- read\n"), 0o644)
	afterTemp = func() { os.WriteFile(path, []byte("- theirs\n"), 0o644) }
	defer func() { afterTemp = nil }()
	if err := ReplaceFile(path, []byte("- read\n"), true, []byte("- ours\n")); !errors.Is(err, ErrChanged) {
		t.Fatalf("err %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != "- theirs\n" {
		t.Fatalf("their save was lost: %q", got)
	}
	if entries, _ := os.ReadDir(dir); len(noSidecars(entries)) != 1 {
		t.Fatalf("left %d files", len(entries))
	}
}

func renameGraph(t *testing.T, files map[string]string) (string, *Graph) {
	t.Helper()
	dir := t.TempDir()
	for rel, body := range files {
		p := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(body), 0o644)
	}
	g, err := LoadGraph(dir)
	if err != nil {
		t.Fatal(err)
	}
	return dir, g
}

// A rename never deletes the page's old file: it goes to
// grove/.recycle/renamed, which Trash does not list, so an editor still
// writing through an open file loses nothing.
func TestRenameKeepsTheOldFileOutOfTrash(t *testing.T) {
	dir, g := renameGraph(t, map[string]string{"pages/Old.md": "- body\n"})
	if err := g.Rename("Old", "New"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "pages", "Old.md")); !os.IsNotExist(err) {
		t.Fatal("the old file stayed")
	}
	entries, _ := os.ReadDir(filepath.Join(dir, filepath.FromSlash(RenamedDir)))
	if len(noSidecars(entries)) != 1 {
		t.Fatalf("%d files kept", len(entries))
	}
	if listed, err := ListRecycled(dir); err != nil || len(listed) != 0 {
		t.Fatalf("Trash lists %d entries (%v)", len(listed), err)
	}
}

// A page whose file is a symbolic link renames: the link goes, the file
// it points to stays.
func TestRenameAPageThatIsALink(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "pages"), 0o755)
	os.MkdirAll(filepath.Join(dir, "real"), 0o755)
	os.WriteFile(filepath.Join(dir, "real", "Old.md"), []byte("- body\n"), 0o644)
	if err := os.Symlink("../real/Old.md", filepath.Join(dir, "pages", "Old.md")); err != nil {
		t.Skip(err)
	}
	g, err := LoadGraph(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Rename("Old", "New"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "real", "Old.md")); string(got) != "- body\n" {
		t.Fatalf("the linked file was lost: %q", got)
	}
}

// A page name near the file-name limit still renames: the kept copy gets
// a shortened name.
func TestRenameALongPageName(t *testing.T) {
	long := strings.Repeat("a", 240)
	dir, g := renameGraph(t, map[string]string{"pages/" + long + ".md": "- body\n"})
	if err := g.Rename(long, "b"+long[1:]); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "pages", long+".md")); !os.IsNotExist(err) {
		t.Fatal("the old file stayed")
	}
}

// removeIfHolds moves only what was read; a file changed since is put
// back as the other program wrote it.
func TestRemoveIfHoldsKeepsAnotherProgramsSave(t *testing.T) {
	dir := t.TempDir()
	keep := filepath.Join(dir, "keep")
	path := filepath.Join(dir, "p.md")
	os.WriteFile(path, []byte("- theirs\n"), 0o644)
	if err := removeIfHolds(path, []byte("- read\n"), keep); !errors.Is(err, ErrChanged) {
		t.Fatalf("removed a changed file: %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != "- theirs\n" {
		t.Fatalf("got %q", got)
	}
	if entries, _ := os.ReadDir(keep); len(noSidecars(entries)) != 0 {
		t.Fatalf("left %d files in keep", len(entries))
	}
}

// Kept copies go after a week; rescued versions and anything else stay.
func TestPruneKeptDropsOnlyOldCopies(t *testing.T) {
	keep := t.TempDir()
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	names := map[string]bool{
		"a.b." + now.Add(-8*24*time.Hour).Format(keptStamp) + ".123.md": false,
		"a." + now.Add(-time.Hour).Format(keptStamp) + ".456.md":        true,
		"a.rescued.789.md": true,
		"pages_x.md":       true,
	}
	for n := range names {
		os.WriteFile(filepath.Join(keep, n), nil, 0o644)
	}
	pruneKept(keep, now)
	for n, stays := range names {
		if _, err := os.Stat(filepath.Join(keep, n)); (err == nil) != stays {
			t.Errorf("%s: stays=%v, got err %v", n, stays, err)
		}
	}
}

// Another program that saves twice while Grove swaps back keeps its
// newest save in place; no temporary file is left.
func TestReplaceFileKeepsTheNewestOfTwoOutsideSaves(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "p.md")
	os.WriteFile(path, []byte("- read\n"), 0o644)
	calls := 0
	swapFiles = func(a, b string) error {
		calls++
		if calls == 1 { // theirs, first save, lands just before the swap
			os.WriteFile(b, []byte("- theirs 1\n"), 0o644)
		}
		err := swapFilesOS(a, b)
		if calls == 1 { // and their second save lands over ours at once
			os.WriteFile(b, []byte("- theirs 2\n"), 0o644)
		}
		return err
	}
	t.Cleanup(func() { swapFiles = swapFilesOS })
	if err := ReplaceFile(path, []byte("- read\n"), true, []byte("- ours\n")); !errors.Is(err, ErrChanged) {
		t.Fatalf("err %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != "- theirs 2\n" {
		t.Fatalf("the newest save is not in place: %q", got)
	}
	if entries, _ := os.ReadDir(dir); len(noSidecars(entries)) != 1 {
		t.Fatalf("left %d files", len(entries))
	}
}
