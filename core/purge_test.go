package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// trashTwice deletes the page x, makes it again and deletes it again: two
// deletions of one name, the second in grove/.recycle/2/.
func trashTwice(t *testing.T, dir string) {
	t.Helper()
	for i, body := range []string{"- first\n", "- second\n"} {
		os.WriteFile(filepath.Join(dir, "pages", "x.md"), []byte(body), 0o644)
		g, err := LoadGraph(dir)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := g.Trash("x"); err != nil {
			t.Fatalf("delete %d: %v", i, err)
		}
	}
}

func TestRecycledNamesThePageAndTellsDeletionsApart(t *testing.T) {
	dir := writeGraph(t, map[string]string{"pages/Keep.md": "- k\n", "journals/2026_12_01.md": "- day\n"})
	trashTwice(t, dir)
	g, _ := LoadGraph(dir)
	if _, err := g.Trash("Dec 1st, 2026"); err != nil {
		t.Fatal(err)
	}
	list, err := ListRecycled(dir)
	if err != nil || len(list) != 3 {
		t.Fatalf("%v %+v", err, list)
	}
	files := map[string]string{}
	for _, r := range list {
		files[r.File] = r.Page
	}
	if files[RecycleDir+"/pages_x.md"] != "x" || files[RecycleDir+"/2/pages_x.md"] != "x" || files[RecycleDir+"/journals_2026_12_01.md"] != "Dec 1st, 2026" {
		t.Fatalf("%v", files)
	}
}

// A deleted file is stamped with its deletion, not its last edit (a move
// keeps that): the page deleted last is listed first, its time now.
func TestRecycledIsListedByWhenDeleted(t *testing.T) {
	dir := writeGraph(t, map[string]string{"pages/Old.md": "- old\n", "pages/New.md": "- new\n"})
	long := time.Now().Add(-48 * time.Hour)
	os.Chtimes(filepath.Join(dir, "pages", "Old.md"), long, long)
	g, _ := LoadGraph(dir)
	before := time.Now().Add(-time.Second)
	if _, err := g.Trash("New"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if _, err := g.Trash("Old"); err != nil {
		t.Fatal(err)
	}
	list, _ := ListRecycled(dir)
	if len(list) != 2 || list[0].Page != "Old" || list[0].Moved.Before(before) {
		t.Fatalf("%+v", list)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, RecycleDir, "pages_Old.md")); string(data) != "- old\n" {
		t.Fatalf("bytes changed: %q", data)
	}
}

func TestPurgeOneThenAll(t *testing.T) {
	dir := writeGraph(t, map[string]string{"pages/Keep.md": "- k\n"})
	trashTwice(t, dir)
	recycled := func() int { l, _ := ListRecycled(dir); return len(l) }
	// A dry run removes nothing.
	if got, err := Purge(dir, nil, true, true); err != nil || len(got) != 2 || recycled() != 2 {
		t.Fatalf("dry: %v %v, %d left", got, err, recycled())
	}
	got, err := Purge(dir, []string{"2/pages_x.md"}, false, false) // as grove recycled names it, or without grove/.recycle/
	if err != nil || len(got) != 1 || got[0] != RecycleDir+"/2/pages_x.md" || recycled() != 1 {
		t.Fatalf("one: %v %v, %d left", got, err, recycled())
	}
	if _, err := os.Stat(filepath.Join(dir, RecycleDir, "2")); err == nil {
		t.Fatal("the emptied numbered folder stayed")
	}
	if got, err := Purge(dir, nil, true, false); err != nil || len(got) != 1 || recycled() != 0 {
		t.Fatalf("all: %v %v", got, err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "pages", "Keep.md")); string(data) != "- k\n" {
		t.Fatal("a page outside Trash changed")
	}
}

// Purge touches nothing outside grove/.recycle: a name leading out of
// it, a numbered folder or grove/.recycle itself that is a link to
// elsewhere, and a recycled entry that is a link, are refused, and the
// files they lead to stay.
func TestPurgeRefusesWhatLeadsOutside(t *testing.T) {
	outside := t.TempDir()
	victim := filepath.Join(outside, "pages_x.md")
	keep := func(t *testing.T) {
		t.Helper()
		if _, err := os.Stat(victim); err != nil {
			t.Fatalf("the file outside went: %v", err)
		}
	}
	fresh := func(t *testing.T) string {
		os.WriteFile(victim, []byte("- outside\n"), 0o644)
		dir := writeGraph(t, map[string]string{"pages/Keep.md": "- k\n", "pages/x.md": "- x\n"})
		g, _ := LoadGraph(dir)
		if _, err := g.Trash("x"); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	t.Run("a name with ..", func(t *testing.T) {
		dir := fresh(t)
		for _, f := range []string{"../../pages/Keep.md", RecycleDir + "/../../pages/Keep.md", "2/../pages_x.md", victim, "pages/Keep.md"} {
			if _, err := Purge(dir, []string{f}, false, false); err == nil {
				t.Errorf("%s: purged", f)
			}
		}
		if _, err := os.Stat(filepath.Join(dir, "pages", "Keep.md")); err != nil {
			t.Fatal("Keep.md went")
		}
	})
	t.Run("a numbered folder that is a link", func(t *testing.T) {
		dir := fresh(t)
		if err := os.Symlink(outside, filepath.Join(dir, RecycleDir, "2")); err != nil {
			t.Fatal(err)
		}
		if _, err := Purge(dir, []string{RecycleDir + "/2/pages_x.md"}, false, false); err == nil { // not listed: the root does not go through it
			t.Fatal("purged through the link")
		}
		if got, err := Purge(dir, nil, true, false); err != nil || len(got) != 1 || got[0] != RecycleDir+"/pages_x.md" {
			t.Fatalf("all: %v %v", got, err) // the link is not a deleted page: --all leaves it
		}
		keep(t)
	})
	t.Run("grove/.recycle a link", func(t *testing.T) {
		dir := writeGraph(t, map[string]string{"pages/Keep.md": "- k\n"})
		os.WriteFile(victim, []byte("- outside\n"), 0o644)
		os.MkdirAll(filepath.Join(dir, HomeDir), 0o755)
		if err := os.Symlink(outside, filepath.Join(dir, RecycleDir)); err != nil {
			t.Fatal(err)
		}
		for _, all := range []bool{false, true} {
			if _, err := Purge(dir, []string{"pages_x.md"}, all, false); err == nil {
				t.Fatalf("all %v: purged through the link", all)
			}
		}
		keep(t)
	})
	t.Run("an entry that is a link", func(t *testing.T) { // a deleted link: the link goes, never what it points to
		dir := fresh(t)
		os.Remove(filepath.Join(dir, RecycleDir, "pages_x.md"))
		if err := os.Symlink(victim, filepath.Join(dir, RecycleDir, "pages_x.md")); err != nil {
			t.Fatal(err)
		}
		if got, err := Purge(dir, []string{"pages_x.md"}, false, false); err != nil || len(got) != 1 {
			t.Fatalf("%v %v", got, err)
		}
		if _, err := os.Lstat(filepath.Join(dir, RecycleDir, "pages_x.md")); err == nil {
			t.Fatal("the link stayed")
		}
		keep(t)
	})
	t.Run("a folder changed into a link between the check and the removal", func(t *testing.T) {
		// The reviewer's race: grove/.recycle/2/pages_x.md is checked, then
		// 2/ is moved aside and a link to pages/ put in its place.
		dir := writeGraph(t, map[string]string{"pages/pages_x.md": "- live\n"})
		os.MkdirAll(filepath.Join(dir, RecycleDir, "2"), 0o755)
		os.WriteFile(filepath.Join(dir, RecycleDir, "2", "pages_x.md"), []byte("- recycled\n"), 0o644)
		list, _ := ListRecycled(dir)
		beforePurgeRemove = func() {
			os.Rename(filepath.Join(dir, RecycleDir, "2"), filepath.Join(dir, RecycleDir, "aside"))
			os.Symlink(filepath.Join(dir, "pages"), filepath.Join(dir, RecycleDir, "2"))
		}
		defer func() { beforePurgeRemove = nil }()
		if gone, _, err := PurgeEntries(dir, list, false); err == nil || len(gone) != 0 {
			t.Fatalf("%v %v", gone, err)
		}
		if data, err := os.ReadFile(filepath.Join(dir, "pages", "pages_x.md")); err != nil || string(data) != "- live\n" {
			t.Fatal("the live page went")
		}
		if _, err := os.Stat(filepath.Join(dir, RecycleDir, "aside", "pages_x.md")); err != nil {
			t.Fatal("the recycled copy went")
		}
	})
}

// When a page was deleted is kept in grove/.recycle's index, never in the
// file's times: a deleted and restored page keeps its last edit time; a
// page that is a link is deleted as the link (listed, its target's times
// untouched) and restored as the link; an entry without a record (older
// Grove) goes by its file's time.
func TestDeletionTimeIsRecordedNotStamped(t *testing.T) {
	dir := writeGraph(t, map[string]string{"pages/Old.md": "- old\n", "pages/live.md": "- live\n"})
	long := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, f := range []string{"Old.md", "live.md"} {
		os.Chtimes(filepath.Join(dir, "pages", f), long, long)
	}
	if err := os.Symlink(filepath.Join(dir, "pages", "live.md"), filepath.Join(dir, "pages", "link.md")); err != nil {
		t.Fatal(err)
	}
	g, _ := LoadGraph(dir)
	before := time.Now().Add(-time.Second)
	for _, name := range []string{"Old", "link"} {
		if _, err := g.Trash(name); err != nil {
			t.Fatal(err)
		}
	}
	list, _ := ListRecycled(dir)
	if len(list) != 2 {
		t.Fatalf("%+v", list)
	}
	for _, r := range list {
		if r.Moved.Before(before) {
			t.Errorf("%s: deleted %v", r.File, r.Moved)
		}
		if r.Link != (r.Page == "link") {
			t.Errorf("%s: link %v", r.File, r.Link)
		}
	}
	if info, _ := os.Stat(filepath.Join(dir, "pages", "live.md")); !info.ModTime().Equal(long) {
		t.Fatalf("the link's target was touched: %v", info.ModTime())
	}
	if info, _ := os.Lstat(filepath.Join(dir, RecycleDir, "pages_Old.md")); !info.ModTime().Equal(long) {
		t.Fatalf("the deleted file was stamped: %v", info.ModTime())
	}
	if _, err := Restore(dir, "pages_Old.md", ""); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(filepath.Join(dir, "pages", "Old.md")); !info.ModTime().Equal(long) {
		t.Fatalf("restored with another time: %v", info.ModTime())
	}
	if _, err := Restore(dir, "pages_link.md", ""); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(filepath.Join(dir, "pages", "link.md")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("not restored as the link: %v", err)
	}
	// No record: the file's time.
	os.WriteFile(filepath.Join(dir, RecycleDir, "pages_Older.md"), []byte("- x\n"), 0o644)
	os.Chtimes(filepath.Join(dir, RecycleDir, "pages_Older.md"), long, long)
	list, _ = ListRecycled(dir)
	if len(list) != 1 || !list[0].Moved.Equal(long) {
		t.Fatalf("%+v", list)
	}
}

// Purging the entries a confirmation showed removes those, and only while
// each is still the one shown: an entry deleted since stays, as does one
// replaced at the same name.
func TestPurgeEntriesActsOnWhatWasShown(t *testing.T) {
	dir := writeGraph(t, map[string]string{"pages/A.md": "- a\n", "pages/B.md": "- b\n", "pages/C.md": "- c\n"})
	g, _ := LoadGraph(dir)
	g.Trash("A")
	g.Trash("B")
	shown, _ := ListRecycled(dir)
	g.Trash("C") // after the confirmation opened
	replaceRecycled(t, filepath.Join(dir, RecycleDir, "pages_B.md"), "- B\n")
	gone, left, err := PurgeEntries(dir, shown, false)
	if err != nil || len(gone) != 1 || gone[0] != RecycleDir+"/pages_A.md" || len(left) != 1 || left[0].File != RecycleDir+"/pages_B.md" {
		t.Fatalf("%v %+v %v", gone, left, err)
	}
	if list, _ := ListRecycled(dir); len(list) != 2 {
		t.Fatalf("%+v", list)
	}
}

// Restore takes back the page it put back when the copy in Trash can't be
// removed (state as before); when even that fails, it says both files
// exist. A name an existing file already reads as is taken.
func TestRestoreUndoesAPartialRestore(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("folder permissions do not hold for root")
	}
	dir := writeGraph(t, map[string]string{"pages/X.md": "- x\n"})
	g, _ := LoadGraph(dir)
	g.Trash("X")
	recycle := filepath.Join(dir, RecycleDir)
	beforeRestoreRemove = func() { os.Chmod(recycle, 0o555) }
	defer func() { beforeRestoreRemove = nil; os.Chmod(recycle, 0o755) }()
	if to, err := Restore(dir, "pages_X.md", ""); err == nil || to != "" || !strings.Contains(err.Error(), "nothing restored") {
		t.Fatalf("%q %v", to, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "pages", "X.md")); err == nil {
		t.Fatal("the restored page stayed")
	}
	os.Chmod(recycle, 0o755)
	pages := filepath.Join(dir, "pages")
	beforeRestoreRemove = func() { os.Chmod(recycle, 0o555); os.Chmod(pages, 0o555) }
	defer os.Chmod(pages, 0o755)
	if _, err := Restore(dir, "pages_X.md", ""); err == nil || !strings.Contains(err.Error(), "both files exist now") ||
		!strings.Contains(err.Error(), "pages/X.md") || !strings.Contains(err.Error(), RecycleDir+"/pages_X.md") {
		t.Fatalf("%v", err)
	}
	os.Chmod(pages, 0o755)
	os.Chmod(recycle, 0o755)
	beforeRestoreRemove = nil

	dir = writeGraph(t, map[string]string{"pages/A%20B.md": "- live\n"})
	os.MkdirAll(filepath.Join(dir, RecycleDir), 0o755)
	os.WriteFile(filepath.Join(dir, RecycleDir, "pages_X.md"), []byte("- x\n"), 0o644)
	if to, err := Restore(dir, "pages_X.md", "A B"); err == nil || !strings.Contains(err.Error(), `a page "A B" exists (pages/A%20B.md)`) {
		t.Fatalf("%q %v", to, err)
	}
}

func replaceRecycled(t *testing.T, file, data string) {
	t.Helper()
	old, err := os.Lstat(file)
	if err != nil {
		t.Fatal(err)
	}
	tmp := file + ".replacement"
	if err := os.WriteFile(tmp, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(tmp, old.Mode().Perm()); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(tmp, old.ModTime(), old.ModTime()); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, file); err != nil {
		t.Fatal(err)
	}
}

func TestPurgeRechecksIdentityImmediatelyBeforeRemove(t *testing.T) {
	dir := writeGraph(t, map[string]string{RecycleDir + "/pages_X.md": "- old\n"})
	shown, err := ListRecycled(dir)
	if err != nil || len(shown) != 1 {
		t.Fatalf("listed %v: %v", shown, err)
	}
	file := filepath.Join(dir, RecycleDir, "pages_X.md")
	beforePurgeRemove = func() { replaceRecycled(t, file, "- new\n") }
	t.Cleanup(func() { beforePurgeRemove = nil })
	gone, left, err := PurgeEntries(dir, shown, false)
	if err != nil || len(gone) != 0 || len(left) != 1 {
		t.Fatalf("gone %v, left %v: %v", gone, left, err)
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "- new\n" {
		t.Fatalf("replacement: %q, %v", data, err)
	}
}

func TestTrashIndexWriteDoesNotFollowTheOldScratchLink(t *testing.T) {
	dir := writeGraph(t, map[string]string{
		RecycleDir + "/pages_Keep.md":   "- keep\n",
		RecycleDir + "/pages_Remove.md": "- remove\n",
	})
	root := filepath.Join(dir, RecycleDir)
	legacyTemp := filepath.Join(root, recycleIndex+".tmp")
	if err := os.Symlink("pages_Keep.md", legacyTemp); err != nil {
		t.Fatal(err)
	}
	if _, err := Purge(dir, []string{"pages_Remove.md"}, false, false); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(root, "pages_Keep.md")); err != nil || string(got) != "- keep\n" {
		t.Fatalf("kept file = %q, %v", got, err)
	}
	if target, err := os.Readlink(legacyTemp); err != nil || target != "pages_Keep.md" {
		t.Fatalf("scratch link = %q, %v", target, err)
	}
	if data, err := os.ReadFile(filepath.Join(root, recycleIndex)); err != nil || string(data) != "{}\n" {
		t.Fatalf("index = %q, %v", data, err)
	}
}

func TestTrashCommandsIgnoreAPipeAtTheIndexPath(t *testing.T) {
	for _, operation := range []string{"list", "purge", "restore"} {
		t.Run(operation, func(t *testing.T) {
			dir := writeGraph(t, map[string]string{RecycleDir + "/pages_X.md": "- x\n"})
			index := filepath.Join(dir, RecycleDir, recycleIndex)
			if err := syscall.Mkfifo(index, 0o600); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() {
				switch operation {
				case "list":
					list, err := ListRecycled(dir)
					if err == nil && (len(list) != 1 || list[0].Page != "X") {
						err = fmt.Errorf("listed %v", list)
					}
					done <- err
				case "purge":
					_, err := Purge(dir, nil, true, false)
					done <- err
				case "restore":
					_, err := Restore(dir, "pages_X.md", "")
					done <- err
				}
			}()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(2 * time.Second):
				t.Fatalf("%s blocked on the deletion index", operation)
			}
		})
	}
}

func TestRestoreRollsBackWhenTheTrashFileIsReplaced(t *testing.T) {
	for _, edit := range []string{"none", "in place", "atomic replacement"} {
		t.Run(edit, func(t *testing.T) {
			dir := writeGraph(t, map[string]string{RecycleDir + "/pages_X.md": "- old\n"})
			file := filepath.Join(dir, RecycleDir, "pages_X.md")
			dst := filepath.Join(dir, "pages", "X.md")
			beforeRestoreRemove = func() {
				replaceRecycled(t, file, "- new\n")
				switch edit {
				case "in place":
					if err := os.WriteFile(dst, []byte("- edited in place"), 0o644); err != nil {
						t.Fatal(err)
					}
				case "atomic replacement":
					replaceRecycled(t, dst, "- edit") // same size and mtime, different file
				}
			}
			t.Cleanup(func() { beforeRestoreRemove = nil })
			to, err := Restore(dir, "pages_X.md", "")
			if edit != "none" {
				if err == nil || to != "pages/X.md" || !strings.Contains(err.Error(), "left in place") {
					t.Fatalf("restore returned %q, %v", to, err)
				}
				want := "- edit"
				if edit == "in place" {
					want = "- edited in place"
				}
				if got, err := os.ReadFile(dst); err != nil || string(got) != want {
					t.Fatalf("destination = %q, %v", got, err)
				}
			} else {
				if to != "" || !errors.Is(err, ErrRecycledChanged) {
					t.Fatalf("restore returned %q, %v", to, err)
				}
				if _, err := os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("destination should have rolled back: %v", err)
				}
			}
			if got, err := os.ReadFile(file); err != nil || string(got) != "- new\n" {
				t.Fatalf("Trash replacement = %q, %v", got, err)
			}
		})
	}
}

func TestRestoreKeepsTrashWhenTheRestoredFileIsEdited(t *testing.T) {
	dir := writeGraph(t, map[string]string{RecycleDir + "/pages_X.md": "- old\n"})
	dst := filepath.Join(dir, "pages", "X.md")
	beforeRestoreRemove = func() { replaceRecycled(t, dst, "- edit") }
	t.Cleanup(func() { beforeRestoreRemove = nil })
	to, err := Restore(dir, "pages_X.md", "")
	if to != "pages/X.md" || err == nil || !strings.Contains(err.Error(), "was left in Trash") {
		t.Fatalf("restore returned %q, %v", to, err)
	}
	if got, err := os.ReadFile(dst); err != nil || string(got) != "- edit" {
		t.Fatalf("destination = %q, %v", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, RecycleDir, "pages_X.md")); err != nil || string(got) != "- old\n" {
		t.Fatalf("Trash entry = %q, %v", got, err)
	}
}

// A file that cannot be read still holds its name: nothing is restored
// under it, and no duplicate appears beside it.
func TestRestoreAsRefusesWhenTheGraphCannotBeRead(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("file permissions do not hold for root")
	}
	dir := writeGraph(t, map[string]string{
		"pages/A%20B.md":           "- live\n",
		"pages/Unreadable.md":      "- unreadable\n",
		RecycleDir + "/pages_X.md": "- old\n",
	})
	if err := os.Chmod(filepath.Join(dir, "pages", "Unreadable.md"), 0); err != nil {
		t.Fatal(err)
	}
	to, err := Restore(dir, "pages_X.md", "unreadable")
	if to != "" || !errors.Is(err, ErrRestoreNameTaken) {
		t.Fatalf("restore returned %q, %v", to, err)
	}
	to, err = Restore(dir, "pages_X.md", "A B")
	if to != "" || !errors.Is(err, ErrRestoreNameTaken) {
		t.Fatalf("restore returned %q, %v", to, err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "pages", "A B.md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("duplicate page appeared: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, RecycleDir, "pages_X.md")); err != nil || string(got) != "- old\n" {
		t.Fatalf("Trash entry = %q, %v", got, err)
	}
}

func TestRestorePreservesPermissionsUnderARestrictiveUmask(t *testing.T) {
	dir := writeGraph(t, map[string]string{RecycleDir + "/pages_X.md": "- x\n"})
	file := filepath.Join(dir, RecycleDir, "pages_X.md")
	if err := os.Chmod(file, 0o664); err != nil {
		t.Fatal(err)
	}
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	to, err := Restore(dir, "pages_X.md", "")
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, to))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o664 {
		t.Fatalf("restored permissions = %o, want 0664", info.Mode().Perm())
	}
}

// A page whose name fills a file name is deleted all the same (the
// recycle bin's "pages_" would make its name too long), listed, and
// restored as it was.
func TestALongNamedPageIsDeletedAndRestored(t *testing.T) {
	file := strings.Repeat("a", 252) + ".md"
	dir := writeGraph(t, map[string]string{"pages/" + file: "- long\n"})
	g, err := LoadGraph(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.Trash(strings.Repeat("a", 252)); err != nil {
		t.Fatal(err)
	}
	list, err := ListRecycled(dir)
	if err != nil || len(list) != 1 || list[0].From != "pages/"+file {
		t.Fatalf("listed %+v, %v", list, err)
	}
	if _, err := Restore(dir, list[0].File, ""); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "pages", file)); string(got) != "- long\n" {
		t.Fatalf("restored %q", got)
	}
}
