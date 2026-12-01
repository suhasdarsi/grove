package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

const (
	defaultTestTask      = "fbedd54c-1d37-4651-a5a4-cbbbc376858e"
	defaultTestFreshTask = "4013a1aa-e103-404e-9c0f-dceb1a0040ce"
)

func defaultTestGraph() map[string]string {
	return map[string]string{
		"pages/Project.md": "- TODO Original release task\n  id:: " + defaultTestTask +
			"\n- TODO Fresh release task\n  id:: " + defaultTestFreshTask +
			"\n- Ordinary release note\n  id:: " + agentTestAnchor + "\n",
		"pages/agents___agent.md": "- This ordinary page already exists.\n",
	}
}

func waitDefaultTurn(t *testing.T, h *harness) {
	t.Helper()
	if h.a.daily.finished != nil {
		finishFakeDaily(t, h)
	}
}

func TestDefaultAgentKeepsLegacyThreadsAndIsolatesMemoryAcrossRestart(t *testing.T) {
	h := dailyHarness(t, defaultTestGraph())
	root := fakeCodex(t, h)
	s := h.a.daily
	legacy := submitTestInstruction(t, h, defaultTestTask, "@agent")
	waitDefaultTurn(t, h)
	task := s.Records[defaultTestTask]
	_, reply := h.a.g.block(importedID("reply:" + task.Job.ID))
	if task.Agent != nil || task.Job.Child != legacy.ID || !task.Job.Delivered || reply == nil || reply.Content != "@agent: Draft agenda" {
		t.Fatalf("legacy task hand-off changed: %+v", task.Job)
	}
	oldProviderThread := task.Thread

	h.click("Agents")
	h.tt.Frame()
	h.click("@agent")
	h.tt.Frame()
	page := h.a.shown
	if agentNoteID(page) != defaultAgentID || len(s.Agents) != 0 || page.name == "agents/agent" {
		t.Fatal("the default agent did not open a distinct typed note")
	}
	h.shown("#instructions | Agent = @agent", "#memories | Agent = @agent", "#skills | Agent = @agent", "Open in note")
	h.click("Open in note")
	h.tt.Frame()
	if h.a.zoom == nil || h.a.zoom.ID != defaultTestTask {
		t.Fatal("the default note did not link to the existing task thread")
	}
	instructions := agentSection(page, "instructions")
	entry := core.AppendBlock(page.doc, instructions, "Use release language that a new customer can understand.")
	if err := tagAgentItem(page.doc, entry, agentKind("instructions"), page.name); err != nil {
		t.Fatal(err)
	}
	h.a.dailyEdit(page)
	if err := h.a.dailySave(page); err != nil {
		t.Fatal(err)
	}
	remember := submitTestInstruction(t, h, defaultTestTask, "@agent remember that release notes use cobalt titles")
	if r := s.MemoryReceipts[remember.ID]; r.Profile != defaultAgentID || r.After != "release notes use cobalt titles" || s.active != "" {
		t.Fatalf("the task-child remember did not reach the built-in note: %+v", r)
	}
	h.shown("Grove status: Saved to @agent memory", "Open memory")
	h.click("Open memory")
	h.tt.Frame()
	if h.a.shown != page || h.a.zoom == nil || agentEntryText(h.a.zoom.Content) != "release notes use cobalt titles" {
		t.Fatal("the memory acknowledgement did not open the saved entry")
	}

	read := func(thread string) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(root, thread+".json"))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	h.a.closeAll()
	a, err := newApp(h.a.dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.closeAll)
	reopenDaily(t, a, s.path)
	a.clock, a.daily.buildBridge = h.a.clock, s.buildBridge
	reopened := &harness{t: t, a: a, tt: ui.NewTester(a.view, 1120, 1100)}
	addTestAgent(t, a.daily, "editor", "")
	submitTestInstruction(t, reopened, defaultTestFreshTask, "@agent Draft from the current guidance")
	waitDefaultTurn(t, reopened)
	fresh := a.daily.Records[defaultTestFreshTask]
	if fresh == nil || !fresh.Job.Delivered || fresh.Thread == oldProviderThread || fresh.Job.TaskAgent.MemoryCount != 1 {
		t.Fatal("a new task did not use the built-in's saved memory after restart")
	}
	if got := read(fresh.Thread); !strings.Contains(got, "cobalt titles") || !strings.Contains(got, "a new customer") {
		t.Fatal("default provider input missed its memory or instructions")
	}
	named := submitTestInstruction(t, reopened, agentTestAnchor, "@editor Draft separate copy")
	waitDefaultTurn(t, reopened)
	record := a.daily.agentThreadAt(named.ID)
	if record == nil || strings.Contains(read(record.Thread), "cobalt titles") {
		t.Fatal("the named agent received built-in memory")
	}
	correct := submitTestInstruction(t, reopened, agentTestAnchor, "@agent correct release notes use cobalt titles -> release notes use plain titles")
	if r := a.daily.MemoryReceipts[correct.ID]; r.After != "release notes use plain titles" {
		t.Fatalf("ordinary-note correction was not recorded: %+v", r)
	}
	ordinary := submitTestInstruction(t, reopened, agentTestAnchor, "@agent Draft a new release note")
	waitDefaultTurn(t, reopened)
	record = a.daily.agentThreadAt(ordinary.ID)
	if record == nil || !record.Job.Delivered || record.Agent.ProfileID != defaultAgentID || !strings.Contains(read(record.Thread), "plain titles") {
		t.Fatal("the built-in did not run a scoped thread under an ordinary note")
	}
	forget := submitTestInstruction(t, reopened, agentTestAnchor, "@agent forget release notes use plain titles")
	if r := a.daily.MemoryReceipts[forget.ID]; r.Action != "forget" {
		t.Fatalf("ordinary-note forget was not recorded: %+v", r)
	}
	original, err := os.ReadFile(filepath.Join(a.dir, "pages", "agents___agent.md"))
	if err != nil || string(original) != "- This ordinary page already exists.\n" {
		t.Fatal("the built-in overwrote the same-name ordinary page")
	}
	if len(a.daily.Agents) != 1 || a.daily.Records[defaultTestTask].Thread != oldProviderThread {
		t.Fatal("the built-in acquired a named profile or displaced the saved legacy thread")
	}
}

func TestDefaultAgentShots(t *testing.T) {
	out := os.Getenv("GROVE_DEFAULT_AGENT_SHOTS")
	if out == "" {
		t.Skip("set GROVE_DEFAULT_AGENT_SHOTS to render the built-in agent")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{false, true} {
		h := dailyHarness(t, defaultTestGraph())
		h.tt.SetSize(1200, 920)
		h.tt.SetScale(1.5)
		h.tt.SetTitleBar(lightsBar)
		h.tt.SetDark(dark)
		fakeCodex(t, h)
		h.a.daily.agentProviders[codexAgent] = agentProviderStatus{Status: "Signed in with ChatGPT", Ready: true}
		submitTestInstruction(t, h, defaultTestTask, "@agent")
		waitDefaultTurn(t, h)
		saved := submitTestInstruction(t, h, agentTestAnchor, "@agent remember that release summaries use bullets")
		capture := func(name string, want ...string) {
			t.Helper()
			h.tt.Advance(300 * time.Millisecond)
			mustShow(t, h, 1.5, name, want)
			file, err := os.Create(filepath.Join(out, name+"-"+pick(dark, "dark", "light")+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			if err := png.Encode(file, h.tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
		h.a.focusDaily(saved.ID)
		capture("saved-memory", "Open memory", "Undo memory change", "release summaries use bullets")
		h.click("Agents")
		h.tt.Frame()
		h.click("@agent")
		capture("built-in-note", "Default agent", "1 of 100 memory entries loaded", "remembered-from", "Open in note")
		h.click(saved.Content)
		h.tt.Frame()
		if h.a.zoom != saved {
			t.Fatal("the remembered-from link did not open the original request")
		}
	}
}
