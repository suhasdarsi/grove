package main

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func contrastRatio(fg, bg ui.Color) float64 {
	lum := func(c ui.Color) float64 {
		ch := func(x uint8) float64 {
			v := float64(x) / 255
			if v <= 0.04045 {
				return v / 12.92
			}
			return math.Pow((v+0.055)/1.055, 2.4)
		}
		return 0.2126*ch(c.R) + 0.7152*ch(c.G) + 0.0722*ch(c.B)
	}
	a, b := lum(fg), lum(bg)
	return (max(a, b) + 0.05) / (min(a, b) + 0.05)
}

// Every named tag color has a light and a dark pair that passes WCAG AA.
func TestTagPaletteContrast(t *testing.T) {
	if len(tagPalette) < 5 || tagPalette[0] != "teal" {
		t.Fatalf("palette = %v, want a small named palette that keeps teal", tagPalette)
	}
	for _, th := range []*theme{lightTheme, darkTheme} {
		for _, name := range tagPalette {
			color, ok := th.tagColors[name]
			if !ok {
				t.Fatalf("%s has no %s pair", pick(th.dark, "dark", "light"), name)
			}
			if r := contrastRatio(color.fg, color.bg); r < 4.5 {
				t.Errorf("%s %s chip contrast %.2f:1 is below 4.5:1", pick(th.dark, "dark", "light"), name, r)
			}
		}
	}
}

// The definition's picker saves each palette name the way teal always was,
// and chips follow it; an unknown name reads as the default.
func TestSupertagPickerSavesEveryPaletteColor(t *testing.T) {
	const outline = "- Reading #Book\n"
	h := open(t, "pages/Book.md", map[string]string{"pages/Book.md": outline})
	h.tt.Frame()
	h.click("More")
	h.click("Configure supertag")
	h.tt.Advance(time.Second)
	chip := func() ui.Span {
		for _, r := range h.a.noteRuns(h.a.shown.doc.Blocks[0]) {
			if r.kind == tokTag {
				return r.span
			}
		}
		t.Fatal("no chip")
		return ui.Span{}
	}
	for _, name := range tagPalette {
		h.click(tagColorLabel(name))
		h.tt.Frame()
		if !strings.Contains(h.file(), "supertag-color:: "+name+"\n") {
			t.Fatalf("%s was not saved: %q", name, h.file())
		}
		want := h.a.th.tagColors[name]
		if got := chip(); got.Color != want.fg || got.Background != want.bg {
			t.Fatalf("%s chip = %+v", name, got)
		}
		if b, ok := h.tt.AccessByRole(ui.RoleButton, tagColorLabel(name)); !ok || b.Bounds.W <= 0 {
			t.Fatalf("%s button missing", name)
		}
	}
	unknown := open(t, "pages/Book.md", map[string]string{"pages/Book.md": "- Supertag fields\n  supertag-template:: true\n  supertag-color:: chartreuse\n- Reading #Book\n"})
	unknown.tt.Frame()
	if supertagColor(unknown.a.g.find("Book")) != "" {
		t.Fatal("an unknown color name should read as the default")
	}
}
