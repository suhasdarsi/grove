package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

const (
	bookType = "- Supertag fields\n  supertag-template:: true\n\t- Press:\n\t- Status: To read\n\t- Agenda\n\t\t- open questions\n"
	filmType = "- Supertag fields\n  supertag-template:: true\n\t- Studio:\n\t- Status:\n"
	shelf    = "- Dune #Book\n  - Press: Ace\n  - my note\n- Ubik #Book\n- plain\n"
)

func booksGraph(t *testing.T, journal string) *harness {
	t.Helper()
	return open(t, "pages/Shelf.md", map[string]string{
		"pages/Shelf.md": journal,
		"pages/Book.md":  bookType,
		"pages/Film.md":  filmType,
	})
}

// outside writes rel behind Grove's back and has it read again.
func (h *harness) outside(rel, content string) {
	h.t.Helper()
	h.flushAll()
	if err := os.WriteFile(filepath.Join(h.a.dir, filepath.FromSlash(rel)), []byte(content), 0o644); err != nil {
		h.t.Fatal(err)
	}
	h.tt.Advance(time.Second)
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	h.tt.Frame()
}

// phones runs test at the desktop size and at a phone's.
func phones(t *testing.T, test func(t *testing.T, size func(*harness))) {
	t.Run("desktop", func(t *testing.T) { test(t, func(h *harness) { h.tt.Frame() }) })
	t.Run("phone", func(t *testing.T) {
		test(t, func(h *harness) {
			h.tt.SetSize(390, 844)
			h.tt.Frame()
			h.tt.Frame()
		})
	})
}

// A field a tagged block has no line for is an empty row; filling it
// writes that one line, and undo takes it out again.
func TestAFieldWithNoLineIsAnEmptyRowUntilFilled(t *testing.T) {
	phones(t, func(t *testing.T, size func(*harness)) {
		h := booksGraph(t, shelf)
		size(h)
		h.shown("Set Status", "Set Press") // Dune lacks Status, Ubik both
		h.wantFile(shelf)

		h.click("Set Status") // Dune's: the first
		h.tt.Frame()
		h.tt.Type("Read")
		h.key(0, ui.KeyEnter)
		h.tt.Frame()
		h.tt.Frame()
		filled := "- Dune #Book\n  - Press: Ace\n  - Status: Read\n  - my note\n- Ubik #Book\n- plain\n"
		h.wantFile(filled) // only Dune's one line, among its fields
		h.a.undoStep()
		h.tt.Frame()
		h.wantFile(shelf)
		h.shown("Set Status")
		h.a.redoStep()
		h.tt.Frame()
		h.wantFile(filled)

		// An outside edit that writes the other block's field: the row is
		// the line now, and nothing is written over it.
		out := "- Dune #Book\n  - Press: Ace\n  - Status: Read\n  - my note\n- Ubik #Book\n  - Press: Tor\n- plain\n"
		h.outside("pages/Shelf.md", out)
		h.shown("Tor", "Set Status")
		h.wantFile(out)
	})
}

// A field added to a type later shows on every instance, zoomed too, and
// writes nothing; the block folds as any other.
func TestAFieldAddedLaterShowsOnEveryInstance(t *testing.T) {
	phones(t, func(t *testing.T, size func(*harness)) {
		h := booksGraph(t, shelf)
		size(h)
		h.notShown("Rating")
		h.outside("pages/Book.md", bookType+"\t- Rating:\n")
		h.shown("Set Rating")
		h.wantFile(shelf)
		h.a.zoomTo(h.a.shown.doc.Blocks[1])
		h.tt.Frame()
		h.shown("Set Press", "Set Status", "Set Rating")
		h.click("Set Rating")
		h.tt.Frame()
		h.tt.Type("5")
		h.key(0, ui.KeyEnter)
		h.tt.Frame()
		h.tt.Frame()
		h.wantFile("- Dune #Book\n  - Press: Ace\n  - my note\n- Ubik #Book\n  - Rating: 5\n- plain\n")
		h.a.zoomOut()
		h.tt.Frame()
		// A leaf with only empty rows folds too, which the file records.
		h.a.undoStep()
		h.tt.Frame()
		ubik := h.a.shown.doc.Blocks[1]
		h.a.toggleLater(h.a.shown, ubik, h.a.now, true)
		h.tt.Advance(time.Second)
		h.wantFile("- Dune #Book\n  - Press: Ace\n  - my note\n- Ubik #Book\n  collapsed:: true\n- plain\n")
	})
}

// Typing a tag writes all its fields and starter content on that block
// alone; Enter then goes to the next block, and undo takes it all out.
func TestTaggingABlockWritesItsFieldsAndStarter(t *testing.T) {
	h := booksGraph(t, shelf)
	h.tt.Frame()
	h.editAt("plain", len("plain"))
	h.typeEach(" #Book")
	h.key(0, ui.KeyEnter) // takes the suggestion
	h.tt.Frame()
	h.key(0, ui.KeyEnter)
	h.tt.Type("next")
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	tagged := "- Dune #Book\n  - Press: Ace\n  - my note\n- Ubik #Book\n- plain #Book\n  - Press:\n  - Status: To read\n  - Agenda\n    - open questions\n"
	h.wantFile(tagged + "- next\n")
	for h.fileOf("pages/Shelf.md") != shelf && len(h.a.undo) > 0 {
		h.a.undoStep()
		h.tt.Frame()
		h.flushAll()
	}
	h.wantFile(shelf)
}

// A block with two types: taking either tag out of the text leaves the
// other's fields as fields, and every line where it was.
func TestABlockOfTwoTypes(t *testing.T) {
	const both = "- Dune #Book #Film\n  - Press: Ace\n  - Studio: Legendary\n  - Status: Seen\n  - Agenda\n"
	h := booksGraph(t, both)
	h.tt.Frame()
	h.shown("Ace", "Legendary", "Seen")
	h.notShown("Set ")
	h.editAt("Dune #Book #Film", len("Dune #Book"))
	for range len(" #Book") {
		h.key(0, ui.KeyBackspace)
	}
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	h.wantFile("- Dune #Film\n  - Press: Ace\n  - Studio: Legendary\n  - Status: Seen\n  - Agenda\n")
	h.shown("Press: Ace", "Legendary", "Seen") // Press is text now
}

// Removing either of a page's types, the first included, keeps the other's
// fields; adding it back finds its values.
func TestAPageOfTwoTypes(t *testing.T) {
	const two = "#Book #Film\nPress: Ace\nStudio: Legendary\nStatus: Seen\n\n- body\n"
	h := booksGraph(t, two)
	h.tt.Frame()
	p := h.a.shown
	h.a.removePageTag(&h.a.note, p, "Book")
	h.tt.Frame()
	h.wantFile("#Film\nStudio: Legendary\nStatus: Seen\nPress: Ace\n\n- body\n")
	h.shown("Legendary", "Seen", "Press: Ace")
	h.a.addPageTag(p, "Book")
	h.tt.Frame()
	h.wantFile("#Film #Book\nStudio: Legendary\nStatus: Seen\nPress: Ace\n\n- body\n- Agenda\n\t- open questions\n")
	// Each change was one step.
	h.a.undoStep()
	h.tt.Frame()
	h.wantFile("#Film\nStudio: Legendary\nStatus: Seen\nPress: Ace\n\n- body\n")
	h.a.undoStep()
	h.tt.Frame()
	h.wantFile(two)
}

// A type taken off, its values changed outside, and put back: the values
// read are the ones kept, and the starter content is the definition's as
// it is now.
func TestAPageTypeAfterOutsideChanges(t *testing.T) {
	h := booksGraph(t, "#Book #Film\nPress: Ace\nStudio: Legendary\n\n- body\n")
	h.tt.Frame()
	p := h.a.shown
	h.a.removePageTag(&h.a.note, p, "Book")
	h.tt.Frame()
	h.outside("pages/Shelf.md", "#Film\nStudio: Legendary\nPress: Tor\n\n- body\n")
	h.outside("pages/Book.md", strings.Replace(bookType, "Agenda", "Outline", 1))
	h.a.addPageTag(p, "Book")
	h.tt.Frame()
	h.wantFile("#Film #Book\nStudio: Legendary\nPress: Tor\nStatus: To read\n\n- body\n- Outline\n\t- open questions\n")
	h.a.undoStep()
	h.tt.Frame()
	h.wantFile("#Film\nStudio: Legendary\nPress: Tor\n\n- body\n")
}

// The definition's pane opens the definition, where starter content is
// written; a tag typed afterwards copies it.
func TestEditStarterContent(t *testing.T) {
	h := booksGraph(t, shelf)
	h.tt.SetSize(1200, 1200)
	h.a.openSupertagDefinition(h.a.g.page("Book"))
	h.tt.Frame()
	h.tt.Frame()
	h.tt.Advance(time.Second) // the sidebar slides in
	h.click("Edit starter content")
	h.tt.Frame()
	h.tt.Frame()
	if h.a.shown.name != "Book" || h.a.zoom == nil || !core.IsTemplate(h.a.zoom) {
		t.Fatalf("showing %q, zoomed on %v", h.a.shown.name, h.a.zoom)
	}
}

// New on a type's table makes a page with the type's fields, their
// defaults and its starter content.
func TestNewMakesAnObjectOfTheType(t *testing.T) {
	h := booksGraph(t, shelf)
	h.tt.Frame()
	h.openTagTable("Book")
	h.click("New")
	h.tt.Frame()
	h.tt.Type("Persuasion")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.tt.Frame()
	h.showing("Persuasion")
	h.wantFileOf("pages/Persuasion.md", "#Book\nPress:\nStatus: To read\n\n- Agenda\n\t- open questions\n")
	h.wantFileOf("pages/Shelf.md", shelf)
}

// A field added to the type outside appears as an empty row, with nothing
// written; the block changed outside keeps what was written there.
func TestEmptyRowsFollowOutsideChanges(t *testing.T) {
	h := booksGraph(t, shelf)
	h.tt.Frame()
	h.notShown("Set Year")
	h.outside("pages/Book.md", strings.Replace(bookType, "\t- Press:\n", "\t- Press:\n\t- Year:\n", 1))
	h.shown("Set Year")
	h.wantFile(shelf)
	filled := strings.Replace(shelf, "  - my note\n", "  - my note\n  - Year: 1965\n", 1)
	h.outside("pages/Shelf.md", filled)
	h.shown("1965")
	h.wantFile(filled)
}
