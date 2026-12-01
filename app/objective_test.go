package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

func TestObjectiveArchivesAndReopensFromItsWorkNote(t *testing.T) {
	h := dailyHarness(t, map[string]string{
		"pages/Grove.md": "- Add Teal\n  id:: " + agentTestAnchor + "\n  - Specification\n    - Preserve this detail\n  - \n- Another objective\n",
	})
	a, s := h.a, h.a.daily
	fakeCodex(t, h)
	profile, err := s.saveAgent(agentProfile{Handle: "builder", Name: "Builder", Engine: codexAgent})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	dir, err = projectCheckout(dir, a.dir, filepath.Dir(s.path))
	if err != nil {
		t.Fatal(err)
	}
	p := a.g.find("Grove")
	if !a.setProjectFolder(p.rel, dir) {
		t.Fatal("checkout was not linked")
	}
	a.show(place{p: p})
	h.tt.Frame()
	_, origin := a.g.block(agentTestAnchor)
	detailID := a.blockID(acItem{p: p, b: origin.Children[0].Children[0]})

	run := func(child *core.Block, mention string) *dailyRecord {
		t.Helper()
		a.edit(child, 0)
		h.tt.Frame()
		h.typeEach(mention)
		h.key(0, ui.KeyEnter)
		h.tt.Frame()
		finishFakeDaily(t, h)
		r := s.agentThreadAt(child.ID)
		if r == nil || r.Agent.ProfileID != profile.ID || r.Job.State != "Ready" || !r.Job.Delivered {
			t.Fatalf("missing successful agent run: %+v", r)
		}
		return r
	}
	agent := run(origin.Children[1], "@builder Add Teal")
	thread := agent.Thread
	if box, ok := h.tt.AccessByRole(ui.RoleCheckBox, "Complete objective"); !ok || box.Checked {
		t.Fatal("an accepted mention did not add an open checkbox")
	}
	h.click("Complete objective")
	h.tt.Frame()
	_, origin = a.g.block(agentTestAnchor)
	if p.doc.Blocks[len(p.doc.Blocks)-1] != origin || property(origin, objectiveProperty) != objectiveDone || len(origin.Children) != 1 {
		t.Fatalf("source did not retain a compact completed item: %s", core.Serialize(p.doc))
	}
	if box, ok := h.tt.AccessByRole(ui.RoleCheckBox, "Open completed work"); !ok || !box.Checked {
		t.Fatal("completed objective does not have a checked control")
	}
	work, root := a.g.block(workRecordID(agentTestAnchor))
	if work == nil || work == p || !strings.Contains(origin.Children[0].Content, "[["+work.name+"]]") ||
		!strings.Contains(root.Content, "(("+agentTestAnchor+"))") {
		t.Fatal("work note and source do not link to each other")
	}
	if p2, detail := a.g.block(detailID); p2 != work || detail == nil || detail.Content != "Preserve this detail" {
		t.Fatal("archived specification lost its block link")
	}
	_, reply := a.g.block(importedID("reply:" + agent.Job.ID))
	h.click("Open completed work")
	h.tt.Frame()
	if a.shown != work {
		t.Fatal("checkbox did not open the work note")
	}
	follow := core.AppendBlock(work.doc, reply, "")
	a.dailyEdit(work)
	h.tt.Frame()
	next := run(follow, "@builder Verify Teal survives restart")
	if next.Thread != thread || next != agent || next.Job.Agent.Project != dir ||
		!strings.Contains(next.Job.ObjectiveContext, "Preserve this detail") {
		t.Fatal("work note did not continue the same thread, checkout and context")
	}
	if property(origin, objectiveProperty) != objectiveDoing {
		t.Fatal("the fresh mention did not reopen the original objective")
	}
	_, followReply := a.g.block(importedID("reply:" + next.Job.ID))
	h.shown("To @builder Verify Teal survives restart", "Reply · @builder:")
	for _, turn := range []*core.Block{reply, follow, followReply} {
		ri, ok := a.rowOf[turn]
		if !ok || a.rows[ri].depth != a.rows[a.rowOf[reply]].depth {
			t.Fatal("the request and reply should be shown at the same outline level")
		}
	}
	h.click("Complete objective")
	h.tt.Frame()
	if again, b := a.g.block(workRecordID(agentTestAnchor)); again != work || b == nil || !strings.Contains(string(core.Serialize(again.doc)), follow.Content) {
		t.Fatal("re-completing did not preserve the same work note and follow-up")
	}
	fresh := loadGraph(a.dir)
	if source, b := fresh.block(agentTestAnchor); source == nil || b == nil || property(b, objectiveProperty) != objectiveDone {
		t.Fatal("objective state did not survive reload from Markdown")
	}
	if p2, detail := fresh.block(detailID); p2 == nil || p2.rel != work.rel || detail == nil {
		t.Fatal("archived block ID did not survive reload from Markdown")
	}
}

func TestObjectiveCompletionRequiresVerifiedCommand(t *testing.T) {
	run := &agentRun{Project: "/workspace/grove", CompletionCheck: objectiveCompletionCheck("Fix it. Mark this done if `go test ./app` passes.")}
	success, fail := 0, 1
	item := codexItem{Type: "commandExecution", Cwd: run.Project, Command: "go test ./app", Status: "completed", ExitCode: &success}
	job := dailyJob{Agent: run}
	check := func(items ...codexItem) bool {
		return codexOutput("thread", codexTurn{Status: "completed", Items: items}, "READY: Updated and tested.", job).CompletionVerified
	}
	if run.CompletionCheck == "" || !check(item) {
		t.Fatal("successful authorized command was not recognized")
	}
	if check() || objectiveCompletionCheck("Do not mark this done if `go test ./app` passes.") != "" {
		t.Fatal("unverified or negated authorization was accepted")
	}
	failed := item
	failed.ExitCode = &fail
	if check(item, failed) {
		t.Fatal("an old success masked a newer failure")
	}
	item.Cwd = "/workspace/sibling"
	if check(item) {
		t.Fatal("check used the wrong checkout")
	}
}

func TestObjectiveArchiveRecoversAfterOnlyWorkNoteWasWritten(t *testing.T) {
	const history = "4f2618bd-e4b6-4cd3-8e3e-b08a4c8e793f"
	const source = "pages/Source.md"
	const work = "pages/History.md"
	before := []byte("- Objective\n  id:: " + agentTestAnchor + "\n  grove-objective:: doing\n  - Evidence\n    id:: " + history + "\n")
	after := []byte("- Objective\n  id:: " + agentTestAnchor + "\n  grove-objective:: done\n  - [[History]]\n    id:: " + workSummaryID(agentTestAnchor) + "\n")
	record := []byte("- Objective: ((" + agentTestAnchor + "))\n  id:: " + workRecordID(agentTestAnchor) + "\n  grove-work-origin:: " + agentTestAnchor + "\n  - Evidence\n    id:: " + history + "\n")
	h := dailyHarness(t, map[string]string{source: string(before), work: string(record)})
	a := h.a
	journal := a.objectiveJournal()
	if err := writeDailyJSON(journal, []objectiveWrite{
		{Rel: work, After: record}, {Rel: source, Before: before, After: after},
	}); err != nil {
		t.Fatal(err)
	}
	a.recoverObjectiveArchive()
	if _, err := os.Stat(journal); !os.IsNotExist(err) {
		t.Fatal("recovery did not remove the completed journal")
	}
	if disk, err := os.ReadFile(filepath.Join(a.dir, source)); err != nil || string(disk) != string(after) {
		t.Fatalf("source was not recovered: %q, %v", disk, err)
	}
	if p, b := a.g.block(history); p == nil || p.rel != work || b == nil || b.Content != "Evidence" {
		t.Fatal("the recovered outline did not retain the moved block")
	}
}
