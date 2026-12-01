package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestBoardShowsAndNavigatesOutlineTasks(t *testing.T) {
	h := dailyHarness(t, map[string]string{
		"pages/Grove.md": "- A regular block\n- TODO Attach screenshots\n  - Keep this reference\n- DONE Ship the outline\n",
	})
	h.tt.SetSize(1350, 760)
	a := h.a
	p := a.g.find("Grove")
	a.show(place{p: p})
	h.tt.Frame()
	h.click("Board")
	h.tt.Frame()
	if tab, ok := h.tt.AccessByRole(ui.RoleTab, "Needs you"); !ok || !tab.Selected {
		t.Fatal("the Board should open on Needs you")
	}
	h.click("All tasks")
	h.tt.Frame()
	h.shown("To do", "In progress", "Needs attention", "Done", "Manage Attach screenshots", "Manage Ship the outline")
	open, openOK := h.tt.AccessByRole(ui.RoleButton, "Manage Attach screenshots")
	done, doneOK := h.tt.AccessByRole(ui.RoleButton, "Manage Ship the outline")
	if !openOK || !doneOK || open.Bounds.X >= done.Bounds.X || open.Bounds.Y != done.Bounds.Y {
		t.Fatalf("ready and completed cards should have separate columns: %+v, %+v", open.Bounds, done.Bounds)
	}
	h.click("Manage Attach screenshots")
	h.tt.Advance(250 * time.Millisecond)
	h.shown("Keep this reference", "To do · from Grove", "Manage Attach screenshots")
	inspector, ok := h.tt.Find("More task actions")
	if !ok || inspector.X <= open.Bounds.X {
		t.Fatal("the inspector should open to the right of the board")
	}
	// One close control and one primary action; the rest is behind ···.
	if h.tt.HasText("Close sidebar") || h.tt.HasText("Open in outline") || h.tt.HasText("Task settings") {
		t.Fatalf("the task pane header is still a row of buttons: %q", h.tt.Texts())
	}
	h.click("More task actions")
	h.chooseMenu("Open in outline")
	if a.boardView || a.shown != p || a.zoom != p.doc.Blocks[1] {
		t.Fatal("Board did not open the original task")
	}
	h.click("Back")
	h.tt.Frame()
	h.click("Manage Attach screenshots")
	h.tt.Advance(250 * time.Millisecond)
	h.click("More task actions")
	h.chooseMenu("Task settings")
	h.shown("Task settings", "Agent", "Reason for hold or cancellation", "Complete task")
	h.click("Close task settings")
	h.tt.Frame()
	h.notShown("Reason for hold or cancellation")
	h.click("Complete task")
	h.tt.Frame()
	if !strings.HasPrefix(p.doc.Blocks[1].Content, "DONE ") {
		t.Fatal("Completing a Board task did not update the source")
	}
	h.click("Reopen task")
	h.tt.Frame()
	if !strings.HasPrefix(p.doc.Blocks[1].Content, "TODO ") {
		t.Fatal("Reopening a Board task did not update the source")
	}
}

func TestBoardDependenciesAndAgentHandoffs(t *testing.T) {
	h := dailyHarness(t, map[string]string{
		"pages/Grove.md": "- TODO Design the change\n- TODO Implement the change\n- TODO Review the docs\n",
	})
	fakeCodex(t, h)
	a, s := h.a, h.a.daily
	builder, err := s.saveAgent(agentProfile{Handle: "builder", Name: "Builder", Engine: codexAgent})
	if err != nil {
		t.Fatal(err)
	}
	p := a.g.find("Grove")
	a.show(place{p: p})
	design, build, docs := p.doc.Blocks[0], p.doc.Blocks[1], p.doc.Blocks[2]
	designTask, buildTask, docsTask := boardTask{page: p, block: design}, boardTask{page: p, block: build}, boardTask{page: p, block: docs}
	a.boardDependency(p, build, designTask, false)
	a.boardDependency(p, design, buildTask, false)
	if got := property(design, taskNeeds); got != "" {
		t.Fatalf("cycle was inserted: %s", got)
	}
	if !a.setBoardProperty(p, build, taskAssignee, builder.ID) {
		t.Fatal(a.notice)
	}
	if _, b := loadGraph(a.dir).block(build.ID); b == nil || property(b, taskAssignee) != builder.ID || property(b, taskNeeds) != design.ID {
		t.Fatal("assignment and prerequisite did not survive a graph reload")
	}
	if err := a.startBoardTask(buildTask); err != nil {
		t.Fatal(err)
	}
	if err := a.startBoardTask(docsTask); err != nil {
		t.Fatal(err)
	}
	waiting := s.agentThreadAt(build.Children[0].ID)
	runnable := s.agentThreadAt(docs.Children[0].ID)
	if waiting == nil || runnable == nil || waiting.Agent.ProfileID != builder.ID {
		t.Fatal("Board did not persist both queued requests with the selected assignee")
	}
	waiting.Job.Agent.QueuedAt = runnable.Job.Agent.QueuedAt.Add(-1)
	if state, _, _ := a.boardStatus(build, a.boardTaskActivity()[build]); state != boardWaiting {
		t.Fatalf("build status = %s before prerequisite", state)
	}
	if !a.launchNextAgent() || s.active != runnable.key() || waiting.Job.State != "Queued" {
		t.Fatal("waiting task prevented an eligible task from claiming work")
	}
	finishFakeDaily(t, h)
	a.boardDone(designTask)
	if !a.launchNextAgent() || s.active != waiting.key() {
		t.Fatal("completing the prerequisite did not release the queued work")
	}
	finishFakeDaily(t, h)
	if state, _, actor := a.boardStatus(build, a.boardTaskActivity()[build]); state != boardBlocked || actor != "@builder" {
		t.Fatalf("build status = %s, actor = %s after agent output", state, actor)
	}
	h.a.navigate(place{board: true})
	h.tt.Frame()
	h.click("Manage Implement the change")
	h.tt.Advance(250 * time.Millisecond)
	h.click("Complete task")
	h.tt.Frame()
	_, archived := a.g.block(build.ID)
	if _, work := a.g.block(workRecordID(build.ID)); work == nil || archived == nil || property(archived, objectiveProperty) != objectiveDone {
		t.Fatalf("Board did not archive the completed task: %s", a.notice)
	}
	h.click("More task actions")
	h.chooseMenu("Open work note")
	if a.boardView || a.shown == p {
		t.Fatal("Board did not open the saved work note")
	}
}

func TestBoardCancelsQueuedWorkAndReopens(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/Grove.md": "- TODO Draft the proposal\n"})
	a := h.a
	p := a.g.find("Grove")
	a.show(place{p: p})
	b := p.doc.Blocks[0]
	task := boardTask{page: p, block: b}
	if !a.setBoardProperty(p, b, taskHold, "Waiting on review") {
		t.Fatal(a.notice)
	}
	if err := a.startBoardTask(task); err != nil {
		t.Fatal(err)
	}
	record := a.daily.agentThreadAt(b.Children[0].ID)
	if record == nil || a.launchNextAgent() {
		t.Fatal("a held task acquired a claim")
	}
	a.cancelBoardTask(task, "Changed direction")
	if record.Job.State != "Canceled" || !boardTaskCanceled(b) {
		t.Fatal("canceling did not remove the queued request")
	}
	a.reopenBoardTask(task)
	if state, _, _ := a.boardStatus(b, a.boardTaskActivity()[b]); state != boardBlocked {
		t.Fatalf("task should still be held after reopening, got %s", state)
	}
	a.setBoardProperty(p, b, taskHold, "")
	if state, _, _ := a.boardStatus(b, a.boardTaskActivity()[b]); state != boardReady || a.launchNextAgent() {
		t.Fatal("reopening should restore task readiness without rescheduling the canceled request")
	}
	if _, ok := h.tt.AccessByRole(ui.RoleButton, "Board"); !ok {
		t.Fatal("Board is absent from navigation")
	}
}

func TestBoardNeedsYouShowsAgentResultsAndClearsOnCompletion(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/Grove.md": "- TODO Prepare the release notes\n- TODO Wait for the source files\n"})
	a := h.a
	fakeCodex(t, h)
	h.tt.SetSize(1350, 760)
	p := a.g.find("Grove")
	a.show(place{p: p})
	draft, held := p.doc.Blocks[0], p.doc.Blocks[1]
	a.setBoardProperty(p, held, taskHold, "Waiting for source files")
	a.navigate(place{board: true})
	h.tt.Frame()
	reviewTab, hasReview := h.tt.AccessByRole(ui.RoleTab, "Needs you")
	allTab, hasAll := h.tt.AccessByRole(ui.RoleTab, "All tasks")
	if !hasReview || !hasAll || reviewTab.Bounds.X >= allTab.Bounds.X {
		t.Fatal("Needs you should come before All tasks")
	}
	h.click("Needs you")
	h.tt.Frame()
	h.shown("Nothing needs you", "New task title")
	if _, ok := h.tt.AccessByRole(ui.RoleButton, "New task"); ok {
		t.Fatal("an empty Needs you should offer one new-task entry, not two")
	}
	if h.tt.HasText("Manage Wait for the source files") {
		t.Fatal("a manually held task appeared in the review inbox")
	}
	if err := a.startBoardTask(boardTask{page: p, block: draft}); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	finishFakeDaily(t, h)
	h.shown("Manage Prepare the release notes", "Ready for review")
	h.click("Manage Prepare the release notes")
	h.tt.Advance(250 * time.Millisecond)
	h.shown("@agent Work on this objective", "@agent: thread-1")
	h.click("Complete task")
	h.tt.Frame()
	h.shown("Nothing needs you", "New task title")
	h.click("Close task details")
	h.tt.Frame()
	h.click("All tasks")
	h.tt.Frame()
	h.click("New task")
	h.tt.Frame()
	h.shown("New task title")
	h.notShown("Create task")
	h.tt.Frame()
	h.shown("Done", "Manage Prepare the release notes", "Manage Wait for the source files")
}

func TestBoardTaskPaneContinuesAnArchivedAgentThread(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/Grove.md": "- TODO Draft the release notes\n- Keep this outside the task\n"})
	a := h.a
	fakeCodex(t, h)
	h.tt.SetSize(1400, 850)
	p := a.g.find("Grove")
	a.show(place{p: p})
	root := p.doc.Blocks[0]
	if err := a.startBoardTask(boardTask{page: p, block: root}); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	finishFakeDaily(t, h)
	first := a.daily.agentThreadAt(root.Children[0].ID)
	if first == nil || !first.Job.Delivered {
		t.Fatal("the first reply was not delivered")
	}
	sourceID, thread, firstRun := root.ID, first.Thread, first.Job.ID
	a.navigate(place{board: true})
	h.tt.Frame()
	h.click("Manage Draft the release notes")
	h.tt.Advance(250 * time.Millisecond)
	h.click("Complete task")
	h.tt.Advance(250 * time.Millisecond)
	work, workRoot := a.g.block(workRecordID(sourceID))
	if !a.boardView || len(a.pane) != 1 || a.pane[0].p != work || a.pane[0].s.zoom != workRoot {
		t.Fatal("the Board pane did not follow the objective into its work note")
	}
	_, reply := a.g.block(importedID("reply:" + firstRun))
	if reply == nil || !h.inPane("@agent: thread-1, turn 1, model") {
		t.Fatal("the archived agent response is missing from the outline pane")
	}
	h.click("@agent: thread-1, turn 1, model")
	h.key(ui.Cmd, ui.KeyRight)
	h.key(0, ui.KeyEnter)
	h.key(0, ui.KeyTab)
	h.tt.Frame()
	follow := a.editing
	if follow == nil || a.editIn != a.pane[0].s || len(reply.Children) != 1 || reply.Children[0] != follow {
		t.Fatalf("Enter and Tab did not create an editable follow-up under the reply")
	}
	h.typeEach("@agent Tighten the release summary")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	finishFakeDaily(t, h)
	_, origin := a.g.block(sourceID)
	if a.daily.agentThreadAt(follow.ID) != first || first.Thread != thread || first.Job.ID == firstRun || !first.Job.Delivered {
		t.Fatal("the Board follow-up did not continue the existing provider conversation")
	}
	if property(origin, objectiveProperty) != objectiveDoing || !a.boardView || a.pane[0].p != work {
		t.Fatal("the follow-up should reopen the objective and leave its work note beside the Board")
	}
	h.shown("@agent Tighten the release summary", "@agent: thread-1, turn 2, model")
}

func TestBoardNewTaskIsSavedToTodayFromAnotherPage(t *testing.T) {
	h := dailyHarness(t, map[string]string{
		"pages/Grove.md":         "- Keep this on the project page\n",
		"journals/2026_12_01.md": "- Existing plan for today\n",
	})
	a := h.a
	p := a.g.find("Grove")
	a.show(place{p: p})
	h.tt.Frame()
	h.click("Board")
	h.tt.Frame()
	// An empty Needs you puts the one-line entry right under its note.
	h.click("New task title")
	h.tt.Type("Draft the outline")
	h.key(0, ui.KeyEnter)
	h.tt.Advance(250 * time.Millisecond)

	page, task := loadGraph(a.dir).block(a.taskBoard.selected)
	if page == nil || task == nil || page.date() != todayDaily ||
		task.Content != "Draft the outline" || property(task, objectiveProperty) != objectiveDoing ||
		len(page.doc.Blocks) != 2 || page.doc.Blocks[0].Content != "Existing plan for today" || page.doc.Blocks[1] != task {
		t.Fatal("the task was not appended and saved to today's journal")
	}
	if len(p.doc.Blocks) != 1 || p.doc.Blocks[0].Content != "Keep this on the project page" {
		t.Fatal("a Board task was written to the last open page")
	}
	if !a.boardView || len(a.pane) != 1 || a.pane[0].p.date() != todayDaily {
		t.Fatal("the Board should open the new task from Today in the sidebar")
	}
}
