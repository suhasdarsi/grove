package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An older graph opens with its backups and deleted pages under grove/,
// its journals named as before, and Logseq's own files where they were.
func TestOpeningAnOlderGraphCarriesItsHousekeeping(t *testing.T) {
	edn := "{:journal/page-title-format \"EEEE, MMM do, yyyy\"}\n"
	h := open(t, "pages/p.md", map[string]string{
		"pages/p.md":                 "- p\n",
		"journals/2026_03_04.md":     "- that day\n",
		"logseq/config.edn":          edn,
		"logseq/custom.css":          "body {}",
		"logseq/bak/pages/p/1.md":    "old p",
		"logseq/.recycle/pages_x.md": "- x\n",
	})
	if p := h.a.g.find("Wednesday, Mar 4th, 2026"); p == nil || !p.exists {
		t.Fatal("the journal's title changed")
	}
	if h.a.carryNotice != "" {
		t.Fatalf("notice %q", h.a.carryNotice)
	}
	for rel, want := range map[string]string{
		"grove/bak/pages/p/1.md":    "old p",
		"grove/.recycle/pages_x.md": "- x\n",
		"logseq/config.edn":         edn,
		"logseq/custom.css":         "body {}",
	} {
		h.wantFileOf(rel, want)
	}
	for _, gone := range []string{"logseq/bak", "logseq/.recycle"} {
		if _, err := os.Stat(filepath.Join(h.a.dir, gone)); err == nil {
			t.Errorf("%s is still there", gone)
		}
	}
}

// What can't move stays where it was, and the window says so. A file
// that clashes with one in grove/ moves beside it.
func TestOpeningAGraphSaysWhatCouldNotMove(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{
		"pages/p.md":                 "- p\n",
		"logseq/bak/pages/p/1.md":    "logseq's",
		"grove/bak/pages/p/1.md":     "grove's",
		"logseq/.recycle/pages_x.md": "x",
		"grove/.recycle":             "a file where the folder would be",
	})
	h.tt.Frame()
	if !strings.Contains(h.a.carryNotice, "logseq/.recycle/pages_x.md") || !h.tt.HasText(h.a.carryNotice) {
		t.Fatalf("notice %q", h.a.carryNotice)
	}
	h.wantFileOf("logseq/.recycle/pages_x.md", "x")
	h.wantFileOf("grove/bak/pages/p/1.md", "grove's")
	h.wantFileOf("grove/bak/pages/p/1.1.md", "logseq's")
}

// A grove/config.json Grove can't read is said at open, and left alone.
func TestAnUnreadableConfigIsSaidAtOpen(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{
		"pages/p.md":        "- p\n",
		"grove/config.json": "[1, 2]",
	})
	h.tt.Frame()
	if !strings.Contains(h.a.carryNotice, "grove/config.json is not a config Grove can read") || !h.tt.HasText(h.a.carryNotice) {
		t.Fatalf("notice %q", h.a.carryNotice)
	}
	h.wantFileOf("grove/config.json", "[1, 2]")
}
