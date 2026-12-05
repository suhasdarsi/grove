package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Review round 2 on cards and views: each test fails on f1c0c3e.

// cardsShow is whether result i is on the first line of cards in view
// (or the line under the group heading in view).
func (h *harness) cardsShow(i int) (bool, string) {
	first, last := h.a.cardList.Visible()
	lines := h.a.cardsLines
	k := first
	if k < len(lines) && lines[k].n == 0 {
		k++
	}
	if k >= len(lines) {
		return false, "past the end"
	}
	l := lines[k]
	return i >= l.start && i < l.start+l.n, fmt.Sprintf("lines %d–%d, first results %d+%d", first, last, l.start, l.n)
}

func TestGroupedListAndCardsKeepThePlace(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 120; i++ {
		fmt.Fprintf(&sb, "- Item %03d #topic\n\t- Owner: O%02d\n", i, i/8)
		if i/2%2 == 0 {
			sb.WriteString("\t- one\n\t- two\n\t- three\n")
		}
	}
	h := topicHarness(t, map[string]string{"pages/Notes.md": sb.String()}, 1100)
	h.a.setTagView("topic", tableView{Sort: columnTitle, Group: "Owner"})
	h.click("List view")
	h.tt.Frame()
	arr := func() *arrangement {
		return h.a.arrangement("topic", h.a.g.taggedBlocks("topic"), h.a.tagView("topic"))
	}
	for _, line := range []int{70, 30} { // the cards' first opening and a later one
		h.a.supertagNodes.ScrollTo(line, ui.Start)
		h.tt.Frame()
		h.tt.Frame()
		want := h.a.firstResultShown(arr(), false)
		h.click("Cards view")
		for i := 0; i < 10; i++ {
			h.tt.Frame()
		}
		if ok, where := h.cardsShow(want); !ok {
			t.Fatalf("from list line %d: result %d not in view; %s", line, want, where)
		}
		shown := h.a.firstResultShown(arr(), true)
		h.click("List view")
		h.tt.Frame()
		h.tt.Frame()
		if got := h.a.firstResultShown(arr(), false); got != shown {
			t.Fatalf("back in the list at %d, the cards showed %d", got, shown)
		}
	}
}

// A card with more fields than it shows counts the rest: no field goes
// missing without a word.
func TestCardsCountTheFieldsTheyDoNotShow(t *testing.T) {
	var def, vals strings.Builder
	def.WriteString("- Supertag fields\n  supertag-template:: true\n")
	for i := 0; i < 36; i++ {
		fmt.Fprintf(&def, "\t- Field %02d wide enough to fill:\n", i)
		fmt.Fprintf(&vals, "\t- Field %02d wide enough to fill: value %02d\n", i, i)
	}
	h := open(t, "pages/Notes.md", map[string]string{
		"pages/many.md":  def.String(),
		"pages/Notes.md": "- Packed #many\n" + vals.String(),
	})
	h.tt.SetSize(1200, 900)
	h.tt.Frame()
	h.openTagTable("many")
	h.click("Cards view")
	h.tt.Frame()
	h.tt.Frame()
	card, _ := h.cardOf("Packed")
	// Each field is about a line wide: two lines hold two, the count goes
	// on the second if it fits there, else in the second field's place.
	name := func(i int) string { return fmt.Sprintf("Field %02d wide enough to fill", i) }
	var shown []ui.Rect
	for i := 0; i < 36; i++ {
		if r, ok := h.tt.Find(fmt.Sprintf("%s: value %02d", name(i), i)); ok {
			shown = append(shown, r)
		}
	}
	if len(shown) == 0 || len(shown) > 2 {
		t.Fatalf("%d fields shown", len(shown))
	}
	more, ok := h.tt.Find(plural(36-len(shown), "more field"))
	if !ok {
		t.Fatal("the fields not shown are not counted")
	}
	for _, r := range append(shown, more) {
		if r.Y+r.H > card.Y+card.H+0.5 || r.X+r.W > card.X+card.W+0.5 {
			t.Fatalf("%v outside the card %v", r, card)
		}
	}
}

// A long field name in the Sort or Group control is cut: the controls
// stay out from under the definition pane.
func TestTagToolbarWithALongFieldName(t *testing.T) {
	long := strings.TrimSpace(strings.Repeat("Long name ", 12))
	h := open(t, "pages/Notes.md", map[string]string{
		"pages/topic.md": "- Supertag fields\n  supertag-template:: true\n\t- " + long + ":\n",
		"pages/Notes.md": "- One #topic\n\t- " + long + ": x\n",
	})
	h.a.settingsFile = t.TempDir() + "/settings.json"
	h.tt.SetSize(980, 800)
	h.tt.Frame()
	h.openTagTable("topic")
	h.a.setTagView("topic", tableView{Sort: long, Group: long, Cards: true})
	h.tt.Frame()
	h.click("Supertag options")
	h.chooseMenu("Edit definition")
	h.tt.Advance(time.Second)
	def, ok := h.tt.Find("Definition")
	if !ok {
		t.Fatal("no definition pane")
	}
	for _, name := range []string{"Sort by", "Group by", "List view", "Cards view", "New"} {
		n, ok := h.tt.Access(name)
		if !ok {
			t.Fatalf("no %q", name)
		}
		if n.Bounds.X+n.Bounds.W > def.X-paneGut+1 {
			t.Fatalf("%q at %v runs under the pane at %v", name, n.Bounds, def.X-paneGut)
		}
	}
}

// The tag's last use gone, its page left with no definition: the view
// leaves, as for a removed tag.
func TestATagWithOnlyAPlainPageLeavesItsView(t *testing.T) {
	h := open(t, "pages/Notes.md", map[string]string{
		"pages/Notes.md": "- Ship #gone\n",
		"pages/gone.md":  "- just notes\n",
	})
	h.tt.SetSize(1200, 800)
	h.tt.Frame()
	h.openTagTable("gone")
	os.WriteFile(filepath.Join(h.a.dir, "pages", "Notes.md"), []byte("- Ship\n"), 0o644)
	h.tt.Advance(2 * pollEvery)
	h.tt.Frame()
	h.tt.Frame()
	if h.a.supertagDetail || h.a.pageList != pagesAll {
		t.Fatal("still showing a tag nothing has")
	}
}
