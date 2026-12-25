package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Review findings on the tag look's write path (the colour, beside the
// icon line).

// A___B.md is the page A/B's file: the tag A___B's colour goes to a file
// of its own (names round-trip), and A/B is untouched.
func TestTagColourLeavesAnotherPagesFile(t *testing.T) {
	h := open(t, "pages/Notes.md", map[string]string{
		"pages/A___B.md": "- Existing irreplaceable data\n",
		"pages/Notes.md": "- Work #[[A___B]]\n",
	})
	h.tt.Frame()
	h.a.setTagColor("A___B", "teal")
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/A___B.md"); got != "- Existing irreplaceable data\n" {
		t.Fatalf("overwritten: %q", got)
	}
	if got := h.fileOf("pages/A%5F%5F%5FB.md"); !strings.Contains(got, "supertag-color:: teal") {
		t.Fatalf("own file %q (notice %q)", got, h.a.notice)
	}
}

// A change made on disk to the tag's page, not yet scanned, stays: the
// colour is set on the page as read then.
func TestTagColourKeepsAnEditMadeOnDisk(t *testing.T) {
	h := tagsHarness(t)
	h.a.tagColorName("project") // the page is read
	path := filepath.Join(h.a.dir, "pages", "project.md")
	if err := os.WriteFile(path, []byte(projectDef+"- External content\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.a.setTagColor("project", "teal")
	h.tt.Frame()
	h.flushAll()
	want := strings.Replace(projectDef, "true\n", "true\n  supertag-color:: teal\n", 1) + "- External content\n"
	if got := h.fileOf("pages/project.md"); got != want {
		t.Fatalf("file %q", got)
	}
	if h.a.tagColorName("project") != "teal" {
		t.Fatal("the app does not show the colour")
	}
	// The page is read as it is on disk before the edit, so nothing of
	// it is lost and no backup is needed.
}

// Changing a colour while editing a block on another page leaves that
// editing alone: typing goes on, and is saved.
func TestTagColourLeavesTheEditorAlone(t *testing.T) {
	h := tagsHarness(t)
	h.editAt("Ship it #project", len("Ship it"))
	h.tt.Type(" now")
	h.tt.Frame()
	cur := h.a.cur
	h.rightClickSide("Tag project")
	if err := h.tt.ChooseMenuItem("Colour", "Teal"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	if h.a.cur != cur {
		t.Fatal("the colour moved the page being edited")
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
	if h.a.tagColorName("project") != "teal" {
		t.Fatal("no colour")
	}
}

// The tag's page has edits not saved yet: the colour joins them.
func TestTagColourOnAPageWithUnsavedEdits(t *testing.T) {
	h := tagsHarness(t)
	h.a.openPage(h.a.g.find("project"))
	h.tt.Frame()
	h.editAt("Owner:", len("Owner:"))
	h.tt.Type(" Sam")
	h.tt.Frame()
	h.a.setTagColor("project", "teal")
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/project.md"); got != "- Supertag fields\n  supertag-template:: true\n  supertag-color:: teal\n\t- Owner: Sam\n" {
		t.Fatalf("file %q", got)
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
