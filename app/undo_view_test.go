package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Known limit 4: undo and redo where no outline is shown, and an icon's
// step, which puts back its page and moves nothing of the view.

// Cmd+Z and Cmd+Shift+Z work while All pages or Untagged is showing.
func TestUndoWorksOnThePageLists(t *testing.T) {
	for _, list := range []uint8{pagesAll, pagesUntagged} {
		h := tagsHarness(t)
		h.editAt("Ship it #project", len("Ship it"))
		h.tt.Type(" now")
		h.tt.Frame()
		h.key(0, ui.KeyEscape)
		h.tt.Frame()
		h.a.navigate(place{pages: list})
		h.tt.Frame()
		h.key(ui.Cmd, ui.KeyZ)
		h.tt.Frame()
		h.flushAll()
		if got := h.fileOf("journals/2026_12_01.md"); strings.Contains(got, "now") {
			t.Fatalf("list %d: not undone: %q", list, got)
		}
		h.key(ui.Cmd|ui.Shift, ui.KeyZ)
		h.tt.Frame()
		h.flushAll()
		if got := h.fileOf("journals/2026_12_01.md"); !strings.Contains(got, "Ship it now #project") {
			t.Fatalf("list %d: not redone: %q", list, got)
		}
	}
}

// Undoing a colour change while editing on another page leaves the editor
// and the page alone; redo too.
func TestUndoingAColourKeepsTheEditor(t *testing.T) {
	h := tagsHarness(t)
	h.editAt("Ship it #project", len("Ship it"))
	h.tt.Type(" now")
	h.tt.Frame()
	h.a.setTagColor("project", "teal")
	h.tt.Frame()
	cur, shown, editing := h.a.cur, h.a.shown, h.a.editing
	h.key(ui.Cmd, ui.KeyZ) // the colour, the newest step
	h.tt.Frame()
	if h.a.tagColorName("project") != core.DefaultTagColor("project") {
		t.Fatal("the colour was not undone")
	}
	if h.a.editing != editing || h.a.cur != cur || h.a.shown != shown {
		t.Fatalf("the undo moved the editor: editing %v shown %s", h.a.editing, h.a.shown.name)
	}
	h.key(ui.Cmd|ui.Shift, ui.KeyZ)
	h.tt.Frame()
	if h.a.tagColorName("project") != "teal" || h.a.editing != editing || h.a.shown != shown {
		t.Fatalf("redo moved the editor, or did not redo: colour %q editing %v shown %s redo %d", h.a.tagColorName("project"), h.a.editing != nil, h.a.shown.name, len(h.a.redo))
	}
	h.tt.Type("!")
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("journals/2026_12_01.md"); !strings.HasPrefix(got, "- Ship it now! #project\n") {
		t.Fatalf("journal %q", got)
	}
}

// Undoing a colour keeps the note's zoom, and the tag's page stays in the
// right sidebar, not opened in the note.
func TestUndoingAColourKeepsZoomAndTheSidebar(t *testing.T) {
	h := tagsHarness(t)
	garden := h.a.g.find("Garden")
	h.a.navigate(place{p: garden})
	h.tt.Frame()
	beds := garden.doc.Blocks[0]
	h.a.zoomTo(beds)
	h.tt.Frame()
	h.a.openBeside("project", tokLink)
	h.tt.Frame()
	h.a.setTagColor("project", "teal")
	h.tt.Frame()
	h.a.undoStep()
	h.tt.Frame()
	if h.a.tagColorName("project") != core.DefaultTagColor("project") {
		t.Fatal("the colour was not undone")
	}
	if h.a.note.shown != garden || h.a.note.zoom != beds {
		t.Fatalf("the note moved: %s zoom %v", h.a.note.shown.name, h.a.note.zoom)
	}
	if len(h.a.pane) != 1 || h.a.pane[0].p != h.a.g.find("project") {
		t.Fatal("the tag's page left the right sidebar")
	}
	h.flushAll()
	if got := h.fileOf("pages/project.md"); strings.Contains(got, "supertag-color") {
		t.Fatalf("file %q", got)
	}
}
