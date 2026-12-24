package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Review round 2: the tag's colour and the app's own document, undo and
// editor.

// The first colour of a tag with no page, while a block is being edited
// elsewhere: no crash, the editing goes on, the page is made.
func TestFirstColourWhileEditingElsewhere(t *testing.T) {
	h := open(t, "pages/Notes.md", map[string]string{"pages/Notes.md": "- A result #topic\n"})
	h.tt.SetSize(1200, 800)
	h.tt.Frame()
	h.editAt("A result #topic", len("A result"))
	h.tt.Type(" here")
	h.tt.Frame()
	h.rightClickSide("Tag topic")
	want := pick(core.DefaultTagColor("topic") == "teal", "pink", "teal")
	if err := h.tt.ChooseMenuItem("Colour", colorTitle(want)); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	h.tt.Type("!")
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/Notes.md"); got != "- A result here! #topic\n" {
		t.Fatalf("note %q", got)
	}
	if got := h.fileOf("pages/topic.md"); got != "- Supertag fields\n  supertag-template:: true\n  supertag-color:: "+want+"\n" {
		t.Fatalf("tag page %q", got)
	}
}

// A new tag page with unsaved text: the colour joins it, and its first
// save keeps both.
func TestColourOnANewTagPageBeforeItsFirstSave(t *testing.T) {
	h := open(t, "pages/Notes.md", map[string]string{"pages/Notes.md": "- x #topic\n"})
	h.tt.SetSize(1200, 800)
	h.tt.Frame()
	h.a.openPage(h.a.g.page("topic"))
	h.tt.Frame()
	h.editAt("", 0)
	h.tt.Type("First paragraph")
	h.tt.Frame()
	h.a.setTagColor("topic", "teal")
	h.tt.Frame()
	h.flushAll()
	got := h.fileOf("pages/topic.md")
	if !strings.Contains(got, "- First paragraph\n") || !strings.Contains(got, "supertag-color:: teal\n") {
		t.Fatalf("file %q (%s)", got, h.a.notice)
	}
}

// The colour is its own undo step: undoing a later edit keeps it, undoing
// once more takes it out; an edit made on disk meanwhile is kept in a
// backup, with a notice, never lost silently.
func TestColourIsAnUndoStep(t *testing.T) {
	h := tagsHarness(t)
	h.a.openPage(h.a.g.find("project"))
	h.tt.Frame()
	h.editAt("Owner:", len("Owner:"))
	h.tt.Type(" Sam")
	h.tt.Frame()
	h.flushAll()
	path := filepath.Join(h.a.dir, "pages", "project.md")
	disk, _ := os.ReadFile(path)
	os.WriteFile(path, append(disk, "- Outside\n"...), 0o644)
	h.a.setTagColor("project", "teal")
	h.tt.Frame()
	h.editAt("Owner: Sam", len("Owner: Sam"))
	h.tt.Type("!")
	h.tt.Frame()
	h.flushAll()
	h.key(ui.Cmd, ui.KeyZ) // the second edit
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/project.md"); !strings.Contains(got, "supertag-color:: teal") || strings.Contains(got, "Sam!") {
		t.Fatalf("after one undo %q", got)
	}
	h.key(ui.Cmd, ui.KeyZ) // the colour
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/project.md"); strings.Contains(got, "supertag-color") || !strings.Contains(got, "Owner: Sam\n") {
		t.Fatalf("after two undos %q", got)
	}
	found := false
	filepath.Walk(filepath.Join(h.a.dir, "grove", "bak"), func(p string, info os.FileInfo, err error) error {
		if data, _ := os.ReadFile(p); strings.Contains(string(data), "- Outside") {
			found = true
		}
		return nil
	})
	if !found {
		t.Fatal("the edit made on disk is in no backup")
	}
}

// A block inserted on disk above the one being edited: the colour leaves
// the caret in its block.
func TestColourKeepsTheCaretInItsBlock(t *testing.T) {
	h := tagsHarness(t)
	h.a.openPage(h.a.g.find("project"))
	h.tt.Frame()
	h.editAt("Owner:", len("Owner:"))
	path := filepath.Join(h.a.dir, "pages", "project.md")
	os.WriteFile(path, []byte("- Inserted on disk\n"+projectDef), 0o644)
	h.a.setTagColor("project", "teal")
	h.tt.Frame()
	h.tt.Type(" Kim")
	h.tt.Frame()
	h.flushAll()
	if h.a.editing == nil || !strings.HasPrefix(h.a.editing.Content, "Owner: Kim") {
		t.Fatalf("editing %v", h.a.editing)
	}
	if got := h.fileOf("pages/project.md"); strings.Contains(got, "Inserted on disk Kim") || !strings.Contains(got, "Owner: Kim") {
		t.Fatalf("file %q", got)
	}
}

// Review round 2: an hl- property's tag and link count, in the app too.
func TestAnHlPropertyStillTagsAndLinks(t *testing.T) {
	h := open(t, "pages/Notes.md", map[string]string{
		"pages/Notes.md":  "- a highlight\n  hl-source:: [[Target]] #topic\n",
		"pages/Target.md": "- the target\n",
	})
	h.tt.Frame()
	if h.a.g.tagBlocks["topic"] != 1 {
		t.Fatalf("topic used %d times", h.a.g.tagBlocks["topic"])
	}
	if len(h.a.g.linked["target"]) != 1 {
		t.Fatal("no backlink to Target")
	}
	if got := h.a.pageListPages(pagesUntagged); len(got) != 1 || got[0].name != "Target" {
		t.Fatal("Notes is Untagged")
	}
}
