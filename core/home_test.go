package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const oldEdn = "{:meta/version 1\n :journal/page-title-format \"yyyy-MM-dd\"\n :favorites [\"Inbox\" \"Plans\"]}\n"

// files is every file under dir, relative, with its bytes.
func files(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && !sidecar(d.Name()) {
			rel, _ := filepath.Rel(dir, path)
			data, _ := os.ReadFile(path)
			out[filepath.ToSlash(rel)] = string(data)
		}
		return nil
	})
	return out
}

// A fresh graph's housekeeping goes to grove/; no logseq/ is ever made.
func TestFreshGraphKeepsHousekeepingInGrove(t *testing.T) {
	dir := writeTagGraph(t, map[string]string{"pages/A.md": "- a\n"})
	if moved, err := CarryLogseq(dir); moved != nil || err != nil {
		t.Fatalf("carried %v %v", moved, err)
	}
	bak, err := Backup(dir, "pages/A.md", []byte("- a\n"), time.Now())
	if err != nil || !strings.HasPrefix(bak, "grove/bak/pages/A/") {
		t.Fatalf("backup %q %v", bak, err)
	}
	g, _ := LoadGraph(dir)
	if rel, err := g.Trash("A"); err != nil || rel != "grove/.recycle/pages_A.md" {
		t.Fatalf("trash %q %v", rel, err)
	}
	if err := UpdateConfig(dir, func(c *Config) { c.Favorites = []string{"A"} }); err != nil {
		t.Fatal(err)
	}
	if c, _ := ReadConfig(dir); c.Format() != DefaultJournalTitleFormat || c.Favorites[0] != "A" {
		t.Fatalf("config %+v", c)
	}
	if _, err := os.Stat(filepath.Join(dir, "logseq")); err == nil {
		t.Fatal("a logseq/ folder was made")
	}
}

// An older graph's backups, deleted pages, journal format and favorites
// move to grove/; Logseq's own files stay; a second run changes nothing.
func TestCarryLogseqMovesHousekeepingOnce(t *testing.T) {
	dir := writeTagGraph(t, map[string]string{
		"pages/A.md":                       "- a\n",
		"logseq/bak/pages/A/2026-01-01.md": "old a",
		"logseq/.recycle/pages_B.md":       "- b\n",
		"logseq/config.edn":                oldEdn,
		"logseq/custom.css":                "body {}",
	})
	moved, err := CarryLogseq(dir)
	if err != nil || len(moved) != 3 {
		t.Fatalf("moved %q, %v", moved, err)
	}
	got := files(t, dir)
	for rel, want := range map[string]string{
		"grove/bak/pages/A/2026-01-01.md": "old a",
		"grove/.recycle/pages_B.md":       "- b\n",
		"logseq/config.edn":               oldEdn,
		"logseq/custom.css":               "body {}",
	} {
		if got[rel] != want {
			t.Errorf("%s: %q", rel, got[rel])
		}
	}
	if c, _ := ReadConfig(dir); c.Format() != "yyyy-MM-dd" || strings.Join(c.Favorites, "|") != "Inbox|Plans" {
		t.Fatalf("config %+v", c)
	}
	if _, err := os.Stat(filepath.Join(dir, "logseq", "bak")); err == nil {
		t.Fatal("logseq/bak is still there")
	}
	before := files(t, dir)
	if moved, err := CarryLogseq(dir); moved != nil || err != nil {
		t.Fatalf("second run: %q %v", moved, err)
	}
	if after := files(t, dir); len(after) != len(before) {
		t.Fatalf("second run changed files")
	}
	// Only housekeeping there: logseq/ goes once it is empty.
	dir = writeTagGraph(t, map[string]string{"logseq/bak/pages/A/1.md": "x"})
	CarryLogseq(dir)
	if _, err := os.Stat(filepath.Join(dir, "logseq")); err == nil {
		t.Fatal("an empty logseq/ stayed")
	}
}

// When grove/ has backups already (or a run stopped half way), files
// merge: nothing is replaced, a copy carried before is not kept twice,
// and one that differs moves beside it as name.1.md. An existing
// grove/config.json keeps what it has and gets what it lacks, once.
func TestCarryLogseqMergesWithoutReplacing(t *testing.T) {
	dir := writeTagGraph(t, map[string]string{
		"logseq/bak/pages/A/1.md": "one",      // not in grove/ yet
		"logseq/bak/pages/A/2.md": "two",      // carried by the stopped run
		"logseq/bak/pages/A/3.md": "logseq 3", // a different file of that name
		"grove/bak/pages/A/2.md":  "two",
		"grove/bak/pages/A/3.md":  "grove 3",
		"grove/config.json":       "{\"journalTitleFormat\": \"MMMM do, yyyy\", \"mine\": 1}\n",
		"logseq/config.edn":       oldEdn,
	})
	moved, err := CarryLogseq(dir)
	if err != nil || len(moved) != 3 {
		t.Fatalf("moved %q, %v", moved, err)
	}
	got := files(t, dir)
	for rel, want := range map[string]string{
		"grove/bak/pages/A/1.md":   "one",
		"grove/bak/pages/A/2.md":   "two",
		"grove/bak/pages/A/3.md":   "grove 3",
		"grove/bak/pages/A/3.1.md": "logseq 3",
	} {
		if got[rel] != want {
			t.Errorf("%s: %q", rel, got[rel])
		}
	}
	if _, ok := got["logseq/bak/pages/A/2.md"]; ok {
		t.Error("a carried copy stayed twice")
	}
	if _, err := os.Stat(filepath.Join(dir, "logseq", "bak")); err == nil {
		t.Error("logseq/bak stayed")
	}
	c, _ := ReadConfig(dir)
	if c.Format() != "MMMM do, yyyy" || len(c.Favorites) != 2 || !c.Carried || !strings.Contains(got["grove/config.json"], `"mine": 1`) {
		t.Fatalf("config %+v %q", c, got["grove/config.json"])
	}
}

// A logseq/ or grove/ that is a link out of the graph is not followed:
// nothing moves, and backups refuse to go there.
func TestCarryLogseqFollowsNoLinkOut(t *testing.T) {
	outside := writeTagGraph(t, map[string]string{"bak/pages/A/1.md": "outside"})
	dir := writeTagGraph(t, map[string]string{"pages/A.md": "- a\n"})
	if err := os.Symlink(outside, filepath.Join(dir, "logseq")); err != nil {
		t.Skip(err)
	}
	if _, err := CarryLogseq(dir); err == nil {
		t.Fatal("followed logseq/ out of the graph")
	}
	if got := files(t, outside); got["bak/pages/A/1.md"] != "outside" || len(got) != 1 {
		t.Fatalf("outside changed: %q", got)
	}
	os.Remove(filepath.Join(dir, "logseq"))
	os.Symlink(outside, filepath.Join(dir, "grove"))
	if _, err := Backup(dir, "pages/A.md", []byte("x"), time.Now()); err == nil {
		t.Fatal("backed up through grove/ out of the graph")
	}
	if err := UpdateConfig(dir, func(c *Config) { c.Favorites = []string{"A"} }); err == nil {
		t.Fatal("wrote config through grove/ out of the graph")
	}
}

// A grove/config.json Grove can't read (the user's own) is never
// written; the journal format and favorites are then config.edn's.
func TestConfigLeavesAForeignFileAlone(t *testing.T) {
	dir := writeTagGraph(t, map[string]string{"grove/config.json": "my notes, not JSON", "logseq/config.edn": oldEdn})
	c, err := ReadConfig(dir)
	if err == nil {
		t.Fatal("read a foreign file as config")
	}
	if c.Format() != "yyyy-MM-dd" || len(c.Favorites) != 2 {
		t.Fatalf("config.edn is not the fallback: %+v", c)
	}
	CarryLogseq(dir)
	if err := UpdateConfig(dir, func(c *Config) { c.Favorites = []string{"A"} }); err == nil {
		t.Fatal("wrote over a foreign file")
	}
	if got := files(t, dir)["grove/config.json"]; got != "my notes, not JSON" {
		t.Fatalf("%q", got)
	}
}

// The settings are carried once: a favorite removed after the carry
// stays removed, and the next run reports nothing.
func TestCarryLogseqSettingsOnce(t *testing.T) {
	dir := writeTagGraph(t, map[string]string{"logseq/config.edn": oldEdn})
	if moved, err := CarryLogseq(dir); err != nil || len(moved) != 1 {
		t.Fatalf("%q %v", moved, err)
	}
	if err := UpdateConfig(dir, func(c *Config) { c.Favorites = nil }); err != nil {
		t.Fatal(err)
	}
	if moved, err := CarryLogseq(dir); moved != nil || err != nil {
		t.Fatalf("second run: %q %v", moved, err)
	}
	if c, _ := ReadConfig(dir); len(c.Favorites) != 0 || c.Format() != "yyyy-MM-dd" {
		t.Fatalf("removed favorites came back: %+v", c)
	}
}

// A logseq link to a folder elsewhere is read (it changes nothing there)
// but not moved; a logseq link to a folder in the graph is never removed.
func TestLinkedLogseqIsReadNotRemoved(t *testing.T) {
	outside := writeTagGraph(t, map[string]string{"config.edn": oldEdn})
	dir := writeTagGraph(t, map[string]string{"pages/A.md": "- a\n"})
	if err := os.Symlink(outside, filepath.Join(dir, "logseq")); err != nil {
		t.Skip(err)
	}
	CarryLogseq(dir)
	if c, _ := ReadConfig(dir); c.Format() != "yyyy-MM-dd" || len(c.Favorites) != 2 {
		t.Fatalf("config.edn through the link: %+v", c)
	}
	if got := files(t, outside); len(got) != 1 {
		t.Fatalf("outside changed: %q", got)
	}

	dir = writeTagGraph(t, map[string]string{"real-logseq/custom.css": "body {}"})
	os.Symlink("real-logseq", filepath.Join(dir, "logseq"))
	CarryLogseq(dir)
	if st, err := os.Lstat(filepath.Join(dir, "logseq")); err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the logseq link was removed: %v", err)
	}
}

// grove/bak or grove/.recycle linked out of the graph: nothing moves
// there, the old files stay, and the run says so.
func TestCarryLogseqFollowsNoLinkAtGroveSubfolders(t *testing.T) {
	for _, sub := range []string{"bak", ".recycle"} {
		outside := t.TempDir()
		dir := writeTagGraph(t, map[string]string{"logseq/" + sub + "/x.md": "old", "grove/keep.md": "k"})
		os.Symlink(outside, filepath.Join(dir, "grove", sub))
		_, err := CarryLogseq(dir)
		if err == nil || !strings.Contains(err.Error(), "outside the graph") {
			t.Fatalf("%s: %v", sub, err)
		}
		if got := files(t, outside); len(got) != 0 {
			t.Fatalf("%s: moved out of the graph: %q", sub, got)
		}
		if files(t, dir)["logseq/"+sub+"/x.md"] != "old" {
			t.Fatalf("%s: the old file did not stay", sub)
		}
	}
}

// A setting of another kind in the user's config.json is refused, not
// overwritten.
func TestUpdateConfigRefusesASettingOfAnotherKind(t *testing.T) {
	for _, body := range []string{`{"favorites": {"mine": 1}}`, `{"journalTitleFormat": 7}`} {
		dir := writeTagGraph(t, map[string]string{"grove/config.json": body})
		if err := UpdateConfig(dir, func(c *Config) { c.Favorites = []string{"A"}; c.JournalTitleFormat = "yyyy" }); err == nil {
			t.Fatalf("%s overwritten", body)
		}
		if files(t, dir)["grove/config.json"] != body {
			t.Fatalf("%s changed", body)
		}
	}
}

// A grove/config.json there before the carry, an object without Grove's
// settings, gets config.edn's once; read-only commands see them before.
func TestCarryLogseqFillsAConfigThatWasThere(t *testing.T) {
	for _, body := range []string{"{}", `{"theme":"dark"}`} {
		dir := writeTagGraph(t, map[string]string{"logseq/config.edn": oldEdn, "grove/config.json": body})
		if c, _ := ReadConfig(dir); c.Format() != "yyyy-MM-dd" || len(c.Favorites) != 2 {
			t.Fatalf("%s before the carry: %+v", body, c)
		}
		CarryLogseq(dir)
		c, _ := ReadConfig(dir)
		if c.Format() != "yyyy-MM-dd" || len(c.Favorites) != 2 || !c.Carried {
			t.Fatalf("%s: %+v", body, c)
		}
		if body != "{}" && !strings.Contains(files(t, dir)["grove/config.json"], `"theme": "dark"`) {
			t.Fatal("the user's key was lost")
		}
		UpdateConfig(dir, func(c *Config) { c.Favorites = nil })
		if moved, _ := CarryLogseq(dir); moved != nil {
			t.Fatalf("carried twice: %q", moved)
		}
		if c, _ := ReadConfig(dir); len(c.Favorites) != 0 {
			t.Fatalf("%s: removed favorites came back", body)
		}
	}
}

// A link below grove/bak (or grove/.recycle) is not followed either.
func TestCarryLogseqFollowsNoLinkBelowGroveSubfolders(t *testing.T) {
	outside := t.TempDir()
	dir := writeTagGraph(t, map[string]string{"logseq/bak/pages/A/1.md": "old", "logseq/bak/pages/B/1.md": "b", "grove/bak/keep.md": "k"})
	if err := os.Symlink(outside, filepath.Join(dir, "grove", "bak", "pages")); err != nil {
		t.Skip(err)
	}
	if _, err := CarryLogseq(dir); err == nil || !strings.Contains(err.Error(), "outside the graph") {
		t.Fatalf("%v", err)
	}
	if got := files(t, outside); len(got) != 0 {
		t.Fatalf("moved out of the graph: %q", got)
	}
	if files(t, dir)["logseq/bak/pages/A/1.md"] != "old" {
		t.Fatal("the old file did not stay")
	}
}
