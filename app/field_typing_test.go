package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A field's editor opens with its value selected: brackets typed there
// replace it, one bracket adds nothing, and [[ and (( are closed.
func TestTypingInAFieldReplacesItsValue(t *testing.T) {
	const (
		page   = "#Book\nPress:%s\nStatus: read\n\n- body\n"
		block  = "- Dune #Book\n  - Press:%s\n  - Status: read\n"
		query  = "- #Book | Status = read\n" + block
		noLine = "- Dune #Book\n  - Status: read\n"
	)
	table := func(h *harness) { h.a.navigate(h.a.supertagPlace("Book")) }
	zoom := func(h *harness) { h.a.zoomTo(h.a.shown.doc.Blocks[0]) }
	for _, at := range []struct {
		name, notes   string
		show          func(*harness)
		filled, empty string // what is clicked to edit Press
	}{
		{"page header", page, nil, "old value", "Empty"},
		{"table cell", block, table, "Edit Press", "Edit Press"},
		{"query cell", query, nil, "Press of Dune", "Press of Dune"},
		{"block row", noLine, nil, "", "Set Press"},
		{"zoomed block", block, zoom, "old value", "Empty"},
		{"zoomed block row", noLine, zoom, "", "Set Press"},
	} {
		for _, typed := range []string{"[[Page]]", "(415) 555-0100", "[draft] two", "((note"} {
			for _, filled := range []bool{true, false} {
				label := pick(filled, at.filled, at.empty)
				if label == "" { // a row with no line has no value yet
					continue
				}
				t.Run(at.name+" "+typed+pick(filled, " over a value", " into empty"), func(t *testing.T) {
					value := pick(filled, " old value", "")
					notes := strings.Replace(at.notes, "%s", value, 1)
					h := open(t, "pages/Notes.md", map[string]string{"pages/Notes.md": notes, "pages/Book.md": bookType})
					h.tt.Frame()
					if at.show != nil {
						at.show(h)
						h.tt.Frame()
						h.tt.Frame()
					}
					h.unfold()
					h.click(label)
					h.tt.Frame()
					h.tt.Frame()
					if e := h.a.supertagEdit; e == nil || e.field != "Press" {
						t.Fatalf("not editing Press: %q", h.tt.Texts())
					}
					h.typeEach(typed)
					h.key(0, ui.KeyEnter)
					h.tt.Frame()
					h.tt.Frame()
					h.flushAll()
					saved := typed + pick(typed == "((note", "))", "") // closed for it
					want := strings.Replace(at.notes, "%s", " "+saved, 1)
					if at.notes == noLine {
						want = noLine + "  - Press: " + saved + "\n"
					}
					h.wantFileOf("pages/Notes.md", want)
				})
			}
		}
	}
}

// Over part of a field's value too.
func TestABracketReplacesASelectionInAField(t *testing.T) {
	h := open(t, "pages/Notes.md", map[string]string{"pages/Notes.md": "#Book\nPress: old value\n\n- body\n", "pages/Book.md": bookType})
	h.tt.Frame()
	h.click("old value")
	h.tt.Frame()
	h.tt.Frame()
	h.key(0, ui.KeyRight)
	for range len("value") {
		h.key(ui.Shift, ui.KeyLeft)
	}
	h.typeEach("(x")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.tt.Frame()
	h.flushAll()
	h.wantFileOf("pages/Notes.md", "#Book\nPress: old (x\n\n- body\n")
}
