package main

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

func TestDailyCodexPlanningPreservesTheOutlineAndCachesByContext(t *testing.T) {
	h := dailyHarness(t, map[string]string{
		"journals/2026_12_01.md": "- Notes from my morning walk\n- TODO Draft the team agenda\n  - Include the service rollout.\n- [[Action Item]]\n",
		"pages/Launch.md":        "- TODO Publish launch notes\n  due:: 2026-12-01\n",
	})
	installSampleTasks(h, "Draft a partner update")
	// Today's catch-up repeats task titles; this test is about the outline.
	h.a.catchUpClosed = true
	root := fakeCodex(t, h)
	h.tt.SetSize(1360, 900)
	h.tt.Frame()
	a, s := h.a, h.a.daily
	starts := func() int {
		raw, _ := os.ReadFile(filepath.Join(root, "fake-starts"))
		return strings.Count(string(raw), "start\n")
	}
	if starts() != 0 || s.planning != nil {
		t.Fatal("opening Today started Codex")
	}
	h.click("More")
	h.shown("Shares up to three task excerpts with Codex.")
	h.click("Suggest actions")
	h.tt.Frame()
	finishFakePlanning(t, h)
	h.shown("Notes from my morning walk", "Draft the team agenda", "Publish launch notes", "Action Item")
	var local, external, imported dailyTask
	for _, item := range s.suggestions() {
		switch item.Title {
		case "Draft the team agenda":
			local = item
		case "Publish launch notes":
			external = item
		case "Draft a partner update":
			imported = item
		}
	}
	if !local.Planned || local.Group != "agent" || !strings.Contains(local.Plan, "service rollout") {
		t.Fatalf("local plan was not supplied by Codex: %+v", local)
	}
	if !external.Planned || external.Group != "review" || !imported.Planned || imported.Group != "review" {
		t.Fatalf("model classification bypassed the local gate: external %+v imported %+v", external, imported)
	}
	a.startDaily(external.ID, "", "")
	a.startDaily(imported.ID, "", "")
	if s.active != "" || starts() != 1 {
		t.Fatal("a review task reached preparation")
	}
	p, b := a.g.block(local.ID)
	ep, eb := a.g.block(external.ID)
	if p.date() != todayDaily || a.rows[a.rowOf[b]].p != p {
		t.Fatal("the handwritten task is missing from the canonical outline")
	}
	parent := dailyParent(p)
	if parent == nil || parent.ID != "" || parent != p.doc.Blocks[2] {
		t.Fatal("the original Action Item link was not reused")
	}
	ordinary, projected := 0, 0
	for _, r := range a.rows {
		if r.b == b {
			if r.ref || r.depth != 0 {
				t.Fatal("the handwritten task moved")
			}
			ordinary++
		}
	}
	for _, it := range a.items {
		if it.kind == itemProjection && it.projection.b == eb {
			r := it.projection
			if !r.ref || r.depth != 1 || r.p != ep {
				t.Fatal("the external task is not a reference beneath Action Item")
			}
			projected++
		}
	}
	if ordinary != 1 || projected != 1 {
		t.Fatalf("duplicated task rows: %d local, %d projected", ordinary, projected)
	}
	review, ok := h.tt.Find(dailySuggestionText(external))
	task, taskOK := h.tt.Find("Publish launch notes")
	if !ok || !taskOK || review.X < task.X || review.Y <= task.Y {
		t.Fatalf("review advice is not nested beneath the task: task %v, review %v", task, review)
	}
	checkbox := func(title string) ui.Rect {
		row, ok := h.tt.Find(title)
		if !ok {
			t.Fatalf("no row for %q", title)
		}
		for _, n := range h.tt.AccessAll() {
			if n.Name == "TODO" && n.Bounds.Y == row.Y && n.Bounds.X+n.Bounds.W <= row.X {
				return n.Bounds
			}
		}
		t.Fatalf("no ordinary checkbox beside %q", title)
		return ui.Rect{}
	}
	_ = checkbox("Draft the team agenda")
	box := checkbox("Publish launch notes")
	if path := os.Getenv("GROVE_DAILY_SHOT"); path != "" {
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, h.tt.Image()); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	h.tt.ClickAt(box.X+8, box.Y+box.H/2)
	h.tt.Frame()
	a.flushNow()
	content, err := os.ReadFile(filepath.Join(a.dir, "pages", "Launch.md"))
	if err != nil || marker(eb.Content) != "DONE" || !strings.Contains(string(content), "DONE Publish launch notes") {
		t.Fatalf("the projected checkbox did not save the canonical task: %q %v", content, err)
	}
	a.undoStep()
	a.flushNow()
	content, _ = os.ReadFile(filepath.Join(a.dir, "pages", "Launch.md"))
	if !strings.Contains(string(content), "TODO Publish launch notes") {
		t.Fatal("undo did not restore the canonical task")
	}
	// Dismissing and reloading the view leave the context fingerprints intact.
	a.navigate(place{journal: true})
	reopenDaily(t, a, s.path)
	a.daily.buildBridge = s.buildBridge
	s = a.daily
	h.tt.Frame()
	a.startDailyPlanning()
	if s.planning != nil || starts() != 1 || len(s.planTargets()) != 0 {
		t.Fatal("refresh or reopen repeated a completed plan")
	}
	p, b = a.g.block(local.ID)
	core.AppendBlock(p.doc, b, "Include the security approval.")
	a.dailyEdit(p)
	h.tt.Frame()
	a.startDailyPlanning()
	finishFakePlanning(t, h)
	data, err := os.ReadFile(filepath.Join(root, "fake-plan-input.json"))
	var sent []planCandidate
	if err != nil || json.Unmarshal(data, &sent) != nil || len(sent) != 1 || sent[0].ID != local.ID || starts() != 2 {
		t.Fatalf("material edit replanned the wrong tasks: %s", data)
	}
	for _, item := range s.suggestions() {
		if item.ID == local.ID && !strings.Contains(item.Plan, "security approval decision") {
			t.Fatalf("edited task did not receive the updated plan: %+v", item)
		}
	}
}

func finishFakePlanning(t *testing.T, h *harness) {
	t.Helper()
	ch := h.a.daily.planning
	if ch == nil {
		t.Fatal("no planning pass")
	}
	select {
	case result := <-ch:
		if result.Err != nil {
			t.Fatal(result.Err)
		}
		h.a.finishDailyPlanning(result)
	case <-time.After(8 * time.Second):
		t.Fatal("fake planning did not finish")
	}
	h.tt.Frame()
}

func TestDailyPlansValidateIDsShapeAndReviewQuestions(t *testing.T) {
	candidates := []planCandidate{{ID: "task-1"}}
	for _, invalid := range []dailyPlan{
		{ID: "made-up", Group: "agent", Action: "Compare supplier options.", Expected: "A comparison table."},
		{ID: "task-1", Group: "review", Action: "Compare supplier options.", Expected: "A comparison table."},
		{ID: "task-1", Group: "execute", Action: "Compare supplier options.", Expected: "A comparison table."},
		{ID: "task-1", Group: "agent", Action: "", Expected: "A comparison table."},
	} {
		data, _ := json.Marshal(map[string]any{"plans": []dailyPlan{invalid}})
		if _, err := decodeDailyPlans(string(data), candidates); err == nil {
			t.Fatalf("accepted invalid plan: %+v", invalid)
		}
	}
	one := dailyPlan{ID: "task-1", Group: "agent", Action: "Compare supplier options.", Expected: "A comparison table."}
	data, _ := json.Marshal(map[string]any{"plans": []dailyPlan{one, one}})
	if _, err := decodeDailyPlans(string(data), []planCandidate{{ID: "task-1"}, {ID: "task-2"}}); err == nil {
		t.Fatal("accepted a duplicate task ID")
	}
}
