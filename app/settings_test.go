package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

func (h *harness) openSettings() {
	h.t.Helper()
	h.tt.Frame()
	if err := h.tt.Click("More"); err != nil {
		h.t.Fatal(err)
	}
	h.tt.Frame()
	if err := h.tt.Click("Settings"); err != nil {
		h.t.Fatal(err)
	}
	h.tt.Frame()
	h.tt.Advance(200 * time.Millisecond)
	if !h.tt.HasText("On launch") {
		h.t.Fatalf("settings not open; texts %q", h.tt.Texts())
	}
}

func TestCommandCommaOpensTabbedSettingsWhileEditing(t *testing.T) {
	h := openPage(t, "- Edit this block\n")
	h.editAt("Edit this block", 4)
	h.tt.Key(ui.Cmd, ui.KeyComma)
	h.tt.Frame()
	h.shown("General", "Appearance", "Shortcuts", "Library", "About", "On launch")
	h.notShown("Interface font")
	h.click("Appearance")
	h.tt.Frame()
	h.shown("Interface font")
	h.notShown("Built-in theme", "Light palette", "Dark palette")
	h.click("Themes")
	h.tt.Frame()
	h.shown("Built-in theme", "Light palette", "Dark palette")
	h.notShown("On launch")
	h.click("Library")
	h.tt.Frame()
	h.shown("Journal title", "Graph folder")
	h.click("Back to notes")
	h.tt.Frame()
	if h.a.settingsOpen {
		t.Fatal("Back to notes did not close Settings")
	}
}

// The theme follows the system until Light or Dark is chosen, and the
// choice is kept in Grove's settings file.
func TestTheThemeSettingOverridesTheSystem(t *testing.T) {
	h := openPage(t, "- x\n")
	h.a.settingsFile = filepath.Join(t.TempDir(), "settings.json")
	h.openSettings()
	h.click("Appearance")
	h.tt.Frame()
	if h.a.th.dark {
		t.Fatal("dark before choosing (the tester's system is light)")
	}
	bg := h.tt.Image().RGBAAt(5, 690)
	h.tt.Click("Dark")
	h.tt.Frame()
	h.tt.Advance(200 * time.Millisecond)
	if !h.a.th.dark || h.tt.Image().RGBAAt(5, 690) == bg {
		t.Fatal("Dark not drawn")
	}
	data, err := os.ReadFile(h.a.settingsFile)
	if err != nil || !strings.Contains(string(data), `"theme": "dark"`) {
		t.Fatalf("settings file %q %v", data, err)
	}
	if readSettings(h.a.settingsFile).Theme != "dark" {
		t.Fatal("not read back")
	}
	h.tt.Click("System")
	h.tt.Frame()
	if h.a.th.dark {
		t.Fatal("System still dark")
	}
}

// Choosing a journal title format writes it to the graph's config (only
// that entry) and renames the journals; their files stay.
func TestChoosingAJournalFormatRenamesTheJournals(t *testing.T) {
	cfg := "{:meta/version 1\n :favorites [\"p\"]}\n"
	h := open(t, "pages/p.md", map[string]string{
		"pages/p.md":             "- x\n",
		"journals/2026_03_04.md": "- that day\n",
		"logseq/config.edn":      cfg,
	})
	h.a.clock = func() time.Time { return time.Date(2026, 3, 5, 9, 0, 0, 0, time.Local) }
	h.openSettings()
	if h.tt.HasText("2026-03-05") {
		t.Fatal("journal formats are visible off the Library page")
	}
	h.click("Library")
	h.tt.Advance(150 * time.Millisecond)
	if !h.tt.HasText("Mar 5th, 2026") || !h.tt.HasText("2026-03-05") {
		t.Fatalf("formats not shown with today; texts %q", h.tt.Texts())
	}
	if err := h.tt.Click("2026-03-05"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	// The format goes to grove/config.json, with the favorites carried
	// from the older logseq/config.edn, which stays as it was.
	if c, _ := core.ReadConfig(h.a.dir); c.JournalTitleFormat != "yyyy-MM-dd" || strings.Join(c.Favorites, "|") != "p" {
		t.Fatalf("config %+v", c)
	}
	if data, _ := os.ReadFile(filepath.Join(h.a.dir, "logseq", "config.edn")); string(data) != cfg {
		t.Fatalf("logseq/config.edn changed: %q", data)
	}
	if p := h.a.g.page("2026-03-04"); !p.exists || p.rel != "journals/2026_03_04.md" {
		t.Fatalf("journal under the new name: exists %v at %q", p.exists, p.rel)
	}
	if p, ok := h.a.g.byName["mar 4th, 2026"]; ok {
		t.Fatalf("old name still listed: %q", p.rel)
	}
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	h.tt.Advance(200 * time.Millisecond)
	if h.a.settingsOpen {
		t.Fatal("Escape did not close the settings")
	}
	// The graph opened again reads the format.
	if g := loadGraph(h.a.dir); g.dateFmt != "yyyy-MM-dd" || g.byName["2026-03-04"] == nil {
		t.Fatalf("reloaded format %q", g.dateFmt)
	}
}

// Choose… asks for a folder (the system's dialog in the window) and opens
// that graph in place of this one, remembering it.
func TestChoosingAGraphFolderSwitchesToIt(t *testing.T) {
	h := openPage(t, "- in the first graph\n")
	other := t.TempDir()
	os.MkdirAll(filepath.Join(other, "pages"), 0o755)
	os.WriteFile(filepath.Join(other, "pages", "elsewhere.md"), []byte("- in the second graph\n"), 0o644)
	sf := filepath.Join(t.TempDir(), "settings.json")
	h.a.settingsFile = sf
	asked := ""
	h.a.pickFolder = func(from string) string { asked = from; return other }

	s := &shell{a: h.a}
	tt := ui.NewTester(s.view, 1000, 700)
	t.Cleanup(func() { s.a.closeAll() })
	tt.Frame()
	tt.Click("More")
	tt.Frame()
	tt.Click("Settings")
	tt.Frame()
	tt.Click("Library")
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	if err := tt.Click("Choose…"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20 && s.a == h.a; i++ {
		tt.Advance(60 * time.Millisecond)
	}
	if s.a == h.a || s.a.dir != other || asked != h.a.dir {
		t.Fatalf("not switched: dir %q, asked from %q", s.a.dir, asked)
	}
	tt.Frame()
	if s.a.g.find("elsewhere") == nil || tt.HasText("in the first graph") {
		t.Fatalf("second graph not shown; texts %q", tt.Texts())
	}
	if readSettings(sf).Graph != other {
		t.Fatal("folder not remembered")
	}
	if got, _ := graphDir(other); got != other && os.Getenv("GROVE_GRAPH") == "" {
		t.Fatalf("graphDir %q", got)
	}
}

// faceOf is the font a glyph was shaped in: a Glyph keeps it unexported,
// and reflect reads a pointer without exporting it.
func faceOf(g ui.Glyph) uintptr {
	return reflect.ValueOf(g).FieldByName("font").Pointer()
}

// glyphIDs are the glyphs shaping chose, which an OpenType feature
// changes.
func glyphIDs(gs []ui.Glyph) []uint64 {
	var ids []uint64
	for _, g := range gs {
		ids = append(ids, reflect.ValueOf(g).FieldByName("id").Uint())
	}
	return ids
}

// Each of Paper Mono's eight weights is its own bundled face: none falls
// back to another weight's.
func TestEveryWeightIsItsOwnFace(t *testing.T) {
	seen := map[uintptr]int{}
	for _, fw := range fontWeights {
		g := ui.Shape("W", ui.Font{Family: fontText, Size: 15, Weight: wt(fw.weight)})
		if len(g) != 1 {
			t.Fatalf("%d: %+v", fw.weight, g)
		}
		if w, ok := seen[faceOf(g[0])]; ok {
			t.Errorf("weight %d draws in the face of %d", fw.weight, w)
		}
		seen[faceOf(g[0])] = fw.weight
	}
}

// Every option Settings offers changes how its sample is shaped: the
// font has the feature and MyGo applies it.
func TestEveryFontOptionChangesItsSample(t *testing.T) {
	for _, o := range fontOptions {
		off := ui.Shape(o.sample, ui.Font{Family: fontText, Size: 15})
		on := ui.Shape(o.sample, ui.Font{Family: fontText, Size: 15, Features: o.tag})
		if reflect.DeepEqual(glyphIDs(off), glyphIDs(on)) {
			t.Errorf("%s (%s) changes nothing in %q", o.name, o.tag, o.sample)
		}
	}
	// Narrow spaces narrow the space; duospace widens some letters.
	sp := func(s, f string) float32 {
		g := ui.Shape(s, ui.Font{Family: fontText, Size: 15, Features: f})
		return g[len(g)-1].X + g[len(g)-1].Advance
	}
	if sp(" ", "ss03") >= sp(" ", "") {
		t.Error("ss03 does not narrow the space")
	}
	if sp("mw", "ss02") == sp("mw", "") {
		t.Error("ss02 does not change m and w")
	}
}

// Box drawing, blocks, numbers and symbols come from Paper Mono itself,
// at its one advance, never from a fallback font.
func TestBoxDrawingAndSymbolsArePaperMono(t *testing.T) {
	ref := ui.Shape("W", ui.Font{Family: fontText, Size: 15})[0]
	var chars []rune
	for r := rune(0x2500); r <= 0x259F; r++ { // 128 box drawing, 32 blocks
		chars = append(chars, r)
	}
	chars = append(chars, []rune("1234567890$,.×%@&#½²")...)
	for _, r := range chars {
		g := ui.Shape(string(r), ui.Font{Family: fontText, Size: 15})
		if len(g) != 1 || faceOf(g[0]) != faceOf(ref) || g[0].Advance != ref.Advance {
			t.Errorf("%q U+%04X not drawn in Paper Mono at its advance: %+v", r, r, g)
		}
	}
}

// The Font section keeps the weight and options in Grove's settings, and
// every piece of text takes them.
func TestFontSettingsAreKeptAndUsed(t *testing.T) {
	t.Cleanup(func() { useType(settings{}) })
	h := openPage(t, "- x\n")
	h.a.settingsFile = filepath.Join(t.TempDir(), "settings.json")
	h.openSettings()
	h.click("Appearance")
	h.tt.Frame()
	h.tt.Advance(150 * time.Millisecond)
	if !h.tt.HasText("Weight") {
		t.Fatalf("no Font section; texts %q", h.tt.Texts())
	}
	for _, fw := range fontWeights {
		if !h.tt.HasText(strconv.Itoa(fw.weight)) {
			t.Fatalf("no %d button; texts %q", fw.weight, h.tt.Texts())
		}
	}
	for _, label := range []string{"300", "Coding ligatures", "Slashed zero"} {
		h.scrollTo(label)
		if err := h.tt.Click(label); err != nil {
			t.Fatal(err)
		}
		h.tt.Frame()
	}
	if weightShift != -100 || typeFeatures != "ss01,zero" {
		t.Fatalf("shift %d, features %q", weightShift, typeFeatures)
	}
	if wt(400) != faceWeight(300) || wt(700) != 600 || wt(100) != 100 {
		t.Fatalf("wt: %d %d %d", wt(400), wt(700), wt(100))
	}
	got := readSettings(h.a.settingsFile)
	if got.Weight != 300 || !reflect.DeepEqual(got.Features, []string{"ss01", "zero"}) {
		t.Fatalf("kept %+v", got)
	}
	h.tt.Click("Coding ligatures") // off again
	h.tt.Click("400")
	h.tt.Frame()
	if weightShift != 0 || typeFeatures != "zero" {
		t.Fatalf("shift %d, features %q", weightShift, typeFeatures)
	}
	if got := readSettings(h.a.settingsFile); got.Weight != 0 || !reflect.DeepEqual(got.Features, []string{"zero"}) {
		t.Fatalf("kept %+v", got)
	}
}

// With options that change advances (duospace, narrow spaces) and another
// weight, Grove's own measuring still matches the caret the input draws,
// so Up and Down and clicks land where they look.
func TestMeasuringFollowsTheFontOptions(t *testing.T) {
	t.Cleanup(func() { useType(settings{}) })
	const text = "warm mint wave now"
	h := openPage(t, "- "+text+"\n")
	h.a.prefs = settings{Weight: 300, Features: []string{"ss02", "ss03"}}
	h.tt.Frame()
	h.editAt(text, 0)
	x0, _ := h.tt.TextCaret()
	xs := advances([]rune(text), weightsOf(text), tsBody.size)
	useType(settings{})
	plain := advances([]rune(text), weightsOf(text), tsBody.size)
	useType(h.a.prefs)
	if xs[len(text)] == plain[len(text)] {
		t.Fatal("the options do not change the measured width: the test tells nothing")
	}
	for _, k := range []int{4, 5, 9, 14, len(text)} {
		h.editAt(text, k)
		x, ok := h.tt.TextCaret()
		if !ok {
			t.Fatal("no caret")
		}
		if d := abs((x.X - x0.X) - xs[k]); d > 0.5 {
			t.Errorf("caret %d drawn at %.2f, measured %.2f", k, x.X-x0.X, xs[k])
		}
	}
}

// scrollTo scrolls Settings until name is in the window.
func (h *harness) scrollTo(name string) {
	h.t.Helper()
	at, _ := h.tt.Find(h.a.settingsTab + " settings")
	for range 60 {
		if r, ok := h.tt.Find(name); ok && r.Y >= 0 && r.Y+r.H < 690 {
			return
		}
		h.tt.Scroll(at.X+10, 300, 0, 100)
		h.tt.Frame()
	}
	h.t.Fatalf("%q never came into view", name)
}
