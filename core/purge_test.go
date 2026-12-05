package core

import (
	"os"
	"path/filepath"
	"strings"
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
		if _, err := Purge(dir, []string{RecycleDir + "/2/pages_x.md"}, false, false); err == nil || !strings.Contains(err.Error(), "symbolic link") {
			t.Fatalf("purged through the link: %v", err)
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
	t.Run("an entry that is a link", func(t *testing.T) {
		dir := fresh(t)
		os.Remove(filepath.Join(dir, RecycleDir, "pages_x.md"))
		if err := os.Symlink(victim, filepath.Join(dir, RecycleDir, "pages_x.md")); err != nil {
			t.Fatal(err)
		}
		if _, err := Purge(dir, []string{"pages_x.md"}, false, false); err == nil {
			t.Fatal("purged a link")
		}
		keep(t)
	})
}
