package main

import (
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// demoGraph reads docs/demo, the small graph the README's screenshots
// show. The tests copy it into a temporary folder: the repo's copy is
// never written.
func demoGraph(t *testing.T) map[string]string {
	t.Helper()
	root := filepath.Join("..", "docs", "demo")
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		files[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// demoDay is the day the screenshots are taken on: the demo's newest
// journal.
var demoDay = time.Date(2026, 12, 4, 10, 0, 0, 0, time.Local)

// TestDemoGraphOpens keeps the demo graph working: it opens, its pages
// read back byte for byte, and Today carries the task due on the day.
func TestDemoGraphOpens(t *testing.T) {
	files := demoGraph(t)
	h := open(t, "pages/Garden plan.md", files)
	h.a.clock = func() time.Time { return demoDay }
	h.a.startDailyFeature()
	h.tt.SetSize(1280, 800)
	h.tt.Frame()
	h.shown("Beds", "Order bare-root apple trees", "Spring 2027")
	h.a.navigate(place{journal: true})
	h.tt.Frame()
	h.shown("Dec 4th, 2026", "Walked the allotment")
	h.tt.Advance(time.Second)
	h.a.flushNow()
	for rel, content := range files {
		if data, err := os.ReadFile(filepath.Join(h.a.dir, filepath.FromSlash(rel))); err != nil || string(data) != content {
			t.Fatalf("%s changed without an edit: %v", rel, err)
		}
	}
}

// shotScale renders the 1280x800 window 1600 pixels wide: sharp enough
// on a high-density screen, small enough to keep in the repo.
const shotScale = 1.25

// TestReadmeShots renders the README's screenshots from docs/demo. It runs
// only when asked:
//
//	GROVE_SHOTS=../docs/screenshots CGO_ENABLED=0 go test ./app -run TestReadmeShots
func TestReadmeShots(t *testing.T) {
	out := os.Getenv("GROVE_SHOTS")
	if out == "" {
		t.Skip("set GROVE_SHOTS to a folder to render the screenshots")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	files := demoGraph(t)
	shot := func(name string, dark bool, want []string, setup func(h *harness)) {
		t.Helper()
		h := open(t, "pages/Garden plan.md", files)
		h.a.clock = func() time.Time { return demoDay }
		h.a.startDailyFeature()
		for _, n := range []string{"Reading list", "Sam", "Garden plan"} {
			h.a.visit(h.a.g.find(n))
		}
		h.tt.SetSize(1280, 800)
		h.tt.SetScale(shotScale)
		h.tt.SetTitleBar(lightsBar) // as the real window's traffic lights
		h.tt.SetDark(dark)
		h.tt.Frame()
		setup(h)
		h.tt.Frame()
		// Past the page's fade-in and a popover's scale-in.
		h.tt.Advance(400 * time.Millisecond)
		h.tt.Frame()
		mustShow(t, h, shotScale, name, want)
		f, err := os.Create(filepath.Join(out, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, h.tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	page := func(name string) func(h *harness) {
		return func(h *harness) { h.a.navigate(place{p: h.a.g.find(name)}) }
	}
	shot("page", false, []string{"Beds", "Draw the irrigation line"}, page("Garden plan"))
	shot("page-dark", true, []string{"Beds", "Draw the irrigation line"}, page("Garden plan"))
	shot("today", false, []string{"Dec 4th, 2026", "Walked the allotment"}, func(h *harness) {
		h.a.navigate(place{journal: true})
	})
	shot("references", false, []string{"How to Take Smart Notes", "Finished chapter four"}, page("How to Take Smart Notes"))
	shot("search", false, []string{"Search@100", "Bed 1: potatoes"}, func(h *harness) {
		h.key(ui.Cmd, ui.KeyK)
		h.tt.Frame()
		h.tt.Type("bed")
		h.tt.Frame()
	})
	shot("supertag", false, []string{"Reading now", "Braiding Sweetgrass"}, page("book"))
	shot("sidebar", false, []string{"Close sidebar", "Tool hoarder"}, func(h *harness) {
		h.a.navigate(place{p: h.a.g.find("Garden plan")})
		h.tt.Frame()
		h.a.openBeside("Sam", tokLink)
	})
	shot("editing", false, []string{"Suggestions", "New page Sa"}, func(h *harness) {
		h.a.navigate(place{p: h.a.g.find("Garden plan")})
		h.a.flatten()
		for _, r := range h.a.rows {
			if r.b.Content == "Paths are 60 cm, wide enough for the barrow." {
				h.a.edit(r.b, runeLen(r.b.Content))
				break
			}
		}
		h.tt.Frame()
		h.tt.Type(" Ask [[Sa")
	})
	shot("settings", false, []string{"Theme", "Interface font"}, func(h *harness) {
		h.a.openSettingsAt("Appearance")
	})
	shot("settings-shortcuts", false, []string{"Search pages and blocks", "Keys for Back"}, func(h *harness) {
		h.a.openSettingsAt("Shortcuts")
	})
	shot("settings-general", false, []string{"On launch"}, func(h *harness) { h.a.openSettingsAt("General") })
	shot("settings-library", false, []string{"Graph folder"}, func(h *harness) { h.a.openSettingsAt("Library") })
	shot("settings-agent", false, []string{"The grove command", "Grove skill"}, func(h *harness) {
		h.a.agentExe = func() (string, error) { return "/Applications/Grove.app/Contents/MacOS/Grove", nil }
		h.a.openSettingsAt("Agent")
	})
	shot("find", false, []string{"Replace all"}, func(h *harness) {
		h.a.navigate(place{p: h.a.g.find("Garden plan")})
		h.tt.Frame()
		h.key(ui.Cmd|ui.Alt, ui.KeyF)
		h.tt.Frame()
		h.tt.Type("bed")
	})
	shot("links-plain", false, []string{"Ask Sam about the rotavator"}, func(h *harness) {
		h.a.prefs.HideBrackets = true
		h.a.navigate(place{p: h.a.g.find("Garden plan")})
	})
	for _, th := range themeSpecs[1:] {
		for _, dark := range []bool{false, true} {
			name := "theme-" + th.id + pick(dark, "-dark", "")
			shot(name, dark, []string{"Beds"}, func(h *harness) {
				h.a.prefs.Look = th.id
				h.a.navigate(place{p: h.a.g.find("Garden plan")})
			})
		}
	}
}
