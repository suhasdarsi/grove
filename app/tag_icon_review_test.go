package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Review findings on the icon's write path: each test fails on 73d29c0.

// A___B.md is the page A/B's file: the tag A___B's icon goes to a file
// of its own (names round-trip), and A/B is untouched.
func TestTagIconLeavesAnotherPagesFile(t *testing.T) {
	h := open(t, "pages/Notes.md", map[string]string{
		"pages/A___B.md": "- Existing irreplaceable data\n",
		"pages/Notes.md": "- Work #[[A___B]]\n",
	})
	h.tt.Frame()
	h.a.setTagIcon("A___B", "book-open")
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/A___B.md"); got != "- Existing irreplaceable data\n" {
		t.Fatalf("overwritten: %q", got)
	}
	if got := h.fileOf("pages/A%5F%5F%5FB.md"); !strings.Contains(got, "supertag-icon:: book-open") {
		t.Fatalf("own file %q (notice %q)", got, h.a.notice)
	}
}

// A change made on disk to the tag's page, not yet scanned, stays: the
// icon is set on the page as read then.
func TestTagIconKeepsAnEditMadeOnDisk(t *testing.T) {
	h := tagsHarness(t)
	h.a.tagIconName("project") // the page is read
	path := filepath.Join(h.a.dir, "pages", "project.md")
	if err := os.WriteFile(path, []byte(projectDef+"- External content\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.a.setTagIcon("project", "star")
	h.tt.Frame()
	h.flushAll()
	want := strings.Replace(projectDef, "true\n", "true\n  supertag-icon:: star\n", 1) + "- External content\n"
	if got := h.fileOf("pages/project.md"); got != want {
		t.Fatalf("file %q", got)
	}
	if h.a.tagIconName("project") != "star" {
		t.Fatal("the app does not show the icon")
	}
	// The page is read as it is on disk before the edit, so nothing of
	// it is lost and no backup is needed.
}

// Changing an icon while editing a block on another page leaves that
// editing alone: typing goes on, and is saved.
func TestTagIconLeavesTheEditorAlone(t *testing.T) {
	h := tagsHarness(t)
	h.editAt("Ship it #project", len("Ship it"))
	h.tt.Type(" now")
	h.tt.Frame()
	cur := h.a.cur
	h.rightClickSide("Tag project")
	h.choose("Change icon and colour…")
	h.tt.Type("rocket")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if h.a.cur != cur {
		t.Fatal("the icon moved the page being edited")
	}
	h.editAt("Ship it now #project", len("Ship it now"))
	h.tt.Type("!")
	h.tt.Frame()
	h.flushAll()
	if strings.Contains(h.a.notice, "failed") {
		t.Fatal(h.a.notice)
	}
	if got := h.fileOf("journals/2026_12_01.md"); !strings.HasPrefix(got, "- Ship it now! #project\n") {
		t.Fatalf("journal %q", got)
	}
	if h.a.tagIconName("project") != "rocket" {
		t.Fatal("no icon")
	}
}

// The tag's page has edits not saved yet: the icon joins them.
func TestTagIconOnAPageWithUnsavedEdits(t *testing.T) {
	h := tagsHarness(t)
	h.a.openPage(h.a.g.find("project"))
	h.tt.Frame()
	h.editAt("Owner:", len("Owner:"))
	h.tt.Type(" Sam")
	h.tt.Frame()
	h.a.setTagIcon("project", "star")
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/project.md"); got != "- Supertag fields\n  supertag-template:: true\n  supertag-icon:: star\n\t- Owner: Sam\n" {
		t.Fatalf("file %q", got)
	}
}

// Enter with nothing found keeps the icon; only No icon clears it.
func TestIconPickerEnterWithNoMatchKeepsTheIcon(t *testing.T) {
	h := tagsHarness(t)
	h.a.setTagIcon("project", "star")
	h.tt.Frame()
	h.rightClickSide("Tag project")
	h.choose("Change icon and colour…")
	h.tt.Type("zzzzz-no-match")
	h.tt.Frame()
	h.shown("No icons match")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if h.a.tagIconName("project") != "star" {
		t.Fatal("Enter on no match cleared the icon")
	}
	if h.a.picker == nil {
		t.Fatal("the picker closed")
	}
}

// An icon line on an ordinary block names no tag: not in the sidebar,
// and the page stays Untagged.
func TestAnIconLineIsNoTagUse(t *testing.T) {
	h := open(t, "pages/Plain.md", map[string]string{
		"pages/Plain.md": "- a note\n  supertag-icon:: #ghost\n",
	})
	h.tt.Frame()
	for _, it := range h.a.sideItems() {
		if it.kind == sideTag {
			t.Fatalf("tag %q in the sidebar", it.label)
		}
	}
	if got := h.a.pageListPages(pagesUntagged); len(got) != 1 {
		t.Fatalf("untagged %d", len(got))
	}
}
