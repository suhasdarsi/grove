package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The tag view as the owner asked for it: no title row, a toolbar, cards
// by default, cards as previews of the notes.

const launchNotes = "#[[Blog Post]]\nStatus: Draft\nWords: 300\n\n" +
	"- # Plan\n- TODO Call [[Sam]] about the **venue**\n- DONE Book the room\n" +
	"- Steps\n\t- Draft the invite\n\t- Send it\n" +
	"- Order\n\t- First\n\t  logseq.order-list-type:: number\n\t- Second\n\t  logseq.order-list-type:: number\n" +
	"- One more line\n- And another\n- And the last\n"

func previewHarness(t *testing.T, w int) *harness {
	h := open(t, "journals/2026_12_01.md", map[string]string{
		"pages/Blog Post.md":     typedBlogDef,
		"journals/2026_12_01.md": cardsJournal,
		"pages/Launch notes.md":  launchNotes,
	})
	h.a.clock = func() time.Time { return time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local) }
	h.a.settingsFile = filepath.Join(t.TempDir(), "settings.json")
	h.tt.SetSize(w, 900)
	h.tt.Frame()
	h.openTagTable("Blog Post")
	h.tt.Frame()
	return h
}

// No title row and no # before the tag's name in its view: the name is
// in the breadcrumb (and the sidebar), the toolbar holds the controls.
func TestTagViewHasNoTitleRow(t *testing.T) {
	h := previewHarness(t, 1300)
	crumb, ok := h.tt.Find("#Blog Post")
	if !ok {
		t.Fatal("no breadcrumb")
	}
	var bar ui.AccessInfo // the toolbar's own row may lead with the tag's name and count
	for _, n := range h.tt.AccessAll() {
		if n.Role == ui.RoleToolbar && n.Name == "#Blog Post" {
			bar = n
		}
	}
	for _, n := range h.tt.AccessAll() {
		if n.Bounds.Y < bar.Bounds.Y+bar.Bounds.H {
			continue
		}
		if (n.Name == "#Blog Post" || n.Name == "Blog Post") && n.Role != ui.RoleToolbar && n.Bounds.Y > crumb.Y+crumb.H && n.Bounds.X > 260 {
			t.Fatalf("a title in the view: %+v", n)
		}
	}
	h.notShown("New")
	for _, name := range []string{"Cards view", "List view", "Sort by", "Group by", "Filter", "Supertag options"} {
		if _, ok := h.tt.Access(name); !ok {
			t.Fatalf("no %q in the toolbar", name)
		}
	}
	if !h.a.tagView("Blog Post").Cards {
		t.Fatal("not cards by default")
	}
}

// Cards are the default; a view kept as the list (in settings from
// before the default changed, or now) stays the list.
func TestCardsByDefaultAndASavedListKept(t *testing.T) {
	for _, c := range []struct {
		saved string
		cards bool
	}{
		{"", true},
		{`{"cards":true}`, true},
		{`{"sort":"Words"}`, false}, // before: a list view with a sort
		{`{"layout":"list"}`, false},
		{`{"layout":"cards","group":"Status"}`, true},
	} {
		h := previewHarness(t, 1300)
		key := tagViewKey(h.a.dir, "Blog Post")
		h.a.prefs.TagViews = nil
		if c.saved != "" {
			var v tableView
			if err := json.Unmarshal([]byte(c.saved), &v); err != nil {
				t.Fatal(err)
			}
			h.a.prefs.TagViews = map[string]tableView{key: v}
		}
		if got := h.a.tagView("Blog Post").Cards; got != c.cards {
			t.Fatalf("%s: cards %v", c.saved, got)
		}
		// Written back, it reads the same.
		data, _ := json.Marshal(h.a.tagView("Blog Post"))
		var back tableView
		json.Unmarshal(data, &back)
		if back != h.a.tagView("Blog Post") {
			t.Fatalf("%s: wrote %s", c.saved, data)
		}
	}
}

// A card's preview reads as plain running text: a heading as a line of
// text, tasks with their boxes (drawn, not controls), links without
// brackets, bold as plain, children one small step in with a bullet or
// their number.
func TestCardPreviewShowsTheNotesMarks(t *testing.T) {
	h := previewHarness(t, 1300)
	var e taggedBlock
	for _, r := range h.a.g.taggedBlocks("Blog Post") {
		if r.p.name == "Launch notes" {
			e = r
		}
	}
	blocks := h.a.cardPreviewBlocks("Blog Post", e)
	want := []previewBlock{
		{head: true, text: "Plan"},
		{mark: "TODO", text: "Call Sam about the venue"},
		{mark: "DONE", text: "Book the room"},
		{text: "Steps"},
		{depth: 1, text: "Draft the invite"},
		{depth: 1, text: "Send it"},
		{text: "Order"},
		{depth: 1, num: 1, text: "First"},
	}
	if len(blocks) != cardBlocksN {
		t.Fatalf("%d blocks: %+v", len(blocks), blocks)
	}
	for i, w := range want {
		got := blocks[i]
		got.lead, got.rest, got.leadHead = "", "", false // sharedOpening's, not shown
		if got != w {
			t.Fatalf("block %d: %+v, want %+v", i, blocks[i], w)
		}
	}
	_, texts := h.cardOf("Launch notes")
	all := strings.Join(texts, "|")
	for _, s := range []string{"Call Sam about the venue", "Book the room", "Plan"} {
		if !strings.Contains(all, s) {
			t.Fatalf("no %q on the card: %q", s, texts)
		}
	}
	if strings.Contains(all, "[[") || strings.Contains(all, "**") {
		t.Fatalf("Markdown shows: %q", texts)
	}
	// The box is drawn, labelled, not a checkbox: clicking it opens the
	// note and writes nothing.
	for _, n := range h.tt.AccessAll() {
		if n.Role == ui.RoleCheckBox {
			t.Fatalf("a control on a card: %+v", n)
		}
	}
	before := h.fileOf("pages/Launch notes.md")
	line, ok := h.tt.Find("Call Sam about the venue")
	if !ok {
		t.Fatal("no task line")
	}
	h.tt.ClickAt(line.X-taskBox/2-6, line.Y+line.H/2) // on the box
	h.tt.Frame()
	h.flushAll()
	if h.fileOf("pages/Launch notes.md") != before || h.a.cur == nil || h.a.cur.name != "Launch notes" {
		t.Fatalf("the click did not just open the note: %v", h.a.cur)
	}
}

// Grouped, every card is the same size too, under its group's heading.
func TestGroupedCardsAreTheSameSize(t *testing.T) {
	h := previewHarness(t, 1000)
	h.a.setTagView("Blog Post", tableView{Group: "Status", Cards: true})
	h.tt.Frame()
	h.tt.Frame()
	var size ui.Rect
	n := 0
	for _, a := range h.tt.AccessAll() {
		if a.Role == ui.RoleButton && strings.HasPrefix(a.Name, "Open ") && a.Bounds.W >= cardMinW {
			if n > 0 && a.Bounds.W != size.W || n > 0 && a.Bounds.Y == size.Y && a.Bounds.H != size.H { // a row's cards: one height
				t.Fatalf("%q is %v, another %v", a.Name, a.Bounds, size)
			}
			size, n = a.Bounds, n+1
		}
	}
	if n < 3 || size.H < cardFootH() {
		t.Fatalf("%d cards of %v", n, size)
	}
}

// The filter keeps the results whose title or preview holds what is
// typed; Esc clears it.
func TestTagFilterKeepsMatchingResults(t *testing.T) {
	h := previewHarness(t, 1300)
	h.click("Filter")
	h.tt.Frame()
	h.tt.Type("venue")
	h.tt.Frame()
	h.tt.Frame()
	if _, ok := h.tt.Access("Open Launch notes"); !ok {
		t.Fatal("the match is gone")
	}
	if _, ok := h.tt.Access("Open Bravo"); ok {
		t.Fatal("Bravo does not match")
	}
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	h.tt.Frame()
	if _, ok := h.tt.Access("Open Bravo"); !ok || h.a.tagFilter != "" {
		t.Fatal("Esc did not clear the filter")
	}
}

// TestRenderTagView writes the tag view, light and dark, to
// $GROVE_RENDER_DIR: cards, cards grouped, the list, and narrow with the
// definition open.
func TestRenderTagView(t *testing.T) {
	if os.Getenv("GROVE_RENDER_DIR") == "" {
		t.Skip("GROVE_RENDER_DIR not set")
	}
	for _, dark := range []bool{false, true} {
		sfx := pick(dark, "-dark", "-light") + ".png"
		h := previewHarness(t, 1300)
		h.a.setTagIcon("Blog Post", "book-open")
		h.tt.SetDark(dark)
		h.tt.SetTitleBar(lightsBar)
		h.tt.Frame()
		renderTo(t, h, "tagview-cards"+sfx)
		h.a.setTagView("Blog Post", tableView{Group: "Status", Cards: true})
		h.tt.Frame()
		renderTo(t, h, "tagview-grouped"+sfx)
		h.a.setTagView("Blog Post", tableView{})
		h.tt.Frame()
		renderTo(t, h, "tagview-list"+sfx)
		h.a.setTagView("Blog Post", defaultTagView)
		h.tt.SetSize(820, 900)
		h.click("Supertag options")
		h.chooseMenu("Edit definition")
		h.tt.Frame()
		renderTo(t, h, "tagview-narrow-definition"+sfx)
	}
}
