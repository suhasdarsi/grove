package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// DESIGN.md 0.12: the right sidebar is the page, drawn and edited by the
// same code as the note.

const specPage = "status:: draft\n\n" +
	"- ## Section\n" +
	"- TODO a task\n  owner:: me\n" +
	"- body with `code` in it\n" +
	"\t- a child\n" +
	"- ### Sub\n"

// sideBySide shows pages/p.md in the note and in the sidebar, at 1400.
func sideBySide(t *testing.T) *harness {
	h := open(t, "pages/p.md", map[string]string{"pages/p.md": specPage})
	h.tt.SetSize(1400, 800)
	h.tt.Frame()
	h.a.openBeside("p", tokLink)
	h.tt.Frame()
	h.tt.Advance(300 * time.Millisecond)
	return h
}

// both returns the bounds of the node named s in the note and in the
// sidebar.
func (h *harness) both(s string) (note, pane ui.Rect) {
	h.t.Helper()
	edge := 1400 - h.a.paneW
	var n, p bool
	for _, info := range h.tt.AccessAll() {
		if info.Name != s || info.Bounds.Y < headerH {
			continue
		}
		if info.Bounds.X < edge && !n {
			note, n = info.Bounds, true
		} else if info.Bounds.X >= edge && !p {
			pane, p = info.Bounds, true
		}
	}
	if !n || !p {
		h.t.Fatalf("%q: in the note %v, in the sidebar %v; texts %q", s, n, p, h.tt.Texts())
	}
	return note, pane
}

// bulletBy is the "Zoom in" bullet on the line of r, in the same pane.
func (h *harness) bulletBy(r ui.Rect) ui.Rect {
	h.t.Helper()
	edge := 1400 - h.a.paneW
	for _, info := range h.tt.AccessAll() {
		b := info.Bounds
		if info.Name == "Zoom in" && b.Y == r.Y && (b.X < edge) == (r.X < edge) && b.X < r.X {
			return b
		}
	}
	h.t.Fatalf("no bullet on the line of %v", r)
	return ui.Rect{}
}

// A block is drawn the same in the sidebar as in the note: the same
// line height and wrap (its text fills the narrower column), the same bullet, task box, heading spacing
// and properties, at the same place from its bullet; only the column's
// left edge differs.
func TestTheSidebarDrawsABlockAsTheNoteDoes(t *testing.T) {
	h := sideBySide(t)
	near := func(x, y float32) bool { return x-y < 0.01 && y-x < 0.01 }
	for _, s := range []string{"Section", "a task", "body with code in it", "a child", "Sub"} {
		n, p := h.both(s)
		if !near(n.H, p.H) {
			t.Fatalf("%q is %v tall in the note, %v in the sidebar", s, n.H, p.H)
		}
		nb, pb := h.bulletBy(n), h.bulletBy(p)
		if !near(n.X-nb.X, p.X-pb.X) || !near(nb.W, pb.W) || !near(nb.H, pb.H) {
			t.Fatalf("%q sits %v from its bullet %v in the note, %v from %v in the sidebar", s, n.X-nb.X, nb, p.X-pb.X, pb)
		}
	}
	// The vertical rhythm: each row's distance from the one before.
	rows := []string{"Section", "a task", "body with code in it", "a child", "Sub"}
	for k := 1; k < len(rows); k++ {
		n0, p0 := h.both(rows[k-1])
		n1, p1 := h.both(rows[k])
		if !near(n1.Y-n0.Y, p1.Y-p0.Y) {
			t.Fatalf("%q to %q: %v in the note, %v in the sidebar", rows[k-1], rows[k], n1.Y-n0.Y, p1.Y-p0.Y)
		}
	}
	for _, s := range []string{"TODO", "owner", "status"} { // a value fills its row, as text does
		n, p := h.both(s)
		if !near(n.W, p.W) || !near(n.H, p.H) {
			t.Fatalf("%q is %vx%v in the note, %vx%v in the sidebar", s, n.W, n.H, p.W, p.H)
		}
	}
	// The title: the note's style, 24 from the sidebar's edge, with a
	// close button by it.
	var nt, pt ui.Rect
	for _, info := range h.tt.AccessAll() {
		if info.Name == "p" && info.Bounds.H == tsTitle.line {
			if info.Bounds.X < 1400-h.a.paneW {
				nt = info.Bounds
			} else {
				pt = info.Bounds
			}
		}
	}
	if pt.H == 0 || nt.H == 0 || pt.Y != nt.Y {
		t.Fatalf("the title in the style of the note's, level with it: note %v, sidebar %v", nt, pt)
	}
	if left := 1400 - h.a.paneW + paneGrip; !near(pt.X-left, paneGut) {
		t.Fatalf("the sidebar's title is %v from its edge, want %v", pt.X-left, paneGut)
	}
	x, ok := h.tt.Find("Close p")
	if !ok || x.Y > pt.Y+pt.H || x.Y+x.H < pt.Y {
		t.Fatalf("no close button by the title: %v, title %v", x, pt)
	}
	// Nothing of the old small renderer: no caption-size block text.
	for _, info := range h.tt.AccessAll() {
		if info.Bounds.X >= 1400-h.a.paneW && info.Name == "TODO a task" {
			t.Fatal("the sidebar shows the marker as text")
		}
	}
}

// An edit typed in the sidebar goes through the note's own path: it
// lands in the file, and the note, showing the same page, shows it as it
// is typed. Then the note's edit of the same page keeps the sidebar's:
// nothing lost, nothing doubled.
func TestAnEditInTheSidebarLandsInTheFileAndTheNote(t *testing.T) {
	h := sideBySide(t)
	_, p := h.both("a child")
	h.tt.ClickAt(p.X+p.W-1, p.Y+p.H/2)
	h.tt.Frame()
	if in, ok := h.tt.AccessByRole(ui.RoleTextField, "block"); !ok || in.Bounds.X < 1400-h.a.paneW {
		t.Fatalf("not edited in the sidebar: %v %v", in.Bounds, ok)
	}
	h.tt.Type(" from the side")
	h.tt.Frame()
	h.tt.Frame()
	n := findIn(h, "a child from the side", 0)
	if n.X >= 1400-h.a.paneW {
		t.Fatalf("the note does not show the sidebar's edit; texts %q", h.tt.Texts())
	}
	h.wantFileOf("pages/p.md", strings.Replace(specPage, "a child", "a child from the side", 1))

	// Now the note edits the same page.
	note, _ := h.both("body with code in it")
	h.tt.ClickAt(note.X+note.W-1, note.Y+note.H/2)
	h.tt.Frame()
	if in, ok := h.tt.AccessByRole(ui.RoleTextField, "block"); !ok || in.Bounds.X >= 1400-h.a.paneW {
		t.Fatalf("not edited in the note: %v %v", in.Bounds, ok)
	}
	h.tt.Type(", and the note")
	h.tt.Frame()
	h.tt.Frame()
	if h.input() != "body with `code` in it, and the note" {
		t.Fatalf("editing %q", h.input())
	}
	if _, p := h.both("Sub"); !h.inSide("body with code in it, and the note") || p.H == 0 {
		t.Fatalf("the sidebar does not show the note's edit; texts %q", h.tt.Texts())
	}
	h.tt.Key(0, ui.KeyEscape)
	h.tt.Frame()
	want := strings.Replace(specPage, "a child", "a child from the side", 1)
	want = strings.Replace(want, "`code` in it", "`code` in it, and the note", 1)
	h.wantFileOf("pages/p.md", want)
}

// Enter in the sidebar splits the block there and keeps the keyboard in
// the sidebar, as in the note.
func TestEnterInTheSidebarAddsABlockThere(t *testing.T) {
	h := sideBySide(t)
	_, p := h.both("a child")
	h.tt.ClickAt(p.X+p.W-1, p.Y+p.H/2)
	h.tt.Frame()
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Frame()
	h.tt.Type("new one")
	h.tt.Frame()
	h.tt.Frame()
	in, ok := h.tt.AccessByRole(ui.RoleTextField, "block")
	if !ok || in.Bounds.X < 1400-h.a.paneW || h.input() != "new one" {
		t.Fatalf("editing %q at %v", h.input(), in.Bounds)
	}
	if r := findIn(h, "new one", 0); r.X >= 1400-h.a.paneW {
		t.Fatalf("the note does not show the new block at %v", r)
	}
	h.wantFileOf("pages/p.md", strings.Replace(specPage, "\t- a child\n", "\t- a child\n\t- new one\n", 1))
}

// inSide reports whether s is shown in the sidebar.
func (h *harness) inSide(s string) bool {
	for _, info := range h.tt.AccessAll() {
		if info.Name == s && info.Bounds.X >= 1400-h.a.paneW {
			return true
		}
	}
	return false
}

// Escape in the sidebar chooses the block there, as in the note; Enter
// edits it again, in the sidebar.
func TestChoosingBlocksInTheSidebar(t *testing.T) {
	h := sideBySide(t)
	_, p := h.both("a child")
	h.tt.ClickAt(p.X+p.W-1, p.Y+p.H/2)
	h.tt.Frame()
	h.tt.Key(0, ui.KeyEscape)
	h.tt.Frame()
	if h.a.selAnchor == nil || h.a.selIn == &h.a.note || h.a.selAnchor.Content != "a child" {
		t.Fatalf("not chosen in the sidebar: %v", h.a.selAnchor)
	}
	h.tt.Key(0, ui.KeyUp)
	h.tt.Frame()
	if h.a.selAnchor == nil || h.a.selAnchor.Content != "body with `code` in it" {
		t.Fatalf("Up chose %v", h.a.selAnchor)
	}
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Frame()
	h.tt.Frame()
	in, ok := h.tt.AccessByRole(ui.RoleTextField, "block")
	if !ok || in.Bounds.X < 1400-h.a.paneW || h.input() != "body with `code` in it" {
		t.Fatalf("editing %q at %v", h.input(), in.Bounds)
	}
}

// The sidebar's title renames its page as the note's does; the note
// stays on what it shows.
func TestRenamingFromTheSidebarsTitle(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- see [[Other]]\n", "pages/Other.md": "- other body\n"})
	h.tt.SetSize(1400, 800)
	h.tt.Frame()
	h.a.openBeside("Other", tokLink)
	h.tt.Frame()
	h.tt.Advance(300 * time.Millisecond)
	var title ui.Rect
	for _, info := range h.tt.AccessAll() {
		if info.Name == "Other" && info.Bounds.H == tsTitle.line && info.Bounds.X >= 1400-h.a.paneW {
			title = info.Bounds
		}
	}
	if title.H == 0 {
		t.Fatalf("no title in the sidebar; texts %q", h.tt.Texts())
	}
	h.tt.ClickAt(title.X+4, title.Y+title.H/2)
	h.tt.Frame()
	in, ok := h.tt.AccessByRole(ui.RoleTextField, "title")
	if !ok || in.Bounds.X < 1400-h.a.paneW {
		t.Fatalf("the title is not edited in the sidebar: %v %v", in.Bounds, ok)
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("Renamed")
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Frame()
	h.tt.Frame()
	h.showing("p")
	if h.a.pane[0].p.name != "Renamed" || !h.inSide("other body") {
		t.Fatalf("sidebar shows %q", h.a.pane[0].p.name)
	}
	h.wantFileOf("pages/p.md", "- see [[Renamed]]\n")
}

// Blocks chosen in the sidebar: the menu bar's block commands are on, and
// run on those blocks.
func TestMenuCommandsActOnBlocksChosenInTheSidebar(t *testing.T) {
	h := sideBySide(t)
	_, p := h.both("a child")
	h.tt.ClickAt(p.X+p.W-1, p.Y+p.H/2)
	h.tt.Frame()
	h.tt.Key(0, ui.KeyEscape)
	h.tt.Frame()
	if h.a.selIn == &h.a.note {
		t.Fatal("not chosen in the sidebar")
	}
	if on, _ := h.a.menuState("toH1"); !on {
		t.Fatal("Heading 1 is off for blocks chosen in the sidebar")
	}
	chosen := h.a.selAnchor
	h.a.menuRan = append(h.a.menuRan, "toH1")
	h.tt.Frame()
	if !strings.HasPrefix(chosen.Content, "# ") {
		t.Fatalf("not turned into a heading: %q", chosen.Content)
	}
}
