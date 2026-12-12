package main

import (
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// ink counts the dark pixels in r of the last frame: how much text shows
// there, and how strongly.
func (h *harness) ink(r ui.Rect) int { return h.inkBelow(r, 128) }

// inkBelow counts r's pixels whose red is under level.
func (h *harness) inkBelow(r ui.Rect, level uint8) int {
	img := h.tt.Image()
	n := 0
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			if img.RGBAAt(x, y).R < level {
				n++
			}
		}
	}
	return n
}

func (h *harness) wait(d time.Duration) { h.tt.Advance(d) }

// Collapsing: the rows under the block shrink and fade over 150ms, then
// the block is collapsed through core; expanding grows them back.
func TestCollapseAndExpandAnimate(t *testing.T) {
	h := openPage(t, "- parent\n\t- child one\n\t- child two\n- after\n")
	h.tt.Frame()
	child, _ := h.tt.Find("child one")
	rest := h.ink(child)
	h.tt.Move(400, 110)
	h.tt.Frame()
	if err := h.tt.Click("Collapse"); err != nil {
		t.Fatal(err)
	}
	h.wait(20 * time.Millisecond)
	if mid := h.ink(child); mid == 0 || mid >= rest {
		t.Fatalf("ink %d of %d 20ms into closing: not fading", mid, rest)
	}
	if h.a.rows[0].b.Collapsed {
		t.Fatal("collapsed before the rows closed")
	}
	h.wait(200 * time.Millisecond)
	if !h.a.rows[0].b.Collapsed || h.tt.HasText("child one") {
		t.Fatal("not collapsed after 150ms")
	}
	h.wantFile("- parent\n  collapsed:: true\n\t- child one\n\t- child two\n- after\n")

	if err := h.tt.Click("Expand"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	h.wait(50 * time.Millisecond)
	if mid := h.ink(child); mid >= rest {
		t.Fatalf("ink %d of %d 50ms into opening: not growing", mid, rest)
	}
	h.wait(200 * time.Millisecond)
	if end := h.ink(child); end != rest {
		t.Fatalf("ink %d, want %d once open", end, rest)
	}
}

// Cmd+Up collapses the same way, keeping the editing.
func TestCmdUpCollapsesAfterTheRowsClose(t *testing.T) {
	h := openPage(t, "- parent\n\t- child\n")
	h.editAt("parent", 2)
	h.key(ui.Cmd, ui.KeyUp)
	h.tt.Frame()
	if h.a.rows[0].b.Collapsed {
		t.Fatal("collapsed at once")
	}
	h.wait(200 * time.Millisecond)
	if !h.a.rows[0].b.Collapsed || h.input() != "parent" {
		t.Fatalf("collapsed %v, editing %q", h.a.rows[0].b.Collapsed, h.input())
	}
}

// Another page fades in over 120ms.
func TestOpeningAPageFadesIn(t *testing.T) {
	h := links(t, "- see [[Other]] here\n", map[string]string{"pages/Other.md": "- other body\n"})
	h.tt.Frame()
	h.clickPart(0, "see [[Other]] here", "Other")
	h.tt.Frame()
	body, ok := h.tt.Find("other body")
	if !ok {
		t.Fatal("Other not shown")
	}
	h.wait(40 * time.Millisecond)
	mid := h.ink(body)
	h.wait(200 * time.Millisecond)
	if end := h.ink(body); mid >= end {
		t.Fatalf("ink %d at 40ms, %d at the end: no fade", mid, end)
	}
}

// The palette opens over 120ms from 0.98 and fades out over 80ms.
func TestThePaletteScalesInAndFadesOut(t *testing.T) {
	h := open(t, "pages/home.md", map[string]string{"pages/home.md": "- start\n"})
	h.tt.Frame()
	shot := h.tt.Image() // the note under where the panel will be
	h.key(ui.Cmd, ui.KeyK)
	h.tt.Frame()
	h.tt.Type("zzz")
	h.tt.Frame()
	panel, _ := h.tt.Find("Create page zzz")
	// Count text during the fade, excluding the darker edges of the
	// scaling panel and its shadow.
	const inkLevel = 160
	under := 0
	for y := int(panel.Y); y < int(panel.Y+panel.H); y++ {
		for x := int(panel.X); x < int(panel.X+panel.W); x++ {
			if shot.RGBAAt(x, y).R < inkLevel {
				under++
			}
		}
	}
	h.wait(30 * time.Millisecond)
	early := h.inkBelow(panel, inkLevel)
	h.wait(200 * time.Millisecond)
	full := h.inkBelow(panel, inkLevel)
	if early >= full || full == 0 {
		t.Fatalf("ink %d early, %d open: not fading in", early, full)
	}
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	h.wait(20 * time.Millisecond)
	if closing := h.inkBelow(panel, inkLevel); closing == under || closing >= full {
		t.Fatalf("ink %d 20ms into closing, %d open: no fade out", closing, full)
	}
	h.wait(120 * time.Millisecond)
	if gone := h.inkBelow(panel, inkLevel); gone != under {
		t.Fatalf("ink %d after 80ms: still there", gone)
	}
}

// A row's hover wash comes in over 80ms.
func TestHoverWashesInOver80ms(t *testing.T) {
	h := open(t, "pages/home.md", map[string]string{"pages/home.md": "- start\n", "pages/other.md": "- x\n"})
	h.tt.Frame()
	r, _ := h.tt.Find("Untagged")
	px := func() color.RGBA { return h.tt.Image().RGBAAt(int(r.X+r.W-30), int(r.Y+r.H/2)) }
	before := px()
	h.tt.Move(r.X+10, r.Y+r.H/2)
	h.tt.Frame()
	h.wait(30 * time.Millisecond)
	mid := px()
	h.wait(200 * time.Millisecond)
	end := px()
	if before == end || mid == end || mid == before {
		t.Fatalf("hover %v -> %v -> %v: not eased", before, mid, end)
	}
}

// Typing shows at once: text is never animated.
func TestTypingIsNotAnimated(t *testing.T) {
	h := openPage(t, "- x\n")
	h.editAt("x", 1)
	h.tt.Type("yz long words")
	h.tt.Frame()
	r, ok := h.tt.Find("block")
	if !ok {
		t.Fatalf("texts %q", h.tt.Texts())
	}
	r.W = 40 // "xyz l": clear of the caret, which blinks
	now := h.ink(r)
	h.wait(300 * time.Millisecond)
	if later := h.ink(r); later != now {
		t.Fatalf("ink %d then %d: typing animated", now, later)
	}
}

func TestMotionOffSettlesFoldingImmediately(t *testing.T) {
	h := openPage(t, "- parent\n\t- child\n")
	h.a.prefs.NoMotion = true
	h.tt.Frame()
	h.editAt("parent", 2)
	h.key(ui.Cmd, ui.KeyUp)
	h.tt.Frame()
	if !h.a.rows[0].b.Collapsed || h.a.toggle != nil || len(h.a.anims) != 0 {
		t.Fatal("fold was delayed with motion disabled")
	}
	h.key(ui.Cmd, ui.KeyDown)
	h.tt.Frame()
	if h.a.rows[0].b.Collapsed || h.a.toggle != nil || len(h.a.anims) != 0 {
		t.Fatal("unfold was delayed with motion disabled")
	}
}

func TestPageListTransitionKeepsHitTargetsStill(t *testing.T) {
	h := openPage(t, "- first\n")
	h.tt.Frame()
	h.click("All pages")
	h.tt.Frame()
	r, ok := h.tt.Find("Untagged")
	if !ok {
		t.Fatal("missing sidebar")
	}
	bounds, ok := h.tt.Find("p")
	if !ok || bounds.X < r.X+r.W {
		t.Fatalf("missing page row %v", bounds)
	}
	first := h.ink(bounds)
	h.wait(170 * time.Millisecond)
	settled, _ := h.tt.Find("p")
	if settled != bounds || h.ink(bounds) <= first {
		t.Fatalf("row must fade in without moving: %v -> %v, ink %d -> %d", bounds, settled, first, h.ink(bounds))
	}
}

func TestViewSwitchStaysPut(t *testing.T) {
	h := blogColumns(t)
	before, ok := h.tt.Find("Cards view")
	if !ok {
		t.Fatal("missing switch")
	}
	h.click("Cards view")
	h.tt.Frame()
	after, _ := h.tt.Find("Cards view")
	if before != after {
		t.Fatalf("switch moved from %v to %v", before, after)
	}
}
