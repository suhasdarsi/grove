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
		"pages/Ace.md":   "- the publisher\n",
		"pages/Book.md":  bookType,
		"pages/Notes.md": notes,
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

// A link or a search result for a page holding only a type's definition
// opens the type's table; a page with its own text opens as a page.
func TestADefinitionPageOpensAsItsTable(t *testing.T) {
	h := open(t, "pages/Notes.md", map[string]string{
		"pages/Notes.md": "- see [[Book]] and [[Film]]\n",
		"pages/Book.md":  bookType,
		"pages/Film.md":  "- what I watch\n" + filmType,
	})
	for _, tc := range []struct {
		page  string
		table bool
	}{{"Book", true}, {"Film", false}} {
		check := func(how string) {
			t.Helper()
			h.tt.Frame()
			h.tt.Frame()
			if h.a.shown.name != tc.page || h.a.supertagDetail != tc.table {
				t.Fatalf("%s: showing %q, table %v; want %q, table %v", how, h.a.shown.name, h.a.supertagDetail, tc.page, tc.table)
			}
		}
		h.a.navigate(place{p: h.a.g.page("Notes")})
		h.a.follow(nil, tc.page, tokLink)
		h.tt.Frame()
		check("a link")
		h.a.navigate(place{p: h.a.g.page("Notes")})
		h.a.openChoice(palItem{kind: palPage, name: tc.page}, false)
		check("a search result")
	}
}

// The tag view's menu renames the tag and comes back to its table.
func TestRenameFromTheTagView(t *testing.T) {
	h := open(t, "pages/Notes.md", map[string]string{"pages/Notes.md": "- Dune #Book\n", "pages/Book.md": bookType})
	h.a.navigate(h.a.supertagPlace("Book"))
	h.tt.Frame()
	h.click("Supertag options")
	h.chooseMenu("Rename…")
	h.tt.Frame()
	h.key(ui.Cmd, ui.KeyA)
	h.tt.Type("Novel")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.flushAll()
	if h.a.shown.name != "Novel" || !h.a.supertagDetail {
		t.Fatalf("showing %q, table %v", h.a.shown.name, h.a.supertagDetail)
	}
	h.wantFileOf("pages/Notes.md", "- Dune #Novel\n")
}
