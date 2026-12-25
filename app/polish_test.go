package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Dates are one format everywhere, a journal's title included (its page
// and file keep the graph's format): Dec 4, 2026, and with a time,
// Dec 7, 2026, 15:52.
func TestDatesShowInOneFormat(t *testing.T) {
	if got := shownDay("2026-12-04"); got != "Dec 4, 2026" {
		t.Fatalf("day %q", got)
	}
	if got := shownDay("soon"); got != "soon" {
		t.Fatalf("a non-date is as written: %q", got)
	}
	if got := shownTime(time.Date(2026, 12, 7, 15, 52, 0, 0, time.Local)); got != "Dec 7, 2026, 15:52" {
		t.Fatalf("time %q", got)
	}
}

// Grouping ties "Draft" and "draft" into one group.
func TestGroupingIgnoresCase(t *testing.T) {
	h := typedGraph(t) // Alpha: Draft, Gamma: draft
	h.openTagTable("Blog Post")
	h.click("Group by")
	h.chooseMenu("Status")
	if _, ok := h.tt.Access("Draft, 2"); !ok {
		t.Fatalf("Draft and draft are not one group; texts %q", h.tt.Texts())
	}
}

// A status in a table cell is a pill: Draft amber.
func TestTableStatusesArePills(t *testing.T) {
	h := typedGraph(t)
	h.openTagTable("Blog Post")
	r, ok := h.tt.Find("Draft")
	if !ok {
		t.Fatalf("no Draft; texts %q", h.tt.Texts())
	}
	img := h.tt.Image()
	c := img.RGBAAt(int(r.X)+2, int(r.Y+r.H/2))
	if c.R != 0xF6 || c.G != 0xEB || c.B != 0xD3 {
		t.Fatalf("Draft's pill is %v, want the amber #F6EBD3", c)
	}
}

// One colour per tag: the sidebar's #, the inline pill and the editor's
// ranges take the colour the tag's page names.
func TestATagHasOneColourEverywhere(t *testing.T) {
	h := open(t, "pages/Notes.md", map[string]string{
		"pages/Notes.md":     "- idea #Plan\n",
		"pages/Plan.md":      "color:: purple\n\n- the plan\n",
		"pages/Blog Post.md": "- Supertag fields\n  supertag-template:: true\n",
	})
	h.tt.Frame()
	th := h.a.th
	want := h.a.tagInk("Plan", th.text2)
	if want == th.text2 {
		t.Fatalf("the tag has no colour: %v", core.TagColor(h.a.g.find("Plan").doc, "Plan"))
	}
	if ink, _ := tagColors("Plan", th); ink != want {
		t.Fatalf("pill ink %v, sidebar %v", ink, want)
	}
	if ink, _ := tagColors("plan", th); ink != want {
		t.Fatalf("the name's case changes the colour: %v", ink)
	}
	for _, r := range restRuns("idea #Plan", th, nil) {
		if r.kind == tokTag && r.span.Color != want {
			t.Fatalf("inline pill %v, want %v", r.span.Color, want)
		}
	}
}

// Typing in the search finds real matches first: "Create page" closes
// the list, and the first match is the one chosen.
func TestSearchPutsCreatePageLast(t *testing.T) {
	h := searching(t)
	h.tt.Type("appl")
	h.tt.Frame()
	names := palNames(h)
	if got := names[len(names)-1]; got != "Create page appl" {
		t.Fatalf("items %q", names)
	}
	if it := h.a.pal.items[h.a.pal.chosen]; it.kind != palPage || !strings.Contains(strings.ToLower(it.name), "appl") {
		t.Fatalf("chosen %+v, want the first real match", it)
	}
}

// Trash names the folder a page came from, not its .recycle path; Delete
// is red and Restore neutral.
func TestTrashRowsNameTheirFolder(t *testing.T) {
	h := trashHarness(t)
	h.shown("From Pages")
	h.notShown("pages_x.md")
	if got := trashFolder(core.Recycled{From: "journals/2026_12_01.md"}); got != "From Journals" {
		t.Fatalf("journal: %q", got)
	}
	if got := trashFolder(core.Recycled{From: "pages/Work/Plan.md"}); got != "From Pages/Work" {
		t.Fatalf("folder: %q", got)
	}
}

// A page nothing mentions has no unlinked section: no caption over an
// empty rule. One that is mentioned shows its count, shut.
func TestUnlinkedReferencesHideWhenThereAreNone(t *testing.T) {
	h := open(t, "pages/Lonely.md", map[string]string{"pages/Lonely.md": "- alone\n", "pages/Other.md": "- nothing here\n"})
	h.notShown("Unlinked references", "0 unlinked references")
	h = open(t, "pages/Garden.md", map[string]string{"pages/Garden.md": "- beds\n", "pages/Other.md": "- the garden again\n"})
	h.shown("1 unlinked reference")
	h.notShown("the garden again") // shut until clicked
}

// A cancelled task is struck through in the secondary text colour, never
// the error red, in every theme.
func TestACanceledTaskIsMuted(t *testing.T) {
	for _, th := range []*theme{lightTheme, darkTheme} {
		for _, r := range restRuns("CANCELED call the plumber", th, nil) {
			if r.span.Text != "" && r.span.Color == th.canceledText {
				t.Fatalf("%q in canceledText", r.span.Text)
			}
		}
	}
}

// A page's empty field folds into a row; opened, it shows a faint "Empty"
// beside its name.
func TestAnEmptyFieldSaysEmpty(t *testing.T) {
	h := open(t, "pages/Post.md", map[string]string{
		"pages/Blog Post.md": "- Supertag fields\n  supertag-template:: true\n\t- Status: Draft\n\t- Published:\n",
		"pages/Post.md":      "#[[Blog Post]]\nStatus: Draft\nPublished:\n\n- body\n",
	})
	h.shown("1 empty field")
	h.notShown("Published", "Empty")
	h.unfold()
	h.shown("Published", "Empty", "Hide empty fields")
}

// A date in a table cell is in the secondary text colour, as Dec 4,
// 2026: not the link colour, which reads as a link.
func TestCellDatesAreSecondaryText(t *testing.T) {
	h := typedGraph(t)
	runs := h.a.cellRuns(core.Field{Name: "Published", Type: core.TypeDate}, "2026-12-04")
	if len(runs) != 1 || runs[0].span.Text != "Dec 4, 2026" || runs[0].span.Color != h.a.th.text2 {
		t.Fatalf("runs %+v", runs)
	}
}

// Light mode is the cream paper on every screen, not the greige.
func TestLightModeIsCream(t *testing.T) {
	if lightTheme.surface != ui.Hex("#F9F6F0") || lightTheme.background != ui.Hex("#F1ECE2") {
		t.Fatalf("surface %v, window %v", lightTheme.surface, lightTheme.background)
	}
}
