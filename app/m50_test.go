package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// M5.0, the owner's review of 0.2.0 (DESIGN.md 0.12).

// --- Four sizes ----------------------------------------------------------------

// scaleSizes and scaleLines are DESIGN.md 0.12's sizes and their lines.
var (
	scaleSizes = map[float32]bool{26: true, 24: true, 18: true, 15: true, 13: true}
	scaleLines = map[float32]bool{34: true, 32: true, 26: true, 24: true, 18: true}
)

func TestTheScaleHasFourSizes(t *testing.T) {
	sizes := map[float32]bool{}
	for _, s := range typeScale {
		if !scaleSizes[s.size] || !scaleLines[s.line] {
			t.Errorf("%+v is off the scale", s)
		}
		sizes[s.size] = true
	}
	if len(sizes) != 4 {
		t.Errorf("%d sizes drawn, want 4: %v", len(sizes), sizes)
	}
	if tsCaption.size != tsUI.size || tsCaption.weight != 500 {
		t.Errorf("caption %+v: the UI size at 500", tsCaption)
	}
	if tsMono.size != tsBody.size || tsMono.line != tsBody.line {
		t.Errorf("code %+v: body size", tsMono)
	}
}

// sizeNamed is a size or a line height set from a number, as
// `const fs, lh = 14, 21` or `size := 12`: each number must be on the scale.
var sizeNamed = regexp.MustCompile(`\b(?:fs|lh|size|fontSize|lineH|lineHeight)\b(?:\s*,\s*\w+)*\s*(?::=|=)\s*([0-9][0-9.]*(?:\s*,\s*[0-9][0-9.]*)*)\s*$`)

// offScale finds the sizes set from numbers off the scale in src.
func offScale(src string) []string {
	var bad []string
	for n, line := range strings.Split(src, "\n") {
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		m := sizeNamed.FindStringSubmatch(line)
		if m == nil || strings.Contains(line, "==") {
			continue
		}
		for _, num := range strings.Split(m[1], ",") {
			v, err := strconv.ParseFloat(strings.TrimSpace(num), 32)
			if err != nil || !scaleSizes[float32(v)] && !scaleLines[float32(v)] {
				bad = append(bad, strconv.Itoa(n+1)+": "+line)
				break
			}
		}
	}
	return bad
}

// No file of app/ sets a size or line height from a number off the
// scale: not 34, 21, 19, 14 or 12, and not a local `const fs, lh = 14, 21`.
func TestNoSizeOffTheScale(t *testing.T) {
	if bad := offScale("\tconst fs, lh = 14, 21\n\tsize := 12\n\tlineH = 24\n\tx := 14\n"); len(bad) != 2 {
		t.Fatalf("the check itself: %q", bad)
	}
	files, _ := filepath.Glob("*.go")
	checked := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		checked++
		for _, b := range offScale(string(data)) {
			t.Errorf("%s:%s sets a size off the scale", f, b)
		}
		if f != "theme.go" && strings.Contains(string(data), "textStyle{") {
			t.Errorf("%s makes a text style outside theme.go", f)
		}
	}
	if checked < 10 {
		t.Fatalf("checked %d files", checked)
	}
}

// --- Headings -----------------------------------------------------------------

// A heading block has 16 above its text and 4 below (DESIGN.md 0.12).
func TestAHeadingHas16AboveAnd4Below(t *testing.T) {
	for _, hd := range []string{"# one", "## two", "### three", "#### four"} {
		h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- before\n- " + hd + "\n- after\n"})
		h.tt.SetSize(1440, 900)
		h.tt.Frame()
		name := hd[strings.Index(hd, " ")+1:]
		before := findIn(h, "before", sidebarW+1)
		head := findIn(h, name, sidebarW+1)
		after := findIn(h, "after", sidebarW+1)
		if got := head.Y - (before.Y + before.H); got != headAbove {
			t.Errorf("%q: %v above, want %v", hd, got, headAbove)
		}
		if got := after.Y - (head.Y + head.H); got != headBelow {
			t.Errorf("%q: %v below, want %v", hd, got, headBelow)
		}
		if lv, _, _ := headingAt(hd); head.H != headingStyle(lv).line {
			t.Errorf("%q: %v tall, want %v", hd, head.H, headingStyle(lv).line)
		}
	}
	// Body rows keep the 6 gap.
	h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- one\n- two\n"})
	h.tt.Frame()
	if a, b := findIn(h, "one", sidebarW+1), findIn(h, "two", sidebarW+1); b.Y-(a.Y+a.H) != rowGap {
		t.Errorf("body rows %v apart", b.Y-(a.Y+a.H))
	}
}

// ### and deeper are text/secondary at 600; # and ## text/primary at 700.
func TestHeadingWeightsAndColors(t *testing.T) {
	th := lightTheme
	for _, c := range []struct {
		src    string
		weight int
		color  ui.Color
	}{{"# a", 700, th.text}, {"## a", 700, th.text}, {"### a", 600, th.text2}, {"##### a", 600, th.text2}} {
		runs := restRuns(c.src, th, nil)
		if len(runs) != 1 || runs[0].span.Text != "a" || runs[0].span.Weight != c.weight || runs[0].span.Color != c.color {
			t.Errorf("%q: %+v", c.src, runs)
		}
	}
}

// --- Everything on its line ----------------------------------------------------

// Every style's bullet, task box and editing input sit on its text's
// first line: the same top and the style's line height.
func TestEveryStyleSitsOnItsLine(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- body\n- # h1\n- ## h2\n- ### h3\n- TODO task\n- `code` here\n"})
	h.tt.SetSize(1440, 900)
	h.tt.Frame()
	all := h.tt.AccessAll()
	near := func(name string, y float32) (ui.Rect, bool) {
		for _, n := range all {
			if n.Name == name && n.Bounds.X > sidebarW && n.Bounds.Y == y {
				return n.Bounds, true
			}
		}
		return ui.Rect{}, false
	}
	for _, c := range []struct {
		text string
		line float32
	}{{"body", tsBody.line}, {"h1", tsH1.line}, {"h2", tsH2.line}, {"h3", tsH3.line}, {"task", tsBody.line}, {"code here", tsBody.line}} {
		r := findIn(h, c.text, sidebarW+1)
		if r.H != c.line {
			t.Errorf("%q is %v tall, want %v", c.text, r.H, c.line)
		}
		if b, ok := near("Zoom in", r.Y); !ok || b.H != c.line {
			t.Errorf("%q at %v: no bullet on its line (%v)", c.text, r, b)
		}
		if c.text == "task" {
			if b, ok := near("TODO", r.Y); !ok || b.H != c.line {
				t.Errorf("task box %v not on the line of %v", b, r)
			}
		}
	}
	// Editing a heading: the input stands where the text was, as tall.
	for _, s := range []string{"h1", "h2", "h3", "body"} {
		r := findIn(h, s, sidebarW+1)
		h.tt.ClickAt(r.X+r.W-1, r.Y+r.H/2)
		h.tt.Frame()
		var in ui.Rect
		for _, n := range h.tt.AccessAll() {
			if n.Name == "block" {
				in = n.Bounds
			}
		}
		if in.Y != r.Y || in.H != r.H {
			t.Errorf("editing %q: input %v, text was %v", s, in, r)
		}
		h.key(0, ui.KeyEscape)
		h.tt.Frame()
		all = h.tt.AccessAll()
	}
}
