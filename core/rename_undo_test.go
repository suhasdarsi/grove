package core

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// renameGraph has every kind of file a page rename touches: links (the
// page's own too), tags, field values, a type's From target, favorites
// and a journal.
func kindsGraph(t *testing.T) string {
	return writeGraph(t, map[string]string{
		"pages/A.md":             "- a, see [[A]]\n",
		"pages/Links.md":         "- see [[A]] and #A\n",
		"pages/Values.md":        "- Dune #Book\n  - Press: [[A]]\n",
		"pages/Book.md":          "- Supertag fields\n  supertag-template:: true\n\t- Press:\n\t\t- type: reference\n\t\t- from: A\n",
		"journals/2026_11_30.md": "- met [[A]]\n",
		"grove/config.json":      "{\n  \"favorites\": [\n    \"A\",\n    \"Links\"\n  ],\n  \"mine\": 1\n}\n",
	})
}

// notesIn is every file of the graph but Grove's kept copies.
func notesIn(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || sidecar(d.Name()) {
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, RecycleDir+"/") || strings.HasPrefix(rel, BackupDir+"/") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		out[rel] = string(data)
		return nil
	})
	return out
}

func sameNotes(t *testing.T, got, want map[string]string) {
	t.Helper()
	for rel, w := range want {
		if g, ok := got[rel]; !ok || g != w {
			t.Errorf("%s = %q (there: %v), want %q", rel, g, ok, w)
		}
	}
	for rel, g := range got {
		if _, ok := want[rel]; !ok {
			t.Errorf("%s should not be there: %q", rel, g)
		}
	}
}

// renamed is what the graph holds once A is New.
func renamed(t *testing.T) map[string]string {
	t.Helper()
	dir := kindsGraph(t)
	mustRename(t, dir, "A", "New", nil)
	return notesIn(t, dir)
}

func mustRename(t *testing.T, dir, from, to string, keep func(string, []byte) error) {
	t.Helper()
	if err := renameIn(t, dir, from, to, keep); err != nil {
		t.Fatalf("rename %s to %s: %v", from, to, err)
	}
}

func renameIn(t *testing.T, dir, from, to string, keep func(string, []byte) error) error {
	t.Helper()
	g, err := LoadGraph(dir)
	if err != nil {
		t.Fatal(err)
	}
	return g.RenameKeeping(from, to, keep)
}

// onSwap has f decide each swap of a file: an error from it is the disk
// refusing that write. path is the file written, n how often it has been.
func onSwap(t *testing.T, f func(rel string, n int) error) {
	t.Helper()
	was, seen := swapFiles, map[string]int{}
	swapFiles = func(a, b string) error {
		rel := filepath.Base(filepath.Dir(b)) + "/" + filepath.Base(b)
		seen[rel]++
		if err := f(rel, seen[rel]); err != nil {
			return err
		}
		return was(a, b)
	}
	t.Cleanup(func() { swapFiles = was })
}

// rewrittenByRename are the files a rename of A rewrites in place.
var rewrittenByRename = []string{"journals/2026_11_30.md", "pages/Book.md", "pages/Links.md", "pages/Values.md", "grove/config.json"}

func TestRenameRewritesEveryKind(t *testing.T) {
	got := renamed(t)
	sameNotes(t, got, map[string]string{
		"pages/New.md":           "- a, see [[New]]\n",
		"pages/Links.md":         "- see [[New]] and #New\n",
		"pages/Values.md":        "- Dune #Book\n  - Press: [[New]]\n",
		"pages/Book.md":          "- Supertag fields\n  supertag-template:: true\n\t- Press:\n\t\t- type: reference\n\t\t- from: New\n",
		"journals/2026_11_30.md": "- met [[New]]\n",
		"grove/config.json":      "{\n  \"favorites\": [\n    \"New\",\n    \"Links\"\n  ],\n  \"mine\": 1\n}\n",
	})
}

// A rename that fails at any step undoes itself: the notes are as they
// were, and it can be tried again.
func TestAFailedRenameUndoesItself(t *testing.T) {
	want := renamed(t)
	check := func(t *testing.T, dir string, before map[string]string, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "nothing was renamed") {
			t.Fatalf("err %v", err)
		}
		sameNotes(t, notesIn(t, dir), before)
		swapFiles = swapFilesOS
		afterTemp = nil
		mustRename(t, dir, "A", "New", nil)
		sameNotes(t, notesIn(t, dir), want)
	}
	// Each file's copy that can't be kept stops the rename before it.
	for _, rel := range []string{"pages/A.md", "journals/2026_11_30.md", "pages/Book.md", "pages/Links.md", "pages/Values.md"} {
		t.Run("backup of "+rel, func(t *testing.T) {
			dir := kindsGraph(t)
			before := notesIn(t, dir)
			check(t, dir, before, renameIn(t, dir, "A", "New", func(r string, _ []byte) error {
				if r == rel {
					return errors.New("backup blocked")
				}
				return nil
			}))
		})
	}
	for _, rel := range rewrittenByRename {
		t.Run("disk refuses "+rel, func(t *testing.T) {
			dir := kindsGraph(t)
			before := notesIn(t, dir)
			onSwap(t, func(r string, n int) error {
				if r == rel {
					return syscall.EIO
				}
				return nil
			})
			check(t, dir, before, renameIn(t, dir, "A", "New", nil))
		})
		t.Run("changed before the write of "+rel, func(t *testing.T) {
			dir := kindsGraph(t)
			theirs := notesIn(t, dir)[rel] + "\n"
			onSwap(t, func(r string, n int) error {
				if r == rel && n == 1 {
					os.WriteFile(filepath.Join(dir, rel), []byte(theirs), 0o644)
				}
				return nil
			})
			before := notesIn(t, dir)
			before[rel] = theirs
			err := renameIn(t, dir, "A", "New", nil)
			if !errors.Is(err, ErrChanged) || !strings.Contains(err.Error(), "nothing was renamed") {
				t.Fatalf("err %v", err)
			}
			sameNotes(t, notesIn(t, dir), before)
		})
	}
	t.Run("the new file is taken", func(t *testing.T) {
		dir := kindsGraph(t)
		before := notesIn(t, dir)
		at := filepath.Join(dir, "pages", "New.md")
		afterTemp = func() {
			if _, err := os.Stat(at); err != nil {
				os.WriteFile(at, []byte("- theirs\n"), 0o644)
			}
		}
		t.Cleanup(func() { afterTemp = nil })
		// The first file written is a journal: the new page's comes later.
		err := renameIn(t, dir, "A", "New", nil)
		if err == nil {
			t.Fatal("renamed over their file")
		}
		before["pages/New.md"] = "- theirs\n"
		sameNotes(t, notesIn(t, dir), before)
	})
	t.Run("the new file goes", func(t *testing.T) {
		dir := kindsGraph(t)
		before := notesIn(t, dir)
		onSwap(t, func(r string, n int) error {
			if r == "grove/config.json" {
				os.Remove(filepath.Join(dir, "pages", "New.md"))
			}
			return nil
		})
		check(t, dir, before, renameIn(t, dir, "A", "New", nil))
	})
	t.Run("the old file changes", func(t *testing.T) {
		dir := kindsGraph(t)
		before := notesIn(t, dir)
		onSwap(t, func(r string, n int) error {
			if r == "grove/config.json" && n == 1 {
				os.WriteFile(filepath.Join(dir, "pages", "A.md"), []byte("- theirs\n"), 0o644)
			}
			return nil
		})
		err := renameIn(t, dir, "A", "New", nil)
		if !errors.Is(err, ErrChanged) || !strings.Contains(err.Error(), "nothing was renamed") {
			t.Fatalf("err %v", err)
		}
		before["pages/A.md"] = "- theirs\n"
		sameNotes(t, notesIn(t, dir), before)
	})
	t.Run("the old file can't be taken away", func(t *testing.T) {
		if os.Getuid() == 0 {
			t.Skip("root writes anywhere")
		}
		dir := kindsGraph(t)
		before := notesIn(t, dir)
		pages := filepath.Join(dir, "pages")
		t.Cleanup(func() { os.Chmod(pages, 0o755) })
		// Once the last file is written, the old page can't be moved, nor,
		// until its own undo, the new one.
		onSwap(t, func(r string, n int) error {
			if r == "grove/config.json" {
				mode := os.FileMode(0o755)
				if n == 1 {
					mode = 0o555
				}
				os.Chmod(pages, mode)
			}
			return nil
		})
		check(t, dir, before, renameIn(t, dir, "A", "New", nil))
	})
}

// The old file gone by someone else's hand: the new one is the page, and
// the rename is complete.
func TestRenameWhenAnotherProgramRemovesTheOldFile(t *testing.T) {
	want := renamed(t)
	dir := kindsGraph(t)
	onSwap(t, func(r string, n int) error {
		if r == "grove/config.json" {
			os.Remove(filepath.Join(dir, "pages", "A.md"))
		}
		return nil
	})
	mustRename(t, dir, "A", "New", nil)
	sameNotes(t, notesIn(t, dir), want)
}

// failedPartway renames A, fails at the last step (the favorites), and
// meanwhile does what spoil does to the undo.
func failedPartway(t *testing.T, dir string, spoil func(rel string, n int) error) error {
	t.Helper()
	onSwap(t, func(r string, n int) error {
		err := spoil(r, n)
		if r == "grove/config.json" {
			return syscall.EIO
		}
		return err
	})
	err := renameIn(t, dir, "A", "New", nil)
	if err == nil {
		t.Fatal("renamed")
	}
	return err
}

// A file that can't be put back keeps the new page too, which it links
// to, and the error says which and how it stands.
func TestARenameThatCannotBeUndoneKeepsBothPages(t *testing.T) {
	want := renamed(t)
	restored := []string{"journals/2026_11_30.md", "pages/Book.md", "pages/Links.md", "pages/Values.md"}
	for _, rel := range restored {
		for name, c := range map[string]struct {
			spoil func(path string) error
			holds func() (string, bool)
			says  string
		}{
			"the disk refuses": {func(string) error { return syscall.EIO }, func() (string, bool) { return want[rel], true }, "input/output error"},
			"changed since": {func(path string) error { return os.WriteFile(path, []byte("- theirs [[New]]\n"), 0o644) },
				func() (string, bool) { return "- theirs [[New]]\n", true }, "changed after"},
			"removed since": {os.Remove, func() (string, bool) { return "", false }, "removed"},
		} {
			t.Run(rel+" "+name, func(t *testing.T) {
				dir := kindsGraph(t)
				before := notesIn(t, dir)
				// The second swap of a file is its undo; "changed since" and
				// "removed since" happen just before it reads the file, at the
				// undo of the file put back before it.
				order := []string{"pages/Values.md", "pages/Links.md", "pages/Book.md", "journals/2026_11_30.md"}
				path := filepath.Join(dir, filepath.FromSlash(rel))
				var err error
				if name == "the disk refuses" {
					err = failedPartway(t, dir, func(r string, n int) error {
						if r == rel && n == 2 {
							return c.spoil(path)
						}
						return nil
					})
				} else {
					i := slices.Index(order, rel)
					err = failedPartway(t, dir, func(r string, n int) error {
						if i == 0 && r == "grove/config.json" || i > 0 && r == order[i-1] && n == 2 {
							c.spoil(path)
						}
						return nil
					})
				}
				for _, part := range []string{rel, c.says, "pages/A.md", "pages/New.md"} {
					if !strings.Contains(err.Error(), part) {
						t.Errorf("error lacks %q: %v", part, err)
					}
				}
				wantNow := map[string]string{}
				for k, v := range before {
					wantNow[k] = v
				}
				if held, there := c.holds(); there {
					wantNow[rel] = held
				} else {
					delete(wantNow, rel)
				}
				wantNow["pages/New.md"] = want["pages/New.md"]
				sameNotes(t, notesIn(t, dir), wantNow)
			})
		}
	}
	t.Run("the new file changed", func(t *testing.T) {
		dir := kindsGraph(t)
		before := notesIn(t, dir)
		err := failedPartway(t, dir, func(r string, n int) error {
			if r == "journals/2026_11_30.md" && n == 2 {
				os.WriteFile(filepath.Join(dir, "pages", "New.md"), []byte("- theirs\n"), 0o644)
			}
			return nil
		})
		if !strings.Contains(err.Error(), "pages/New.md") || !strings.Contains(err.Error(), "changed after") {
			t.Fatalf("err %v", err)
		}
		before["pages/New.md"] = "- theirs\n"
		sameNotes(t, notesIn(t, dir), before)
	})
	t.Run("the new file can't be removed", func(t *testing.T) {
		if os.Getuid() == 0 {
			t.Skip("root writes anywhere")
		}
		dir := kindsGraph(t)
		before := notesIn(t, dir)
		pages := filepath.Join(dir, "pages")
		t.Cleanup(func() { os.Chmod(pages, 0o755) })
		// The journal is the last file put back, after which the new page's
		// folder can't be changed.
		err := failedPartway(t, dir, func(r string, n int) error {
			if r == "journals/2026_11_30.md" && n == 2 {
				os.Chmod(pages, 0o555)
			}
			return nil
		})
		os.Chmod(pages, 0o755)
		if !strings.Contains(err.Error(), "pages/New.md") || !strings.Contains(err.Error(), "could not be removed") {
			t.Fatalf("err %v", err)
		}
		before["pages/New.md"] = want["pages/New.md"]
		sameNotes(t, notesIn(t, dir), before)
	})
}

// A journal keeps its file and its favorite; only links to its name are
// rewritten, and undone when it fails.
func TestAFailedJournalRenameUndoesItself(t *testing.T) {
	dir := writeGraph(t, map[string]string{
		"journals/2026_11_30.md": "- today, [[Nov 30th, 2026]]\n",
		"pages/Links.md":         "- see [[Nov 30th, 2026]]\n",
		"grove/config.json":      "{\n  \"favorites\": [\n    \"Nov 30th, 2026\"\n  ]\n}\n",
	})
	before := notesIn(t, dir)
	for _, rel := range []string{"journals/2026_11_30.md", "pages/Links.md"} {
		onSwap(t, func(r string, n int) error {
			if r == rel {
				return syscall.EIO
			}
			return nil
		})
		if err := renameIn(t, dir, "Nov 30th, 2026", "Launch", nil); err == nil {
			t.Fatal("renamed")
		}
		sameNotes(t, notesIn(t, dir), before)
		swapFiles = swapFilesOS
	}
	mustRename(t, dir, "Nov 30th, 2026", "Launch", nil)
	got := notesIn(t, dir)
	before["journals/2026_11_30.md"] = "- today, [[Launch]]\n"
	before["pages/Links.md"] = "- see [[Launch]]\n"
	sameNotes(t, got, before)
}

// A rename of case alone is undone too, at each file and at the file's
// own rename.
func TestAFailedCaseOnlyRenameUndoesItself(t *testing.T) {
	for _, fail := range append(slices.Clone(rewrittenByRename), "pages/A.md", "the rename") {
		t.Run(fail, func(t *testing.T) {
			dir := kindsGraph(t)
			before := notesIn(t, dir)
			onSwap(t, func(r string, n int) error {
				if r == fail {
					return syscall.EIO
				}
				return nil
			})
			if fail == "the rename" {
				renameCase = func(string, string) error { return syscall.EIO }
				t.Cleanup(func() { renameCase = os.Rename })
			}
			err := renameIn(t, dir, "A", "a", nil)
			if err == nil || !strings.Contains(err.Error(), "nothing was renamed") {
				t.Fatalf("err %v", err)
			}
			sameNotes(t, notesIn(t, dir), before)
			swapFiles, renameCase = swapFilesOS, os.Rename
			mustRename(t, dir, "A", "a", nil)
			names, err := os.ReadDir(filepath.Join(dir, "pages"))
			if err != nil || !slices.ContainsFunc(names, func(e os.DirEntry) bool { return e.Name() == "a.md" }) {
				t.Fatalf("pages: %v %v", names, err)
			}
		})
	}
}

// refusingPutBack has the disk refuse to put a changed file back where it
// was, so it stays where it was moved aside.
func refusingPutBack(t *testing.T) {
	t.Helper()
	publishBack = func(string, string) error { return syscall.EIO }
	t.Cleanup(func() { publishBack = renameNew })
}

// keptIn is the path, in an error, of a version moved aside.
func keptIn(t *testing.T, err error) string {
	t.Helper()
	_, path, ok := strings.Cut(err.Error(), "their version is in ")
	if !ok {
		t.Fatalf("no kept file named: %v", err)
	}
	path, _, _ = strings.Cut(path, ".md")
	return path + ".md"
}

// Another program's save of the old page that could not be put back is
// reported, with where it is. The rename stands: there is no old page to
// go back to.
func TestRenameReportsASaveItCouldNotPutBack(t *testing.T) {
	dir := kindsGraph(t)
	want := renamed(t)
	delete(want, "pages/A.md")
	refusingPutBack(t)
	onSwap(t, func(rel string, n int) error {
		if rel == "grove/config.json" {
			return os.WriteFile(filepath.Join(dir, "pages", "A.md"), []byte("- theirs\n"), 0o644)
		}
		return nil
	})
	err := renameIn(t, dir, "A", "New", nil)
	var stands RenameStands // the app follows the page to its new name
	if !errors.As(err, &stands) || !errors.Is(err, ErrChanged) || !strings.Contains(err.Error(), "pages/A.md") {
		t.Fatalf("err %v", err)
	}
	if got, _ := os.ReadFile(keptIn(t, err)); string(got) != "- theirs\n" {
		t.Fatalf("kept %q, err %v", got, err)
	}
	sameNotes(t, notesIn(t, dir), want)
}

// The same for the new page, when an undone rename goes to remove it.
func TestAnUndoneRenameReportsASaveOfTheNewPage(t *testing.T) {
	dir := kindsGraph(t)
	before := notesIn(t, dir)
	refusingPutBack(t)
	onSwap(t, func(rel string, n int) error {
		if rel == "grove/config.json" && n == 1 {
			if err := os.WriteFile(filepath.Join(dir, "pages", "New.md"), []byte("- theirs\n"), 0o644); err != nil {
				return err
			}
			return syscall.EIO
		}
		return nil
	})
	err := renameIn(t, dir, "A", "New", nil)
	if err == nil || strings.Contains(err.Error(), "are kept, so no link is broken") {
		t.Fatalf("err %v", err)
	}
	if got, _ := os.ReadFile(keptIn(t, err)); string(got) != "- theirs\n" {
		t.Fatalf("kept %q, err %v", got, err)
	}
	sameNotes(t, notesIn(t, dir), before)
}

// A favorite still in logseq/config.edn follows a rename too, and an
// undone one leaves no grove/config.json behind.
func TestRenameWithTheFavoriteInLogseqsConfig(t *testing.T) {
	files := map[string]string{
		"pages/A.md":        "- a\n",
		"pages/Links.md":    "- see [[A]]\n",
		"logseq/config.edn": "{:favorites [\"A\"]}\n",
	}
	t.Run("undone", func(t *testing.T) {
		dir := writeGraph(t, files)
		onSwap(t, func(rel string, n int) error {
			if rel == "pages/Links.md" && n == 1 { // the old page saved elsewhere: the last step fails
				return os.WriteFile(filepath.Join(dir, "pages", "A.md"), []byte("- theirs\n"), 0o644)
			}
			return nil
		})
		before := notesIn(t, dir)
		before["pages/A.md"] = "- theirs\n"
		if err := renameIn(t, dir, "A", "New", nil); err == nil {
			t.Fatal("renamed")
		}
		sameNotes(t, notesIn(t, dir), before)
	})
	t.Run("done", func(t *testing.T) {
		dir := writeGraph(t, files)
		mustRename(t, dir, "A", "New", nil)
		c, err := ReadConfig(dir)
		if err != nil || len(c.Favorites) != 1 || c.Favorites[0] != "New" {
			t.Fatalf("favorites %q %v", c.Favorites, err)
		}
	})
}
