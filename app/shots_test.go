package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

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
		"pages/Release Plan.md":    "- M2: the editor.\n- TODO Check the release notes.\n- CANCELED Ship a web view.\n",
		"journals/2026_11_30.md":   "- Shot the M2 screenshots.\n",
	}
	// Each shot in light, as name.png, and in dark, as name-dark.png
	// ("light" makes light.png and dark.png).
	shot := func(name string, want []string, setup func(h *harness)) {
		for _, dark := range []bool{false, true} {
			h := open(t, "pages/Grove.md", files)
			h.a.clock = func() time.Time { return time.Date(2026, 11, 30, 10, 0, 0, 0, time.Local) }
			h.tt.SetScale(2)
			h.tt.SetTitleBar(lightsBar) // as the real window's traffic lights
			h.tt.SetDark(dark)
			h.tt.Frame()
			setup(h)
			h.tt.Frame()
			h.tt.Advance(time.Second)
			mustShow(t, h, 2, name, want)
			file := name
			switch {
			case dark && name == "light":
				file = "dark"
			case dark:
				file += "-dark"
			}
			f, err := os.Create(filepath.Join(out, file+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, h.tt.Image()); err != nil {
				t.Fatal(err)
			}
			f.Close()
		}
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
	shot("light", []string{"Grove ships an outliner"}, func(h *harness) {})
	shot("wide", []string{"Grove ships an outliner"}, func(h *harness) { h.tt.SetSize(1440, 860) })
	layout := func(h *harness) {
		h.tt.SetSize(1440, 860)
		h.a.toggleFavorite("Grove")
		h.a.openBeside("Release Plan", tokLink)
		h.tt.Frame()
	}
	shot("theme-note", []string{"Favorites", "All pages", "Measure typing on 5,000 blocks", "Close sidebar", "Check the release notes."}, func(h *harness) {
		layout(h)
		h.a.flatten()
		for _, r := range h.a.rows {
			if marker(r.b.Content) == "DOING" {
				h.a.choose(r.b, r.b)
				break
			}
		}
	})
	shot("icons-menu", []string{"Favorites", "All pages", "Close sidebar", "Copy page as Markdown", "Keyboard shortcuts"}, func(h *harness) {
		layout(h)
		h.click("More")
	})
	shot("theme-search", []string{"Search@100", "Measure typing on 5,000 blocks", "Close sidebar"}, func(h *harness) {
		layout(h)
		h.key(ui.Cmd, ui.KeyK)
		h.tt.Frame()
		h.tt.Type("measure")
		h.tt.Frame()
		h.key(0, ui.KeyDown)
		pl := h.a.pal
		if selected := pl.items[pl.chosen]; selected.kind != palBlock || marker(selected.name) != "DOING" {
			t.Fatalf("search did not select the Doing block: %+v", selected)
		}
	})
	shot("nested", []string{"Logseq's file format", "Blocks start with a dash."}, func(h *harness) {
		find(h, "Research")
		h.key(ui.Cmd, ui.KeyPeriod)
		h.key(0, ui.KeyEscape)
		h.key(0, ui.KeyEscape)
	})
	shot("tasks", []string{"Write the release notes", "Measure typing"}, func(h *harness) { find(h, "TODO"); h.key(0, ui.KeyEscape); h.key(0, ui.KeyEscape) })
	shot("links", []string{"Keyboard Map"}, func(h *harness) {
		find(h, "Pages link")
		h.key(ui.Cmd, ui.KeyPeriod)
		h.key(0, ui.KeyEscape)
		h.key(0, ui.KeyEscape)
	})
	shot("tags", []string{"Prior art"}, func(h *harness) {
		find(h, "Prior art")
		h.key(0, ui.KeyEscape)
		h.key(0, ui.KeyEscape)
		h.a.list.ScrollTo(len(h.a.items)-1, ui.End) // the tagged block is the page's last
	})
	shot("collapsed", []string{"Grove ships an outliner", "Research"}, func(h *harness) {
		find(h, "Grove ships")
		h.key(ui.Cmd, ui.KeyUp)
		find(h, "Research")
		h.key(ui.Cmd, ui.KeyUp)
		h.key(0, ui.KeyEscape)
		h.key(0, ui.KeyEscape)
	})
	shot("editing", []string{"block@20"}, func(h *harness) { find(h, "Pages link") })
	shot("several-selected", []string{"Write the release notes", "Ship a web view"}, func(h *harness) {
		find(h, "TODO")
		h.key(ui.Shift, ui.KeyDown)
		h.key(ui.Shift, ui.KeyDown)
		h.key(ui.Shift, ui.KeyDown)
		h.key(ui.Shift, ui.KeyDown)
	})
	shot("zoomed", []string{"Blocks start with a dash."}, func(h *harness) { find(h, "Logseq's file format"); h.key(ui.Cmd, ui.KeyPeriod) })
	shot("journal", []string{"Nov 30th, 2026"}, func(h *harness) { h.a.navigate(place{journal: true}) })
	shot("day", []string{"Nov 30th, 2026"}, func(h *harness) { h.a.goDay("2026-11-30") })
	shot("calendar", []string{"Calendar@100"}, func(h *harness) {
		h.a.goDay("2026-11-30")
		h.tt.Frame()
		h.click("Calendar")
	})
	shot("menu", []string{"More@100", "Copy page as Markdown"}, func(h *harness) { h.click("More") })
}
