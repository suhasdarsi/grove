package main

import (
	"context"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Small gaps from the screen audits, one test each.

func TestCardQuotesOpenAfterAnOpeningQuote(t *testing.T) {
	if got := curly(`"'Tis the season"`); got != "“‘Tis the season”" {
		t.Fatalf("%q", got)
	}
	if got := curly(`'"nested" single'`); got != "‘“nested” single’" {
		t.Fatalf("%q", got)
	}
}

func TestReadTextNeverExceedsItsLimit(t *testing.T) {
	id := func(s string) string { return s }
	for _, s := range []string{"abcdefghijklmnop qrst", "one two three four five six seven", strings.Repeat("é", 30)} {
		for max := 4; max < 40; max++ {
			if got := readText(s, max, "", id, id); len(got) > max {
				t.Fatalf("readText(%q, %d) = %q (%d bytes)", s, max, got, len(got))
			}
		}
	}
}

func TestAMermaidHeaderAloneStaysSource(t *testing.T) {
	if mermaidHasBody("flowchart LR") || mermaidHasBody("flowchart LR\n%% a note\n") || !mermaidHasBody("flowchart LR\nA --> B") {
		t.Fatal("wrong")
	}
}

// "foo  bar" in the palette finds foo bar, not "Create page".
func TestThePaletteReadsSpacesAsNamesDo(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- p\n", "pages/foo bar.md": "- body\n"})
	h.a.openPalette()
	h.a.pal.query = "foo  bar"
	h.a.search()
	found := false
	for _, it := range h.a.pal.items {
		if it.kind == palCreate {
			t.Fatalf("offers to create %q", it.name)
		}
		found = found || it.kind == palPage && it.name == "foo bar"
	}
	if !found {
		t.Fatal("foo bar not listed")
	}
}

// Deleting a page the note doesn't show leaves the note; a deleted page
// opened again (Back, Recent, a favorite) says so, and Recent drops it.
func TestADeletedPageIsNeverABlankLookalike(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- p\n", "pages/B.md": "- b\n"})
	h.a.show(place{p: h.a.g.find("B")})
	h.a.show(place{p: h.a.g.find("p")})
	b := h.a.g.find("B")
	h.a.deletePage(b)
	if h.a.journal || h.a.shown.name != "p" {
		t.Fatalf("the note moved to %s", h.a.shown.name)
	}
	h.a.show(place{p: b})
	if !strings.Contains(h.a.notice, `"B" was deleted`) {
		t.Fatalf("notice %q", h.a.notice)
	}
	h.a.openPalette()
	h.a.search()
	for _, it := range h.a.pal.items {
		if it.name == "B" {
			t.Fatal("Recent lists the deleted page")
		}
	}
}

// Undo in the organizer stops only a run of the page it undoes.
func TestOrganizerUndoLeavesAnotherPagesRun(t *testing.T) {
	h := knowledgeHarness(t)
	k := &h.a.knowledge
	k.persist(library{Sources: map[string]extraction{}, History: []revision{{Page: "pages/a.md", Action: "Organized"}}})
	stopped := false
	k.running, k.cancel = h.a.g.find("p"), context.CancelFunc(func() { stopped = true })
	k.undo()
	if stopped || k.running == nil {
		t.Fatal("undo stopped another page's run")
	}
	k.running, k.cancel = nil, nil
}

// A Convert announced in Settings › Library and left before it ran never
// runs later.
func TestALeftConvertNeverRunsLater(t *testing.T) {
	h := openPage(t, "- p\n")
	h.a.tagConverting = 2
	h.tt.Frame()
	if h.a.tagConverting != 0 {
		t.Fatal("still pending")
	}
}

// A chat turn that fails gives back what was typed, and leaves no turn
// Claude never took in.
func TestAFailedChatTurnGivesBackTheQuestion(t *testing.T) {
	s := &claudeChat{}
	s.turns = []claudeTurn{{question: "old", answer: "kept"}, {question: "fail  ·  p", typed: "fail"}}
	s.asking = true
	s.unsent()
	if len(s.turns) != 1 || s.draft != "fail" || s.turns[0].answer != "kept" {
		t.Fatalf("%+v %q", s.turns, s.draft)
	}
	s.unsent() // nothing asked: the last answer is left alone
	if s.turns[0].answer != "kept" {
		t.Fatal(s.turns[0].answer)
	}
}

// Chosen blocks' keys don't run while Find has the keyboard: Tab there
// never indents the blocks behind it.
func TestChosenBlocksIgnoreKeysMeantForFind(t *testing.T) {
	h := openPage(t, "- one\n- two\n")
	h.a.choose(h.a.cur.doc.Blocks[1], h.a.cur.doc.Blocks[1])
	h.tt.Frame()
	h.a.openFind(false)
	h.tt.Frame()
	h.tt.Frame()
	h.key(0, ui.KeyTab)
	h.tt.Frame()
	if len(h.a.cur.doc.Blocks) != 2 {
		t.Fatal("Tab in Find indented the chosen block")
	}
}
