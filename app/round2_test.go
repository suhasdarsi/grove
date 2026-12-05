package main

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Round 2 of the types review: T2's remainder, R2-1's notice, R2-6.

// T2: Enter on an untouched choice keeps it as written, even when it is
// an option in another spelling.
func TestEnterKeepsAnUntouchedChoiceAsWritten(t *testing.T) {
	listByDefault(t) // a test of the list
	h := open(t, "journals/2026_12_01.md", map[string]string{
		"pages/Blog Post.md":     typedBlogDef,
		"journals/2026_12_01.md": "- Gamma #[[Blog Post]]\n\t- Status: dRaFt \n",
	})
	h.tt.SetSize(1300, 760)
	h.tt.Frame()
	h.openTagTable("Blog Post")
	journal := h.fileOf("journals/2026_12_01.md")
	h.click("dRaFt")
	h.tt.Frame()
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("journals/2026_12_01.md"); got != journal {
		t.Fatalf("Enter on an untouched value wrote %q", got)
	}
}

// R2-1: a rename that fails after writing notes says what it wrote.
func TestRenameNoticeOnAFailureListsWhatWasWritten(t *testing.T) {
	res := core.OptionRename{Written: []core.OptionFile{{File: "pages/A.md", Values: 2}}, Values: 2}
	want := `Could not rename the option: disk full. Written: pages/A.md (2 values).`
	if got := renameNotice("Draft", "Open", res, errors.New("disk full")); got != want {
		t.Fatalf("%s", got)
	}
}

// R2-6: a value its type doesn't take shows as written, brackets and
// all; so does a choice whose options tell Draft from [[Draft]].
func TestCellsShowWhatTheirTypeDoesntReadAsWritten(t *testing.T) {
	h := sortGraph(t, nil)
	date := h.a.fieldDefOf("Blog Post", "Published")
	if got := plainRuns(h.a.cellRuns(date, "[[not a date]]")); got != "[[not a date]]" {
		t.Fatalf("an invalid date shows as %q", got)
	}
	choice := core.Field{Name: "Status", Type: core.TypeChoice, Options: []string{"Draft", "[[Draft]]"}}
	if a, b := plainRuns(h.a.cellRuns(choice, "[[Draft]]")), plainRuns(h.a.cellRuns(choice, "Draft")); a != "[[Draft]]" || b != "Draft" {
		t.Fatalf("the two options show as %q and %q", a, b)
	}
	text := core.Field{Name: "Author"}
	if got := plainRuns(h.a.cellRuns(text, "[[Toni Morrison]]")); got != "Toni Morrison" {
		t.Fatalf("a link in a text cell: %q", got)
	}
}
