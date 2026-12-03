package main

import (
	"os"
	"path/filepath"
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

func TestDailyProjectionPreservesTheEarlierJournalTask(t *testing.T) {
	const yesterday = "journals/2026_11_30.md"
	const today = "journals/2026_12_01.md"
	const title = "Draft yesterday's agenda"
	const child = "Yesterday's detail"
	h := dailyHarness(t, map[string]string{
		today:     "- Today's own note\n",
		yesterday: "- TODO " + title + "\n  due:: 2026-11-30\n  - " + child + "\n",
	})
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
