package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A cell at rest shows a date as its day's journal title, in the link
// colour, in one form whatever the note wrote, in full; links lose their
// brackets whatever the setting. The notes keep their text, and the
// editor shows it as written.
func TestCellsShowDatesAndLinksWithoutBrackets(t *testing.T) {
	h := sortGraph(t, map[string]string{
		"pages/Book.md":    "- Supertag fields\n  supertag-template:: true\n\t- Author:\n",
		"pages/Beloved.md": "#Book\nAuthor: [[Toni Morrison]]\n\n- body\n",
	})
	h.a.prefs.ShowBrackets = true // "Show link brackets" on: cells still leave them out
	journal := h.fileOf("journals/2026_12_01.md")
	h.openTagTable("Blog Post")
	h.shown("Dec 5, 2025", "Jan 1, 2026", "Jan 5, 2026", "Feb 1, 2026")
	h.notShown("[[Dec 5, 2025", "Dec 5th, 2025", "[[2026-01-01", "2026-02-01", "2026-01-05")
	// In full: the column is as wide as the date's own text.
	for _, s := range []string{"Dec 5, 2025", "Feb 1, 2026"} {
		r, _ := h.tt.Find(s)
		l := ui.ShapeRichText([]ui.Span{{Text: s}}, fontIn(uiFace, tsUI.size, tsUI.weight), 0)
		if w, _ := l.Size(); r.W+0.5 < w {
			t.Fatalf("%q is cut off: %v < %v", s, r.W, w)
		}
	}
	def := h.a.fieldDefOf("Blog Post", "Published")
	for _, v := range []string{"2026-02-01", "[[2026-02-01]]", "[[Feb 1st, 2026]]"} {
		runs := h.a.cellRuns(def, v)
		if len(runs) != 1 || runs[0].span.Text != "Feb 1, 2026" || runs[0].span.Color != h.a.th.text2 {
			t.Fatalf("%q shows as %+v", v, runs)
		}
	}
	if got := plainRuns(h.a.cellRuns(def, "soon")); got != "soon" {
		t.Fatalf("a value that is no date shows as written: %q", got)
	}

	// A link in a text cell: no brackets at rest, as written in the editor.
	h.openTagTable("Book")
	h.shown("Toni Morrison")
	h.notShown("[[Toni")
	cell, _ := h.tt.Access("Edit Author") // beside the link, which a click follows
	h.tt.ClickAt(cell.Bounds.X+cell.Bounds.W-8, cell.Bounds.Y+cell.Bounds.H/2)
	h.tt.Frame()
	if e := h.a.supertagEdit; e == nil || e.text != "[[Toni Morrison]]" {
		t.Fatalf("the editor shows %+v", e)
	}
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	h.flushAll()
	if h.fileOf("journals/2026_12_01.md") != journal || h.fileOf("pages/Beloved.md") != "#Book\nAuthor: [[Toni Morrison]]\n\n- body\n" {
		t.Fatal("showing a value changed a note")
	}
}
