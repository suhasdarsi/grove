package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A link in a page's header field is a linked reference, shown as the
// field; one in a block's field shows the block it is a field of.
func TestFieldLinksAreLinkedReferences(t *testing.T) {
	const notes = "- Lunch #Book\n  - Press: [[Ace]]\n  - with notes\n- unrelated\n"
	const header = "#Book\nPress: [[Ace]]\nStatus:\n\n- body\n"
	h := open(t, "pages/Ace.md", map[string]string{
		"pages/Ace.md":    "- the publisher\n",
		"pages/Book.md":   bookType,
		"pages/Notes.md":  notes,
		"pages/Novel.md": header,
	})
	h.tt.Frame()
	h.shown("2 linked references", "Press", "Lunch #Book", "with notes")
	h.notShown("unrelated", "body")
	h.wantFileOf("pages/Notes.md", notes)
	h.wantFileOf("pages/Novel.md", header)
}

// A zoomed block shows what refers to it, from its own page too.
func TestAZoomedBlockShowsItsReferences(t *testing.T) {
	const id = "11111111-2222-3333-4444-555555555555"
	const note = "- Target\n  id:: " + id + "\n  - child\n- here ((" + id + "))\n- apart\n"
	const other = "- there ((" + id + "))\n  - under it\n- #Film pick\n  - Studio: ((" + id + "))\n"
	phones(t, func(t *testing.T, size func(*harness)) {
		h := open(t, "pages/Notes.md", map[string]string{"pages/Notes.md": note, "pages/Other.md": other, "pages/Film.md": filmType})
		size(h)
		h.notShown("linked reference")
		h.a.zoomTo(h.a.shown.doc.Blocks[0])
		h.tt.Frame()
		h.shown("3 linked references", "child", "under it", "#Film pick")
		h.notShown("apart")
		h.wantFileOf("pages/Notes.md", note)
		h.wantFileOf("pages/Other.md", other)

		// A reference edited so it no longer refers stays under the caret.
		h.editAt("here (("+id+"))", 4)
		for range 4 {
			h.key(0, ui.KeyBackspace)
		}
		h.tt.Frame()
		if h.a.editing == nil {
			t.Fatal("the edited reference went away")
		}
		h.key(0, ui.KeyEscape)
		h.a.zoomOut()
		h.tt.Frame()
		h.notShown("linked reference")
	})
}
