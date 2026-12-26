package core

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"grove/internal/testdisk"
)

func TestMain(m *testing.M) {
	switch os.Getenv(testdisk.Env) {
	case "simulated":
		refuseAtomicSteps()
	case "mounted": // never a pass that was really run on APFS
		if !PlainDisk(os.TempDir()) {
			panic("not on the test volume: " + os.TempDir())
		}
	}
	os.Exit(m.Run())
}

// refuseAtomicSteps has the disk answer as exFAT does.
func refuseAtomicSteps() {
	PlainDisk = func(string) bool { return true }
	carryLink = func(a, b string) error { return &os.LinkError{Op: "link", Old: a, New: b, Err: syscall.ENOTSUP} }
}

// onPlainDisk is refuseAtomicSteps for one test.
func onPlainDisk(t *testing.T) {
	t.Helper()
	plain, link := PlainDisk, carryLink
	t.Cleanup(func() { PlainDisk, carryLink, afterHold, afterClaim, renameExcl = plain, link, nil, nil, renameExclOS })
	refuseAtomicSteps()
}

// fileTests are the tests of what Grove does to files; those left out
// need folder permissions or pipes, which exFAT and FAT32 don't have.
const (
	fileTests   = `Rename|Replace|Restore|Trash|Carr|Logseq|Purge|Recycle|Remove|Create|Backup|DeleteTag|Migrat|Field|Config|PlainDisk`
	needsUnixFS = `TestApplyReportsTheBackupOfAFailedPage|TestRestoreUndoesAPartialRestore|TestTrashCommandsIgnoreAPipe|TestRestorePreservesPermissions|/the_old_file_can't_be_taken_away|/the_new_file_can't_be_removed`
)

func TestFileWorkWithoutAtomicSteps(t *testing.T) {
	if os.Getenv(testdisk.Env) != "" {
		t.Skip("already run again")
	}
	// A read-only folder can't be moved out of without hard links.
	testdisk.Rerun(t, "simulated", "", fileTests, "WithoutAtomicSteps|OnVolumes|TestCarryFromAReadOnlyLogseqSaysOnce")
}

func TestFileWorkOnVolumes(t *testing.T) {
	if os.Getenv(testdisk.Env) != "" {
		t.Skip("already run again")
	}
	for _, kind := range testdisk.Volumes {
		t.Run(kind, func(t *testing.T) {
			testdisk.Rerun(t, "mounted", testdisk.Mount(t, kind), fileTests, "WithoutAtomicSteps|OnVolumes|"+needsUnixFS)
		})
	}
}

// plainGraph is a graph with one page, on a disk with no atomic steps.
func plainGraph(t *testing.T) (dir, page string) {
	t.Helper()
	onPlainDisk(t)
	dir = writeGraph(t, map[string]string{"pages/P.md": "- read\n", "journals/2026_12_01.md": "- j\n"})
	return dir, filepath.Join(dir, "pages", "P.md")
}

// onlyPage asserts pages/ holds P.md alone, reading want, with no
// temporary or moved file beside it.
func onlyPage(t *testing.T, page, want string) {
	t.Helper()
	got, err := os.ReadFile(page)
	if err != nil || string(got) != want {
		t.Fatalf("page %q %v, want %q", got, err, want)
	}
	if entries, _ := os.ReadDir(filepath.Dir(page)); len(noSidecars(entries)) != 1 {
		t.Fatalf("beside the page: %v", entries)
	}
}

func replaced(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(ReplacedDir), "pages_P.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestPlainDiskSaveKeepsTheVersionReplaced(t *testing.T) {
	dir, page := plainGraph(t)
	for _, step := range [][2]string{{"- read\n", "- one\n"}, {"- one\n", "- two\n"}} {
		if err := ReplaceFile(page, []byte(step[0]), true, []byte(step[1])); err != nil {
			t.Fatal(err)
		}
		onlyPage(t, page, step[1])
		if got := replaced(t, dir); got != step[0] {
			t.Fatalf("kept %q, want %q", got, step[0])
		}
	}
	if listed, err := ListRecycled(dir); err != nil || len(listed) != 0 {
		t.Fatalf("Trash lists %v %v", listed, err)
	}
}

// Between the two moves the page has no file: what it held is in Trash,
// so a stop there leaves it where it can be restored.
func TestPlainDiskAStopBetweenTheMovesLeavesThePageInTrash(t *testing.T) {
	dir, page := plainGraph(t)
	seen := false
	afterHold = func() {
		seen = true
		if _, err := os.Lstat(page); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("page: %v", err)
		}
		listed, err := ListRecycled(dir)
		if err != nil || len(listed) != 1 || listed[0].From != "pages/P.md" {
			t.Fatalf("Trash %v %v", listed, err)
		}
		if got, _ := os.ReadFile(filepath.Join(dir, listed[0].File)); string(got) != "- read\n" {
			t.Errorf("Trash holds %q", got)
		}
	}
	if err := ReplaceFile(page, []byte("- read\n"), true, []byte("- ours\n")); err != nil || !seen {
		t.Fatal(err, seen)
	}
}

func TestPlainDiskAFileMadeBetweenTheMovesStays(t *testing.T) {
	dir, page := plainGraph(t)
	afterHold = func() { os.WriteFile(page, []byte("- theirs\n"), 0o644) }
	if err := ReplaceFile(page, []byte("- read\n"), true, []byte("- ours\n")); !errors.Is(err, ErrChanged) {
		t.Fatalf("err %v", err)
	}
	onlyPage(t, page, "- theirs\n")
	if got := replaced(t, dir); got != "- read\n" {
		t.Fatalf("kept %q", got)
	}
}

// A program writing through a file it opened before the move is noticed,
// and its version goes back.
func TestPlainDiskALateWriteIsPutBack(t *testing.T) {
	_, page := plainGraph(t)
	f, err := os.OpenFile(page, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	afterHold = func() {
		afterHold = nil
		f.WriteString("- theirs\n")
		f.Sync()
	}
	if err := ReplaceFile(page, []byte("- read\n"), true, []byte("- ours\n")); !errors.Is(err, ErrChanged) {
		t.Fatalf("err %v", err)
	}
	onlyPage(t, page, "- read\n- theirs\n")
}

func TestPlainDiskADiskErrorPutsTheFileBack(t *testing.T) {
	_, page := plainGraph(t)
	calls := 0
	renameExcl = func(a, b string) error {
		if calls++; calls == 1 {
			return syscall.EIO
		}
		return syscall.ENOTSUP
	}
	err := ReplaceFile(page, []byte("- read\n"), true, []byte("- ours\n"))
	if !errors.Is(err, syscall.EIO) {
		t.Fatalf("err %v", err)
	}
	onlyPage(t, page, "- read\n")
}

// Another program's file over a claimed name, saved in place or moved
// there, is never written over.
func TestPlainDiskAFileOverAClaimStays(t *testing.T) {
	for name, save := range map[string]func(dir, path string){
		"written in place": func(_, path string) { os.WriteFile(path, []byte("- theirs\n"), 0o644) },
		"moved there": func(dir, path string) {
			other := filepath.Join(dir, "other")
			os.WriteFile(other, []byte("- theirs\n"), 0o644)
			os.Rename(other, path)
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir, page := plainGraph(t)
			os.Remove(page)
			afterClaim = func(path string) { save(dir, path) }
			if err := ReplaceFile(page, nil, false, []byte("- ours\n")); !errors.Is(err, ErrChanged) {
				t.Fatalf("err %v", err)
			}
			onlyPage(t, page, "- theirs\n")
		})
	}
}

// The "._x" files macOS keeps beside x on such a disk are no pages of Trash.
func TestPlainDiskSidecarsAreNotDeletedPages(t *testing.T) {
	for _, rel := range []string{"pages/._P.md", "pages_._P.md", "2/journals/._P.md"} {
		if from, ok := recycledFrom(rel); ok {
			t.Errorf("%s reads as %s", rel, from)
		}
	}
}
