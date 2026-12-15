package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"grove/core"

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
	if n < 1 || !h.inPane("Close Other") { // the header's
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

// Each entry has a visible close button and can be dismissed on its own.
func TestTheEntryCloseButtonIsVisibleWithoutHover(t *testing.T) {
	h := paneGraph(t)
	h.a.openBeside("Other", tokLink)
	h.a.openBeside("Third", tokLink)
	h.tt.Frame()
	h.tt.Advance(300 * time.Millisecond)
	h.tt.Move(1, 1)
	h.tt.Frame()
	x, ok := h.tt.AccessByRole(ui.RoleButton, "Close Third")
	if !ok || h.ink(x.Bounds) == 0 {
		t.Fatal("no visible close button by the title while the pointer is away")
	}
	if err := h.tt.Click("Close Third"); err != nil {
		t.Fatal(err)
	}
	h.tt.Advance(300 * time.Millisecond)
	if len(h.a.pane) != 1 || h.a.pane[0].p.name != "Other" || h.inPane("Third") {
		t.Fatalf("Third not closed: %d entries", len(h.a.pane))
	}
	if err := h.tt.Click("Close Other"); err != nil {
		t.Fatal(err)
	}
	h.tt.Advance(300 * time.Millisecond)
	if len(h.a.pane) != 0 || h.tt.HasText("other body") {
		t.Fatal("sidebar still open")
	}
}

func TestCloseSidebarStaysVisibleWhileScrolledAndClosesAllEntries(t *testing.T) {
	h := links(t, "- main note\n", map[string]string{
		"pages/Other.md": "- other body\n",
		"pages/Long.md":  strings.Repeat("- more content\n", 100),
	})
	h.tt.SetSize(1400, 800)
	h.tt.Frame()
	h.a.openBeside("Other", tokLink)
	h.a.openBeside("Long", tokLink)
	h.tt.Frame()
	h.tt.Advance(300 * time.Millisecond)
	button, ok := h.tt.AccessByRole(ui.RoleButton, "Close sidebar")
	if !ok || !h.inPane("Close sidebar") {
		t.Fatal("no Close sidebar button at the top of the pane")
	}
	h.a.paneList.ScrollTo(50, ui.Start)
	h.tt.Frame()
	if h.inPane("Close Long") {
		t.Fatal("the pane did not scroll away from the first entry's title")
	}
	scrolled, ok := h.tt.AccessByRole(ui.RoleButton, "Close sidebar")
	if !ok || scrolled.Bounds != button.Bounds {
		t.Fatalf("Close sidebar moved while scrolling: %v to %v", button.Bounds, scrolled.Bounds)
	}
	if err := h.tt.Click("Close sidebar"); err != nil {
		t.Fatal(err)
	}
	h.tt.Advance(300 * time.Millisecond)
	if len(h.a.pane) != 0 || h.tt.HasText("Close sidebar") || !h.tt.HasText("main note") {
		t.Fatal("closing the sidebar should dismiss every entry and leave the main note open")
	}
	h.a.openBeside("Long", tokLink)
	h.tt.Frame()
	h.tt.Advance(300 * time.Millisecond)
	if len(h.a.pane) != 1 || !h.inPane("Close Long") {
		t.Fatal("reopening should show the new sidebar at the top")
	}
}

func TestRightSidebarCloseButtonsFitInTheSmallestWindow(t *testing.T) {
	const page = "A page with a long title in the right sidebar"
	h := links(t, "- main note\n", map[string]string{"pages/" + page + ".md": "- other body\n"})
	h.a.openBeside(page, tokLink)
	h.tt.SetSize(640, 400)
	h.tt.Advance(300 * time.Millisecond)
	for _, label := range []string{"Close sidebar", "Close " + page} {
		button, ok := h.tt.AccessByRole(ui.RoleButton, label)
		r := button.Bounds
		if !ok || r.W <= 0 || r.H <= 0 || r.X < 0 || r.X+r.W > 640 || r.Y < 0 || r.Y+r.H > 400 {
			t.Fatalf("%s is clipped at the minimum window size: %v", label, r)
		}
	}
	if err := h.tt.Click("Close " + page); err != nil {
		t.Fatal(err)
	}
	h.tt.Advance(300 * time.Millisecond)
	if len(h.a.pane) != 0 {
		t.Fatal("the entry close button did not dismiss the sidebar at the minimum window size")
	}
}

func TestCloseSidebarKeepsAnActiveBlockEdit(t *testing.T) {
	h := sideBySide(t)
	_, block := h.both("a child")
	h.tt.ClickAt(block.X+block.W-1, block.Y+block.H/2)
	h.tt.Frame()
	h.tt.Type(" edited")
	if err := h.tt.Click("Close sidebar"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	if h.a.editing != nil || len(h.a.pane) != 0 {
		t.Fatal("closed sidebar still has an active editor")
	}
	h.wantFileOf("pages/p.md", strings.Replace(specPage, "a child", "a child edited", 1))
}

func TestCloseSidebarKeepsTheMainNoteEdit(t *testing.T) {
	h := sideBySide(t)
	block, _ := h.both("a child")
	h.tt.ClickAt(block.X+block.W-1, block.Y+block.H/2)
	h.tt.Frame()
	h.tt.Type(" edited in the note")
	if err := h.tt.Click("Close sidebar"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	h.showing("p")
	if len(h.a.pane) != 0 || h.a.editing == nil || h.a.editIn != &h.a.note {
		t.Fatal("closing the sidebar should leave the main note's block editor open")
	}
	h.wantFileOf("pages/p.md", strings.Replace(specPage, "a child", "a child edited in the note", 1))
}

func TestClosingASidebarEntryKeepsItsTitleEdit(t *testing.T) {
	h := links(t, "- see [[Other]]\n", map[string]string{
		"pages/Other.md": "- other body\n",
		"pages/Third.md": "- third body\n",
	})
	h.tt.SetSize(1400, 800)
	h.tt.Frame()
	h.a.openBeside("Third", tokLink)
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
		t.Fatal("no page title in the sidebar")
	}
	h.tt.ClickAt(title.X+4, title.Y+title.H/2)
	h.tt.Frame()
	if !h.tt.Focused("title") {
		t.Fatal("the sidebar title is not being edited")
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("Renamed")
	if err := h.tt.Click("Close Other"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	h.showing("p")
	if h.a.titleEdit || len(h.a.pane) != 1 || h.a.pane[0].p.name != "Third" {
		t.Fatal("closing the entry should end its title edit and keep the other entry")
	}
	h.wantFileOf("pages/Renamed.md", "- other body\n")
	h.wantFileOf("pages/p.md", "- see [[Renamed]]\n")
}

func TestCloseSidebarKeepsAnActivePropertyEdit(t *testing.T) {
	h := sideBySide(t)
	_, value := h.both("draft")
	h.tt.ClickAt(value.X+4, value.Y+value.H/2)
	h.tt.Frame()
	if !h.tt.Focused("status") {
		t.Fatal("the sidebar property is not being edited")
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("done")
	if err := h.tt.Click("Close sidebar"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	if h.a.supertagEdit != nil || len(h.a.pane) != 0 || !h.tt.HasText("done") {
		t.Fatal("the property should be saved and visible in the main note")
	}
	h.wantFileOf("pages/p.md", strings.Replace(specPage, "status:: draft", "status:: done", 1))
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
	if h.a.paneW > 1400-sidebarW-360 {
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

// Shift+click on a link inside the sidebar opens it there, next frame,
// rather than shifting the list being drawn under it (a crash).
func TestShiftClickInsideTheSidebarOpensBesideIt(t *testing.T) {
	h := links(t, "- note\n", map[string]string{
		"pages/O1.md":    "- see [[Third]] now\n- two\n- three\n- four\n",
		"pages/Third.md": "- third body\n",
	})
	h.tt.SetSize(1400, 800)
	h.a.openBeside("O1", tokLink)
	h.tt.Frame()
	h.tt.Advance(300 * time.Millisecond)
	h.clickPart(ui.Shift, "see [[Third]] now", "Third")
	h.tt.Frame()
	h.tt.Advance(300 * time.Millisecond)
	if len(h.a.pane) != 2 || h.a.pane[0].p.name != "Third" || !h.inPane("third body") {
		t.Fatalf("pane %d; texts %q", len(h.a.pane), h.tt.Texts())
	}
}

// A block entry follows its block (by id, then text) when the file is
// changed on disk, not whatever block comes to sit at its old path; a
// page removed on disk closes its entry instead of offering to write it.
func TestASidebarEntryFollowsItsBlockAndClosesWhenRemoved(t *testing.T) {
	h := paneGraph(t)
	h.a.openBeside("6566b2a0-0000-4000-8000-000000000001", tokBlockRef)
	h.a.openBeside("Other", tokLink)
	h.tt.Frame()
	h.tt.Advance(300 * time.Millisecond)
	third := filepath.Join(h.a.dir, "pages", "Third.md")
	os.WriteFile(third, []byte("- new first\n- quoted\n  id:: 6566b2a0-0000-4000-8000-000000000001\n\t- under it\n- not this\n"), 0o644)
	os.Remove(filepath.Join(h.a.dir, "pages", "Other.md"))
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	h.tt.Frame()
	h.tt.Frame()
	h.tt.Advance(300 * time.Millisecond)
	if len(h.a.pane) != 1 || h.a.pane[0].p.name != "Third" {
		t.Fatalf("entries %d", len(h.a.pane))
	}
	if b := h.a.pane[0].block(); b == nil || b.Content != "quoted" {
		t.Fatalf("entry shows %v", b)
	}
	if !strings.Contains(h.a.notice, "Other was removed on disk") {
		t.Fatalf("notice %q", h.a.notice)
	}
}

// Cmd+K opens the palette over the full-window chat; a block's commands
// do nothing while the palette has the keys.
func TestThePaletteOpensOverTheChatAndHoldsTheKeys(t *testing.T) {
	h := openPage(t, "- a one\n")
	h.tt.SetSize(700, 700)
	h.editAt("a one", 5)
	h.a.chat.open = true
	h.tt.Frame()
	h.key(ui.Cmd, ui.KeyK)
	h.tt.Frame()
	if h.a.pal == nil || !slices.Contains(h.tt.Texts(), "↑↓ to select, Enter to open") {
		t.Fatalf("palette not drawn; texts %q", h.tt.Texts())
	}
	h.a.menuRan = append(h.a.menuRan, "bold")
	h.tt.Frame()
	if got := h.a.shown.doc.Blocks[0].Content; got != "a one" {
		t.Fatalf("bold ran behind the palette: %q", got)
	}
}

// A block opened beside the note after its file changed on disk (not yet
// read again) is that block, not the one now at its old place.
func TestABlockOpenedBesideFindsItsBlockInAChangedFile(t *testing.T) {
	h := paneGraph(t)
	os.WriteFile(filepath.Join(h.a.dir, "pages", "Third.md"), []byte("- new first\n- quoted\n  id:: 6566b2a0-0000-4000-8000-000000000001\n\t- under it\n"), 0o644)
	h.a.openBeside("6566b2a0-0000-4000-8000-000000000001", tokBlockRef)
	h.tt.Frame()
	if b := h.a.pane[0].block(); b == nil || b.Content != "quoted" {
		t.Fatalf("entry shows %v", b)
	}
}

// Two blocks reading alike: after a block is inserted above them on
// disk, the entry is never the other one (it shows the page instead).
func TestASidebarEntryNeverTakesALookalike(t *testing.T) {
	h := paneGraph(t)
	third := filepath.Join(h.a.dir, "pages", "Third.md")
	os.WriteFile(third, []byte("- TODO Review\n\t- a\n- TODO Review\n\t- b\n"), 0o644)
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	p := h.a.g.find("Third")
	h.a.pushPane(paneEntry{p: p, path: []int{1}})
	h.tt.Frame()
	os.WriteFile(third, []byte("- new\n- TODO Review\n\t- a\n- TODO Review\n\t- b\n"), 0o644)
	h.tt.Advance(time.Second)
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	h.tt.Frame()
	if b := h.a.pane[0].block(); b != nil && (len(b.Children) == 0 || b.Children[0].Content != "b") {
		t.Fatalf("entry took a lookalike: %q", core.Serialize(&core.Document{Blocks: []*core.Block{b}}))
	}
}

// Lookalike siblings told apart only by their properties: the entry is
// never the other one.
func TestASidebarEntryNeverTakesALookalikeByProperties(t *testing.T) {
	h := paneGraph(t)
	third := filepath.Join(h.a.dir, "pages", "Third.md")
	os.WriteFile(third, []byte("- TODO Review\n  owner:: A\n- TODO Review\n  owner:: B\n"), 0o644)
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	h.a.pushPane(paneEntry{p: h.a.g.find("Third"), path: []int{1}})
	h.tt.Frame()
	os.WriteFile(third, []byte("- new\n- TODO Review\n  owner:: A\n- TODO Review\n  owner:: B\n"), 0o644)
	h.tt.Advance(time.Second)
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	h.tt.Frame()
	if b := h.a.pane[0].block(); b != nil && property(b, "owner") != "B" {
		t.Fatalf("entry took owner %s", property(b, "owner"))
	}
}
