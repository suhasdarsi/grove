package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Needs you is a flat inbox row: unread dot, source, bold title, a preview
// of the agent's reply and the status word; opening a row reads it.
func TestBoardNeedsYouIsAFlatInbox(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/Grove.md": "- TODO Prepare the release notes\n- TODO Something else\n"})
	a := h.a
	fakeCodex(t, h)
	h.tt.SetSize(1350, 760)
	p := a.g.find("Grove")
	a.show(place{p: p})
	if err := a.startBoardTask(boardTask{page: p, block: p.doc.Blocks[0]}); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	finishFakeDaily(t, h)
	a.navigate(place{board: true})
	h.tt.Frame()
	h.shown("Grove · @agent", "Prepare the release notes", "thread-1, turn 1, model", "Ready for review", "Unread")
	tabs, _ := h.tt.AccessByRole(ui.RoleTab, "Needs you")
	h.click("Manage Prepare the release notes")
	h.tt.Advance(250 * time.Millisecond)
	if h.tt.HasText("Unread") {
		t.Fatal("an opened row still reads as unread")
	}
	h.click("All tasks")
	h.tt.Frame()
	if again, _ := h.tt.AccessByRole(ui.RoleTab, "Needs you"); again.Bounds.Y != tabs.Bounds.Y {
		t.Fatalf("the tabs moved when the filters appeared: %v then %v", tabs.Bounds.Y, again.Bounds.Y)
	}
	h.shown("Find tasks", "All statuses")
}

// At a narrow window the four lanes stay, each at a readable width, and
// scroll sideways instead of squeezing cards.
func TestBoardLanesKeepAReadableWidthWhenNarrow(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/Grove.md": "- TODO One\n- DOING Two\n- DONE Three\n"})
	a := h.a
	h.tt.SetSize(820, 700)
	a.show(place{p: a.g.find("Grove")})
	a.navigate(place{board: true})
	h.tt.Frame()
	h.click("All tasks")
	h.tt.Frame()
	h.shown("To do", "In progress", "Needs attention")
	card, ok := h.tt.AccessByRole(ui.RoleButton, "Manage One")
	if !ok || card.Bounds.W < boardLaneMin-2*8-1 {
		t.Fatalf("a narrow Board squeezed its cards: %+v", card.Bounds)
	}
	h.tt.SetSize(1300, 700)
	h.tt.Frame()
	h.click("Manage One")
	h.tt.Advance(300 * time.Millisecond)
	h.tt.Frame()
	tabs, _ := h.tt.AccessByRole(ui.RoleTabList, "")
	newTask, ok := h.tt.AccessByRole(ui.RoleButton, "New task")
	if !ok {
		t.Fatal("no New task button")
	}
	right := newTask.Bounds.X + newTask.Bounds.W
	for _, label := range []string{"All statuses", "All agents"} {
		filter, ok := h.tt.AccessByRole(ui.RoleMenuButton, label)
		if !ok {
			t.Fatalf("no %s filter", label)
		}
		if filter.Bounds.X+filter.Bounds.W > right+0.5 {
			t.Fatalf("%s runs past the Board's edge with the pane open: %+v > %.1f (tabs %+v)", label, filter.Bounds, right, tabs.Bounds)
		}
	}
}
