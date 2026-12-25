package main

import (
	"regexp"
	"testing"

	"github.com/egoist/mygo/ui"
)

const pickShelf = "- Dune saga #Book\n  - Press:\n  - Status:\n- plain\n"

func pickGraph(t *testing.T) *harness {
	t.Helper()
	return open(t, "pages/Notes.md", map[string]string{
		"pages/Notes.md":    "- start\n",
		"pages/Shelf.md":    pickShelf,
		"pages/Book.md":     bookType,
		"pages/Duneside.md": "- a page\n",
	})
}

// [[ completes in a field's editor, a block's and a page's.
func TestLinksCompleteInFieldEditors(t *testing.T) {
	phones(t, func(t *testing.T, size func(*harness)) {
		h := open(t, "pages/P.md", map[string]string{
			"pages/P.md":        "#Book\nPress:\n\n- body\n",
			"pages/Book.md":     bookType,
			"pages/Duneside.md": "- a page\n",
		})
		size(h)
		h.unfold()
		h.click("Empty")
		h.tt.Frame()
		h.typeEach("by [[Dunes")
		h.shown("Duneside")
		h.key(0, ui.KeyEnter) // takes the page, and keeps editing
		h.tt.Frame()
		h.tt.Type(" press")
		h.key(0, ui.KeyEnter)
		h.tt.Frame()
		h.tt.Frame()
		h.wantFile("#Book\nPress: by [[Duneside]] press\n\n- body\n")
	})
}

// @ picks a page or a tagged block: a block becomes a reference and gets
// an id. An email's @ picks nothing.
func TestAtPicksAPageOrATaggedBlock(t *testing.T) {
	phones(t, func(t *testing.T, size func(*harness)) {
		h := pickGraph(t)
		size(h)
		h.editAt("start", len("start"))
		h.typeEach(" me@dune")
		if h.a.ac != nil {
			t.Fatal("an email opened the picker")
		}
		h.typeEach(" @dunes")
		h.shown("Duneside")
		h.key(0, ui.KeyEnter)
		h.tt.Frame()
		h.typeEach(" and @dune sa")
		h.shown("Dune saga")
		h.key(0, ui.KeyEnter)
		h.tt.Frame()
		h.key(0, ui.KeyEscape)
		h.tt.Frame()
		h.flushAll()
		id := regexp.MustCompile(`id:: ([0-9a-f-]{36})`).FindStringSubmatch(h.fileOf("pages/Shelf.md"))
		if id == nil {
			t.Fatalf("no id: %q", h.fileOf("pages/Shelf.md"))
		}
		h.wantFileOf("pages/Shelf.md", "- Dune saga #Book\n  id:: "+id[1]+"\n  - Press:\n  - Status:\n- plain\n")
		h.wantFile("- start me@dune [[Duneside]] and ((" + id[1] + "))\n")
	})
}

// @ works in a field's editor too.
func TestAtWorksInFieldEditors(t *testing.T) {
	h := pickGraph(t)
	h.tt.Frame()
	h.openTagTable("Book")
	h.unfold()
	h.click("Edit Press")
	h.tt.Frame()
	h.typeEach("@dunes")
	h.shown("Duneside")
	h.key(0, ui.KeyEnter)
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.tt.Frame()
	h.wantFileOf("pages/Shelf.md", "- Dune saga #Book\n  - Press: [[Duneside]]\n  - Status:\n- plain\n")
}

// A space typed after the name keeps the @ list only while a name goes on
// from it: else Enter is a new line. Names with spaces are found.
func TestASpaceAfterAnAtNameClosesItsList(t *testing.T) {
	h := pickGraph(t)
	h.tt.Frame()
	h.editAt("start", len("start"))
	h.typeEach(" @dune ")
	h.shown("Dune saga")
	h.typeEach("sa")
	h.shown("Dune saga")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.typeEach(" @book ")
	h.notShown("Dune saga")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.typeEach("next")
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	h.flushAll()
	got := h.fileOf("pages/Notes.md")
	if !regexp.MustCompile(`^- start \(\([0-9a-f-]{36}\)\) @book ?\n- next\n$`).MatchString(got) {
		t.Fatalf("%q", got)
	}
}
