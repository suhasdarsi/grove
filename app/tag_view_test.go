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

const launchNotes = "#[[Blog Post]]\nStatus: Draft\nWords: 300\n\n" +
	"- # Plan\n- TODO Call [[Sam]] about the **venue**\n- DONE Book the room\n" +
	"- Steps\n\t- Draft the invite\n\t- Send it\n" +
	"- Order\n\t- First\n\t  logseq.order-list-type:: number\n\t- Second\n\t  logseq.order-list-type:: number\n" +
	"- One more line\n- And another\n- And the last\n"

// blogNotes is three notes of the Blog Post tag, the first with more
// text than a filter reads.
const blogNotes = "- Alpha #[[Blog Post]] and a much longer title that goes on and on so that it has to wrap over more than two lines of a card\n" +
	"\t- Status: Published\n\t- Words: 10\n\t- Published: 2026-01-05\n\t- Featured: Yes\n" +
	"\t- First line of the body, see [[Garden]]\n\t- Second line\n\t\t- Third line\n\t- Fourth line\n" +
	"- Bravo #[[Blog Post]]\n\t- Status: draft\n\t- Words: 9\n\t- Featured: No\n" +
	"- Charlie #[[Blog Post]]\n\t- Status: bogus\n"

func previewHarness(t *testing.T, w int) *harness {
	h := open(t, "journals/2026_12_01.md", map[string]string{
		"pages/Blog Post.md":     typedBlogDef,
		"journals/2026_12_01.md": blogNotes,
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

func TestTagViewTitleAndToolbar(t *testing.T) {
	h := previewHarness(t, 1300)
	bar, ok := h.tt.Access("Supertag options")
	if !ok {
		t.Fatal("missing toolbar")
	}
	title := false
	for _, n := range h.tt.AccessAll() {
		if n.Name == "Blog Post" && n.Bounds.X > 260 && n.Bounds.Y < bar.Bounds.Y {
			title = true
		}
	}
	if !title {
		t.Fatal("missing title above the toolbar")
	}
	h.shown("New")
	for _, name := range []string{"Sort by", "Group by", "Filter", "Supertag options"} {
		if _, ok := h.tt.Access(name); !ok {
			t.Fatalf("no %q in the toolbar", name)
		}
	}
}

// A view saved while there was a cards layout loads as the table, with
// its sort and group.
func TestViewsSavedWithACardsLayoutLoad(t *testing.T) {
	for _, c := range []struct {
		saved string
		want  tableView
	}{
		{`{"cards":true}`, tableView{}},
		{`{"sort":"Words"}`, tableView{Sort: "Words"}},
		{`{"layout":"list"}`, tableView{}},
		{`{"layout":"cards","group":"Status","desc":true,"sort":"Words"}`, tableView{Sort: "Words", Desc: true, Group: "Status"}},
	} {
		var v tableView
		if err := json.Unmarshal([]byte(c.saved), &v); err != nil || v != c.want {
			t.Fatalf("%s: %+v, %v", c.saved, v, err)
		}
	}
}

// The filter keeps the results whose title or text holds what is typed;
// Esc clears it.
func TestTagFilterKeepsMatchingResults(t *testing.T) {
	h := previewHarness(t, 1300)
	h.click("Filter")
	h.tt.Frame()
	h.tt.Type("venue") // in Launch notes' text, not its title
	h.tt.Frame()
	h.tt.Frame()
	h.shown("Launch notes")
	h.notShown("Bravo")
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	h.tt.Frame()
	h.shown("Bravo")
	if h.a.tagFilter != "" {
		t.Fatal("Esc did not clear the filter")
	}
}

// TestRenderTagView writes the tag view, light and dark, to
// $GROVE_RENDER_DIR: the table, grouped, and narrow with the definition
// open.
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
		renderTo(t, h, "tagview-list"+sfx)
		h.a.setTagView("Blog Post", tableView{Group: "Status"})
		h.tt.Frame()
		renderTo(t, h, "tagview-grouped"+sfx)
		h.a.setTagView("Blog Post", defaultTagView)
		h.tt.SetSize(820, 900)
		h.click("Supertag options")
		h.chooseMenu("Edit definition")
		h.tt.Frame()
		renderTo(t, h, "tagview-narrow-definition"+sfx)
	}
}

func TestTagPageNewNote(t *testing.T) {
	h := previewHarness(t, 1300)
	h.click("New")
	h.tt.Frame()
	h.tt.Type("Sample")
	h.tt.Frame()
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.flushAll()
	h.showing("Sample")
	if !strings.Contains(h.fileOf("pages/Sample.md"), "#[[Blog Post]]") {
		t.Fatal("missing tag")
	}
}

func TestTagPageCreateAndCancel(t *testing.T) {
	h := previewHarness(t, 1300)
	h.click("New")
	h.tt.Frame()
	h.tt.Type("Cancelled")
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	if h.a.g.find("Cancelled") != nil {
		t.Fatal("created a cancelled note")
	}
	h.click("New")
	h.tt.Frame()
	h.tt.Type("Another sample")
	h.tt.Frame()
	h.click("Create")
	h.tt.Frame()
	h.showing("Another sample")
}

func TestCorrectNewTitle(t *testing.T) {
	h := previewHarness(t, 1300)
	h.click("New")
	h.tt.Frame()
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.shown("Enter a title")
	h.tt.Type("Launch notes")
	h.tt.Frame()
	h.click("Create")
	h.tt.Frame()
	h.shown("Create", "Cancel")
	if e := h.a.supertagEdit; e == nil || e.text != "Launch notes" {
		t.Fatal("lost duplicate title")
	}
	h.tt.Type(" revised")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.flushAll()
	h.showing("Launch notes revised")
	if h.fileOf("pages/Launch notes.md") != launchNotes {
		t.Fatal("existing note changed")
	}
}
func TestFindNoteByProperty(t *testing.T) {
	h := previewHarness(t, 1300)
	h.click("Filter")
	h.tt.Frame()
	h.tt.Type("300")
	h.tt.Frame()
	h.tt.Frame()
	h.shown("Launch notes")
	h.notShown("Bravo")
	h.click("Clear filter")
	h.tt.Frame()
	h.tt.Frame()
	h.shown("Bravo")
}
