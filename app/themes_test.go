package main

import (
	"encoding/json"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/egoist/mygo/ui"
)

// readSettings is loadSettings for a file the test wrote.
func readSettings(path string) settings {
	s, _ := loadSettings(path)
	return s
}

// A settings file from before themes loads as it was, and is written back
// byte for byte: no new field appears unless it is set.
func TestAnOldSettingsFileLoadsUnchanged(t *testing.T) {
	old := "{\n  \"graph\": \"/tmp/notes\",\n  \"theme\": \"dark\",\n  \"weight\": 500,\n  \"features\": [\n    \"zero\"\n  ],\n  \"noAutoUpdate\": true\n}"
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := loadSettings(path)
	if err != nil || s.Graph != "/tmp/notes" || s.Theme != "dark" || s.Weight != 500 || !s.NoAutoUpdate || s.Look != "" || s.Keys != nil {
		t.Fatalf("%+v %v", s, err)
	}
	data, _ := json.MarshalIndent(s, "", "  ")
	if string(data) != old {
		t.Fatalf("written back as\n%s", data)
	}
}

// A settings file that cannot be read is reported, not reset in silence:
// the defaults apply, and the file is kept aside before the first save.
func TestAnUnreadableSettingsFileIsReportedAndKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"theme": "dark",`), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := loadSettings(path)
	if err == nil || s.Theme != "" {
		t.Fatalf("%+v %v", s, err)
	}
	if !strings.Contains(settingsUnreadable(path, err), "settings.json.unreadable") {
		t.Fatal(settingsUnreadable(path, err))
	}
	if _, err := loadSettings(filepath.Join(t.TempDir(), "none.json")); err != nil {
		t.Fatal("a missing file is no error:", err)
	}
	h := openPage(t, "- x\n")
	h.a.settingsFile, h.a.prefsBad = path, true
	h.a.prefs.Look = "ink"
	h.a.saveSettings()
	kept, _ := os.ReadFile(path + ".unreadable")
	if string(kept) != `{"theme": "dark",` {
		t.Fatalf("kept %q", kept)
	}
	if readSettings(path).Look != "ink" {
		t.Fatal("not saved")
	}
}

// Each theme draws its own palette, light and dark, and its layout.
func TestEachThemeDrawsItsPalettes(t *testing.T) {
	h := openPage(t, "- a\n")
	for _, spec := range themeSpecs {
		for _, dark := range []bool{false, true} {
			h.a.prefs.Look = spec.id
			h.tt.SetDark(dark)
			h.tt.Frame()
			want := pick(dark, spec.dark, spec.light)
			if h.a.th != want || look.id != spec.id || colMax != spec.colMax {
				t.Errorf("%s dark=%v: theme not drawn", spec.name, dark)
			}
			if got := h.tt.Image().RGBAAt(500, 400); got != rgba8(want.surface) {
				t.Errorf("%s dark=%v: note %v, want %v", spec.name, dark, got, want.surface)
			}
		}
	}
}

// The text size moves the notes' styles together; the interface keeps its.
func TestTheTextSizeMovesTheNotesType(t *testing.T) {
	h := openPage(t, "- body\n- # head\n")
	h.a.prefs.TextSize = 18
	h.tt.Frame()
	if tsBody.size != 18 || tsUI.size != 13 || tsH1.size <= tsBody.size || tsTitle.size <= tsH1.size {
		t.Fatalf("body %v ui %v h1 %v title %v", tsBody, tsUI, tsH1, tsTitle)
	}
	if r := findIn(h, "body", sidebarW+1); r.H != tsBody.line {
		t.Fatalf("row %v tall, line %v", r.H, tsBody.line)
	}
	h.a.prefs.TextSize, h.a.prefs.UISize, h.a.prefs.TitleSize = 0, "large", "small"
	h.tt.Frame()
	if tsBody != classicType.body || tsUI.size != 14 || tsTitle.size != tsH1.size {
		t.Fatalf("body %v ui %v title %v", tsBody, tsUI, tsTitle)
	}
}

// Settings' families: the notes, the interface and code each take theirs.
func TestTheFamiliesSettingsChoose(t *testing.T) {
	h := openPage(t, "- some `code` here\n")
	h.a.prefs.TextFont, h.a.prefs.UIFont, h.a.prefs.CodeFont = "Georgia", "system-ui", "Menlo"
	h.tt.Frame()
	if textFace != "Georgia" || uiFace != "system-ui" || codeFace != "Menlo" {
		t.Fatal(textFace, uiFace, codeFace)
	}
	runs := restRuns("some `code` here", h.a.th, nil)
	found := false
	for _, r := range runs {
		if r.kind == tokCode {
			found = r.span.Font == "Menlo"
		}
	}
	if !found {
		t.Fatalf("code span %+v", runs)
	}
	h.a.prefs = settings{Look: "reading"}
	h.tt.Frame()
	if textFace != serifFaces || uiFace != fontSans { // the interface is the system sans in every theme
		t.Fatal("Reading's text face", textFace, uiFace)
	}
}

// In Reading's serif, a click puts the caret where the click was: the
// text is hit as it is drawn, not as Paper Mono would lay it out.
func TestTheCaretLandsWhereClickedInTheSerif(t *testing.T) {
	const text = "iiiiiiii WWWW mmm"
	h := openPage(t, "- "+text+"\n")
	h.a.prefs.Look = "reading"
	h.tt.SetSize(1280, 800)
	h.tt.Frame()
	r := findIn(h, text, sidebarW+1)
	at := func(family string, k int) float32 {
		f := fontIn(family, tsBody.size, wt(400))
		f.LineHeight = tsBody.lh()
		l := ui.ShapeRichText([]ui.Span{{Text: text}}, f, 1000)
		return l.Caret(len(utf16.Encode([]rune(text[:k])))).X
	}
	const k = 9 // after the i's and the space
	serif, mono := at(textFace, k), at(fontText, k)
	if d := serif - mono; d > -4 && d < 4 {
		t.Fatalf("the faces lay the text out alike (%v, %v): the test shows nothing", serif, mono)
	}
	h.tt.ClickAt(r.X+serif+1, r.Y+r.H/2)
	h.tt.Frame()
	h.tt.Frame()
	if h.a.editing == nil || h.a.caret != k {
		t.Fatalf("caret %d, want %d", h.a.caret, k)
	}
}

// Last page at start: the page shown last opens instead of the journal.
func TestTheLastPageOpensAtStart(t *testing.T) {
	h := open(t, "pages/a.md", map[string]string{"pages/a.md": "- a\n", "pages/b.md": "- b\n"})
	b := h.a.g.find("b")
	h.a.visit(b)
	h.a.show(place{journal: true})
	h.a.openStart()
	if h.a.note.shown == b {
		t.Fatal("Start is the journal by default, but openStart moved")
	}
	h.a.prefs.Start = "last"
	h.a.openStart()
	if h.a.note.shown != b {
		t.Fatalf("shown %v", h.a.note.shown)
	}
}

// rgba8 is c as the tester's image holds it, for an opaque color.
func rgba8(c ui.Color) color.RGBA { return color.RGBA{c.R, c.G, c.B, 255} }

func TestInterfaceContentIndependentOfNoteZoom(t *testing.T) {
	h := openPage(t, "- body\n")
	for _, size := range []string{"small", "", "large"} {
		for _, zoom := range []int{12, 28} {
			h.a.prefs.UISize, h.a.prefs.TextSize = size, zoom
			h.tt.Frame()
			if tsCrumbHere.size != uiSizes[size].size || cardFootSt().size != tsUI.size || cardTextSt().size != tsUI.size+1 || cardTitleSt().size <= cardTextSt().size || sectionTitle().size <= cardTitleSt().size {
				t.Fatalf("interface %q at zoom %d has inconsistent text sizes", size, zoom)
			}
			if tsBody.size != float32(zoom) {
				t.Fatal("document zoom ignored")
			}
		}
	}
}
