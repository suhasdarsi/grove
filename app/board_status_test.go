package main

import (
	"strings"
	"testing"
	"time"
)

// One task reads the same everywhere: the Needs you row, its card, the pane
// caption and the status filter all use the one status vocabulary.
func TestBoardUsesOneStatusVocabulary(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/Grove.md": "- TODO Prepare the release notes\n- TODO Wait for the source files\n- DONE Ship it\n- DOING Build it\n"})
	a := h.a
	fakeCodex(t, h)
	h.tt.SetSize(1350, 760)
	p := a.g.find("Grove")
	a.show(place{p: p})
	draft, held := p.doc.Blocks[0], p.doc.Blocks[1]
	a.setBoardProperty(p, held, taskHold, "Waiting for source files")
	if err := a.startBoardTask(boardTask{page: p, block: draft}); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	finishFakeDaily(t, h)
	a.navigate(place{board: true})
	h.tt.Frame()
	h.click("Needs you")
	h.tt.Frame()
	h.shown("Ready for review")
	h.click("All tasks")
	h.tt.Frame()
	h.shown("Ready for review", "On hold", "Done", "In progress")
	h.click("Manage Prepare the release notes")
	h.tt.Advance(250 * time.Millisecond)
	h.shown("Ready for review · from Grove")
	for _, text := range h.tt.Texts() {
		for _, raw := range []string{"Blocked", "Claimed", "Completed"} {
			if strings.Contains(text, raw) {
				t.Fatalf("raw state %q shows in %q", raw, text)
			}
		}
	}
	a.taskBoard.status = statusReview
	h.tt.Frame()
	if !h.tt.HasText("Manage Prepare the release notes") || h.tt.HasText("Manage Wait for the source files") {
		t.Fatal("the status filter does not match the word the card shows")
	}
}
