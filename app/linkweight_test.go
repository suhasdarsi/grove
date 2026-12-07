package main

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A link, a tag and a block reference are told by their colour alone:
// at rest and while editing they have the weight of the text around them,
// bold only inside ** **, with brackets shown or hidden.
func TestLinksHaveTheTextsWeight(t *testing.T) {
	t.Cleanup(func() { useType(settings{}) })
	const s = "plain [[Page]] #tag #[[two words]] ((6566b2a0-0000-4000-8000-000000000001)) and **bold [[Strong]] #loud**"
	for _, hide := range []bool{false, true} {
		useType(settings{ShowBrackets: !hide})
		weights := map[string]int{}
		for _, r := range restRuns(s, lightTheme, nil) {
			weights[r.span.Text] = r.span.Weight
		}
		plain := weights["plain "]
		for _, name := range []string{"Page", "#tag", "#two\u00a0words", "6566b2a0-0000-4000-8000-000000000001"} {
			if w, ok := weights[name]; !ok || w != plain {
				t.Errorf("hide %v: %q at %v, plain text at %v (%v)", hide, name, w, plain, weights)
			}
		}
		bold := weights["bold "]
		if bold == plain {
			t.Fatalf("bold is not bold: %v", weights)
		}
		for _, name := range []string{"Strong", "#loud"} {
			if weights[name] != bold {
				t.Errorf("hide %v: %q in bold at %v, bold at %v", hide, name, weights[name], bold)
			}
		}
	}
	// Editing: the ranges colour links and tags but leave their weight,
	// except in bold.
	r := []rune(s)
	for _, rg := range editRanges(s, lightTheme) {
		text := string(r[rg.Start:rg.End])
		switch text {
		case "Page", "#tag", "two words":
			if rg.Weight != 0 {
				t.Errorf("editing: %q at %v", text, rg.Weight)
			}
		case "Strong", "#loud":
			if rg.Weight != wt(600) {
				t.Errorf("editing: %q in bold at %v", text, rg.Weight)
			}
		}
	}
}

// Without the weight, the link colour must stand apart from the text's
// in every theme, light and dark: a CIELAB distance of at least 25.
func TestTheLinkColourStandsApartFromTheText(t *testing.T) {
	for _, spec := range themeSpecs {
		for _, th := range []*theme{spec.light, spec.dark} {
			d := deltaE(th.link, th.text)
			t.Logf("%-8s dark=%v link %v text %v ΔE %.0f", spec.name, th.dark, th.link, th.text, d)
			if d < 25 {
				t.Errorf("%s (dark %v): link and text ΔE %.0f", spec.name, th.dark, d)
			}
		}
	}
}

// deltaE is the CIE76 distance of two sRGB colours.
func deltaE(a, b ui.Color) float64 {
	la, aa, ba := lab(a)
	lb, ab, bb := lab(b)
	return math.Sqrt((la-lb)*(la-lb) + (aa-ab)*(aa-ab) + (ba-bb)*(ba-bb))
}

func lab(c ui.Color) (l, a, b float64) {
	lin := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	r, g, bl := lin(c.R), lin(c.G), lin(c.B)
	x := (0.4124*r + 0.3576*g + 0.1805*bl) / 0.95047
	y := 0.2126*r + 0.7152*g + 0.0722*bl
	z := (0.0193*r + 0.1192*g + 0.9505*bl) / 1.08883
	f := func(t float64) float64 {
		if t > 216.0/24389 {
			return math.Cbrt(t)
		}
		return (24389.0/27*t + 16) / 116
	}
	fx, fy, fz := f(x), f(y), f(z)
	return 116*fy - 16, 500 * (fx - fy), 200 * (fy - fz)
}
