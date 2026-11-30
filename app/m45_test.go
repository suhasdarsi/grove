package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// M4.5: DESIGN.md 0.10, the window as Quiet's: no title strip, the
// traffic lights in the sidebar's top strip, no line between the sidebar
// and the note.

// lightsBar is the room the traffic lights take on macOS at
// TrafficLightPosition (18, 18), as MyGo's darwin backend reports it:
// 16-tall buttons with 18 above and below, the zoom button's right edge
// at 72.
var lightsBar = ui.TitleBar{Height: 52, Left: 72, Bottom: 34}

func fill(c ui.Color) [3]uint8 { return [3]uint8{c.R, c.G, c.B} }

// No column at the sidebar's right edge is anything but the sidebar's fill
// or the note's, from the window's top to its bottom, in either theme:
// no divider line is drawn between them, and the fills meet at sidebarW.
func TestNoLineBetweenTheSidebarAndTheNote(t *testing.T) {
	for _, dark := range []bool{false, true} {
		h := openPage(t, "- a\n")
		h.tt.SetTitleBar(lightsBar)
		h.tt.SetDark(dark)
		h.tt.Frame()
		h.tt.Advance(300 * time.Millisecond)
		h.tt.Frame()
		th := h.a.th
		side, note := fill(th.background), fill(th.surface)
		if side == note {
			t.Fatalf("dark %v: the sidebar and the note are one color", dark)
		}
		img := h.tt.Image()
		for x := sidebarW - 4; x < sidebarW+4; x++ {
			want := pick(x < sidebarW, side, note)
			for y := 0; y < img.Bounds().Dy(); y++ {
				if got := rgbAt(h, x, y); got != want {
					t.Fatalf("dark %v: (%d, %d) is %x, want %x: a line at the sidebar's edge", dark, x, y, got, want)
				}
			}
		}
	}
}

// Nothing the user can press sits under the traffic lights, with the
// sidebar shown (its top strip is empty there) or hidden (the header's
// controls start after them): the area is plain drag handle.
func TestNothingInteractiveUnderTheTrafficLights(t *testing.T) {
	lights := ui.Rect{W: lightsBar.Left, H: lightsBar.Bottom}
	for _, hidden := range []bool{false, true} {
		h := openPage(t, "- a\n")
		h.tt.SetTitleBar(lightsBar)
		h.a.sideHidden = hidden
		h.tt.Frame()
		h.tt.Advance(300 * time.Millisecond)
		h.tt.Frame()
		for _, n := range h.tt.AccessAll() {
			switch n.Role {
			case ui.RoleGroup, ui.RoleText, ui.RoleList, ui.RoleScroll, ui.RoleImage, ui.RoleNone, ui.RoleAuto:
				continue
			}
			if overlaps(n.Bounds, lights) {
				t.Errorf("hidden %v: %v %q at %v, under the traffic lights %v", hidden, n.Role, n.Name, n.Bounds, lights)
			}
		}
		// Pointed at and clicked anywhere there, nothing changes.
		shown, journal := h.a.shown, h.a.journal
		for y := float32(2); y < lights.H; y += 6 {
			for x := float32(2); x < lights.W; x += 6 {
				h.tt.Move(x, y)
				h.tt.Frame()
				if cur := h.tt.Cursor(); cur != ui.CursorDefault {
					t.Fatalf("hidden %v: cursor %v at (%v, %v), under the traffic lights", hidden, cur, x, y)
				}
				h.tt.ClickAt(x, y)
				h.tt.Frame()
				if h.a.sideHidden != hidden || h.a.shown != shown || h.a.journal != journal || h.a.menuOpen || h.a.editing != nil {
					t.Fatalf("hidden %v: a click at (%v, %v), under the traffic lights, did something", hidden, x, y)
				}
			}
		}
	}
}

// With the sidebar hidden, the header's first control (the sidebar
// toggle) starts at 80, after the traffic lights; in full screen, where
// MyGo reports no title bar, it keeps the usual 12. With the sidebar
// shown, the toggle sits at the right end of the sidebar's top strip and
// the first sidebar row starts below the strip.
func TestTheHeaderAndTheSidebarKeepClearOfTheTrafficLights(t *testing.T) {
	h := openPage(t, "- a\n")
	h.tt.SetTitleBar(lightsBar)
	h.tt.Frame()
	toggle, ok := h.tt.AccessByRole(ui.RoleButton, "Hide sidebar")
	if !ok {
		t.Fatal("no Hide sidebar button")
	}
	if b := toggle.Bounds; b.X+b.W != sidebarW-12 || b.Y+b.H/2 != stripH/2 {
		t.Errorf("sidebar toggle at %v, want its right edge at %d and its middle at %d", b, sidebarW-12, stripH/2)
	}
	if j, ok := h.tt.Access("Journals"); !ok || j.Bounds.Y < stripH {
		t.Errorf("Journals row at %v, want below the %d-tall strip", j.Bounds, stripH)
	}
	back, _ := h.tt.AccessByRole(ui.RoleButton, "Back")
	if back.Bounds.Y+back.Bounds.H/2 != headerH/2 || headerH != stripH {
		t.Errorf("Back's middle at %v, want on the strip's centre line %d", back.Bounds.Y+back.Bounds.H/2, stripH/2)
	}

	h.a.sideHidden = true
	h.tt.Frame()
	show, ok := h.tt.AccessByRole(ui.RoleButton, "Show sidebar")
	if !ok || show.Bounds.X != lightsEnd {
		t.Errorf("Show sidebar at %v, want x %d", show.Bounds, lightsEnd)
	}

	h.tt.SetTitleBar(ui.TitleBar{}) // full screen: no traffic lights
	h.tt.Frame()
	if show, _ = h.tt.AccessByRole(ui.RoleButton, "Show sidebar"); show.Bounds.X != 12 {
		t.Errorf("full screen: Show sidebar at %v, want x 12", show.Bounds)
	}
}

// No "Grove" is drawn anywhere in the window: the app's name is only the
// window's title, which the hidden title bar never shows.
func TestTheWindowDrawsNoAppName(t *testing.T) {
	h := openPage(t, "- a\n")
	h.tt.SetTitleBar(lightsBar)
	h.tt.Frame()
	for _, s := range h.tt.Texts() {
		if s == "Grove" || s == "grove" {
			t.Fatalf("the window draws %q", s)
		}
	}
}
