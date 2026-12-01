package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

func TestNamedAgentNotesMemoryAcrossRestart(t *testing.T) {
	h := dailyHarness(t, map[string]string{
		"pages/Project.md":         "- Project note\n  id:: " + agentTestAnchor + "\n",
		"pages/agents___editor.md": "- Ordinary note occupying the preferred name\n",
	})
	root := fakeCodex(t, h)
	s := h.a.daily
	editor := addTestAgent(t, s, "editor", "")
	research := addTestAgent(t, s, "research", "")
	first := submitTestInstruction(t, h, agentTestAnchor, "@editor remember that release notes use violet bullets")
	if s.active != "" {
		t.Fatal("remembering used a model")
	}
	if receipt, ok := s.MemoryReceipts[first.ID]; !ok || receipt.After != "release notes use violet bullets" {
		t.Fatalf("memory receipt missing: %+v", receipt)
	}
	note, err := h.a.agentNote(editor)
	if err != nil || note == nil || agentNoteID(note) != editor.ID || note.name == "agents/editor" {
		t.Fatalf("typed note migration did not handle the name collision: %+v %v", note, err)
	}
	legacy, err := os.ReadFile(filepath.Join(h.a.dir, "pages", "agents___editor.md"))
	if err != nil || string(legacy) != "- Ordinary note occupying the preferred name\n" {
		t.Fatal("existing note was overwritten")
	}
	memory := agentSection(note, "memory")
	if len(memory.Children) != 1 || property(memory.Children[0], "remembered-from") != "(("+first.ID+"))" {
		t.Fatalf("memory was not sourced: %+v", memory.Children)
	}
	h.click("Undo memory change")
	h.tt.Frame()
	if section := agentSection(note, "memory"); len(section.Children) != 0 {
		t.Fatal("Undo did not remove the exact remembered entry")
	}
	h.a.redoStep()
	h.tt.Frame()
	if section := agentSection(note, "memory"); len(section.Children) != 1 {
		t.Fatal("Redo did not restore the memory entry")
	}
	if err := h.a.dailySave(note); err != nil {
		t.Fatal(err)
	}

	h.a.closeAll()
	a, err := newApp(h.a.dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.closeAll)
	a.clock = h.a.clock
	reopenDaily(t, a, s.path)
	a.daily.buildBridge = s.buildBridge
	reopened := &harness{t: t, a: a, tt: ui.NewTester(a.view, 1100, 1600)}
	migrated, err := a.agentNote(editor)
	if err != nil || migrated.rel != note.rel {
		t.Fatalf("agent note was not found by ID after restart: %v", err)
	}
	readInput := func(r *dailyRecord) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(root, r.Thread+".json"))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	job := submitTestInstruction(t, reopened, agentTestAnchor, "@editor Start the release draft")
	finishFakeDaily(t, reopened)
	editorThread := a.daily.agentThreadAt(job.ID)
	if editorThread.Job.Agent.MemoryCount != 1 || !strings.Contains(readInput(editorThread), "violet bullets") {
		t.Fatal("new thread did not read memory after restart")
	}
	other := submitTestInstruction(t, reopened, agentTestAnchor, "@research Start a separate release draft")
	finishFakeDaily(t, reopened)
	otherThread := a.daily.agentThreadAt(other.ID)
	if otherThread.Agent.ProfileID != research.ID || strings.Contains(readInput(otherThread), "violet bullets") {
		t.Fatal("other agent received this agent's memory")
	}
	edit := submitTestInstruction(t, reopened, agentTestAnchor, "@editor correct release notes use violet bullets -> release notes use numbered lists")
	if receipt := a.daily.MemoryReceipts[edit.ID]; receipt.Before != "release notes use violet bullets" ||
		receipt.After != "release notes use numbered lists" || receipt.Entry != a.daily.MemoryReceipts[first.ID].Entry {
		t.Fatalf("explicit correction did not update the original entry: %+v", receipt)
	}
	follow := submitTestInstruction(t, reopened, job.ID, "@editor + Restate the current format")
	finishFakeDaily(t, reopened)
	followThread := a.daily.agentThreadAt(follow.ID)
	if !strings.Contains(readInput(followThread), "numbered lists") || strings.Contains(readInput(followThread), "violet bullets") {
		t.Fatal("continuation carried stale memory")
	}
	forget := submitTestInstruction(t, reopened, agentTestAnchor, "@editor forget release notes use numbered lists")
	if receipt := a.daily.MemoryReceipts[forget.ID]; receipt.Action != "forget" {
		t.Fatalf("the exact memory entry was not removed: %s", a.notice)
	}
	after := submitTestInstruction(t, reopened, agentTestAnchor, "@editor Start another new thread")
	if a.daily.finished != nil {
		finishFakeDaily(t, reopened)
	}
	latest := a.daily.agentThreadAt(after.ID)
	if latest == nil || !latest.Job.Delivered {
		t.Fatalf("the new thread after forgetting did not complete: block %q, notice %q", after.Content, a.notice)
	}
	if got := readInput(latest); strings.Contains(got, "numbered lists") || strings.Contains(got, "violet bullets") {
		t.Fatal("forgotten memory appeared in a fresh thread")
	}
}

func TestNamedAgentNoteUsesEditableSectionsAndRedactsMemory(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/Project.md": "- Project note\n  id:: " + agentTestAnchor + "\n"})
	fakeCodex(t, h)
	p := addTestAgent(t, h.a.daily, "editor", "")
	note, err := h.a.agentNote(p)
	if err != nil {
		t.Fatal(err)
	}
	instructions := agentSection(note, "instructions")
	if err := core.ApplyOps(note.doc, []core.Op{
		{Op: "set_content", At: note.doc.PathOf(instructions), Content: "Working guidance"},
		{Op: "set_content", At: note.doc.PathOf(instructions.Children[0]), Content: addSupertag("Use plain English only.", agentKind("instructions").tag)},
	}); err != nil {
		t.Fatal(err)
	}
	skill := core.AppendBlock(note.doc, agentSection(note, "skills"), "Release summary")
	core.AppendBlock(note.doc, skill, "List user-visible changes first.")
	if err := tagAgentItem(note.doc, skill, agentKind("skills"), note.name); err != nil {
		t.Fatal(err)
	}
	h.a.dailyEdit(note)
	if err := h.a.dailySave(note); err != nil {
		t.Fatal(err)
	}
	submitTestInstruction(t, h, agentTestAnchor, "@editor remember that API key: sk-ant-fixtureshouldnotpersist")
	raw, err := os.ReadFile(filepath.Join(h.a.dir, note.rel))
	if err != nil || strings.Contains(string(raw), "fixtureshouldnotpersist") || !strings.Contains(string(raw), "«redacted»") {
		t.Fatalf("memory secret redaction did not preserve the note safely: %v", err)
	}
	job := submitTestInstruction(t, h, agentTestAnchor, "@editor /skill Release summary: Draft the summary")
	finishFakeDaily(t, h)
	r := h.a.daily.agentThreadAt(job.ID)
	if r.Job.Agent.Skill != "Release summary" || !strings.Contains(r.Job.Input, "Use plain English only.") ||
		!strings.Contains(r.Job.Input, "List user-visible changes first.") || strings.Contains(r.Job.Input, "Keep the answer short.") {
		t.Fatal("the provider did not use the edited note and selected skill")
	}
}

func TestNamedAgentFeedbackRequiresAnExplicitSave(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/Project.md": "- Project note\n  id:: " + agentTestAnchor + "\n"})
	fakeCodex(t, h)
	h.tt.SetSize(1100, 1000)
	editor := addTestAgent(t, h.a.daily, "editor", "")
	first := submitTestInstruction(t, h, agentTestAnchor, "@editor /feedback The draft was too long.")
	if h.a.daily.finished != nil {
		finishFakeDaily(t, h)
	}
	note, err := h.a.agentNote(editor)
	if err != nil {
		t.Fatal(err)
	}
	if len(agentSection(note, "memory").Children) != 0 {
		t.Fatal("an inference wrote memory without consent")
	}
	h.a.focusDaily(first.ID)
	h.tt.Frame()
	h.click("Save to memory")
	h.tt.Frame()
	if entries := agentSection(note, "memory").Children; len(entries) != 1 || agentEntryText(entries[0].Content) != "Release summaries are concise." {
		t.Fatal("approved suggestion did not become memory")
	}
	second := submitTestInstruction(t, h, agentTestAnchor, "@editor /feedback Try a different form of guidance.")
	if h.a.daily.finished != nil {
		finishFakeDaily(t, h)
	}
	h.a.focusDaily(second.ID)
	h.tt.Frame()
	h.click("Dismiss suggestion")
	h.tt.Frame()
	if r := h.a.daily.agentThreadAt(second.ID); !r.Job.Agent.MemorySuggestion.Dismissed {
		t.Fatal("dismissal did not record the decision")
	}
	if len(agentSection(note, "memory").Children) != 1 {
		t.Fatal("dismissing a suggestion changed memory")
	}
}

func TestNamedAgentMemoryLimitAndHandleAlias(t *testing.T) {
	h := dailyHarness(t, nil)
	p := addTestAgent(t, h.a.daily, "editor", "")
	page, err := h.a.agentNote(p)
	if err != nil {
		t.Fatal(err)
	}
	section := agentSection(page, "memory")
	for range agentMemoryLimit + 2 {
		entry := core.AppendBlock(page.doc, section, "A short entry.")
		if err := tagAgentItem(page.doc, entry, agentKind("memory"), page.name); err != nil {
			t.Fatal(err)
		}
	}
	h.a.g.reindex(page)
	if _, read, skipped := h.a.agentEntriesText(page, "memory", agentMemoryLimit, agentMemoryBytes); read != 100 || skipped != 2 {
		t.Fatalf("loaded %d entries, skipped %d", read, skipped)
	}
	p.Handle = "reviser"
	p, err = h.a.daily.saveAgent(p)
	if err != nil {
		t.Fatal(err)
	}
	if alias, ok := h.a.daily.agentByHandle("EDITOR"); !ok || alias.ID != p.ID {
		t.Fatal("renaming did not preserve the original handle alias")
	}
	if note, err := h.a.agentNote(p); err != nil || note != page {
		t.Fatalf("renaming orphaned the agent note: %v", err)
	}
}
