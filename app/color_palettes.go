package main

import (
	"fmt"
	"hash/crc32"
	"math"

	"github.com/egoist/mygo/ui"
)

// Palette colors are independent of the built-in theme's typography and
// layout. Each appearance can either follow that theme or override its colors.
type colorPalette struct {
	id     string
	name   string
	colors *theme
}

// Grove derives the interface colors from paper, body, title and link,
// with contrast adjustments for each surface. Each ID is fixed, so
// renaming or reordering palettes does not change saved selections.
var colorPalettes = []colorPalette{
	newColorPalette("p-7d212e8f", "Orchard Bloom", false, "FFFFFF", "444444", "424242", "DB444B"),
	newColorPalette("p-88da32af", "Laurel Walk", false, "FBFAF0", "423E37", "2F6656", "297D6B"),
	newColorPalette("p-8595ef42", "Lilac Dew", false, "EFF1F5", "4C4F69", "179299", "8839EF"),
	newColorPalette("p-61c53b6e", "Quiet Inlet", true, "1E1F21", "E1E1E1", "D2DEE9", "50A8EB"),
	newColorPalette("p-319cd34a", "Tidal Pool", true, "0B3540", "A3AFB2", "ABB7B9", "2AA198"),
	newColorPalette("p-824e3bc1", "Iris Lake", true, "24283B", "A9B1D6", "7AA2F7", "B19CF0"),
}

func luminance(c ui.Color) float64 {
	linear := func(b uint8) float64 {
		v := float64(b) / 255
		if v <= .04045 {
			return v / 12.92
		}
		return math.Pow((v+.055)/1.055, 2.4)
	}
	return .2126*linear(c.R) + .7152*linear(c.G) + .0722*linear(c.B)
}

func newColorPalette(id, name string, dark bool, paper, text, title, link string) colorPalette {
	th := *pick(dark, darkTheme, lightTheme)
	black, white := ui.Hex("#000"), ui.Hex("#FFF")
	ink := pick(dark, white, black)
	bg, body, accent := ui.Hex(paper), ui.Hex(text), ui.Hex(link)
	th.surface = bg
	th.background = bg.Mix(black, pick[float32](dark, .18, .045))
	th.raised = bg.Mix(white, pick[float32](dark, .055, .66))
	// Use the least favorable surface, including the slightly darker sidebar.
	surface := pick(dark, th.raised, th.background)
	onBackground := func(col ui.Color, ratio float64, background func(ui.Color) ui.Color) ui.Color {
		for step := 0; step <= 100; step++ {
			c := col.Mix(ink, float32(step)/100)
			l, base := luminance(c)+.05, luminance(background(c))+.05
			if max(l, base)/min(l, base) >= ratio {
				return c
			}
		}
		return ink
	}
	readable := func(col ui.Color, ratio float64) ui.Color {
		return onBackground(col, ratio, func(ui.Color) ui.Color { return surface })
	}
	th.text = readable(body, 5.5)
	th.titleInk = readable(ui.Hex(title), 4.5)
	th.sideText = th.text
	th.text2 = readable(th.text.Mix(bg, .28), 4.5)
	th.text3 = readable(th.text.Mix(bg, .46), 3)
	th.accent = readable(accent, 3)
	th.accentText = readable(accent, 4.5)
	th.link = th.accentText
	th.linkHover = th.link.Mix(ink, .22)
	th.checkInk = pick(luminance(th.accent) > .179, black, white)
	th.hover = ink.Alpha(.055)
	th.sideChosen = th.accent.Alpha(.14)
	th.selection = th.accent.Alpha(.13)
	th.calendarDay = th.accent.Alpha(.18)
	th.textSel = th.accent.Alpha(.26)
	th.divider = bg.Mix(ink, .105)
	th.border = bg.Mix(ink, .17)
	th.codeBg = bg.Mix(ink, .055)
	th.codeRim = th.divider
	th.guide = th.divider
	th.bullet = th.text3
	th.taskRim = th.text3
	th.done = th.accent
	th.doing = readable(th.doing, 4.5)
	th.canceledText = readable(th.canceledText, 4.5)
	th.canceled = th.canceledText
	th.dangerInk = th.canceledText
	th.tagBg = bg.Mix(th.accent, .10)
	th.tag = onBackground(th.accent, 4.5, func(ui.Color) ui.Color { return th.tagBg })
	th.highlight = bg.Mix(ui.Hex("#F7C94A"), pick[float32](dark, .12, .28))
	for i, col := range th.tagHues {
		th.tagHues[i] = onBackground(col, 4.5, func(c ui.Color) ui.Color { return th.tagFill(c).Over(surface) })
	}
	return colorPalette{id: id, name: name, colors: &th}
}

func (s settings) palette(dark bool) colorPalette {
	id := pick(dark, s.DarkPalette, s.LightPalette)
	if id != "" {
		for _, p := range colorPalettes {
			if p.id == id && p.colors.dark == dark {
				return p
			}
		}
	}
	return colorPalette{colors: themeFor(dark)}
}

// The local 0.23.0 preview saved display names. Its CRC-32 values seed
// the permanent IDs so the app need not ship a second list of names.
func savedPaletteID(value string) string {
	if value == "" {
		return ""
	}
	for _, p := range colorPalettes {
		if p.id == value {
			return value
		}
	}
	previous := fmt.Sprintf("p-%08x", crc32.ChecksumIEEE([]byte(value)))
	for _, p := range colorPalettes {
		if p.id == previous {
			return previous
		}
	}
	return "" // A removed palette follows the built-in theme.
}
