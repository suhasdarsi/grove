package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

func submitTestInstruction(t *testing.T, h *harness, id, text string) *core.Block {
	t.Helper()
	p, b := h.a.g.block(id)
	child := core.AppendBlock(p.doc, b, "")
	h.a.dailyEdit(p)
	h.a.focusDaily(id)
	h.tt.Frame()
	h.a.edit(child, 0)
	h.tt.Frame()
	h.tt.Type(text)
	h.tt.Frame()
	if h.a.daily.active != "" {
		t.Fatal("typing without Enter started Codex")
	}
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Frame()
	return child
}

func TestDailyPastedAndLoadedMentionsAreInert(t *testing.T) {
	h := dailyHarness(t, map[string]string{
		"journals/2026_12_01.md": "- TODO Draft the agenda\n  - @agent Loaded instruction\n",
	})
	s := h.a.daily
	s.buildBridge = func() (*codexBridge, error) {
		t.Fatal("pasted or loaded text started Codex")
		return nil, nil
	}
	h.tt.Frame()
	id := s.items[0].ID
	p, b := h.a.g.block(id)
	h.a.focusDaily(id)
	h.tt.Frame()
	loaded := b.Children[0]
	h.a.edit(loaded, runeLen(loaded.Content))
	h.tt.Frame()
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Frame()
	if s.active != "" {
		t.Fatal("a loaded mention started a turn")
	}
	child := core.AppendBlock(p.doc, b, "")
	h.a.dailyEdit(p)
	h.tt.Frame()
	h.a.edit(child, 0)
	h.tt.Frame()
	h.tt.SetClipboard("@agent Draft a pasted message")
	h.tt.Key(ui.Cmd, ui.KeyV)
	h.tt.Frame()
	if !strings.HasPrefix(child.Content, "@agent") {
		t.Fatalf("paste did not reach the block: %q", child.Content)
	}
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Advance(time.Second)
	if s.active != "" || len(s.queue) != 0 {
		t.Fatal("a pasted mention entered the queue")
	}
}
