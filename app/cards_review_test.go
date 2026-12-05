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

// Review findings on cards and the views: each test fails on 73d29c0.

func topicHarness(t *testing.T, files map[string]string, w int) *harness {
	t.Helper()
	files["pages/topic.md"] = "- Supertag fields\n  supertag-template:: true\n\t- Owner:\n\t- Done:\n\t\t- type: checkbox\n" +
		"\t- Kind:\n\t\t- type: choice\n\t\t- options: Short, " + longOption + "\n"
	h := open(t, "pages/Notes.md", files)
	h.a.clock = func() time.Time { return time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local) }
	h.a.settingsFile = filepath.Join(t.TempDir(), "settings.json")
	h.tt.SetSize(w, 900)
	h.tt.Frame()
	h.openTagTable("topic")
	h.click("Cards view")
	h.tt.Frame()
	h.tt.Frame()
	return h
}

var longOption = strings.Repeat("z", 100)

func TestCardsDoNotWrite(t *testing.T) {
	src := "- TODO Task #topic\n"
	h := topicHarness(t, map[string]string{"pages/Notes.md": src}, 1300)
	card, _ := h.cardOf("Task")
	h.tt.ClickAt(card.X+cardPad+16+6+12, card.Y+cardPad+11) // the task box, after the tag's icon
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/Notes.md"); got != src {
		t.Fatalf("a card wrote %q", got)
	}
}

func TestCardPreviewRules(t *testing.T) {
	long := strings.Repeat("x", 75_000)
	h := topicHarness(t, map[string]string{"pages/Notes.md": "- Task #topic\n  Inline paragraph\n\t- child line\n" +
		"- Other #topic\n\t- Owner: Sam\n\t- ordinary\n\t\t- Owner: regular prose\n" +
		"- Long #topic\n\t- " + long + "\n\t- after it\n"}, 1300)
	if got := h.a.cardPreview("topic", h.a.cardsOf.out[0]); got != "Inline paragraph\nchild line" {
		t.Fatalf("own lines first: %q", got)
	}
	// Owner is a field only as the result's own line; deeper, it is text.
	if got := h.a.cardPreview("topic", h.a.cardsOf.out[1]); got != "ordinary\nOwner: regular prose" {
		t.Fatalf("nested: %q", got)
	}
	if got := h.a.cardPreview("topic", h.a.cardsOf.out[2]); len(got) > 3*cardLineMax || !strings.HasSuffix(got, "after it") {
		t.Fatalf("a long line read whole: %d bytes", len(got))
	}
}

func TestCardFieldsShowNoAndFitTheCard(t *testing.T) {
	long := strings.Repeat("y", 100)
	h := topicHarness(t, map[string]string{"pages/Notes.md": "- Task #topic\n\t- Owner: " + long + "\n\t- Kind: " + longOption + "\n\t- Done: No\n" +
		"- Other #topic\n\t- Kind: " + longOption + "\n\t- Done: No\n"}, 600)
	// The value is cut, with an ellipsis, inside the card: its text is no
	// wider than the card's inside.
	for _, c := range []struct{ card, s string }{{"Task", long}, {"Other", "Kind: " + longOption}} { // a value, a choice's chip
		card, _ := h.cardOf(c.card)
		v, ok := h.tt.Find(c.s)
		if !ok {
			t.Fatalf("no %.10q", c.s)
		}
		if v.X+v.W > card.X+card.W-cardPad+0.5 {
			t.Fatalf("%.10q runs out of the card: %v in %v", c.s, v, card)
		}
	}
	// The long value takes a line of the two; Done, the next, fits on the
	// other, and the long Kind is counted after it.
	if _, ok := h.tt.Find("1 more field"); !ok {
		t.Fatal("the fields not shown are not counted")
	}
	if _, texts := h.cardOf("Task"); !strings.Contains(strings.Join(texts, "|"), "Done: No") {
		t.Fatalf("a box saved No is not shown: %q", texts)
	}
}

// Every card is the same size, short or long, and the cards of a row
// line up, at two widths.
func TestEveryCardIsTheSameSize(t *testing.T) {
	for _, w := range []int{1300, 760} {
		h := cardsHarness(t, w)
		var cards []ui.Rect
		for _, name := range []string{"Alpha", "Bravo", "Charlie"} {
			r, _ := h.cardOf(name)
			cards = append(cards, r)
		}
		for _, r := range cards[1:] {
			if r.W != cards[0].W || r.H != cards[0].H {
				t.Fatalf("width %d: cards %v", w, cards)
			}
		}
		rows := map[float32]int{}
		for _, r := range cards {
			rows[r.Y]++
		}
		if len(rows) > len(cards) || cards[0].H != cardH() {
			t.Fatalf("width %d: cards %v, want %v tall", w, cards, cardH())
		}
		if w == 1300 && cards[0].Y != cards[1].Y {
			t.Fatalf("a row does not line up: %v", cards)
		}
	}
}

// The controls stay out from under the definition pane.
func TestTagToolbarStaysOutOfThePane(t *testing.T) {
	h := cardsHarness(t, 1100)
	h.click("Sort by")
	h.chooseMenu("Published")
	h.click("Group by")
	h.chooseMenu("Status")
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

func TestListAndCardsKeepThePlace(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 120; i++ {
		fmt.Fprintf(&sb, "- Item %03d #topic\n", i)
	}
	h := topicHarness(t, map[string]string{"pages/Notes.md": sb.String()}, 1300)
	h.click("List view")
	h.tt.Frame()
	h.a.setTagView("topic", tableView{Sort: columnTitle})
	h.tt.Frame()
	h.a.supertagNodes.ScrollTo(60, ui.Start)
	h.tt.Frame()
	h.tt.Frame()
	first, _ := h.a.supertagNodes.Visible()
	want := h.a.cardsOrList(first)
	h.click("Cards view")
	h.tt.Frame()
	h.tt.Frame()
	if got := h.a.firstResultShown(h.a.cardsOf, true); got/4 != want/4 || got == 0 {
		t.Fatalf("cards open on result %d, the list showed %d", got, want)
	}
	h.a.cardList.ScrollTo(20, ui.Start)
	h.tt.Frame()
	h.tt.Frame()
	shown := h.a.firstResultShown(h.a.cardsOf, true)
	h.click("List view")
	h.tt.Frame()
	h.tt.Frame()
	if got := h.a.firstResultShown(h.a.cardsOf, false); got != shown {
		t.Fatalf("the list opens on %d, the cards showed %d", got, shown)
	}
}

// cardsOrList is the result at list line i.
func (a *app) cardsOrList(i int) int {
	if l := a.cardsOf.line(i); l >= 0 {
		return l
	}
	return 0
}

func TestRenamingATagFromItsRowKeepsItsView(t *testing.T) {
	h := tagsHarness(t)
	h.click("Tag project")
	h.tt.Frame()
	h.rightClickSide("Tag project")
	h.choose("Rename…")
	for range "project" {
		h.tt.Key(0, ui.KeyBackspace)
	}
	h.tt.Type("venture")
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Frame()
	h.tt.Frame()
	if !h.a.supertagDetail || h.a.shown == nil || h.a.shown.name != "venture" {
		t.Fatalf("not on the renamed tag's view (detail %v)", h.a.supertagDetail)
	}
	items := h.a.sideItems()
	if m := h.a.markIndex(items); m < 0 || items[m].label != "venture" {
		t.Fatal("its row is not chosen")
	}
}

func TestARemovedTagsViewCloses(t *testing.T) {
	h := open(t, "pages/Notes.md", map[string]string{
		"pages/Notes.md": "- Ship #gone\n",
		"pages/gone.md":  "- Supertag fields\n  supertag-template:: true\n",
		"pages/Keep.md":  "- stays\n",
	})
	h.tt.SetSize(1200, 800)
	h.tt.Frame()
	h.openTagTable("gone")
	os.WriteFile(filepath.Join(h.a.dir, "pages", "Notes.md"), []byte("- Ship\n"), 0o644)
	os.Remove(filepath.Join(h.a.dir, "pages", "gone.md"))
	h.tt.Advance(2 * pollEvery)
	h.tt.Frame()
	h.tt.Frame()
	if h.a.supertagDetail || h.a.pageList != pagesAll {
		t.Fatal("still showing the removed tag")
	}
}

func TestTheDirectoryWithNoTags(t *testing.T) {
	h := open(t, "pages/a.md", map[string]string{"pages/a.md": "- plain\n"})
	h.tt.Frame()
	h.click("Supertags")
	h.tt.Frame()
	if !h.a.supertagDirectory {
		t.Fatal("no way to the Supertags directory")
	}
	h.shown("Action Item")
}

func TestPageListRowsHaveThePageMenu(t *testing.T) {
	h := tagsHarness(t)
	h.click("All pages")
	h.tt.Frame()
	n, ok := h.tt.Access("Garden")
	if !ok {
		t.Fatal("no Garden row")
	}
	h.tt.RightClickAt(n.Bounds.X+n.Bounds.W/2, n.Bounds.Y+n.Bounds.H/2)
	h.tt.Frame()
	h.choose("Open in sidebar")
	h.tt.Advance(300 * time.Millisecond)
	if len(h.a.pane) != 1 || h.a.pane[0].p != h.a.g.find("Garden") {
		t.Fatal("not opened in the right sidebar")
	}
}
