package main

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestGalleryColors(t *testing.T) {
	names := map[string]bool{}
	for _, p := range colorPalettes {
		if p.name == "" || names[p.name] {
			t.Errorf("invalid or repeated palette %q", p.name)
		}
		names[p.name] = true
		th := p.colors
		contrast := func(fg, bg ui.Color, minRatio float64) {
			t.Helper()
			a, b := luminance(fg)+.05, luminance(bg)+.05
			if ratio := max(a, b) / min(a, b); ratio < minRatio {
				t.Errorf("%s: %.2f contrast for %v on %v", p.name, ratio, fg, bg)
			}
		}
		for _, bg := range []ui.Color{th.background, th.surface, th.raised} {
			for _, fg := range []ui.Color{th.text, th.headingColor(), th.text2, th.link, th.danger()} {
				contrast(fg, bg, 4.5)
			}
			contrast(th.accent, bg, 3)
			for _, ink := range th.tagHues {
				contrast(ink, th.tagFill(ink).Over(bg), 4.5)
			}
		}
		contrast(th.checkInk, th.accent, 4.5)
		contrast(th.tag, th.tagBg, 4.5)
	}
}

func TestPalettePairFollowsAppearance(t *testing.T) {
	h := openPage(t, "- # Grove\n")
	h.a.settingsFile = filepath.Join(t.TempDir(), "prefs.json")
	h.a.prefs.Look = "reading"
	h.a.openSettingsAt("Appearance")
	h.tt.Frame()
	h.click("Light palette")
	h.click("Red Graphite")
	h.tt.Frame()
	light := h.a.th
	if light.surface != ui.Hex("#FFFFFF") || textFace != serifFaces {
		t.Fatal("palette failed to preserve Reading layout")
	}
	h.click("Dark palette")
	h.click("Dark Graphite")
	h.tt.Frame()
	s := readSettings(h.a.settingsFile)
	if s.LightPalette != "Red Graphite" || s.DarkPalette != "Dark Graphite" || s.Theme != "" || s.Look != "reading" || h.a.th != light {
		t.Fatalf("palette pair in system mode: %+v", s)
	}
	h.tt.SetDark(true)
	h.tt.Frame()
	if h.a.th.surface != ui.Hex("#1E1F21") || h.a.th.headingColor() == h.a.th.text {
		t.Fatal("missing dark palette on system change")
	}
	h.click("Reading default")
	h.tt.Frame()
	if h.a.th != readDark || h.a.prefs.LightPalette != s.LightPalette || readSettings(h.a.settingsFile).DarkPalette != "" {
		t.Fatal("reset must be per appearance")
	}
	h.a.prefs.DarkPalette = "Red Graphite"
	h.tt.Frame()
	if h.a.th != readDark {
		t.Fatal("invalid palette for dark mode")
	}
}

func TestPhonePaletteSelection(t *testing.T) {
	h := openPage(t, "- test\n")
	h.tt.SetSize(375, 748)
	h.tt.Frame()
	h.a.openSettingsAt("Themes")
	h.tt.Frame()
	h.click("Dark palette")
	h.scrollTo("Catppuccin Macchiato")
	h.click("Catppuccin Macchiato")
	h.tt.Frame()
	if h.a.prefs.DarkPalette != "Catppuccin Macchiato" || h.a.th.dark {
		t.Fatal("choosing a dark palette should leave light mode active")
	}
}
