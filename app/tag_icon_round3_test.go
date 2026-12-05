package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Round 3 of the icon review: each test fails on 6ca3c2e.

// An outside edit of the tag's page landing straight after the icon
// change (tagIconHook) is kept: in the file, or backed up.
func TestIconThenAnOutsideEditKeepsIt(t *testing.T) {
	h := tagsHarness(t)
	path := filepath.Join(h.a.dir, "pages", "project.md")
	outside := projectDef + "- Written outside at that moment\n"
	tagIconHook = func() { os.WriteFile(path, []byte(outside), 0o644) }
	t.Cleanup(func() { tagIconHook = nil })
	h.a.setTagIcon("project", "star")
	tagIconHook = nil
	h.tt.Frame()
	h.flushAll()
	// The next save of the page: typing in it.
	h.a.openPage(h.a.g.find("project"))
	h.tt.Frame()
	h.editAt("Owner:", len("Owner:"))
	h.tt.Type(" Sam")
	h.tt.Frame()
	h.flushAll()
	kept := strings.Contains(h.fileOf("pages/project.md"), "Written outside")
	filepath.WalkDir(filepath.Join(h.a.dir, "grove", "bak"), func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if b, _ := os.ReadFile(p); strings.Contains(string(b), "Written outside") {
				kept = true
			}
		}
		return nil
	})
	if !kept {
		t.Fatalf("the outside edit is lost: %q", h.fileOf("pages/project.md"))
	}
}

// Choosing an icon while editing a block on another page, then typing:
// the keystroke lands in that block and is saved.
func TestTypingRightAfterChoosingAnIcon(t *testing.T) {
	h := tagsHarness(t)
	h.editAt("Ship it #project", len("Ship it"))
	h.tt.Frame()
	h.a.setTagIcon("project", "rocket")
	h.tt.Frame()
	h.tt.Type("!")
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("journals/2026_12_01.md"); !strings.HasPrefix(got, "- Ship it! #project\n") {
		t.Fatalf("journal %q (notice %q)", got, h.a.notice)
	}
	if !strings.Contains(h.fileOf("pages/project.md"), "supertag-icon:: rocket") {
		t.Fatal("no icon")
	}
}

// pages/Work%20Plan.md is the page "Work Plan" to the scanner: an icon
// for #[[Work Plan]] before that file is read is refused, and no second
// file is made.
func TestIconRefusesAnotherSpellingOfTheTagsFile(t *testing.T) {
	h := tagsHarness(t)
	other := filepath.Join(h.a.dir, "pages", "Work%20Plan.md")
	if err := os.WriteFile(other, []byte("- Plan\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.a.setTagIcon("Work Plan", "star")
	h.tt.Frame()
	h.flushAll()
	if _, err := os.Stat(filepath.Join(h.a.dir, "pages", "Work Plan.md")); err == nil {
		t.Fatal("a second file for Work Plan")
	}
	if got := h.fileOf("pages/Work%20Plan.md"); got != "- Plan\n" {
		t.Fatalf("changed: %q", got)
	}
	if !strings.Contains(h.a.notice, "Icon not changed") {
		t.Fatalf("notice %q", h.a.notice)
	}
}

// The open tag page has two icon lines: choosing the first one's icon,
// or No icon when the first is empty, leaves one line (or none).
func TestIconNormalisesDuplicateLinesOnAnOpenPage(t *testing.T) {
	for _, c := range []struct{ lines, name, want string }{
		{"  supertag-icon:: star\n  supertag-icon:: rocket\n", "star", "  supertag-icon:: star\n"},
		{"  supertag-icon:: \n  supertag-icon:: rocket\n", "", ""},
	} {
		h := open(t, "pages/project.md", map[string]string{
			"pages/project.md": "- Supertag fields\n  supertag-template:: true\n" + c.lines + "\t- Owner:\n",
		})
		h.tt.Frame()
		h.a.setTagIcon("project", c.name)
		h.tt.Frame()
		h.flushAll()
		want := "- Supertag fields\n  supertag-template:: true\n" + c.want + "\t- Owner:\n"
		if got := h.fileOf("pages/project.md"); got != want {
			t.Fatalf("%q: file %q", c.name, got)
		}
	}
}
