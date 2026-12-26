package core

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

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

// A stop between the two moves leaves the settings beside their name: they
// are still read, and put back before the next change.
func TestPlainDiskConfigSurvivesAStopBetweenTheMoves(t *testing.T) {
	const was = `{"journalTitleFormat":"yyyy-MM-dd","favorites":["Apple"],"mine":1}`
	for name, arm := range map[string]func(func()){
		"moved aside":  func(stop func()) { afterHold = stop },
		"name claimed": func(stop func()) { afterClaim = func(string) { stop() } },
	} {
		t.Run(name, func(t *testing.T) {
			dir, _ := plainGraph(t)
			path := filepath.Join(dir, filepath.FromSlash(ConfigFile))
			os.MkdirAll(filepath.Dir(path), 0o755)
			if err := os.WriteFile(path, []byte(was), 0o644); err != nil {
				t.Fatal(err)
			}
			arm(func() { panic("stop") })
			func() {
				defer func() { recover() }()
				UpdateConfig(dir, func(c *Config) { c.Favorites = []string{"Pear"} })
				t.Fatal("did not stop")
			}()
			afterHold, afterClaim = nil, nil
			c, err := ReadConfig(dir)
			if err != nil || c.Format() != "yyyy-MM-dd" || len(c.Favorites) != 1 || c.Favorites[0] != "Apple" {
				t.Fatalf("read %+v %v", c, err)
			}
			RecoverConfig(dir)
			if got, err := os.ReadFile(path); err != nil || string(got) != was {
				t.Fatalf("recovered %q %v", got, err)
			}
			if err := UpdateConfig(dir, func(c *Config) { c.Favorites = []string{"Kiwi"} }); err != nil {
				t.Fatal(err)
			}
			got, _ := os.ReadFile(path)
			for _, want := range []string{`"mine": 1`, `"yyyy-MM-dd"`, `"Kiwi"`} {
				if !strings.Contains(string(got), want) {
					t.Fatalf("lost %s: %s", want, got)
				}
			}
			if entries, _ := os.ReadDir(filepath.Dir(path)); len(noSidecars(entries)) > 2 { // .recycle may be there
				t.Fatalf("left in grove/: %v", entries)
			}
			if _, err := os.Lstat(path + heldSuffix); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("held copy: %v", err)
			}
		})
	}
}

// A held copy beside a whole config is kept, out of the next save's way.
func TestPlainDiskAHeldCopyBesideAWholeConfigIsKept(t *testing.T) {
	dir, _ := plainGraph(t)
	path := filepath.Join(dir, filepath.FromSlash(ConfigFile))
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, []byte(`{"favorites":["Now"]}`), 0o644)
	os.WriteFile(path+heldSuffix, []byte(`{"favorites":["Before"]}`), 0o644)
	RecoverConfig(dir)
	kept := glob(path + ".*.old")
	if len(kept) != 1 {
		t.Fatalf("kept %v", kept)
	}
	if got, _ := os.ReadFile(kept[0]); string(got) != `{"favorites":["Before"]}` {
		t.Fatalf("kept %q", got)
	}
	if _, err := os.Lstat(path + heldSuffix); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("held: %v", err)
	}
	os.WriteFile(path+heldSuffix, nil, 0o644) // a claim never used
	RecoverConfig(dir)
	if _, err := os.Lstat(path + heldSuffix); !errors.Is(err, fs.ErrNotExist) || len(glob(path+".*.old")) != 1 {
		t.Fatalf("empty claim: %v %v", err, glob(path+".*.old"))
	}
}

// Deleting and renaming a page forget the version kept of it, so Empty
// Trash leaves no copy behind.
func TestPlainDiskDeleteAndRenameDropTheReplacedVersion(t *testing.T) {
	dir, page := plainGraph(t)
	kept := filepath.Join(dir, filepath.FromSlash(ReplacedDir), "pages_P.md")
	save := func() {
		t.Helper()
		if err := ReplaceFile(page, []byte("- read\n"), true, []byte("- secret\n")); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(kept); err != nil {
			t.Fatal(err)
		}
	}
	gone := func(after string) {
		t.Helper()
		if _, err := os.Stat(kept); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("after %s: %v", after, err)
		}
	}
	save()
	g, err := LoadGraph(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Rename("P", "Q"); err != nil {
		t.Fatal(err)
	}
	gone("rename")
	os.Rename(filepath.Join(dir, "pages", "Q.md"), page)
	os.WriteFile(page, []byte("- read\n"), 0o644)
	save()
	if g, err = LoadGraph(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Trash("P"); err != nil {
		t.Fatal(err)
	}
	gone("delete")
}

// With nowhere to keep the version replaced, no file is left beside the page.
func TestPlainDiskNothingPilesUpWhenTheVersionCannotBeKept(t *testing.T) {
	dir, page := plainGraph(t)
	os.MkdirAll(filepath.Join(dir, "grove"), 0o755)
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(RecycleDir)), []byte("in the way"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceFile(page, []byte("- read\n"), true, []byte("- ours\n")); err != nil {
		t.Fatal(err)
	}
	onlyPage(t, page, "- ours\n")
}

// A name a drive gives back decomposed reads as it was typed.
func TestPlainDiskNamesAreComposed(t *testing.T) {
	onPlainDisk(t)
	const name = "Café 가"
	dir := writeGraph(t, map[string]string{"pages/" + name + ".md": "- c\n", "pages/Link.md": "- [[" + name + "]]\n"})
	g, err := LoadGraph(dir)
	if err != nil {
		t.Fatal(err)
	}
	p := g.ByLower[strings.ToLower(name)]
	if p == nil || !p.HasFile || p.Name != name {
		t.Fatalf("%+q not found: %+v", name, p)
	}
	if _, err := g.Trash(name); err != nil {
		t.Fatal(err)
	}
	list, err := ListRecycled(dir)
	if err != nil || len(list) != 1 || list[0].Page != name || list[0].Moved.IsZero() {
		t.Fatalf("Trash %+v %v", list, err)
	}
	if _, err := Restore(dir, list[0].File, ""); err != nil {
		t.Fatal(err)
	}
	// And removed or moved by that name, wherever Grove lists names.
	if g, err = LoadGraph(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Trash(name); err != nil {
		t.Fatal(err)
	}
	if _, err := Purge(dir, nil, true, false); err != nil {
		t.Fatal(err)
	}
	kept := filepath.Join(dir, filepath.FromSlash(RenamedDir), name+".20200101T000000.1.md")
	old := filepath.Join(dir, "logseq", "bak", "pages", name, "old.md")
	there := filepath.Join(dir, "grove", "bak", "pages", "other.md")
	for _, path := range []string{kept, old, there} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("- kept\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	pruneKept(filepath.Dir(kept), time.Now())
	if _, err := os.Lstat(kept); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("not pruned: %v", err)
	}
	if _, err := CarryLogseq(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "logseq")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("logseq/ stays: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "grove", "bak", "pages", name, "old.md")); err != nil || string(got) != "- kept\n" {
		t.Fatalf("carried %q %v", got, err)
	}
}

// pages/ is on another drive than the notes folder, through a link.
func TestPagesOnAnotherVolume(t *testing.T) {
	if os.Getenv(testdisk.Env) != "" {
		t.Skip("already run again")
	}
	for _, kind := range testdisk.Volumes {
		t.Run(kind, func(t *testing.T) {
			t.Cleanup(func() { afterHold = nil })
			usb := filepath.Join(testdisk.Mount(t, kind), "pages")
			dir := writeGraph(t, map[string]string{"journals/2026_12_01.md": "- j\n"})
			os.RemoveAll(filepath.Join(dir, "pages"))
			os.MkdirAll(usb, 0o755)
			if err := os.Symlink(usb, filepath.Join(dir, "pages")); err != nil {
				t.Fatal(err)
			}
			page := filepath.Join(dir, "pages", "P.md")
			os.WriteFile(page, []byte("- read\n"), 0o644)
			recycle := func() []string {
				t.Helper()
				list, err := ListRecycled(dir)
				if err != nil {
					t.Fatal(err)
				}
				var out []string
				for _, r := range list {
					data, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(r.File)))
					out = append(out, string(data))
				}
				return out
			}
			afterHold = func() {
				if got := recycle(); len(got) != 1 || got[0] != "- read\n" {
					t.Errorf("between the moves Trash holds %q", got)
				}
			}
			if err := ReplaceFile(page, []byte("- read\n"), true, []byte("- ours\n")); err != nil {
				t.Fatal(err)
			}
			afterHold = nil
			onlyPage(t, page, "- ours\n")
			if got := recycle(); len(got) != 0 {
				t.Fatalf("Trash holds %q", got)
			}
			if got := replaced(t, dir); got != "- read\n" {
				t.Fatalf("kept %q", got)
			}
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
			if err := ReplaceFile(page, []byte("- ours\n"), true, []byte("- again\n")); !errors.Is(err, ErrChanged) {
				t.Fatalf("err %v", err)
			}
			onlyPage(t, page, "- ours\n- theirs\n")
			if got := recycle(); len(got) != 0 {
				t.Fatalf("Trash holds %q", got)
			}
		})
	}
}
