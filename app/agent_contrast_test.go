package main

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestGroveAgentHandleContrast(t *testing.T) {
	luminance := func(color ui.Color) float64 {
		channel := func(x uint8) float64 {
			v := float64(x) / 255
			if v <= 0.04045 {
				return v / 12.92
			}
			return math.Pow((v+0.055)/1.055, 2.4)
		}
		return 0.2126*channel(color.R) + 0.7152*channel(color.G) + 0.0722*channel(color.B)
	}
	blend := func(base, top ui.Color) ui.Color {
		channel := func(bottom, upper uint8) uint8 {
			a := float64(top.A) / 255
			return uint8(math.Round(float64(bottom)*(1-a) + float64(upper)*a))
		}
		return ui.RGB(channel(base.R, top.R), channel(base.G, top.G), channel(base.B, top.B))
	}
	for _, theme := range []*theme{lightTheme, darkTheme} {
		for _, pair := range []struct {
			name                   string
			foreground, background ui.Color
		}{
			{"note", theme.link, theme.surface},
			{"sidebar", theme.link, theme.background},
			{"hovered note", theme.link, blend(theme.surface, theme.hover)},
			{"selected note", theme.link, blend(theme.surface, theme.selection)},
			{"picker", theme.accentText, theme.raised},
		} {
			a, b := luminance(pair.foreground), luminance(pair.background)
			ratio := (max(a, b) + 0.05) / (min(a, b) + 0.05)
			t.Logf("%s %s: %.2f:1", pick(theme.dark, "Dark", "Light"), pair.name, ratio)
			if ratio < 4.5 {
				t.Errorf("%s contrast %.2f:1 is below 4.5:1", pair.name, ratio)
			}
		}
	}
}
