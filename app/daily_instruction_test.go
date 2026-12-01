package main

import (
	"image/png"
	"os"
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

func TestSavedTaskMentionRunsExplicitlyAndQueuesOnce(t *testing.T) {
	const prompt = "@agent Reply with exactly GROVE_OK"
	h := dailyHarness(t, map[string]string{
		"pages/Agenda.md": "- TODO Draft the agenda\n  id:: " + agentTestAnchor + "\n  - " + prompt + "\n",
	})
	a := h.a
	s := a.daily
	fakeCodex(t, h)
	a.focusDaily(agentTestAnchor)
	h.tt.Frame()
	_, parent := a.g.block(agentTestAnchor)
	child := parent.Children[0]
	if len(s.Records) != 0 || len(s.queue) != 0 {
		t.Fatal("opening the saved mention submitted it")
	}
	s.planning = make(chan codexResult)
	if err := h.tt.RightClick("To " + prompt); err != nil {
		t.Fatal(err)
	}
	h.chooseMenu("Send to @agent")
	h.shown("Queued · @agent")
	if len(s.queue) != 1 || s.queue[0].Text != prompt || s.queue[0].Child != child.ID {
		t.Fatalf("the exact saved child was not queued: %+v", s.queue)
	}
	a.runSavedAgentMention(a.shown, child, prompt)
	h.tt.Frame()
	h.shown("This mention was already submitted. Use a new child block for another run.")
	if len(s.queue) != 1 {
		t.Fatal("the same child was queued twice")
	}
	s.planning = nil
	h.tt.Frame()
	finishFakeDaily(t, h)
	record := s.Records[parent.ID]
	if record.Job.Child != child.ID || !record.Job.Delivered || !strings.Contains(record.Job.Input, "GROVE_OK") {
		t.Fatalf("the saved task turn did not complete: %+v", record.Job)
	}
	if _, reply := a.g.block(importedID("reply:" + record.Job.ID)); reply == nil || !withinBlock(a.shown, child, reply) {
		t.Fatal("the reply was not attached to the submitted child")
	}
}

func TestPastedNamedMentionRunsOnlyWithExplicitAction(t *testing.T) {
	const prompt = "@editor Draft a heading"
	h := dailyHarness(t, map[string]string{
		"pages/Note.md": "- Launch brief\n  id:: " + agentTestAnchor + "\n  - \n",
	})
	a := h.a
	s := a.daily
	fakeCodex(t, h)
	profile := addTestAgent(t, s, "editor", "")
	a.focusDaily(agentTestAnchor)
	h.tt.Frame()
	_, anchor := a.g.block(agentTestAnchor)
	child := anchor.Children[0]
	a.edit(child, 0)
	h.tt.Frame()
	h.tt.SetClipboard(prompt)
	h.key(ui.Cmd, ui.KeyV)
	h.tt.Frame()
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if len(s.queue) != 0 || len(s.Records) != 0 || child.Content != prompt {
		t.Fatal("pasting then pressing Enter should only save the text")
	}
	h.notShown("Run agent", "Send to @editor")
	a.edit(child, runeLen(prompt))
	h.tt.Frame()
	h.shown("⇧⌘↵ Send to @editor")
	h.key(ui.Shift, ui.KeyF10)
	h.tt.Frame()
	h.chooseMenu("Send to @editor")
	h.tt.Frame()
	finishFakeDaily(t, h)
	record := s.agentThreadAt(child.ID)
	if record == nil || record.Agent.ProfileID != profile.ID || !record.Job.Delivered ||
		!strings.Contains(record.Job.Input, "Draft a heading") || len(s.Records) != 1 {
		t.Fatalf("the pasted child did not start a named turn: %+v", record)
	}
}

func TestRunSavedAgentMentionExplainsInvalidRows(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/Example.md": "- @agent Top level\n- Draft\n  - @missing An unknown agent\n"})
	h.a.show(place{p: h.a.g.find("Example")})
	h.tt.Frame()
	for _, tc := range []struct{ text, shown, notice string }{
		{"@agent Top level", "To @agent Top level", "Put the agent mention in a child block under the note or task it should use."},
		{"@missing An unknown agent", "@missing An unknown agent", "No agent named @missing. Check the handle in Agents."},
	} {
		if err := h.tt.RightClick(tc.shown); err != nil {
			t.Fatal(err)
		}
		handle, _ := agentMention(tc.text)
		h.chooseMenu("Send to @" + handle)
		h.shown(tc.notice)
	}
	if len(h.a.daily.Records) != 0 || len(h.a.daily.queue) != 0 {
		t.Fatal("an invalid saved mention entered the submission pipeline")
	}
}

func TestAgentMentionTypedCharacterByCharacterSubmitsOnEnter(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/Example.md": "- TODO Draft the agenda\n  id:: " + agentTestAnchor + "\n  - \n"})
	fakeCodex(t, h)
	h.a.focusDaily(agentTestAnchor)
	h.tt.Frame()
	_, task := h.a.g.block(agentTestAnchor)
	child := task.Children[0]
	h.a.edit(child, 0)
	h.tt.Frame()
	h.typeEach("@agent")
	if h.a.ac == nil || h.a.ac.kind != tokAgent || !h.a.daily.input.typed {
		t.Fatal("expected typed input observation and an open mention picker")
	}
	if _, ok := h.tt.Find("↵ Send to @agent"); !ok {
		t.Fatal("the editor did not show the plain Enter hint")
	}
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	finishFakeDaily(t, h)
	record := h.a.daily.Records[task.ID]
	if record == nil || record.Job.Child != child.ID || !record.Job.Delivered {
		t.Fatal("the exact built-in mention was consumed by autocomplete")
	}
}

func TestSendSavedAgentMentionShortcut(t *testing.T) {
	const prompt = "@agent Draft the email"
	h := dailyHarness(t, map[string]string{
		"pages/Example.md": "- TODO Agenda\n  id:: " + agentTestAnchor + "\n  - " + prompt + "\n  - @missing Check\n",
	})
	a, s := h.a, h.a.daily
	fakeCodex(t, h)
	a.focusDaily(agentTestAnchor)
	h.tt.Frame()
	_, task := a.g.block(agentTestAnchor)
	child, invalid := task.Children[0], task.Children[1]
	h.notShown("Run agent", "Send to @agent")
	a.edit(invalid, runeLen(invalid.Content))
	h.tt.Frame()
	h.notShown("Send to @missing")
	h.key(ui.Cmd|ui.Shift, ui.KeyEnter)
	h.tt.Frame()
	h.shown("No agent named @missing")
	if len(s.Records) != 0 || len(s.queue) != 0 || a.editing != invalid {
		t.Fatal("the invalid shortcut modified the outline or submitted")
	}

	a.edit(child, 0)
	h.tt.Frame()
	h.shown("⇧⌘↵ Send to @agent")
	if path := os.Getenv("GROVE_AGENT_SEND_SHOT"); path != "" {
		a.notice = ""
		h.tt.Advance(300 * time.Millisecond)
		out, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(out, h.tt.Image())
		closeErr := out.Close()
		if err != nil || closeErr != nil {
			t.Fatalf("encode preview: %v, close: %v", err, closeErr)
		}
	}
	s.planning = make(chan codexResult)
	h.key(ui.Cmd|ui.Shift, ui.KeyEnter)
	h.tt.Frame()
	h.shown("Queued · @agent")
	if len(s.queue) != 1 || len(task.Children) != 2 {
		t.Fatal("the shortcut should queue the existing block without adding a sibling")
	}
	a.edit(child, runeLen(child.Content))
	h.tt.Frame()
	h.notShown("Send to @agent")
	h.key(ui.Cmd|ui.Shift, ui.KeyEnter)
	h.tt.Frame()
	h.shown("This mention was already submitted.")
	if len(s.queue) != 1 {
		t.Fatal("the same saved mention queued twice")
	}
	s.planning = nil
	h.tt.Frame()
	finishFakeDaily(t, h)
	if r := s.Records[task.ID]; r == nil || r.Job.Child != child.ID || !r.Job.Delivered {
		t.Fatal("the saved shortcut did not deliver a reply")
	}

	a.edit(task, runeLen(task.Content))
	h.tt.Frame()
	h.key(ui.Cmd, ui.KeyEnter)
	h.tt.Frame()
	if marker(task.Content) != "DOING" {
		t.Fatalf("Cmd+Enter no longer cycles TODO: %q", task.Content)
	}
}
