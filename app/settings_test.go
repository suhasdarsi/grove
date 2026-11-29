package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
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
	if !h.tt.HasText("Journal title") {
		h.t.Fatalf("settings not open; texts %q", h.tt.Texts())
	}
}

// The theme follows the system until Light or Dark is chosen, and the
// choice is kept in Grove's settings file.
func TestTheThemeSettingOverridesTheSystem(t *testing.T) {
	h := openPage(t, "- x\n")
	h.a.settingsFile = filepath.Join(t.TempDir(), "settings.json")
	h.openSettings()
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
	if loadSettings(h.a.settingsFile).Theme != "dark" {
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
	if !h.tt.HasText("Mar 5th, 2026") || !h.tt.HasText("2026-03-05") {
		t.Fatalf("formats not shown with today; texts %q", h.tt.Texts())
	}
	if err := h.tt.Click("2026-03-05"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	data, _ := os.ReadFile(filepath.Join(h.a.dir, "logseq", "config.edn"))
	if want := "{:meta/version 1\n :favorites [\"p\"]\n :journal/page-title-format \"yyyy-MM-dd\"}\n"; string(data) != want {
		t.Fatalf("config %q, want %q", data, want)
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
	if !tt.HasText("elsewhere") || tt.HasText("in the first graph") {
		t.Fatalf("second graph not shown; texts %q", tt.Texts())
	}
	if loadSettings(sf).Graph != other {
		t.Fatal("folder not remembered")
	}
	if got, _ := graphDir(other); got != other && os.Getenv("GROVE_GRAPH") == "" {
		t.Fatalf("graphDir %q", got)
	}
}
