package main

import (
	"strings"
	"testing"

	"grove/core"

	"github.com/egoist/mygo/ui"
)

// An agent turn reads as the handle and the words: no "To"/"Reply"
// labels, no "Grove status:" wording, and no status row once Ready.
func TestAgentTurnReadsQuietly(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/Grove.md": "- TODO Draft the release notes\n"})
	fakeCodex(t, h)
	a := h.a
	p := a.g.find("Grove")
	a.show(place{p: p})
	h.tt.Frame()
	if err := a.startBoardTask(boardTask{page: p, block: p.doc.Blocks[0]}); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	h.shown("@agent · Running")
	finishFakeDaily(t, h)
	h.tt.Frame()
	h.shown("@agent Work on this objective and report the result.", "@agent: thread-1, turn 1, model")
	for _, text := range h.tt.Texts() {
		for _, noise := range []string{"Grove status", "To @agent", "Reply · ", "@agent · Ready"} {
			if strings.Contains(text, noise) {
				t.Fatalf("%q still shows %q", text, noise)
			}
		}
	}
	// The finished status stays saved for the readers that look for it.
	request := p.doc.Blocks[0].Children[0]
	var saved bool
	for _, child := range request.Children {
		saved = saved || strings.HasPrefix(child.Content, "Grove status: Ready")
	}
	if !saved {
		t.Fatal("the finished status line was not kept in the note")
	}
}

func TestAgentStatusRunsKeepErrorsAndMoveUsedToTooltip(t *testing.T) {
	s, ok := parseAgentStatus("Grove status: Failed · Used: Instructions · Memory (2) — network down")
	if !ok || s.state != "Failed" || s.used != "Used: Instructions · Memory (2)" || s.err != "network down" {
		t.Fatalf("parsed %+v", s)
	}
	h := dailyHarness(t, map[string]string{"pages/Grove.md": "- note\n"})
	a := h.a
	b := &core.Block{Content: "Grove status: Failed · Used: Instructions — network down"}
	runs := a.statusRuns(b)
	var text string
	for _, r := range runs {
		text += r.span.Text
	}
	if text != "Grove · Failed — network down" || runs[len(runs)-1].src1 != runeLen(b.Content) {
		t.Fatalf("status drawn as %q (%+v)", text, runs)
	}
	if !a.quietStatus(&core.Block{Content: "Grove status: Ready · Used: Instructions"}) ||
		a.quietStatus(&core.Block{Content: "Grove status: Ready — failed to save"}) ||
		a.quietStatus(&core.Block{Content: "Grove status: Edit applied"}) {
		t.Fatal("only a clean Ready status is left out")
	}
}

// Enter that sends a mention keeps the caret in it, so the reply does not
// land above a leftover empty bullet. A second Enter adds a block as usual.
func TestSendingAMentionLeavesNoEmptyBullet(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/p.md": "- TODO Draft the agenda\n  due:: 2026-12-01\n"})
	fakeCodex(t, h)
	h.tt.Frame()
	s := h.a.daily
	id := s.items[0].ID
	request := submitTestInstruction(t, h, id, "@agent Outline the agenda")
	_, task := h.a.g.block(id)
	empty := func() int {
		n := 0
		for _, b := range append(append([]*core.Block{}, task.Children...), request.Children...) {
			if b.Content == "" {
				n++
			}
		}
		return n
	}
	if empty() != 0 || h.a.editing != request {
		t.Fatalf("send split the request: %d empty blocks", empty())
	}
	finishFakeDaily(t, h)
	h.tt.Frame()
	if empty() != 0 {
		t.Fatal("an empty bullet was left beside the reply")
	}
	h.a.edit(request, runeLen(request.Content))
	h.tt.Frame()
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Frame()
	if empty() != 1 {
		t.Fatalf("a second Enter did not add a block: %d empty", empty())
	}
}
