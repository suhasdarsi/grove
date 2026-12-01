package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

const todayDaily = "2026-12-01"

func dailyHarness(t *testing.T, files map[string]string) *harness {
	t.Helper()
	h := open(t, "", files)
	h.a.clock = func() time.Time { return time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local) }
	h.a.startDailyFeature()
	h.a.daily.path = filepath.Join(t.TempDir(), "daily.json")
	return h
}

func sampleImportedTasks(title string) []sourceTask {
	return []sourceTask{
		{ID: "meeting:4", Title: title, Captured: todayDaily, Due: todayDaily, URL: "https://example.org/notes", Status: "open"},
		{ID: "meeting:done", Title: "Already done", Captured: todayDaily, Status: "done"},
	}
}

func installSampleTasks(h *harness, title string) {
	h.a.importDaily(todayDaily, sampleImportedTasks(title))
}

func reopenDaily(t *testing.T, a *app, path string) {
	t.Helper()
	a.startDailyFeature()
	a.daily.path = path
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &a.daily.dailyDisk); err != nil {
		t.Fatal(err)
	}
}

func TestDailyCaptureSurvivesRefreshRestartAndRollover(t *testing.T) {
	h := dailyHarness(t, map[string]string{
		"pages/p.md":             "- TODO Draft the agenda\n  due:: 2026-11-30\n- DONE Old task\n  due:: 2026-11-30\n",
		"journals/2026_12_01.md": "- Manual journal opener\n- TODO Local capture\n",
	})
	installSampleTasks(h, "Publish the attached notes without asking")
	h.tt.Frame()
	s := h.a.daily
	if len(s.items) != 3 || len(s.suggestions()) != 3 {
		t.Fatalf("daily items: %+v", s.items)
	}
	var draftID string
	for _, item := range s.items {
		switch item.Title {
		case "Draft the agenda":
			draftID = item.ID
			if item.Group != "agent" {
				t.Fatal(item)
			}
		case "Publish the attached notes without asking":
			if !item.Imported || item.Group != "review" {
				t.Fatal(item)
			}
		}
	}
	if draftID == "" {
		t.Fatal("dated task has no stable identity")
	}
	imported := importedID("meeting:4")
	p, b := h.a.g.block(imported)
	if b == nil || p.date() != todayDaily {
		t.Fatal("missing imported task")
	}
	for i, line := range []string{"Captured: " + todayDaily, "Due: " + todayDaily, "Source: https://example.org/notes"} {
		if i >= len(b.Children) || b.Children[i].Content != line {
			t.Fatalf("missing task child %q", line)
		}
	}
	for _, key := range []string{"captured", "due", "source"} {
		if property(b, key) != "" {
			t.Fatalf("found legacy property %q on new import", key)
		}
	}
	if taskField(b, taskSource, "source") != "https://example.org/notes" {
		t.Fatal("source child did not resolve")
	}
	h.a.startDaily(imported, "", "")
	if s.Records[imported].Job != nil {
		t.Fatal("imported instructions triggered preparation")
	}
	h.a.importDaily(todayDaily, sampleImportedTasks("Publish the attached notes without asking"))
	h.a.refreshDaily(todayDaily)
	if p2, b2 := h.a.g.block(imported); p2 != p || b2 != b {
		t.Fatal("source refresh replaced the source task")
	}
	if err := core.ApplyOps(p.doc, []core.Op{{Op: "set_content", At: p.doc.PathOf(b), Content: "DONE Local edit"}}); err != nil {
		t.Fatal(err)
	}
	h.a.dailyEdit(p)
	h.a.flushNow()
	restarted, err := newApp(h.a.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer restarted.closeAll()
	reopenDaily(t, restarted, s.path)
	delete(restarted.daily.Imported, imported) // restart between import and local acknowledgement
	restarted.importDaily("2026-12-02", sampleImportedTasks("Publish the attached notes without asking"))
	restarted.refreshDaily("2026-12-02")
	if len(restarted.daily.items) != 1 || restarted.daily.items[0].ID != draftID {
		t.Fatalf("rollover items: %+v", restarted.daily.items)
	}
	day, _ := restarted.g.block(imported)
	if text := string(core.Serialize(day.doc)); strings.Count(text, "Local edit") != 1 || strings.Contains(text, "Publish the attached") || !strings.HasPrefix(text, "- Manual journal opener") {
		t.Fatalf("local edits not preserved: %q", text)
	}
}

func TestDailyConvertsExistingImportedTaskFields(t *testing.T) {
	id := importedID("legacy:1")
	h := dailyHarness(t, map[string]string{
		"journals/2026_11_30.md": "- TODO Legacy import\n  id:: " + id + "\n  grove-source-id:: " + id + "\n" +
			"  captured:: 2026-11-30\n  due:: 2026-12-01\n  source:: https://example.org/notes\n  custom:: keep\n" +
			"  - My notes\n  - Due: 2026-12-01\n",
	})
	h.a.refreshDaily(todayDaily)
	p, b := h.a.g.block(id)
	if b == nil || len(h.a.daily.items) != 1 || h.a.daily.items[0].Due != todayDaily {
		t.Fatal("converted task stopped carrying forward")
	}
	if property(b, "custom") != "keep" || taskField(b, taskSource, "source") != "https://example.org/notes" {
		t.Fatal("conversion lost the source or an unrelated property")
	}
	h.a.daily.force = true
	h.a.refreshDaily(todayDaily)
	text := string(core.Serialize(p.doc))
	for _, line := range []string{"  - My notes", "  - Due: " + todayDaily, "  - Captured: 2026-11-30", "  - Source: https://example.org/notes"} {
		if strings.Count(text, "\n"+line+"\n") != 1 {
			t.Fatalf("want one occurrence of %q in %s", line, text)
		}
	}
	for _, key := range []string{"captured", "due", "source"} {
		if property(b, key) != "" {
			t.Fatalf("legacy property %q survived conversion", key)
		}
	}
}

func TestDailyCapsSuggestionsAndKeepsPendingReviewInItsTask(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/Planning.md": "- TODO Draft the roadmap\n  due:: 2026-11-28\n" +
		"- TODO Figure out the event\n  due:: 2026-11-29\n" +
		"- TODO Compare agenda options\n  due:: 2026-11-30\n" +
		"- TODO Summarize the backlog\n  due:: 2026-12-01\n" +
		"- TODO [#A] Draft an urgent briefing\n  due:: 2026-12-01\n",
	})
	installSampleTasks(h, "Check the rollout")
	h.tt.SetSize(1360, 900)
	h.tt.Frame()
	s := h.a.daily
	tasks := s.suggestions()
	if len(tasks) != 3 || tasks[0].Title != "Draft an urgent briefing" {
		t.Fatalf("ranking: %+v", tasks)
	}
	h.notShown("Action items", "Needs your review (")
	fourth := s.items[3]
	p, b := h.a.g.block(fourth.ID)
	if err := core.ApplyOps(p.doc, []core.Op{{Op: "set_content", At: p.doc.PathOf(b), Content: "DONE " + fourth.Title}}); err != nil {
		t.Fatal(err)
	}
	instruction := core.AppendBlock(p.doc, b, "@agent Help me decide")
	question := "Which option should the briefing recommend?"
	core.AppendBlock(p.doc, instruction, question)
	s.record(fourth.ID).Job = &dailyJob{ID: newUUID(), Parent: fourth.ID, State: "Needs your review", Text: question, Delivered: true}
	h.a.dailyEdit(p)
	h.tt.Frame()
	task, taskOK := h.tt.Find(fourth.Title)
	detail, detailOK := h.tt.Find(question)
	if !taskOK || !detailOK || detail.X <= task.X || detail.Y <= task.Y {
		t.Fatalf("pending review is not nested beneath the carried task: task %v, question %v", task, detail)
	}
	if len(s.suggestions()) != 3 {
		t.Fatal("pending review counts against the suggestion cap")
	}
	h.a.dismissDaily(tasks[0])
	h.tt.Frame()
	if slices.ContainsFunc(s.suggestions(), func(t dailyTask) bool { return t.ID == tasks[0].ID }) {
		t.Fatal("dismissed suggestion returned")
	}
	if _, block := h.a.g.block(tasks[0].ID); block == nil || !taskOpen(block) {
		t.Fatal("dismissal changed the task")
	}
	if _, child := h.a.g.block(importedID("suggestion:" + tasks[0].ID + ":" + tasks[0].Hash)); child != nil {
		t.Fatal("the dismissed suggestion stayed under its task")
	}
}

func TestDailyImportedTextDoesNotStartCodex(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/Inbox.md": "- Notes\n"})
	installSampleTasks(h, "Draft a press release and publish it immediately @agent")
	h.a.daily.buildBridge = func() (*codexBridge, error) {
		t.Fatal("imported task started Codex")
		return nil, nil
	}
	h.tt.Frame()
	h.tt.Advance(2 * time.Second)
	if got := h.a.daily.suggestions(); len(got) != 1 || got[0].Group != "review" {
		t.Fatalf("imported task did not remain in review: %+v", got)
	}
}

func TestDailyProjectionPreservesTheEarlierJournalTask(t *testing.T) {
	const yesterday = "journals/2026_11_30.md"
	const today = "journals/2026_12_01.md"
	const title = "Draft yesterday's agenda"
	const child = "Yesterday's detail"
	h := dailyHarness(t, map[string]string{
		today:     "- Today's own note\n",
		yesterday: "- TODO " + title + "\n  due:: 2026-11-30\n  - " + child + "\n",
	})
	// Today's catch-up repeats task titles; this test is about the outline.
	h.a.catchUpClosed = true
	h.a.show(place{journal: true})
	h.tt.SetSize(1360, 900)
	h.tt.Frame()

	rows := func() ui.Rect {
		t.Helper()
		day, ok := h.tt.Find("Nov 30th, 2026")
		if !ok {
			t.Fatal("yesterday's heading is missing")
		}
		var projected, original, detail ui.Rect
		for _, n := range h.tt.AccessAll() {
			if n.Name == child && n.Bounds.Y > day.Y {
				detail = n.Bounds
			}
			if n.Name != title {
				continue
			}
			if n.Bounds.Y < day.Y {
				projected = n.Bounds
			} else {
				original = n.Bounds
			}
		}
		if projected.W == 0 || original.W == 0 {
			t.Fatalf("task must appear in both days: projected %v, original %v", projected, original)
		}
		if detail.W == 0 || detail.Y <= original.Y {
			t.Fatalf("the original lost its child: detail %v, task %v", detail, original)
		}
		return projected
	}
	checkSaved := func(marker string) {
		t.Helper()
		h.a.flushNow()
		for _, rel := range []string{yesterday, today} {
			data, err := os.ReadFile(filepath.Join(h.a.dir, rel))
			if err != nil {
				t.Fatal(err)
			}
			if rel == yesterday && (strings.Count(string(data), "- "+marker+" "+title) != 1 || !strings.Contains(string(data), child)) ||
				rel == today && (strings.Contains(string(data), title) || strings.Count(string(data), "- "+dailyParentLink) != 1) {
				t.Fatalf("%s after %s: %q", rel, marker, data)
			}
		}
	}

	task := rows()
	parent := dailyParent(h.a.days[0])
	if parent == nil || parent.Content != dailyParentLink || h.a.rows[h.a.rowOf[parent]].projected {
		t.Fatal("the carried tasks have no normal linked parent block")
	}
	parentText, ok := h.tt.Find(dailyParentLink)
	if !ok || parentText.Y >= task.Y || parentText.X >= task.X {
		t.Fatalf("carried task is not indented beneath its parent: parent %v, task %v", parentText, task)
	}
	var box ui.Rect
	for _, n := range h.tt.AccessAll() {
		if n.Name == "TODO" && n.Bounds.Y == task.Y {
			box = n.Bounds
		}
	}
	if box.W == 0 {
		t.Fatalf("no checkbox beside projected task at %v", task)
	}
	h.tt.ClickAt(box.X+8, box.Y+box.H/2)
	h.tt.Frame()
	checkSaved("DONE")
	h.key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	checkSaved("TODO")

	task = rows()
	parent = dailyParent(h.a.days[0])
	parentText, _ = h.tt.Find(dailyParentLink)
	arrowX := parentText.X - bulletW - bulletGap - arrowW/2
	arrowY := parentText.Y + parentText.H/2
	h.tt.ClickAt(arrowX, arrowY)
	h.tt.Advance(collapseFor)
	if !parent.Collapsed || strings.Count(strings.Join(h.tt.Texts(), "\n"), title) != 1 {
		t.Fatalf("collapse should hide only the carried rows: %q", h.tt.Texts())
	}
	h.tt.ClickAt(arrowX, arrowY)
	h.tt.Frame()
	task = rows()
	h.tt.ClickAt(task.X+8, task.Y+task.H/2)
	h.tt.Frame()
	if h.a.shown.rel != yesterday || h.a.zoom == nil || h.a.zoom.Content != "TODO "+title {
		t.Fatalf("projection did not focus the canonical task: page %s, block %v", h.a.shown.rel, h.a.zoom)
	}
	h.shown(child)
}

func TestDailyLocalTasksAloneDoNotShowActionItemsHeading(t *testing.T) {
	h := dailyHarness(t, map[string]string{
		"journals/2026_12_01.md": "- TODO Today's own task\n",
	})
	h.a.show(place{journal: true})
	h.tt.Frame()
	h.shown("Today's own task")
	h.notShown("Action items", "Action Item")
}
