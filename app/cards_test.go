package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// A tag's view as cards: Bear's note list for a tag.

const cardsJournal = "- Alpha #[[Blog Post]] and a much longer title that goes on and on so that it has to wrap over more than two lines of a card\n" +
	"\t- Status: Published\n\t- Words: 10\n\t- Published: 2026-01-05\n\t- Featured: Yes\n" +
	"\t- First line of the body, see [[Garden]]\n\t- Second line\n\t\t- Third line\n\t- Fourth line\n" +
	"- Bravo #[[Blog Post]]\n\t- Status: draft\n\t- Words: 9\n\t- Featured: No\n" +
	"- Charlie #[[Blog Post]]\n\t- Status: bogus\n"

func cardsHarness(t *testing.T, w int) *harness {
	h := open(t, "journals/2026_12_01.md", map[string]string{
		"pages/Blog Post.md":     typedBlogDef,
		"journals/2026_12_01.md": cardsJournal,
		"pages/Essay.md":         "#[[Blog Post]]\nStatus: In review\n\n- An essay's first block\n- #[[Blog Post]] | Status = draft\n",
	})
	h.a.clock = func() time.Time { return time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local) }
	h.a.settingsFile = filepath.Join(t.TempDir(), "settings.json")
	h.tt.SetSize(w, 900)
	h.tt.Frame()
	h.openTagTable("Blog Post")
	h.click("Cards view")
	h.tt.Frame()
	h.tt.Frame()
	return h
}

// cardOf is the card titled title: its bounds and what it says.
func (h *harness) cardOf(title string) (ui.Rect, []string) {
	h.t.Helper()
	var card ui.Rect
	for _, n := range h.tt.AccessAll() {
		if n.Role == ui.RoleButton && strings.HasPrefix(n.Name, "Open "+title) && n.Bounds.W >= cardMinW {
			card = n.Bounds
		}
	}
	if card.W == 0 {
		h.t.Fatalf("no card %q", title)
	}
	var in []string
	for _, s := range h.tt.Texts() {
		b, _ := h.tt.Find(s)
		if b.X >= card.X && b.Y >= card.Y && b.X+b.W <= card.X+card.W+0.5 && b.Y+b.H <= card.Y+card.H+0.5 {
			in = append(in, s)
		}
	}
	return card, in
}

func TestCardsShowTitleBodyFieldsAndPage(t *testing.T) {
	h := cardsHarness(t, 1300)
	if v := h.a.tagView("Blog Post"); !v.Cards {
		t.Fatalf("Cards not kept in the view: %+v", v)
	}
	_, alpha := h.cardOf("Alpha")
	has := func(card []string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains("\x00"+strings.Join(card, "\x00")+"\x00", "\x00"+w+"\x00") {
				t.Fatalf("no %q on the card: %q", w, card)
			}
		}
	}
	// The body: the first lines under it, its fields left out, links
	// without brackets. The foot, one line: a choice as its chip, then the
	// date; what does not fit whole is counted, a box saved No not shown.
	has(alpha, "First line of the body, see Garden", "Second line", "Third line",
		"Status: Published", "Published: Jan 5, 2026")
	counted := func(card []string, fields ...string) {
		t.Helper()
		n, more := 0, 0
		all := "\x00" + strings.Join(card, "\x00") + "\x00"
		for _, f := range fields {
			if strings.Contains(all, "\x00"+f) {
				n++
			}
		}
		for k := 1; k <= len(fields); k++ {
			if strings.Contains(all, "\x00"+plural(k, "more field")+"\x00") {
				more = k
			}
		}
		if n+more != len(fields) {
			t.Fatalf("%d of %d shown, +%d: %q", n, len(fields), more, card)
		}
	}
	counted(alpha, "Status: ", "Words: ", "Published: ", "Featured: ")
	_, bravo := h.cardOf("Bravo")
	has(bravo, "Status: Draft")
	for _, n := range bravo {
		if strings.HasPrefix(n, "Published") || strings.HasPrefix(n, "Featured") {
			t.Fatalf("an empty value or an unticked box shows: %q", bravo)
		}
	}
	_, charlie := h.cardOf("Charlie")
	has(charlie, "Status: bogus") // a value that fits no option: as written
	_, essay := h.cardOf("Essay")
	has(essay, "An essay’s first block", "Status: In review")
	for _, n := range essay {
		if strings.Contains(n, "| Status") || n == "Dec 1st, 2026" {
			t.Fatalf("a query or a page line on a page's card: %q", essay)
		}
	}
	// The long title stops at three lines.
	title, _ := h.tt.Find("Alpha and a much longer title that goes on and on so that it has to wrap over more than two lines of a card")
	if title.H > cardTitleN*cardTitleSt().line+1 {
		t.Fatalf("the title is %v tall", title.H)
	}
	// A click opens the block.
	r, _ := h.cardOf("Bravo")
	h.tt.ClickAt(r.X+r.W/2, r.Y+r.H-10)
	h.tt.Frame()
	if h.a.supertagDetail || h.a.zoom == nil || !strings.HasPrefix(h.a.zoom.Content, "Bravo") {
		t.Fatal("the card did not open its block")
	}
	h.flushAll()
	if h.fileOf("journals/2026_12_01.md") != cardsJournal {
		t.Fatal("showing cards changed a note")
	}
}

func TestCardsReflowWithThePane(t *testing.T) {
	cols := func(w int) (int, float32) {
		h := cardsHarness(t, w)
		a, _ := h.cardOf("Alpha")
		b, _ := h.cardOf("Bravo")
		c, _ := h.cardOf("Charlie")
		if a.W != b.W || a.W != c.W {
			t.Fatalf("width %d: cards of widths %v %v %v", w, a.W, b.W, c.W)
		}
		n := 1
		for _, r := range []ui.Rect{b, c} {
			if r.Y == a.Y {
				n++
			}
		}
		return n, a.W
	}
	wide, ww := cols(1300)
	narrow, nw := cols(760)
	if wide < 3 || narrow > 2 || narrow >= wide || nw < cardMinW || ww < cardMinW {
		t.Fatalf("columns: %d at 1300 (%v wide), %d at 760 (%v wide)", wide, ww, narrow, nw)
	}
}

func TestCardsFollowTheSortAndGroup(t *testing.T) {
	h := cardsHarness(t, 1300)
	h.click("Sort by")
	h.chooseMenu("Words")
	h.tt.Frame()
	order := func() string {
		var out []string
		for _, l := range h.a.cardsLines {
			if l.n == 0 {
				out = append(out, "["+h.a.cardsOf.groups[l.group].label+"]")
				continue
			}
			for i := l.start; i < l.start+l.n; i++ {
				out = append(out, strings.Fields(h.a.cardsOf.out[i].b.Content)[0])
			}
		}
		return strings.Join(out, " ")
	}
	if got := order(); got != "Bravo Alpha Charlie #[[Blog" { // empty values last, in their order
		t.Fatalf("by Words: %s", got)
	}
	h.shown("Sort: Words ↑")
	h.click("Group by")
	h.chooseMenu("Status")
	h.tt.Frame()
	if got := order(); got != "[Draft] Bravo [In review] #[[Blog [Published] Alpha [bogus] Charlie" {
		t.Fatalf("grouped: %s", got)
	}
	h.shown("Draft, 1")
	saved, _ := loadSettings(h.a.settingsFile)
	if v := saved.TagViews[tagViewKey(h.a.dir, "Blog Post")]; v != (tableView{Sort: "Words", Group: "Status", Cards: true}) {
		t.Fatalf("saved %+v", v)
	}
	h.click("List view")
	h.tt.Frame()
	h.shown("Sort by Title") // the list again, same sort and group
	if v := h.a.tagView("Blog Post"); v != (tableView{Sort: "Words", Group: "Status"}) {
		t.Fatalf("view %+v", v)
	}
}

// TestRenderCards writes a tag's cards, ungrouped and grouped, light and
// dark, to $GROVE_RENDER_DIR.
func TestRenderCards(t *testing.T) {
	if os.Getenv("GROVE_RENDER_DIR") == "" {
		t.Skip("GROVE_RENDER_DIR not set")
	}
	for _, dark := range []bool{false, true} {
		h := cardsHarness(t, 1300)
		h.tt.SetDark(dark)
		h.tt.SetTitleBar(lightsBar)
		renderTo(t, h, "cards"+pick(dark, "-dark", "-light")+".png")
		h.a.setTagView("Blog Post", tableView{Group: "Status", Cards: true})
		h.tt.Frame()
		renderTo(t, h, "cards-grouped"+pick(dark, "-dark", "-light")+".png")
	}
}

// listByDefault opens tags' views in the list for this test, as they
// did before cards became the default: for tests of the list.
func listByDefault(t *testing.T) {
	old := defaultTagView
	defaultTagView = tableView{}
	t.Cleanup(func() { defaultTagView = old })
}

func TestPlainCardFieldsHaveSeparateRows(t *testing.T) {
	h := blogColumns(t)
	h.tt.SetSize(1100, 680)
	h.tt.Frame()
	h.click("Cards view")
	h.tt.Advance(time.Second)
	status, ok := h.tt.Find("Status: Draft")
	topic, found := h.tt.Find("Topic: Travel")
	if !ok || !found || topic.Y < status.Y+status.H || topic.X != status.X {
		t.Fatalf("expected stacked field rows, got status %v and topic %v", status, topic)
	}
}

func TestLargeScreenGridFollowsToolbar(t *testing.T) {
	h := ownerHarness(t, 2560, "moon", true, true)
	for _, tc := range []struct{ width, cols int }{{2560, 5}, {1550, 4}, {1300, 3}, {2560, 5}} {
		h.tt.SetSize(tc.width, 1409)
		for range 4 {
			h.tt.Frame()
		}
		var toolbar ui.Rect
		for _, el := range h.tt.AccessAll() {
			if el.Role == ui.RoleToolbar && el.Name == "#Blog Post" {
				toolbar = el.Bounds
			}
		}
		if toolbar.W == 0 || h.a.cardsCols != tc.cols || toolbar.W-h.a.cardsW > 2 || h.a.cardsW-toolbar.W > 2 {
			t.Fatalf("window %d toolbar %v grid %.0f cols %d", tc.width, toolbar, h.a.cardsW, h.a.cardsCols)
		}
	}
}
