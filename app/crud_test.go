package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func (h *harness) rightClickNamed(name string) {
	h.t.Helper()
	n, ok := h.tt.Access(name)
	if !ok {
		h.t.Fatalf("no %q", name)
	}
	h.tt.RightClickAt(n.Bounds.X+n.Bounds.W/2, n.Bounds.Y+n.Bounds.H/2)
	h.tt.Frame()
}

func (h *harness) clickNamed(name string) {
	h.t.Helper()
	n, ok := h.tt.Access(name)
	if !ok {
		h.t.Fatalf("no %q", name)
	}
	h.tt.ClickAt(n.Bounds.X+n.Bounds.W/2, n.Bounds.Y+n.Bounds.H/2)
	h.tt.Frame()
}

// A field moves down and is deleted from its definition, each one undo
// step; the notes' lines stay.
func TestFieldMovesAndDeletesInTheDefinition(t *testing.T) {
	h := previewHarness(t, 1300)
	h.click("Supertag options")
	h.chooseMenu("Edit definition")
	h.tt.Frame()
	h.tt.Advance(time.Second) // the pane slides in
	h.tt.Frame()
	h.clickNamed("Field Status")
	h.chooseMenu("Move down")
	h.tt.Frame()
	h.flushAll()
	def := h.fileOf("pages/Blog Post.md")
	if strings.Index(def, "- Published:") > strings.Index(def, "- Status: Draft") {
		t.Fatalf("not moved: %q", def)
	}
	h.clickNamed("Field Words")
	h.chooseMenu("Delete field")
	h.tt.Frame()
	h.flushAll()
	if strings.Contains(h.fileOf("pages/Blog Post.md"), "Words") {
		t.Fatal("not deleted")
	}
	if !strings.Contains(h.fileOf("pages/Launch notes.md"), "Words: 300") {
		t.Fatal("a note lost its line")
	}
	h.a.undoStep()
	if err := h.a.flushEditing(); err != nil {
		t.Fatal(err)
	}
	h.flushAll()
	if !strings.Contains(h.fileOf("pages/Blog Post.md"), "\t- Words:\n\t\t- type: number\n") {
		t.Fatalf("undo did not bring it back: %q", h.fileOf("pages/Blog Post.md"))
	}
}

// An option moves right: the choice's order.
func TestOptionMovesRight(t *testing.T) {
	h := previewHarness(t, 1300)
	h.click("Supertag options")
	h.chooseMenu("Edit definition")
	h.tt.Frame()
	h.tt.Advance(time.Second) // the pane slides in
	h.tt.Frame()
	h.rightClickNamed("Option Draft")
	h.choose("Move right")
	h.flushAll()
	if !strings.Contains(h.fileOf("pages/Blog Post.md"), "options: In review, Draft, Published") {
		t.Fatalf("%q", h.fileOf("pages/Blog Post.md"))
	}
}

// Reset view puts the tag's view back to the default.
func TestResetTagView(t *testing.T) {
	h := previewHarness(t, 1300)
	h.a.setTagView("Blog Post", tableView{Sort: "Words", Group: "Status"})
	h.tt.Frame()
	h.click("Supertag options")
	h.chooseMenu("Reset view")
	h.tt.Frame()
	if _, ok := h.a.prefs.TagViews[tagViewKey(h.a.dir, "Blog Post")]; ok || h.a.tagView("Blog Post") != defaultTagView {
		t.Fatal("not reset")
	}
}

// Deleting the field the tag's table is sorted and grouped by drops them;
// undoing the delete brings them back.
func TestUndoingAFieldDeleteKeepsTheTablesView(t *testing.T) {
	h := previewHarness(t, 1300)
	h.a.settingsFile = filepath.Join(t.TempDir(), "settings.json")
	h.a.setTagView("Blog Post", tableView{Sort: "Words", Desc: true, Group: "Words"})
	h.click("Supertag options")
	h.chooseMenu("Edit definition")
	h.tt.Frame()
	h.tt.Advance(time.Second)
	h.tt.Frame()
	h.clickNamed("Field Words")
	h.chooseMenu("Delete field")
	h.tt.Frame()
	if v := h.a.tagView("Blog Post"); v.Sort != "" || v.Group != "" {
		t.Fatalf("view on a deleted field: %+v", v)
	}
	h.a.undoStep()
	h.tt.Frame()
	if v := h.a.tagView("Blog Post"); v != (tableView{Sort: "Words", Desc: true, Group: "Words"}) {
		t.Fatalf("after the undo: %+v", v)
	}
	h.a.redoStep()
	h.tt.Frame()
	h.a.undoStep()
	h.tt.Frame()
	if v := h.a.tagView("Blog Post"); v != (tableView{Sort: "Words", Desc: true, Group: "Words"}) {
		t.Fatalf("after redo and undo again: %+v", v)
	}
}
