package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// In table and query cells a link opens and the rest of the cell edits,
// with a mouse or a finger. (A query at phone width shows no columns to tap.)
func TestCellLinksOpenAndTheRestEdits(t *testing.T) {
	const notes = "- #Book | Status = read\n- Dune #Book\n  - Press: [[Ace]] house\n  - Status: read\n"
	for _, view := range []string{"table", "query"} {
		for _, touch := range []bool{false, true} {
			t.Run(view+pick(touch, " touch", " mouse"), func(t *testing.T) {
				h := open(t, "pages/Notes.md", map[string]string{"pages/Notes.md": notes, "pages/Book.md": bookType, "pages/Ace.md": "- publisher\n"})
				if touch && view == "table" { // a query has no columns that narrow
					h.tt.SetSize(390, 844)
				}
				h.tt.Frame()
				show := func() {
					if view == "table" {
						h.a.navigate(h.a.supertagPlace("Book"))
					} else {
						h.a.navigate(place{p: h.a.g.page("Notes")})
					}
					h.tt.Frame()
					h.tt.Frame()
				}
				show()
				tap := func(x, y float32) {
					if touch {
						h.tt.FingerDown(x, y)
						h.tt.FingerUp(x, y)
					} else {
						h.tt.ClickAt(x, y)
					}
					h.tt.Frame()
					h.tt.Frame()
				}
				cell, ok := h.tt.Access(pick(view == "table", "Edit Press", "Press of Dune"))
				if !ok {
					t.Fatalf("no Press cell: %q", h.tt.Texts())
				}
				// Past the link and the word after it: the editor.
				tap(cell.Bounds.X+cell.Bounds.W-8, cell.Bounds.Y+cell.Bounds.H/2)
				if h.a.supertagEdit == nil || h.a.supertagEdit.field != "Press" {
					t.Fatalf("a tap beside the link did not edit (showing %q)", h.a.shown.name)
				}
				h.key(0, ui.KeyEscape)
				h.tt.Frame()
				h.tt.Frame()
				// On the link: its page, and no editor.
				cell, _ = h.tt.Access(pick(view == "table", "Edit Press", "Press of Dune"))
				tap(cell.Bounds.X+supertagCellPad+12, cell.Bounds.Y+cell.Bounds.H/2)
				if h.a.supertagEdit != nil || h.a.shown.name != "Ace" {
					t.Fatalf("a tap on the link: showing %q, editing %v", h.a.shown.name, h.a.supertagEdit != nil)
				}
				h.wantFileOf("pages/Notes.md", notes)
			})
		}
	}
}

// The title column follows its links too; the rest of it opens the block.
func TestTableTitleLinks(t *testing.T) {
	const notes = "- Dune from [[Ace]] house #Book\n"
	h := open(t, "pages/Notes.md", map[string]string{"pages/Notes.md": notes, "pages/Book.md": bookType, "pages/Ace.md": "- publisher\n"})
	for _, at := range []struct {
		x    float32
		want string
	}{{90, "Ace"}, {4, "Notes"}} {
		h.a.navigate(h.a.supertagPlace("Book"))
		h.tt.Frame()
		h.tt.Frame()
		n, ok := h.tt.Access("Dune from Ace house")
		if !ok {
			t.Fatalf("no title: %q", h.tt.Texts())
		}
		h.tt.ClickAt(n.Bounds.X+at.x, n.Bounds.Y+n.Bounds.H/2)
		h.tt.Frame()
		h.tt.Frame()
		if h.a.shown.name != at.want {
			t.Fatalf("a click %v into the title shows %q, want %q", at.x, h.a.shown.name, at.want)
		}
	}
	h.wantFileOf("pages/Notes.md", notes)
}
