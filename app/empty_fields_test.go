package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

const shelfTag = "- Supertag fields\n  supertag-template:: true\n\t- Author:\n\t- Press:\n\t- Year:\n\t- Read:\n\t\t- type: checkbox\n"

// A page's empty fields fold into one row, reached and pressed by keys. A
// field that had a value stays when cleared, until the rows are folded again;
// none of it writes the file.
func TestEmptyFieldsFoldIntoOneRow(t *testing.T) {
	const notes = "#Book\nAuthor: old value\nPress:\nYear:\n\n- body\n"
	h := open(t, "pages/Dune.md", map[string]string{"pages/Dune.md": notes, "pages/Book.md": shelfTag})
	h.tt.Frame()
	h.shown("Author", "old value", "Read", "2 empty fields") // an unset checkbox draws its box
	h.notShown("Press", "Year")

	if err := h.tt.Click("2 empty fields"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	h.shown("Press", "Year", "Hide empty fields")
	h.key(0, ui.KeyEnter) // the row keeps the keyboard
	h.tt.Frame()
	h.shown("2 empty fields")
	h.notShown("Press")

	box, ok := h.tt.Find("old value")
	if !ok {
		t.Fatal("no Author value")
	}
	h.tt.ClickAt(box.X+4, box.Y+box.H/2)
	h.tt.Frame()
	if e := h.a.supertagEdit; e == nil || e.field != "Author" {
		t.Fatalf("not editing Author: %+v", e)
	}
	h.key(ui.Cmd, ui.KeyA)
	h.key(0, ui.KeyBackspace)
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.tt.Frame()
	h.shown("Author", "2 empty fields") // cleared, but still here
	h.unfold()
	h.click("Hide empty fields")
	h.tt.Frame()
	h.shown("3 empty fields")
	h.notShown("Author")
	h.flushAll()
	h.wantFileOf("pages/Dune.md", "#Book\nAuthor:\nPress:\nYear:\n\n- body\n")
}

// A table has no column for a field empty in every row, until asked; one
// that had a value stays when cleared.
func TestATableLeavesOutEmptyColumns(t *testing.T) {
	h := open(t, "pages/Notes.md", map[string]string{
		"pages/Notes.md": "- Dune #Book\n  - Author: old value\n  - Press:\n",
		"pages/Book.md":  shelfTag,
	})
	h.tt.SetSize(1280, 800)
	h.tt.Frame()
	h.openTagTable("Book")
	h.shown("Property Author", "Property Read", "2 empty fields")
	h.notShown("Property Press", "Property Year")

	h.unfold()
	h.shown("Property Press", "Property Year", "Hide empty fields")
	h.click("Hide empty fields")
	h.tt.Frame()
	h.notShown("Property Press")

	h.click("Edit Author")
	h.tt.Frame()
	h.key(ui.Cmd, ui.KeyA)
	h.key(0, ui.KeyBackspace)
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.tt.Frame()
	h.shown("Property Author", "2 empty fields")
	h.flushAll()
	h.wantFileOf("pages/Notes.md", "- Dune #Book\n  - Author:\n  - Press:\n")
}

// A journal day is found by the date its title shows.
func TestSearchShowsAJournalDayAsItsTitle(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{
		"pages/p.md":             "- body\n",
		"journals/2026_12_04.md": "- a day\n",
	})
	h.a.openPalette()
	h.tt.Frame()
	h.typeEach("2026")
	if h.a.pal == nil {
		t.Fatal("no palette")
	}
	h.shown("Dec 4, 2026")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if h.a.shown.date() != "2026-12-04" {
		t.Fatalf("Enter opened %q", h.a.shown.name)
	}
}
