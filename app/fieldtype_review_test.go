package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

// T2: Enter writes an option only when the user picked or typed one.
func TestEnterOnAnUntouchedChoiceWritesNothing(t *testing.T) {
	listByDefault(t) // a test of the list
	h := open(t, "journals/2026_12_01.md", map[string]string{
		"pages/Blog Post.md":     typedBlogDef,
		"journals/2026_12_01.md": "- Gamma #[[Blog Post]]\n\t- Status: bogus\n",
	})
	h.tt.SetSize(1300, 760)
	h.tt.Frame()
	h.openTagTable("Blog Post")
	journal := h.fileOf("journals/2026_12_01.md")
	h.click("bogus")
	h.tt.Frame()
	h.shown("Draft", "In review", "Published")
	for _, o := range []string{"Draft", "In review", "Published"} {
		if n, ok := h.tt.AccessByRole(ui.RoleOption, o); !ok || n.Checked {
			t.Fatalf("%s is highlighted for a value that is none of them", o)
		}
	}
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("journals/2026_12_01.md"); got != journal {
		t.Fatalf("Enter on an untouched value wrote %q", got)
	}
	// An arrow is a pick: Enter takes it.
	h.click("bogus")
	h.tt.Frame()
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("journals/2026_12_01.md"); !strings.Contains(got, "\t- Status: Draft\n") {
		t.Fatalf("the arrow's option: %q", got)
	}
}

// T6: the notice says what was written and what was not.
func TestRenameNoticeSaysWhatWasWritten(t *testing.T) {
	res := core.OptionRename{ // stopped at B: A, written, went back
		RolledBack: []core.OptionFile{{File: "pages/A.md", Values: 1}},
		NotWritten: []core.OptionFile{{File: "pages/B.md", Values: 1, Error: "it changed since it was read"},
			{File: "pages/Tag.md", Error: "not every note was written, so the definition keeps the old option"}},
	}
	want := `Nothing was renamed; the definition still lists "Draft". Not written: pages/B.md (it changed since it was read). Not written: pages/Tag.md (not every note was written, so the definition keeps the old option). Put back as they were: pages/A.md.`
	if got := renameNotice("Draft", "Open", res, nil); got != want {
		t.Fatalf("%s", got)
	}
}

// S6: a query's sort, written by its heading, changes only that line.
func TestQuerySortEditKeepsTheOtherLinesEndings(t *testing.T) {
	const posts = "- #[[Blog Post]] | Status = draft\r\n  note:: kept\n- other\n"
	h := sortGraph(t, map[string]string{"pages/Posts.md": posts})
	h.a.navigate(place{p: h.a.g.find("Posts")})
	h.tt.Frame()
	h.tt.Frame()
	h.click("Sort by Words")
	h.tt.Frame()
	h.flushAll()
	if got, want := h.fileOf("pages/Posts.md"), strings.Replace(posts, "draft\r\n", "draft | sort Words asc\r\n", 1); got != want &&
		got != strings.Replace(posts, "draft\r\n", "draft | sort Words\r\n", 1) {
		t.Fatalf("%q", got)
	}
}
