package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func paneGraph(t *testing.T) *harness {
	h := links(t, "- see [[Other]] and ((6566b2a0-0000-4000-8000-000000000001))\n", map[string]string{
		"pages/Other.md": "- other body\n\t- other child\n",
		"pages/Third.md": "- quoted\n  id:: 6566b2a0-0000-4000-8000-000000000001\n\t- under it\n- not this\n",
	})
	h.tt.SetSize(1400, 800)
	h.tt.Frame()
	return h
}

// inPane reports whether s is shown in the sidebar (right of the note).
func (h *harness) inPane(s string) bool {
	r, ok := h.tt.Find(s)
	return ok && r.X > 1400-float32(h.a.paneW)
}

// Shift+click on a link opens its page beside the note, the note stays.
func TestShiftClickOpensALinkBesideTheNote(t *testing.T) {
	h := paneGraph(t)
	src := "see [[Other]] and ((6566b2a0-0000-4000-8000-000000000001))"
	h.clickPart(ui.Shift, src, "Other")
	h.tt.Advance(300 * time.Millisecond)
	h.showing("p")
	if !h.inPane("other body") || !h.inPane("other child") {
		t.Fatalf("Other not in the sidebar; texts %q", h.tt.Texts())
	}
	n := 0
	for _, s := range h.tt.Texts() {
		if s == "Other" {
			n++
		}
	}
	if n < 2 || !h.inPane("Close Other") { // the page list's and the header's
		t.Fatalf("no breadcrumb header; texts %q", h.tt.Texts())
	}
}

// A block reference opens just that block, zoomed in: its page named
// above it, the block as the title, its children under it. The newest
// entry is on top; opening one again moves it.
func TestTheSidebarIsAStackNewestOnTop(t *testing.T) {
	h := paneGraph(t)
	src := "see [[Other]] and ((6566b2a0-0000-4000-8000-000000000001))"
	h.clickPart(ui.Shift, src, "Other")
	h.a.openBeside("6566b2a0-0000-4000-8000-000000000001", tokBlockRef)
	h.tt.Frame()
	h.tt.Advance(300 * time.Millisecond)
	if !h.inPane("Open Third") || !h.inPane("quoted") || !h.inPane("under it") {
		t.Fatalf("block entry missing; texts %q", h.tt.Texts())
	}
	if h.tt.HasText("not this") {
		t.Fatal("a block entry shows its whole page")
	}
	title, _ := h.tt.Find("quoted")
	if title.H != tsH1.line {
		t.Fatalf("the block entry's title is %v tall, want the zoomed title's %v", title.H, tsH1.line)
	}
	top, _ := h.tt.Find("Open Third")
	below, _ := h.tt.Find("other body")
	if top.Y >= below.Y {
		t.Fatalf("newest not on top: %v vs %v", top, below)
	}
	h.a.openBeside("Other", tokLink)
	h.tt.Frame()
	if len(h.a.pane) != 2 || h.a.pane[0].p.name != "Other" {
		t.Fatalf("stack %d entries, top %q", len(h.a.pane), h.a.pane[0].p.name)
	}
}

// The close button shows on hover of the header and removes the entry.
func TestTheCloseButtonShowsOnHoverAndCloses(t *testing.T) {
	h := paneGraph(t)
	h.a.openBeside("Other", tokLink)
	h.a.openBeside("Third", tokLink)
	h.tt.Frame()
	h.tt.Advance(300 * time.Millisecond)
	x, _ := h.tt.Find("Close Third")
	h.tt.Move(1, 1)
	h.tt.Frame()
	px := h.tt.Image().RGBAAt(int(x.X+x.W/2), int(x.Y+x.H/2))
	h.tt.Move(1100, x.Y+x.H/2) // on the header, away from the button
	h.tt.Frame()
	after := h.tt.Image().RGBAAt(int(x.X+x.W/2), int(x.Y+x.H/2))
	if px == after {
		t.Fatalf("no close mark drawn on hover (%v)", after)
	}
	if err := h.tt.Click("Close Third"); err != nil {
		t.Fatal(err)
	}
	h.tt.Advance(300 * time.Millisecond)
	if len(h.a.pane) != 1 || h.a.pane[0].p.name != "Other" || h.inPane("Third") {
		t.Fatalf("Third not closed: %d entries", len(h.a.pane))
	}
	h.tt.Click("Close Other")
	h.tt.Advance(300 * time.Millisecond)
	if len(h.a.pane) != 0 || h.tt.HasText("other body") {
		t.Fatal("sidebar still open")
	}
}

// Dragging the left edge resizes, never below 420, and the note keeps
// its room.
func TestTheSidebarResizesFromItsEdgeNoNarrowerThan420(t *testing.T) {
	h := paneGraph(t)
	h.a.openBeside("Other", tokLink)
	h.tt.Frame()
	h.tt.Advance(300 * time.Millisecond)
	if h.a.paneW != paneMinW {
		t.Fatalf("width %v, want %v", h.a.paneW, paneMinW)
	}
	x := float32(1400 - paneMinW + paneGrip/2)
	h.tt.Press(x, 400)
	h.tt.Frame()
	h.tt.Move(x-50, 400)
	h.tt.Frame()
	h.tt.Move(x-100, 400)
	h.tt.Frame()
	h.tt.Release(x-100, 400)
	h.tt.Frame()
	if h.a.paneW < 515 || h.a.paneW > 525 {
		t.Fatalf("width %v after dragging 100 left, want 520", h.a.paneW)
	}
	if !h.inPane("other body") {
		t.Fatal("content left the sidebar")
	}
	x = 1400 - h.a.paneW + paneGrip/2
	h.tt.Press(x, 400)
	h.tt.Frame()
	h.tt.Move(x+400, 400)
	h.tt.Frame()
	h.tt.Release(x+400, 400)
	h.tt.Frame()
	if h.a.paneW != paneMinW {
		t.Fatalf("width %v, want no narrower than %v", h.a.paneW, paneMinW)
	}
	h.a.paneW = 5000
	h.tt.Frame()
	if h.a.paneW > 1400-240-360 {
		t.Fatalf("width %v leaves the note under 360", h.a.paneW)
	}
}

// A click on a block's text in the sidebar edits it there, in place; the
// note stays where it is.
func TestClickingASidebarBlockEditsItInPlace(t *testing.T) {
	h := paneGraph(t)
	h.a.openBeside("Other", tokLink)
	h.tt.Frame()
	h.tt.Advance(300 * time.Millisecond)
	r, _ := h.tt.Find("other child")
	h.tt.ClickAt(r.X+r.W-2, r.Y+r.H/2)
	h.tt.Frame()
	h.tt.Frame()
	h.showing("p")
	if h.input() != "other child" {
		t.Fatalf("editing %q", h.input())
	}
	in, _ := h.tt.AccessByRole(ui.RoleTextField, "block")
	if in.Bounds.X < 1400-h.a.paneW {
		t.Fatalf("the input is in the note at %v", in.Bounds)
	}
}
