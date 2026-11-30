package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// M5.1: a ``` fence is one code block on one panel, not a chip per line.

const fencedBlock = "- intro\n  ```go\n  a := 1\n  b := 2\n  ```\n  after\n"

func TestCodeSegmentsHideTheFenceLines(t *testing.T) {
	segs := codeSegments(restRuns("intro\n```go\na := 1\n\nb := 2\n```\nafter", lightTheme, nil))
	var got []string
	for _, sg := range segs {
		var sb strings.Builder
		for _, r := range sg.runs {
			sb.WriteString(r.span.Text)
		}
		got = append(got, map[bool]string{true: "code:", false: "text:"}[sg.code]+sb.String())
	}
	want := []string{"text:intro", "code:a := 1\n\nb := 2", "text:after"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("segments %q, want %q", got, want)
	}
	if codeSegments(restRuns("no fence `here`", lightTheme, nil)) != nil {
		t.Fatal("a block without a fence was split")
	}
	if segs := codeSegments(restRuns("```\n```", lightTheme, nil)); len(segs) != 1 || !segs[0].code {
		t.Fatalf("an empty fence: %+v", segs)
	}
}

func TestAFenceIsOnePanelAndEditsRaw(t *testing.T) {
	h := openPage(t, fencedBlock)
	h.tt.Frame()
	h.shown("intro", "a := 1\nb := 2", "after")
	h.notShown("```")
	box, ok := h.tt.Find("a := 1\nb := 2")
	if !ok {
		t.Fatalf("the code is not one text; texts %q", h.tt.Texts())
	}
	// The panel: chip-coloured (#EFEBE2) in its 8 of padding, left of and
	// above the code, and between the two lines (one panel, not two chips).
	img := h.tt.Image()
	for _, p := range [][2]float32{{box.X - 4, box.Y + box.H/2}, {box.X + box.W/2, box.Y - 4}, {box.X + box.W - 2, box.Y + box.H/2}} {
		if c := img.RGBAAt(int(p[0]), int(p[1])); c.R != 0xEF || c.G != 0xEB || c.B != 0xE2 {
			t.Errorf("at %v: %v, want the chip's #EFEBE2", p, c)
		}
	}
	// The rim is one pixel wide, 8 left of the text.
	if c := img.RGBAAt(int(box.X-8.5), int(box.Y+box.H/2)); c.R != 0xC1 || c.G != 0xBD || c.B != 0xB5 {
		t.Errorf("rim %v, want #C1BDB5", c)
	}
	h.click("a := 1\nb := 2")
	if got := h.input(); got != "intro\n```go\na := 1\nb := 2\n```\nafter" {
		t.Fatalf("editing shows %q, want the raw text with its fences", got)
	}
}

// shotM51 renders name.png and name-dark.png into GROVE_SHOTS, from a
// graph of files showing first, after setup; it skips without GROVE_SHOTS.
func shotM51(t *testing.T, name, first string, files map[string]string, want []string, setup func(h *harness)) {
	t.Helper()
	out := os.Getenv("GROVE_SHOTS")
	if out == "" {
		t.Skip("set GROVE_SHOTS to a folder to render the screenshots")
	}
	for _, dark := range []bool{false, true} {
		h := open(t, first, files)
		h.tt.SetScale(2)
		h.tt.SetTitleBar(lightsBar)
		h.tt.SetDark(dark)
		h.tt.Frame()
		setup(h)
		h.tt.Frame()
		h.tt.Advance(time.Second)
		mustShow(t, h, 2, name, want)
		file := name + map[bool]string{true: "-dark", false: ""}[dark] + ".png"
		f, err := os.Create(filepath.Join(out, file))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, h.tt.Image()); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}

func TestShotsCodeBlock(t *testing.T) {
	files := map[string]string{"pages/Code.md": "- A fenced block draws as one panel:\n  ```go\n  func main() {\n  \tfmt.Println(\"hello\")\n  }\n  ```\n- Inline `code` keeps its chip.\n- Editing shows the fences:\n  ```\n  go test ./...\n  ```\n"}
	shotM51(t, "codeblock", "pages/Code.md", files, []string{"Inline code keeps its chip."}, func(h *harness) {})
	shotM51(t, "codeblock-editing", "pages/Code.md", files, []string{"block@20"}, func(h *harness) { h.click("go test ./...") })
}
