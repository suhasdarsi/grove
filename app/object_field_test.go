package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

const dune = "- Dune #Book\n  - Press:\n  - Status: read\n  - \n"

func fieldHarness(t *testing.T, notes string) *harness {
	t.Helper()
	h := open(t, "pages/Notes.md", map[string]string{"pages/Notes.md": notes, "pages/Book.md": bookType})
	h.tt.Frame()
	return h
}

// emptyChild edits the empty child at the end of notes.
func (h *harness) emptyChild() {
	h.t.Helper()
	kids := h.a.cur.doc.Blocks[0].Children
	b := kids[len(kids)-1]
	if b.Content != "" {
		h.t.Fatalf("the last child is %q", b.Content)
	}
	h.a.edit(b, 0)
	h.tt.Frame()
}

// A > on an empty child of a typed block lists the type's fields, and a
// new one, which the definition gets too. It is one step of undo.
func TestGreaterThanAddsAField(t *testing.T) {
	phones(t, func(t *testing.T, size func(*harness)) {
		h := fieldHarness(t, dune)
		size(h)
		h.emptyChild()
		h.typeEach(">")
		h.shown("Press")
		h.typeEach("Year")
		h.shown("New field Year on #Book")
		h.key(0, ui.KeyEnter)
		h.tt.Frame()
		h.typeEach("1965")
		h.tt.Frame()
		h.flushAll()
		h.wantFileOf("pages/Notes.md", "- Dune #Book\n  - Press:\n  - Status: read\n  - Year: 1965\n")
		if got := h.fileOf("pages/Book.md"); !strings.Contains(got, "Year:") {
			t.Fatalf("the definition has no Year:\n%s", got)
		}
		h.a.undoStep() // the value typed
		h.a.undoStep() // the field, in the note and in the type
		h.tt.Frame()
		h.flushAll()
		h.wantFileOf("pages/Notes.md", "- Dune #Book\n  - Press:\n  - Status: read\n  - >Year\n")
		h.wantFileOf("pages/Book.md", bookType)
		h.a.redoStep()
		h.flushAll()
		if got := h.fileOf("pages/Book.md"); !strings.Contains(got, "Year:") {
			t.Fatalf("redo did not put the field back:\n%s", got)
		}
	})
}

// A field the block has a line for takes the caret there; one it has none
// for gets its line.
func TestGreaterThanOffersTheTypesFields(t *testing.T) {
	h := fieldHarness(t, "- Dune #Book\n  - Status: read\n  - \n")
	h.emptyChild()
	h.typeEach(">Pre")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.flushAll()
	h.wantFileOf("pages/Notes.md", "- Dune #Book\n  - Status: read\n  - Press: \n")
	h.wantFileOf("pages/Book.md", bookType)

	h = fieldHarness(t, dune)
	h.emptyChild()
	h.typeEach(">Stat")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if e := h.a.editing; e == nil || e.Content != "Status: read" {
		t.Fatalf("not on the Status line: %v", e)
	}
	h.flushAll()
	h.wantFileOf("pages/Notes.md", "- Dune #Book\n  - Press:\n  - Status: read\n")
}

// A space after the > or Escape leaves a quote; a > elsewhere is only text.
func TestGreaterThanStaysAQuote(t *testing.T) {
	phones(t, func(t *testing.T, size func(*harness)) {
		for _, tc := range []struct {
			typed string
			esc   bool
			want  string
		}{{"> said", false, "> said"}, {">", true, ">said"}} {
			h := fieldHarness(t, dune)
			size(h)
			h.emptyChild()
			h.typeEach(tc.typed)
			if tc.esc {
				h.key(0, ui.KeyEscape)
				h.tt.Frame()
				h.typeEach("said")
			}
			h.notShown("New field said on #Book")
			h.key(0, ui.KeyEnter)
			h.tt.Frame()
			h.flushAll()
			if got := h.fileOf("pages/Notes.md"); !strings.Contains(got, "- "+tc.want+"\n") {
				t.Fatalf("typed %q: the file is %q", tc.typed, got)
			}
			h.wantFileOf("pages/Book.md", bookType)
		}
	})
	h := fieldHarness(t, "- plain #Nothing\n  - \n")
	h.emptyChild()
	h.typeEach(">Year")
	h.notShown("New field Year on #Nothing")
}

// A definition changed outside is read before a field is added to it, and
// undo does not take the outside change back.
func TestGreaterThanWithTheTypeChangedOutside(t *testing.T) {
	h := fieldHarness(t, dune)
	h.emptyChild()
	h.typeEach(">Year")
	changed := strings.Replace(bookType, "Press", "Publisher", 1)
	h.outside("pages/Book.md", changed)
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.flushAll()
	got := h.fileOf("pages/Book.md")
	if !strings.Contains(got, "Publisher") || !strings.Contains(got, "Year:") {
		t.Fatalf("the definition is\n%s", got)
	}
	h.outside("pages/Book.md", got+"- added by hand\n")
	h.a.undoStep()
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/Book.md"); !strings.Contains(got, "added by hand") {
		t.Fatalf("undo took the outside change back:\n%s", got)
	}
}
