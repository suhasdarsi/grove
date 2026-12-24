package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

const todayDaily = "2026-12-01"

func dailyHarness(t *testing.T, files map[string]string) *harness {
	t.Helper()
	h := open(t, "", files)
	h.a.clock = func() time.Time { return time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local) }
	h.a.startDailyFeature()
	return h
}

// Today shows an earlier task under a heading of its own, and writes
// nothing to show it: not the heading, not the task.
func TestDailyProjectionWritesNothingToToday(t *testing.T) {
	const yesterday = "journals/2026_11_30.md"
	const today = "journals/2026_12_01.md"
	const title = "Draft yesterday's agenda"
	const child = "Yesterday's detail"
	const own = "- Today's own note\n"
	h := dailyHarness(t, map[string]string{
		today:     own,
		yesterday: "- TODO " + title + "\n  due:: 2026-11-30\n  - " + child + "\n",
	})
	h.a.show(place{journal: true})
	h.tt.SetSize(1360, 900)
	h.tt.Frame()

	// Today shows the carried task; its own day is not listed under today.
	rows := func() ui.Rect {
		t.Helper()
		var projected ui.Rect
		n := 0
		for _, node := range h.tt.AccessAll() {
			if node.Name == title {
				projected = node.Bounds
				n++
			}
		}
		if n != 1 {
			t.Fatalf("the task shows %d times, want once, carried on today", n)
		}
		return projected
	}
	checkSaved := func(marker string) {
		t.Helper()
		h.a.flushNow()
		if got := h.fileOf(yesterday); strings.Count(got, "- "+marker+" "+title) != 1 || !strings.Contains(got, child) {
			t.Fatalf("%s: %q", marker, got)
		}
		h.wantFileOf(today, own)
	}

	task := rows()
	heading, ok := h.tt.Find(carriedTitle)
	if !ok || heading.Y >= task.Y || heading.X >= task.X {
		t.Fatalf("carried task is not indented beneath its heading: heading %v, task %v", heading, task)
	}
	checkSaved("TODO")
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

	heading, _ = h.tt.Find(carriedTitle)
	arrowX := heading.X - bulletW - bulletGap - arrowW/2
	arrowY := heading.Y + heading.H/2
	h.tt.ClickAt(arrowX, arrowY)
	h.tt.Frame()
	if !h.a.journal {
		t.Fatal("undoing the tick left Today")
	}
	if !h.a.prefs.CarryFolded || strings.Contains(strings.Join(h.tt.Texts(), "\n"), title) {
		t.Fatalf("collapse should hide the carried rows: %q", h.tt.Texts())
	}
	checkSaved("TODO")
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

// A day with no file yet lists what it carries and still has none.
func TestDailyProjectionMakesNoJournalFile(t *testing.T) {
	h := dailyHarness(t, map[string]string{
		"pages/Project.md": "- TODO Send the notes\n  - Due: 2026-12-01\n",
	})
	h.a.show(place{journal: true})
	h.tt.Frame()
	h.shown(carriedTitle, "Send the notes")
	h.flushAll()
	h.noFile("journals/2026_12_01.md")
	// The task is edited where it lives.
	h.click("Send the notes")
	h.tt.Frame()
	h.editAt("TODO Send the notes", runeLen("TODO Send the notes"))
	h.tt.Type(" today")
	h.wantFileOf("pages/Project.md", "- TODO Send the notes today\n  - Due: 2026-12-01\n")
	h.noFile("journals/2026_12_01.md")
}

// A day that has an [[Action Item]] block lists them under it, with no
// second heading, and the file stays as it is.
func TestDailyKeepsAWrittenActionItemBlock(t *testing.T) {
	const own = "- [[Action Item]]\n  id:: 11111111-1111-4111-8111-111111111111\n"
	h := dailyHarness(t, map[string]string{
		"journals/2026_12_01.md": own,
		"pages/Project.md":       "- TODO Send the notes\n  - Due: 2026-12-01\n",
	})
	h.a.show(place{journal: true})
	h.tt.Frame()
	h.shown("Send the notes")
	n := 0
	for _, s := range h.tt.Texts() {
		if s == carriedTitle {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d headings in %q", n, h.tt.Texts())
	}
	for _, it := range h.a.items {
		if it.kind == itemCarryHead {
			t.Fatal("a heading beside the written block")
		}
	}
	h.flushAll()
	h.wantFileOf("journals/2026_12_01.md", own)
}

func TestShowDueTasksOnTodayCanBeTurnedOff(t *testing.T) {
	h := dailyHarness(t, map[string]string{
		"pages/Project.md": "- TODO Send the notes\n  - Due: 2026-12-01\n",
	})
	h.a.show(place{journal: true})
	h.tt.SetSize(1100, 800)
	h.tt.Frame()
	h.shown("Send the notes")
	h.a.openSettingsAt("General")
	h.tt.Frame()
	h.click("Show due tasks on Today")
	h.tt.Frame()
	if !h.a.prefs.NoCarry {
		t.Fatal("the switch did not turn off")
	}
	h.a.settingsOpen = false
	h.a.version++
	h.tt.Frame()
	h.notShown(carriedTitle, "Send the notes")
	h.a.prefs.NoCarry = false
	h.a.version++
	h.tt.Frame()
	h.shown(carriedTitle, "Send the notes")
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
