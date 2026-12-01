package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

const agentTestAnchor = "3c28a465-d632-44bf-aacd-0199a26bd932"

func addTestAgent(t *testing.T, s *dailyState, handle, model string) agentProfile {
	t.Helper()
	p, err := s.saveAgent(agentProfile{Handle: handle, Name: handle, Engine: codexAgent, Model: model, Instructions: "Keep the answer short."})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func namedTestRecords(s *dailyState, profile agentProfile) map[string]*dailyRecord {
	records := map[string]*dailyRecord{}
	for id, r := range s.Records {
		if r.Agent != nil && r.Agent.ProfileID == profile.ID {
			records[id] = r
		}
	}
	return records
}

func TestNamedAgentsOutlineThreadsSurviveReopen(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/Project.md": "- Project note\n  id:: " + agentTestAnchor + "\n"})
	root := fakeCodex(t, h)
	s := h.a.daily
	editor := addTestAgent(t, s, "Editor", "model-a")
	research := addTestAgent(t, s, "Research", "model-b")
	if _, err := s.saveAgent(agentProfile{Handle: "eDITOR", Name: "Duplicate", Engine: codexAgent}); err == nil {
		t.Fatal("accepted a duplicate handle")
	}
	if _, err := s.saveAgent(agentProfile{Handle: "agent", Name: "Legacy", Engine: codexAgent}); err == nil {
		t.Fatal("accepted the reserved legacy handle")
	}
	original := submitTestInstruction(t, h, agentTestAnchor, "@EDITOR Draft an opening")
	finishFakeDaily(t, h)
	submitTestInstruction(t, h, agentTestAnchor, "@research Summarize the note")
	finishFakeDaily(t, h)

	editRecords, researchRecords := namedTestRecords(s, editor), namedTestRecords(s, research)
	if len(editRecords) != 1 || len(researchRecords) != 1 {
		t.Fatalf("expected one thread per agent, got %d and %d", len(editRecords), len(researchRecords))
	}
	var threadID string
	for id, r := range editRecords {
		threadID = id
		if r.Agent.Anchor != agentTestAnchor || r.Job.Child != original.ID || !r.Job.Delivered || r.Job.Text != "thread-1, turn 1, model model-a" {
			t.Fatalf("editor result = %+v", r.Job)
		}
	}
	for _, r := range researchRecords {
		if !r.Job.Delivered || r.Job.Text != "thread-2, turn 1, model model-b" {
			t.Fatalf("research result = %+v", r.Job)
		}
	}
	raw, err := os.ReadFile(filepath.Join(root, "thread-1.json"))
	if err != nil || !strings.Contains(string(raw), "Keep the answer short.") || strings.Contains(string(raw), "Summarize the note") {
		t.Fatalf("unexpected provider input: %s (%v)", raw, err)
	}
	file, err := os.ReadFile(filepath.Join(h.a.dir, "pages", "Project.md"))
	if err != nil {
		t.Fatal(err)
	}
	disk := core.ParseBytes(file)
	note := disk.At([]int{0})
	for _, want := range []struct{ mention, reply string }{
		{"@EDITOR Draft an opening", "@editor: thread-1"},
		{"@research Summarize the note", "@research: thread-2"},
	} {
		var finished, replied bool
		for _, block := range note.Children {
			if block.Content == want.mention {
				for _, child := range block.Children {
					finished = finished || strings.HasPrefix(child.Content, "Grove status: Ready")
					replied = replied || strings.HasPrefix(child.Content, want.reply)
				}
			}
		}
		if !finished || !replied {
			t.Fatalf("missing nested final status or reply for %q on disk: %s", want.mention, file)
		}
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
	reopened := &harness{t: t, a: a, tt: ui.NewTester(a.view, 1000, 700)}
	editor.Handle = "revise"
	if updated, err := a.daily.saveAgent(editor); err != nil || updated.ID != editor.ID {
		t.Fatalf("rename changed identity: %+v (%v)", updated, err)
	}
	next := submitTestInstruction(t, reopened, original.ID, "@revise + Make it shorter")
	finishFakeDaily(t, reopened)
	r := a.daily.Records[threadID]
	if len(r.Agent.History) != 1 || r.Agent.History[0].Child != original.ID || r.Job.Child != next.ID ||
		r.Job.Text != "thread-1, turn 2, model model-a" || !r.Job.Delivered {
		t.Fatalf("continuation did not preserve thread: %+v %+v", r.Agent, r.Job)
	}
	submitTestInstruction(t, reopened, agentTestAnchor, "@revise Start a new draft")
	finishFakeDaily(t, reopened)
	if len(namedTestRecords(a.daily, editor)) != 2 || a.daily.Records[threadID].Job.Child != next.ID {
		t.Fatal("fresh invocation reused the prior thread")
	}
	editor.Archived = true
	if _, err := a.daily.saveAgent(editor); err != nil {
		t.Fatal(err)
	}
	submitTestInstruction(t, reopened, agentTestAnchor, "@revise Try archived")
	if a.daily.active != "" || len(namedTestRecords(a.daily, editor)) != 2 {
		t.Fatal("archived agent started a new run")
	}
}

func TestNamedAgentProposalAndUndo(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/Project.md": "- Project note\n  id:: " + agentTestAnchor + "\n"})
	fakeCodex(t, h)
	profile := addTestAgent(t, h.a.daily, "editor", "")
	comment := submitTestInstruction(t, h, agentTestAnchor, "@editor /edit Make it more concrete")
	finishFakeDaily(t, h)
	for _, r := range namedTestRecords(h.a.daily, profile) {
		p, anchor := h.a.g.block(agentTestAnchor)
		if r.Job.State != "Needs your review" || anchor.Content != "Project note" || r.Job.Agent.Proposal.Replacement != "Revised project note" {
			t.Fatalf("proposal prematurely applied or unavailable: %+v", r.Job)
		}
		h.a.focusDaily(comment.ID)
		h.tt.Frame()
		h.click("Apply proposed edit")
		h.tt.Frame()
		if anchor.Content != "Revised project note" {
			t.Fatal("approved edit did not apply")
		}
		h.a.undoStep()
		if b := p.doc.At([]int{0}); b.Content != "Project note" {
			t.Fatalf("undo did not restore the source: %q", b.Content)
		}
		h.a.do(core.Op{Op: "set_content", At: []int{0}, Content: "Human edit"})
		h.a.applyAgentNoteChange(r.Job.Agent.Proposal)
		if b := p.doc.At([]int{0}); b.Content != "Human edit" {
			t.Fatal("stale proposal overwrote a human edit")
		}
		return
	}
	t.Fatal("proposal thread missing")
}

func TestNamedAgentCancelAndConnectionStatus(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/Project.md": "- Project note\n  id:: " + agentTestAnchor + "\n"})
	fakeCodex(t, h)
	s := h.a.daily
	profile := addTestAgent(t, s, "editor", "")
	submitTestInstruction(t, h, agentTestAnchor, "@editor wait-for-cancel")
	r := s.Records[s.active]
	h.a.focusDaily(r.Job.Child)
	h.tt.Frame()
	h.click("More")
	h.click("Cancel agent run")
	h.tt.Frame()
	finishFakeDaily(t, h)
	reopenDaily(t, h.a, s.path)
	s = h.a.daily
	if j := s.Records[r.Agent.ID].Job; j.State != "Canceled" || j.Text != "" {
		t.Fatalf("canceled state did not persist: %+v", j)
	}
	source := mcpTaskSource{Server: "custom-wiki", Endpoint: "https://example.org/mcp", TokenEnv: "PRIVATE_MCP_TOKEN"}
	s.Sources = []mcpTaskSource{source}
	profile.Connections = []string{source.recordKey()}
	if _, err := s.saveAgent(profile); err != nil {
		t.Fatal(err)
	}
	submitTestInstruction(t, h, agentTestAnchor, "@editor /app custom-wiki Use the wiki")
	if !strings.Contains(h.a.notice, "Enable agent reads") || s.active != "" || len(namedTestRecords(s, profile)) != 1 {
		t.Fatal("disabled tool access started a named run")
	}
	p, _ := h.a.g.block(agentTestAnchor)
	note := string(core.Serialize(p.doc))
	if strings.Contains(note, source.TokenEnv) || strings.Contains(note, source.Endpoint) {
		t.Fatal("private connection configuration leaked into the note")
	}
}

func TestNamedAgentQueuedRunRecoversFromGraphSettings(t *testing.T) {
	h := open(t, "pages/Project.md", map[string]string{"pages/Project.md": "- Project note\n  id:: " + agentTestAnchor + "\n"})
	h.a.startDailyFeature()
	fakeCodex(t, h)
	s := h.a.daily
	profile := addTestAgent(t, s, "editor", "")
	// An occupied provider slot leaves the explicit Enter in the durable queue.
	s.planning = make(chan codexResult)
	child := submitTestInstruction(t, h, agentTestAnchor, "@editor Draft the summary")
	if s.active != "" || len(namedTestRecords(s, profile)) != 1 {
		t.Fatal("mention did not wait in the queue")
	}
	h.a.closeAll()

	a, err := newApp(h.a.dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.closeAll)
	a.startDailyFeature()
	a.daily.buildBridge = s.buildBridge
	reopened := &harness{t: t, a: a, tt: ui.NewTester(a.view, 1000, 700)}
	reopened.tt.Frame()
	finishFakeDaily(t, reopened)
	for _, r := range namedTestRecords(a.daily, profile) {
		if r.Job.Child == child.ID && r.Job.Delivered {
			return
		}
	}
	t.Fatal("queued invocation did not resume and deliver after reopen")
}

func TestNamedAgentSettingsCreatesProfile(t *testing.T) {
	h := dailyHarness(t, page("- Project note\n"))
	h.tt.SetSize(1000, 1300) // the form leads with identity: avatar, name, handle, description
	fakeCodex(t, h)
	h.tt.Frame()
	h.click("Agents")
	h.tt.Advance(200 * time.Millisecond)
	h.click("New agent")
	h.tt.Advance(200 * time.Millisecond)
	fillSourceField(h, "Display name", "Copy Editor")
	fillSourceField(h, "Mention handle", "Copy-Edit")
	h.click("Save agent")
	h.tt.Frame()
	h.shown("Copy Editor", "Threads")
	p, ok := h.a.daily.agentByHandle("COPY-EDIT")
	if !ok || p.Name != "Copy Editor" || p.Engine != codexAgent || p.ID == "" {
		t.Fatalf("settings did not create a usable profile: %+v", p)
	}
}

func TestNamedAgentPickerAndContinueFromDirectory(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/Project.md": "- Project note\n  id:: " + agentTestAnchor + "\n"})
	fakeCodex(t, h)
	p := addTestAgent(t, h.a.daily, "editor", "")
	h.a.focusDaily(agentTestAnchor)
	h.tt.Frame()
	page, root := h.a.g.block(agentTestAnchor)
	child := core.AppendBlock(page.doc, root, "")
	h.a.dailyEdit(page)
	h.a.edit(child, 0)
	h.tt.Frame()
	h.tt.Type("@ed")
	h.tt.Frame()
	if _, ok := h.tt.AccessByRole(ui.RoleButton, "@editor"); !ok {
		t.Fatal("the picker does not expose an accessible agent choice")
	}
	h.tt.Key(0, ui.KeyTab)
	h.tt.Frame()
	if h.a.text != "@editor " || h.a.daily.active != "" {
		t.Fatalf("choosing a mention submitted a run or inserted the wrong text: %q", h.a.text)
	}
	h.tt.Type("Draft the first line")
	h.tt.Frame()
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Frame()
	finishFakeDaily(t, h)
	r := h.a.daily.agentThreadAt(child.ID)
	if r == nil {
		t.Fatal("picked handle did not dispatch")
	}
	h.click("Agents")
	h.tt.Frame()
	h.click("@editor")
	h.tt.Frame()
	if h.a.agentView || agentNoteID(h.a.shown) != p.ID {
		t.Fatal("directory did not open the profile")
	}
	h.click("Open in note")
	h.tt.Frame()
	if h.a.agentView || h.a.zoom != child {
		t.Fatal("open in note did not find the original mention")
	}
	h.click("Continue thread")
	h.tt.Frame()
	if h.a.editing == nil || h.a.text != "@editor + " || h.a.daily.active != "" {
		t.Fatalf("continuation did not open for editing: %q", h.a.text)
	}
	h.tt.Type("Add the next step")
	h.tt.Frame()
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Frame()
	finishFakeDaily(t, h)
	if len(r.Agent.History) != 1 || r.Thread != "thread-1" || !r.Job.Delivered {
		t.Fatal("in-thread continuation did not reuse the provider thread")
	}
	h.a.goBack()
	h.tt.Frame()
	if h.a.agentView || agentNoteID(h.a.shown) != p.ID {
		t.Fatal("Back did not return to the profile")
	}
}

func TestNamedAgentDismissProposal(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/Project.md": "- Project note\n  id:: " + agentTestAnchor + "\n"})
	fakeCodex(t, h)
	addTestAgent(t, h.a.daily, "editor", "")
	comment := submitTestInstruction(t, h, agentTestAnchor, "@editor /edit Tighten this")
	finishFakeDaily(t, h)
	h.a.focusDaily(comment.ID)
	h.tt.Frame()
	h.click("Dismiss proposal")
	h.tt.Frame()
	path := h.a.daily.path
	reopenDaily(t, h.a, path)
	proposal := h.a.daily.agentThreadAt(comment.ID).Job.Agent.Proposal
	if !proposal.Dismissed {
		t.Fatal("proposal dismissal was lost after reopening")
	}
	h.a.applyAgentNoteChange(proposal)
	_, anchor := h.a.g.block(agentTestAnchor)
	if anchor.Content != "Project note" {
		t.Fatal("dismissed proposal applied an edit")
	}
}
