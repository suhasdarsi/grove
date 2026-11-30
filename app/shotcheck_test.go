package main

import (
	"image"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A screenshot must show what its name says: before each is written, the
// things it is named for are asserted on screen, inside the window and
// drawn (with ink, not mid fade-in at nothing).

// onScreen finds the largest element whose text or label holds s, and
// whose box is at least minH tall, and checks that it lies in the window
// and has ink: pixels well apart from its first one. scale is the image's
// pixels per point.
func onScreen(t *testing.T, h *harness, scale float32, s string, minH float32) ui.Rect {
	t.Helper()
	img := h.tt.Image()
	ww, wh := float32(img.Bounds().Dx())/scale, float32(img.Bounds().Dy())/scale
	var best ui.Rect
	bestName := ""
	for _, d := range h.tt.AccessAll() {
		if strings.Contains(d.Name, s) && d.Bounds.H >= minH && d.Bounds.W*d.Bounds.H > best.W*best.H {
			best, bestName = d.Bounds, d.Name
		}
	}
	if best.W == 0 {
		t.Fatalf("%q is not on screen; texts %q", s, h.tt.Texts())
	}
	if best.X < -1 || best.Y < -1 || best.X+best.W > ww+1 || best.Y+best.H > wh+1 {
		t.Fatalf("%q at %v is not inside the %vx%v window (%q)", s, best, ww, wh, bestName)
	}
	if n := ink(img, best, scale); n < 4 {
		t.Fatalf("%q at %v is not drawn: %d inked pixels", s, best, n)
	}
	return best
}

// ink counts the pixels of r (in points) that differ by more than 48 in
// some channel from r's first pixel.
func ink(img *image.RGBA, r ui.Rect, scale float32) int {
	x0, y0 := int(r.X*scale), int(r.Y*scale)
	x1, y1 := min(int((r.X+r.W)*scale), img.Bounds().Dx()), min(int((r.Y+r.H)*scale), img.Bounds().Dy())
	x0, y0 = max(x0, 0), max(y0, 0)
	bg := img.RGBAAt(x0, y0)
	far := func(a, b uint8) bool { return int(a)-int(b) > 48 || int(b)-int(a) > 48 }
	n := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if c := img.RGBAAt(x, y); far(c.R, bg.R) || far(c.G, bg.G) || far(c.B, bg.B) {
				n++
			}
		}
	}
	return n
}

// mustShow checks each of want on screen: a text, or "label@h" for an
// element at least h tall (a panel), as onScreen does.
func mustShow(t *testing.T, h *harness, scale float32, shot string, want []string) {
	t.Helper()
	if len(want) == 0 {
		t.Fatalf("shot %s names nothing to check", shot)
	}
	for _, w := range want {
		s, minH := w, float32(0)
		if i := strings.LastIndex(w, "@"); i > 0 {
			var n int
			for _, r := range w[i+1:] {
				n = n*10 + int(r-'0')
			}
			s, minH = w[:i], float32(n)
		}
		onScreen(t, h, scale, s, minH)
	}
}
