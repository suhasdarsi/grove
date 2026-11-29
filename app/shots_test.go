package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestShots renders docs/shots/ from a generated sample graph in a
// temporary folder. It runs only when asked:
//
//	GROVE_SHOTS=../docs/shots CGO_ENABLED=0 go test ./app -run TestShots
const samplePage = `type:: [[Project]]
status:: active

- Grove ships an outliner on **plain Markdown** files.
	- The editor is written in Go, with *MyGo* drawing every pixel.
	- Pages link with [[Outliner Design]] and [[Release Plan]]; tags like #design and #[[native apps]] gather blocks.
		- A link inside a block: see [[Keyboard Map]] for every key.
- TODO [#A] Write the release notes
- DOING Measure typing on 5,000 blocks
- DONE Bundle Inter and JetBrains Mono
- CANCELED Ship a web view
- Inline styles: ` + "`go test ./...`" + `, ~~old plan~~, ^^the key point^^ and **bold** text.
- Folded notes
  collapsed:: true
	- Hidden until expanded.
- Research
	- Logseq's file format
		- Blocks start with a dash.
		- Children are indented with tabs.
	- Prior art: #outliners #tools for thought
`

func TestShots(t *testing.T) {
	out := os.Getenv("GROVE_SHOTS")
	if out == "" {
		t.Skip("set GROVE_SHOTS to a folder to render the screenshots")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"pages/Grove.md":           samplePage,
		"pages/Outliner Design.md": "- Bullets, guides and arrows.\n",
		"pages/Release Plan.md":    "- M2: the editor.\n",
		"journals/2026_11_30.md":   "- Shot the M2 screenshots.\n",
	}
	shot := func(name string, setup func(h *harness)) {
		h := open(t, "pages/Grove.md", files)
		h.tt.SetScale(2)
		setup(h)
		h.tt.Frame()
		f, err := os.Create(filepath.Join(out, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, h.tt.Image()); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	find := func(h *harness, prefix string) {
		h.a.flatten()
		for _, r := range h.a.rows {
			if len(r.b.Content) >= len(prefix) && r.b.Content[:len(prefix)] == prefix {
				h.a.edit(r.b, runeLen(r.b.Content))
				h.tt.Frame()
				return
			}
		}
		t.Fatalf("no block %q", prefix)
	}
	shot("light", func(h *harness) {})
	shot("dark", func(h *harness) { h.tt.SetDark(true) })
	shot("nested", func(h *harness) {
		find(h, "Research")
		h.key(ui.Cmd, ui.KeyPeriod)
		h.key(0, ui.KeyEscape)
		h.key(0, ui.KeyEscape)
	})
	shot("tasks", func(h *harness) { find(h, "TODO"); h.key(0, ui.KeyEscape); h.key(0, ui.KeyEscape) })
	shot("links", func(h *harness) {
		find(h, "Pages link")
		h.key(ui.Cmd, ui.KeyPeriod)
		h.key(0, ui.KeyEscape)
		h.key(0, ui.KeyEscape)
	})
	shot("tags", func(h *harness) {
		find(h, "Prior art")
		h.key(0, ui.KeyEscape)
		h.key(0, ui.KeyEscape)
		h.tt.SetDark(true)
	})
	shot("collapsed", func(h *harness) {
		find(h, "Grove ships")
		h.key(ui.Cmd, ui.KeyUp)
		find(h, "Research")
		h.key(ui.Cmd, ui.KeyUp)
		h.key(0, ui.KeyEscape)
		h.key(0, ui.KeyEscape)
	})
	shot("editing", func(h *harness) { find(h, "Pages link") })
	shot("several-selected", func(h *harness) {
		find(h, "TODO")
		h.key(ui.Shift, ui.KeyDown)
		h.key(ui.Shift, ui.KeyDown)
		h.key(ui.Shift, ui.KeyDown)
		h.key(ui.Shift, ui.KeyDown)
	})
	shot("zoomed", func(h *harness) { find(h, "Logseq's file format"); h.key(ui.Cmd, ui.KeyPeriod) })
}
