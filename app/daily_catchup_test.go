package main

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	cuFailed   = "6a1c3e10-0000-4000-8000-000000000001"
	cuReview   = "6a1c3e10-0000-4000-8000-000000000002"
	cuReview2  = "6a1c3e10-0000-4000-8000-000000000003"
	cuOverdue  = "6a1c3e10-0000-4000-8000-000000000004"
	cuDue      = "6a1c3e10-0000-4000-8000-000000000005"
	cuDue2     = "6a1c3e10-0000-4000-8000-000000000006"
	cuFinished = "6a1c3e10-0000-4000-8000-000000000007"
	cuLater    = "6a1c3e10-0000-4000-8000-000000000008"
)

const catchUpToday = "- Notes from my morning walk\n- TODO Draft the team agenda\n  - Include the service rollout.\n"

// catchUpBusy is a day with every kind of row: a failed run, two results
// to review, an overdue task, two due today and one finished by an agent,
// plus a task due later that must stay out.
func catchUpBusy(t *testing.T) *harness {
	t.Helper()
	h := dailyHarness(t, map[string]string{
		"journals/2026_12_01.md": catchUpToday,
		"pages/Launch.md": "- TODO Import the Kaneo backlog\n  id:: " + cuFailed + "\n" +
			"- TODO Draft the release notes\n  id:: " + cuReview + "\n" +
			"- TODO Add setup-guide screenshots\n  id:: " + cuDue + "\n  due:: 2026-12-01\n" +
			"- Ship the pilot checklist\n  id:: " + cuFinished + "\n  grove-objective:: done\n" +
			"  - Completed. Pilot checklist is in the shared folder [[Ship the pilot checklist — Work]]\n    id:: " + workSummaryID(cuFinished) + "\n" +
			"- TODO Plan the second pilot\n  id:: " + cuLater + "\n  due:: 2026-12-09\n",
		"pages/Partners.md": "- TODO Send Josh the live café count\n  id:: " + cuOverdue + "\n  due:: 2026-11-28\n" +
			"- TODO Confirm Alex’s workaround for Square sync\n  id:: " + cuDue2 + "\n  due:: 2026-12-01\n" +
			"- TODO Summarize the Starbucks interview\n  id:: " + cuReview2 + "\n",
	})
	s := h.a.daily
	s.Records[cuFailed] = &dailyRecord{Job: &dailyJob{ID: "job-failed", Parent: cuFailed, State: "Failed", Error: "The Kaneo server did not answer."}}
	s.Records[cuReview] = &dailyRecord{Job: &dailyJob{ID: "job-review", Parent: cuReview, State: "Ready", Delivered: true}}
	s.Records[cuReview2] = &dailyRecord{Job: &dailyJob{ID: "job-review-2", Parent: cuReview2, State: "Ready", Delivered: true}}
	s.Records[cuFinished] = &dailyRecord{Job: &dailyJob{ID: "job-finished", Parent: cuFinished, State: "Ready", Delivered: true}}
	h.a.show(place{journal: true})
	h.tt.Frame()
	h.tt.Frame()
	return h
}

func catchUpLeads(h *harness) []string {
	var out []string
	for _, r := range h.a.catchUp(todayDaily) {
		out = append(out, r.lead+": "+objectiveTitle(r.block))
	}
	return out
}

func TestCatchUpRanksNeedsYouThenDueThenFinished(t *testing.T) {
	h := catchUpBusy(t)
	want := []string{
		"Run failed: Import the Kaneo backlog",
		"Ready for review: Draft the release notes",
		"Ready for review: Summarize the Starbucks interview",
		"Overdue: Send Josh the live café count",
		"Due today: Add setup-guide screenshots",
		"Due today: Confirm Alex’s workaround for Square sync",
		"Done: Ship the pilot checklist",
	}
	if got := catchUpLeads(h); !slices.Equal(got, want) {
		t.Fatalf("catch-up rows\n got %q\nwant %q", got, want)
	}
	texts := strings.Join(h.tt.Texts(), "\n")
	for _, s := range []string{"Catch up", "Run failed:", "Import the Kaneo backlog", "2 more on Board", "3 need you · 7 in all"} {
		if !strings.Contains(texts, s) {
			t.Fatalf("Today does not show %q; texts %q", s, h.tt.Texts())
		}
	}
	if strings.Contains(texts, "Plan the second pilot") && slices.Contains(catchUpLeads(h), "Due today: Plan the second pilot") {
		t.Fatal("a task due next week is in the catch-up")
	}
	// The day's own outline is untouched and nothing generated is saved.
	h.a.closeAll()
	raw, err := os.ReadFile(filepath.Join(h.a.dir, "journals", "2026_12_01.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, generated := range []string{"Catch up", "Run failed", "Ready for review", "Overdue", "Due today", "more on Board"} {
		if strings.Contains(string(raw), generated) {
			t.Fatalf("the catch-up wrote %q into the day's Markdown:\n%s", generated, raw)
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(catchUpToday), "\n") {
		if !strings.Contains(string(raw), line) {
			t.Fatalf("the day lost %q:\n%s", line, raw)
		}
	}
}

func TestCatchUpChecksOffTheRealTask(t *testing.T) {
	h := catchUpBusy(t)
	h.a.catchUpClosed = false
	if err := h.tt.Click("TODO"); err != nil {
		t.Fatalf("no task box: %v", err)
	}
	h.tt.Frame()
	// The first box on Today is the first catch-up row with a task marker.
	_, b := h.a.g.block(cuFailed)
	if marker(b.Content) != "DONE" {
		t.Fatalf("checking the catch-up row did not complete the real task: %q", b.Content)
	}
}

func TestCatchUpOpensTheBlockZoomed(t *testing.T) {
	h := catchUpBusy(t)
	h.click("Run failed: Import the Kaneo backlog")
	h.tt.Frame()
	p, b := h.a.g.block(cuFailed)
	if h.a.shown != p || h.a.zoom != b {
		t.Fatalf("opened %q zoom %v, want Launch zoomed on the task", h.a.shown.name, h.a.zoom)
	}
	if !h.a.taskBoard.read[cuFailed] {
		t.Fatal("opening from the catch-up did not count as opened")
	}
}

func TestCatchUpMoreOpensTheBoard(t *testing.T) {
	h := catchUpBusy(t)
	// The two hidden rows are a due task and finished work: not in Needs you.
	h.click("2 more on Board")
	h.tt.Frame()
	if !h.a.boardView || !h.a.taskBoard.allTasks {
		t.Fatalf("board %v allTasks %v, want the Board on All tasks", h.a.boardView, h.a.taskBoard.allTasks)
	}
	// With a result to review among the hidden rows it opens on Needs you.
	h.a.navigate(place{journal: true})
	for _, id := range []string{cuOverdue, cuDue, cuDue2, cuLater} {
		h.a.daily.Records[id] = &dailyRecord{Job: &dailyJob{ID: "job-" + id, Parent: id, State: "Ready", Delivered: true}}
	}
	h.a.version++
	h.tt.Frame()
	h.click("3 more on Board")
	h.tt.Frame()
	if !h.a.boardView || h.a.taskBoard.allTasks {
		t.Fatalf("board %v allTasks %v, want the Board on Needs you", h.a.boardView, h.a.taskBoard.allTasks)
	}
}

func TestCatchUpCollapses(t *testing.T) {
	h := catchUpBusy(t)
	h.click("Catch up")
	h.tt.Frame()
	if !h.a.catchUpClosed || slices.Contains(h.tt.Texts(), "Import the Kaneo backlog") {
		t.Fatalf("collapsed catch-up still lists rows: %q", h.tt.Texts())
	}
	if !slices.Contains(h.tt.Texts(), "Notes from my morning walk") {
		t.Fatal("collapsing hid the day's own outline")
	}
}

func TestCatchUpQuietWhenClearAndAbsentOnPastDays(t *testing.T) {
	h := dailyHarness(t, map[string]string{
		"journals/2026_12_01.md": catchUpToday,
		"journals/2026_11_30.md": "- TODO Yesterday's open task\n  due:: 2026-11-30\n",
	})
	h.a.show(place{p: h.a.g.find("Dec 1st, 2026")})
	if h.a.shown == nil || h.a.shown.date() != todayDaily {
		h.a.goDay(todayDaily)
	}
	h.tt.Frame()
	h.tt.Frame()
	// Yesterday's task is overdue today, so Today is not clear here.
	if got := catchUpLeads(h); !slices.Equal(got, []string{"Overdue: Yesterday's open task"}) {
		t.Fatalf("rows %q", got)
	}
	h.a.goDay("2026-11-30")
	h.tt.Frame()
	if slices.Contains(h.tt.Texts(), "Catch up") || slices.Contains(h.tt.Texts(), "Nothing needs you today") {
		t.Fatalf("a past day shows a catch-up: %q", h.tt.Texts())
	}

	clear := dailyHarness(t, map[string]string{"journals/2026_12_01.md": catchUpToday})
	clear.a.show(place{journal: true})
	clear.tt.Frame()
	clear.tt.Frame()
	texts := clear.tt.Texts()
	if !slices.Contains(texts, "Nothing needs you today") || slices.Contains(texts, "Catch up") {
		t.Fatalf("clear Today: %q", texts)
	}
}

// TestCatchUpShots renders Today headlessly for design review:
//
//	GROVE_CATCHUP_SHOTS=/tmp/catchup CGO_ENABLED=0 go test ./app -run TestCatchUpShots
func TestCatchUpShots(t *testing.T) {
	out := os.Getenv("GROVE_CATCHUP_SHOTS")
	if out == "" {
		t.Skip("set GROVE_CATCHUP_SHOTS to render Today's catch-up")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{false, true} {
		mode := pick(dark, "dark", "light")
		shoot := func(h *harness, name string) {
			t.Helper()
			h.tt.Frame()
			h.tt.Advance(300 * time.Millisecond)
			h.tt.Frame()
			file, err := os.Create(filepath.Join(out, name+"-"+mode+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(file, h.tt.Image()); err != nil {
				file.Close()
				t.Fatal(err)
			}
			if err := file.Close(); err != nil {
				t.Fatal(err)
			}
		}
		frame := func(h *harness) {
			h.tt.SetSize(1360, 900)
			h.tt.SetScale(1)
			h.tt.SetTitleBar(lightsBar)
			h.tt.SetDark(dark)
			h.tt.Frame()
		}
		busy := catchUpBusy(t)
		frame(busy)
		shoot(busy, "01-today-busy")
		busy.click("Catch up")
		shoot(busy, "02-today-collapsed")
		clear := dailyHarness(t, map[string]string{"journals/2026_12_01.md": catchUpToday})
		clear.a.show(place{journal: true})
		frame(clear)
		shoot(clear, "03-today-clear")
	}
}

func TestCatchUpIsBuiltOncePerChange(t *testing.T) {
	h := catchUpBusy(t)
	built := h.a.catchUpCache.builds
	h.tt.Frame()
	h.tt.Frame()
	if got := h.a.catchUpCache.builds; got != built {
		t.Fatalf("two frames with no change built the list %d more times", got-built)
	}
	// A job changing in place is a change.
	h.a.daily.Records[cuFailed].Job.State = "Ready"
	h.a.daily.Records[cuFailed].Job.Delivered = true
	h.tt.Frame()
	h.tt.Frame()
	if got := h.a.catchUpCache.builds; got != built+1 {
		t.Fatalf("a job change built the list %d times, want once", got-built)
	}
	if leads := catchUpLeads(h); leads[0] != "Ready for review: Import the Kaneo backlog" {
		t.Fatalf("the rebuilt list is stale: %q", leads)
	}
	// So is a save of an edited task.
	_, b := h.a.g.block(cuDue)
	p, _ := h.a.g.block(cuDue)
	b.Content = "DONE Add setup-guide screenshots"
	h.a.markDirty(p)
	h.a.flushNow()
	h.tt.Frame()
	if slices.Contains(catchUpLeads(h), "Due today: Add setup-guide screenshots") {
		t.Fatalf("a task done and saved is still listed: %q", catchUpLeads(h))
	}
}
