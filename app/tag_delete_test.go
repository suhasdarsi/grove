package main

import (
	"grove/core"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Delete a tag from its view's menu: asked with the numbers, then off
// every note, the definition-only page recycled, the saved view and the
// favourite gone, the view left for the Supertags list.
func TestDeleteTagFromItsView(t *testing.T) {
	h := previewHarness(t, 1300)
	h.a.setTagView("Blog Post", tableView{Group: "Status", Cards: true})
	h.a.toggleFavorite("Blog Post")
	h.tt.Frame()
	h.click("Supertag options")
	h.chooseMenu("Delete tag…")
	h.tt.Frame()
	ask, ok := h.tt.Find("Remove #Blog Post from 1 page and 3 blocks, and delete its definition? Each file is kept in grove/bak first.")
	if !ok || ask.W == 0 {
		t.Fatalf("no question with the numbers: %q", h.tt.Texts())
	}
	h.click("Delete #Blog Post")
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("journals/2026_12_01.md"); strings.Contains(got, "Blog Post") || !strings.Contains(got, "\t- Status: Published\n") {
		t.Fatalf("journal %q", got)
	}
	if got := h.fileOf("pages/Launch notes.md"); !strings.HasPrefix(got, "Status: Draft\nWords: 300\n") {
		t.Fatalf("page %q", got)
	}
	if _, err := os.Stat(filepath.Join(h.a.dir, "pages", "Blog Post.md")); err == nil {
		t.Fatal("the definition page stays")
	}
	if _, ok := h.a.prefs.TagViews[tagViewKey(h.a.dir, "Blog Post")]; ok || h.a.isFavorite("Blog Post") {
		t.Fatal("the saved view or the favourite stays")
	}
	if h.a.supertagDetail || !h.a.supertagDirectory {
		t.Fatal("still on the deleted tag's view")
	}
	if !strings.HasPrefix(h.a.notice, "Deleted #Blog Post: removed from 1 page and 3 blocks") {
		t.Fatalf("notice %q", h.a.notice)
	}
}

// The choice: the fields the tag defined go from the notes too.
func TestDeleteTagRemovingItsFields(t *testing.T) {
	h := previewHarness(t, 1300)
	h.rightClickSide("Tag Blog Post")
	h.choose("Delete tag…")
	h.tt.Frame()
	h.click("Remove its fields from the notes")
	h.tt.Frame()
	h.shown("Remove #Blog Post from 1 page and 3 blocks, with 10 field lines, and delete its definition? Each file is kept in grove/bak first.")
	h.click("Delete #Blog Post")
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("journals/2026_12_01.md"); strings.Contains(got, "Status:") || strings.Contains(got, "Words:") {
		t.Fatalf("fields stay: %q", got)
	}
}

// A page whose save failed: nothing is deleted, and it says why.
func TestDeleteTagRefusedWhileAPageIsUnsaved(t *testing.T) {
	h := previewHarness(t, 1300)
	p := h.a.g.find("Launch notes")
	before := h.fileOf("pages/Launch notes.md")
	failSave(t, h, p, "edited")
	plan, _ := core.DeleteTag(h.a.dir, "Blog Post", false, true, time.Now())
	h.a.deleteTag("Blog Post", plan)
	if !strings.Contains(h.a.notice, "Could not delete #Blog Post") {
		t.Fatalf("notice %q", h.a.notice)
	}
	if h.fileOf("pages/Blog Post.md") != typedBlogDef || h.fileOf("pages/Launch notes.md") != before {
		t.Fatal("deleted anyway")
	}
}

// From the Supertags list and the palette too.
func TestDeleteTagFromTheListAndThePalette(t *testing.T) {
	h := previewHarness(t, 1300)
	h.a.navigate(place{supertags: true})
	h.tt.Frame()
	h.click("Delete #Blog Post")
	h.tt.Frame()
	if h.a.tagDeleting == nil || h.a.tagDeleting.tag != "Blog Post" {
		t.Fatal("the list did not ask")
	}
	h.a.tagDeleting = nil
	h.openTagTable("Blog Post")
	if cmd := commandByID("deleteTag"); cmd == nil || !cmd.enabled(h.a) {
		t.Fatal("no palette command in the tag's view")
	}
}

// B13: the bar's plan is what runs: a note tagged after it was shown is
// left as it is.
func TestDeleteTagRunsThePlanShown(t *testing.T) {
	h := previewHarness(t, 1300)
	h.a.askDeleteTag("Blog Post")
	h.tt.Frame()
	later := "- added later #[[Blog Post]]\n"
	os.WriteFile(filepath.Join(h.a.dir, "pages", "Later.md"), []byte(later), 0o644)
	h.click("Delete #Blog Post")
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/Later.md"); got != later {
		t.Fatalf("a note not in the plan was changed: %q", got)
	}
}

// R2.3: a bulk rewrite commits the edit and leaves edit mode first;
// after the reload no editor is re-attached, so typing goes into no
// block, least of all the one now at the edited block's old place.
func TestDeleteTagLeavesEditMode(t *testing.T) {
	h := open(t, "pages/Notes.md", map[string]string{
		"pages/Post.md":  "- Supertag fields\n  supertag-template:: true\n\t- Status:\n",
		"pages/Notes.md": "- note #Post\n\t- Status: Draft\n\t- target\n\t- neighbor\n",
	})
	h.tt.Frame()
	h.click("Open note")
	h.tt.Frame()
	h.editAt("target", len("target"))
	h.tt.Type("ed")
	h.tt.Frame()
	h.a.flushEditing() // as the bar does before it plans; the editor stays
	plan, err := core.DeleteTag(h.a.dir, "Post", true, true, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	h.a.deleteTag("Post", plan)
	h.tt.Frame()
	if h.a.editing != nil {
		t.Fatalf("still editing %q", h.a.editing.Content)
	}
	h.tt.Type("!")
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/Notes.md"); got != "- note\n\t- targeted\n\t- neighbor\n" {
		t.Fatalf("%q", got)
	}
}

// R3.4: a bulk rewrite commits every open editor first: a property's
// value being typed is saved, then the tag goes.
func TestDeleteTagCommitsAPropertyBeingEdited(t *testing.T) {
	h := open(t, "pages/Notes.md", map[string]string{
		"pages/Post.md":  "- Supertag fields\n  supertag-template:: true\n\t- Status:\n",
		"pages/Notes.md": "- a #Post\n  label:: before\n",
	})
	h.tt.Frame()
	p := h.a.shown
	b := p.doc.Blocks[0]
	h.a.editProp(p, b, 0, b.Properties[0])
	h.a.propText = "before pending" // typed, not yet committed
	h.a.askDeleteTag("Post")
	if h.a.tagDeleting == nil || h.a.tagDeleting.err != nil {
		t.Fatalf("not asked: %s", h.a.notice)
	}
	h.a.deleteTag("Post", h.a.tagDeleting.plan)
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/Notes.md"); got != "- a\n  label:: before pending\n" {
		t.Fatalf("%q (%s)", got, h.a.notice)
	}
}

// R3.4: a draft its commit refuses (text in a number field) stays open
// as typed, and the bulk work does not start, saying why.
func TestDeleteTagRefusedWhileADraftCannotBeCommitted(t *testing.T) {
	notes := "- a #Post\n\t- Words: 3\n"
	h := open(t, "pages/Notes.md", map[string]string{
		"pages/Post.md":  "- Supertag fields\n  supertag-template:: true\n\t- Words:\n\t\t- type: number\n",
		"pages/Notes.md": notes,
	})
	h.tt.Frame()
	p := h.a.shown
	edit := &supertagEdit{supertagCell: supertagCell{p: p, b: p.doc.Blocks[0], field: "Words"}, text: "many", before: "3"}
	h.a.supertagEdit = edit
	h.a.askDeleteTag("Post")
	if h.a.tagDeleting != nil || !strings.Contains(h.a.notice, "Could not delete #Post") {
		t.Fatalf("asked anyway: %q", h.a.notice)
	}
	if h.a.supertagEdit != edit || edit.text != "many" {
		t.Fatal("the draft was dropped")
	}
	h.flushAll()
	if got := h.fileOf("pages/Notes.md"); got != notes {
		t.Fatalf("%q", got)
	}
}
