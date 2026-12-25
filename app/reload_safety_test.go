package main

import (
	"strings"
	"syscall"
	"testing"
	"time"

	"grove/core"

	"github.com/egoist/mygo/ui"
)

// A step undone in the sidebar leaves the note zoomed on the page's own
// blocks.
func TestUndoInTheSidebarKeepsTheNotesZoom(t *testing.T) {
	h := open(t, "pages/p.md", page("- alpha\n\t- beta\n"))
	b := h.a.shown.doc.Blocks[0]
	h.sideEntry("p")
	h.a.zoomTo(b)
	h.tt.Frame()
	done := h.a.use(h.a.pane[0].s)
	h.a.cur = h.a.pane[0].p
	h.a.do(core.Op{Op: "set_content", At: []int{0, 0}, Content: "beta!"})
	h.a.undoStep()
	done()
	h.tt.Frame()
	if z := h.a.note.zoom; z != nil && h.a.shown.doc.PathOf(z) == nil {
		t.Fatal("the note is zoomed on a block of the old document")
	}
}

// A partly undone rename reads the files again: a zoomed block is the new
// document's, so typing in it is saved.
func TestAPartlyUndoneRenameKeepsAZoomedBlockTypable(t *testing.T) {
	h := open(t, "pages/A.md", map[string]string{"pages/A.md": "- a\n", "pages/Links.md": "- zoomed\n\t- see [[A]]\n", "pages/Other.md": "- chosen [[A]]\n"})
	real := coreRename
	coreRename = func(g *core.Graph, old, new string) error {
		if err := real(g, old, new); err != nil {
			return err
		}
		return syscall.EIO // as if a later step failed and nothing went back
	}
	t.Cleanup(func() { coreRename = real })
	links := h.a.g.find("Links")
	h.sideEntry("Links")
	h.a.navigate(place{p: links})
	h.a.zoomTo(links.doc.Blocks[0])
	h.tt.Frame()
	h.a.pane[0].s.zoom = links.doc.Blocks[0]
	h.tt.Frame()
	h.a.renamePage(h.a.g.find("A"), "New")
	h.tt.Frame()
	for _, s := range h.a.sheets() {
		if s.zoom != nil && s.shown.doc.PathOf(s.zoom) == nil {
			t.Fatal("a sheet is zoomed on a block of the old document")
		}
	}
	h.editAt("see [[New]]", 11)
	h.typeEach("Z")
	h.commit()
	h.wantFileOf("pages/Links.md", "- zoomed\n\t- see [[New]]Z\n")
}

// A key that moves to another block in the frame a page is read again
// takes the keys with it.
func TestMovingToABlockAsAPageIsReadKeepsTheKeys(t *testing.T) {
	for name, rel := range map[string]string{"another page": "pages/Ref.md", "its own": "pages/p.md"} {
		t.Run(name, func(t *testing.T) {
			h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- alpha\n- beta\n", "pages/Ref.md": "- see [[p]]\n"})
			h.editAt("alpha", 5)
			h.syncedIn(rel, map[string]string{"pages/p.md": "- alpha\n- beta\n- gamma\n", "pages/Ref.md": "- see [[p]] again\n"}[rel])
			h.a.nextPoll = time.Time{} // read in the frame that takes the key
			h.key(0, ui.KeyDown)
			h.tt.Frame()
			h.typeEach("zz")
			if !h.tt.Focused("block") || !strings.Contains(h.a.text, "zz") || !strings.Contains(h.a.text, "beta") {
				t.Fatalf("focused %v, text %q", h.tt.Focused("block"), h.a.text)
			}
		})
	}
}
