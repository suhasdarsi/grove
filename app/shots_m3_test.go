package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestShotsM3 renders docs/shots/m3/, light and dark, from a sample graph
// in a temporary folder. It runs only when asked:
//
//	GROVE_SHOTS=../docs/shots/m3 CGO_ENABLED=0 go test ./app -run TestShotsM3
func TestShotsM3(t *testing.T) {
	out := os.Getenv("GROVE_SHOTS")
	if out == "" {
		t.Skip("set GROVE_SHOTS to a folder to render the screenshots")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"pages/Grove.md":           samplePage,
		"pages/Outliner Design.md": "- Bullets, guides and arrows.\n- Every row is 28 tall in the sidebar.\n",
		"pages/Release Plan.md":    "- M2: the editor.\n- M3: links, references and search.\n",
		"pages/Keyboard Map.md":    "- Cmd+K searches; Cmd+\\ hides the sidebar.\n",
		"pages/design.md":          "- Notes tagged design gather here.\n",
		"pages/native apps.md":     "- Go and MyGo, no web view.\n",
		"pages/Project.md":         "- A page type.\n",
		"pages/Reading list.md":    "- How to Take Smart Notes\n",
		"pages/Garden.md":          "- Plant the apple trees in [[Release Plan]] week.\n",
		"journals/2026_11_30.md":   "- Shot the M3 screenshots.\n- Reviewed the [[Release Plan]] with the team.\n\t- Search is next: see [[Outliner Design]].\n",
		"journals/2026_11_29.md":   "- Wrote the [[Outliner Design]] notes. #design\n- TODO Read the [[Grove]] page again\n",
		"journals/2026_11_27.md":   "- Started the garden page.\n",
		"logseq/config.edn":        "{:meta/version 1\n :favorites [\"Grove\" \"Reading list\"]}\n",
	}
	clock := func() time.Time { return time.Date(2026, 11, 30, 10, 0, 0, 0, time.Local) }
	shot := func(name string, want []string, setup func(h *harness)) {
		for _, dark := range []bool{false, true} {
			h := open(t, "pages/Grove.md", files)
			h.a.clock = clock
			for _, n := range []string{"Release Plan", "Garden", "Grove"} {
				h.a.visit(h.a.g.find(n))
			}
			h.tt.SetScale(2)
			h.tt.SetTitleBar(lightsBar) // as the real window's traffic lights
			h.tt.SetDark(dark)
			h.tt.Frame()
			setup(h)
			h.tt.Frame()
			// Past the page's fade-in, a popover's scale-in and the
			// sidebar wash's transition: without it the shot caught them
			// at their start (a blank page, no palette, no wash).
			h.tt.Advance(300 * time.Millisecond)
			mustShow(t, h, 2, name, want)
			suffix := "-light"
			if dark {
				suffix = "-dark"
			}
			f, err := os.Create(filepath.Join(out, name+suffix+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, h.tt.Image()); err != nil {
				t.Fatal(err)
			}
			f.Close()
		}
	}
	shot("journal", []string{"Shot the M3 screenshots."}, func(h *harness) { h.a.navigate(place{journal: true}) })
	shot("linked-references", []string{"M2: the editor.", "Plant the apple trees"}, func(h *harness) {
		h.a.navigate(place{p: h.a.g.find("Release Plan")})
	})
	shot("autocomplete", []string{"Suggestions@60", "Outliner Design"}, func(h *harness) {
		h.a.navigate(place{p: h.a.g.find("Garden")})
		h.tt.Frame()
		h.a.flatten()
		b := h.a.rows[0].b
		h.a.edit(b, runeLen(b.Content))
		h.tt.Frame()
		for _, r := range " [[o" {
			h.tt.Type(string(r))
			h.tt.Frame()
		}
	})
	shot("palette", []string{"Search@100", "Release Plan"}, func(h *harness) {
		h.key(ui.Cmd, ui.KeyK)
		h.tt.Frame()
		h.tt.Type("re")
	})
	shot("sidebar", []string{"How to Take Smart Notes"}, func(h *harness) {
		h.a.navigate(place{p: h.a.g.find("Reading list")})
	})
}
