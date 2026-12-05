package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Known limit 8: the carry from logseq/.

// A logseq/ that can't be changed: its files are linked into grove/ and
// left behind, said once, by the run that linked them.
func TestCarryFromAReadOnlyLogseqSaysOnce(t *testing.T) {
	dir := writeTagGraph(t, map[string]string{
		"pages/A.md":              "- a\n",
		"logseq/bak/pages/A/1.md": "one",
		"logseq/bak/pages/A/2.md": "two",
	})
	var ro []string
	filepath.WalkDir(filepath.Join(dir, "logseq"), func(path string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			ro = append(ro, path)
		}
		return nil
	})
	for _, d := range ro {
		os.Chmod(d, 0o555)
	}
	t.Cleanup(func() {
		for _, d := range ro {
			os.Chmod(d, 0o755)
		}
	})
	if f, err := os.Create(filepath.Join(dir, "logseq", "probe")); err == nil { // root ignores the mode
		f.Close()
		t.Skip("folders' modes are not kept to here")
	}
	_, err := CarryLogseq(dir)
	if err == nil || !strings.Contains(err.Error(), "2 files were linked into grove/ and also left behind in logseq/") {
		t.Fatalf("first run: %v", err)
	}
	if strings.Contains(err.Error(), "could not move") {
		t.Fatalf("a linked file reported as not moved: %v", err)
	}
	if got := files(t, dir)["grove/bak/pages/A/2.md"]; got != "two" {
		t.Fatalf("not linked: %q", got)
	}
	if _, err := CarryLogseq(dir); err != nil {
		t.Fatalf("said again: %v", err)
	}
}

// Another run carrying at the same time: what it carried is no problem,
// whole folders or file by file.
func TestTwoCarriesAtOnceReportNoFalseProblems(t *testing.T) {
	t.Run("the tree", func(t *testing.T) {
		dir := writeTagGraph(t, map[string]string{"logseq/bak/pages/A/1.md": "one"})
		carryHook = func(path string) { // the other run moves the whole tree first
			if filepath.Base(path) == "bak" {
				os.MkdirAll(filepath.Join(dir, HomeDir), 0o755)
				os.Rename(path, filepath.Join(dir, HomeDir, "bak"))
			}
		}
		defer func() { carryHook = nil }()
		if _, err := CarryLogseq(dir); err != nil {
			t.Fatalf("reported: %v", err)
		}
		if files(t, dir)["grove/bak/pages/A/1.md"] != "one" {
			t.Fatal("lost")
		}
	})
	t.Run("file by file", func(t *testing.T) {
		dir := writeTagGraph(t, map[string]string{
			"logseq/bak/pages/A/1.md": "one",
			"logseq/bak/pages/A/2.md": "two",
			"grove/bak/pages/B/1.md":  "there",
		})
		carryHook = func(path string) { // the other run carries each file just before
			if strings.HasSuffix(path, ".md") {
				to := filepath.Join(dir, HomeDir, "bak", "pages", "A", filepath.Base(path))
				os.MkdirAll(filepath.Dir(to), 0o755)
				os.Link(path, to)
				os.Remove(path)
			}
		}
		defer func() { carryHook = nil }()
		if _, err := CarryLogseq(dir); err != nil {
			t.Fatalf("reported: %v", err)
		}
		got := files(t, dir)
		if got["grove/bak/pages/A/1.md"] != "one" || got["grove/bak/pages/A/2.md"] != "two" {
			t.Fatalf("lost: %v", got)
		}
	})
}
