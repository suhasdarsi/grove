package main

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// Palette colors are independent of the built-in theme's typography and
// layout. Each appearance can either follow that theme or override its colors.
type colorPalette struct {
	name   string
	colors *theme
}

// Visual adaptations of the light and dark samples in Bear's Mac theme
// gallery. The four inputs are paper, body, title and link. Grove derives
// the rest of its interface colors and adjusts contrast on its own surfaces.
var colorPalettes = []colorPalette{
	lightPalette("Red Graphite", "FFFFFF", "444444", "424242", "DB444B"),
	darkPalette("Dark Graphite", "1E1F21", "E1E1E1", "D2DEE9", "50A8EB"),
	lightPalette("High Contrast", "FAFAFA", "202020", "171717", "246DB5"),
	darkPalette("Charcoal", "2E3235", "B9B9BB", "C3C3C4", "96B2BE"),
	lightPalette("Solarized Light", "FDF6E3", "303C43", "405056", "9A610C"),
	darkPalette("Solarized Dark", "0B3540", "A3AFB2", "ABB7B9", "2AA198"),
	darkPalette("Panic Mode", "101C2A", "F7F7F4", "FFB939", "64D1E9"),
	darkPalette("Gotham", "10151C", "79ADBD", "36BA98", "E8805C"),
	darkPalette("Dracula", "353846", "F8F8F2", "50FA7B", "F4B9F2"),
	darkPalette("Toothpaste", "222D33", "DCE5E8", "85CFDB", "E8F498"),
	darkPalette("Cobalt", "142738", "DEF1F2", "DAC747", "3EC6A1"),
	lightPalette("Duotone Light", "FAF8F5", "4C340A", "635746", "2044A3"),
	lightPalette("Duotone Snow", "FDFDFD", "465369", "45699C", "A34342"),
	lightPalette("Duotone Heat", "FCFAF9", "61575F", "894DA4", "B342A1"),
	darkPalette("Dieci", "000000", "D5D5D5", "FFCF29", "E79B21"),
	lightPalette("Ayu", "FAFAFA", "68657E", "6C6A82", "E4610C"),
	darkPalette("Ayu Mirage", "1F2330", "DDDAD3", "A7B1BE", "FFD173"),
	lightPalette("Gandalf", "EFEFEF", "485461", "3C506D", "7B3748"),
	lightPalette("Olive Dunk", "FBFAF0", "423E37", "2F6656", "297D6B"),
	lightPalette("D.Boring", "FBFBFD", "101010", "000000", "59748D"),
	lightPalette("Nord Light", "FFFFFF", "434C5E", "BF616A", "BD644B"),
	darkPalette("Nord", "2E3440", "ECEFF4", "D8DEE9", "B7C9A5"),
	lightPalette("Notes", "FFFFFF", "464646", "424242", "F7B630"),
	darkPalette("Dark Notes", "202020", "E2E2E2", "DEDEDE", "FABD33"),
	darkPalette("Lighthaus", "19181F", "FFFADE", "FFF38C", "CD9ECD"),
	darkPalette("Rosé Pine", "232136", "E0DEF4", "C4A7E7", "F6C177"),
	lightPalette("Rosé Pine Dawn", "FAF4ED", "575279", "286983", "B4637A"),
	darkPalette("Tokyo Night", "24283B", "A9B1D6", "7AA2F7", "B19CF0"),
	lightPalette("Tokyo Night Light", "EAEAF0", "343B58", "00627A", "995515"),
	darkPalette("Academia", "5A4242", "D8C6BC", "DEC5C4", "DD8037"),
	darkPalette("Atom", "282C34", "DADCDF", "E0E0E1", "79AEE5"),
	lightPalette("Gruvbox", "F9F5D7", "3C3836", "79751F", "427B58"),
	lightPalette("Catppuccin Latte", "EFF1F5", "4C4F69", "179299", "8839EF"),
	darkPalette("Catppuccin Macchiato", "24273A", "CAD3F5", "8BD5CA", "C6A0F6"),
	darkPalette("Shibuya Jazz", "000000", "D6D6D6", "55ABAA", "D9939D"),
	darkPalette("Shibuya Lo-fi", "000000", "D6D6D6", "AB9AE2", "FFAD17"),
	darkPalette("Everforest Dark", "1E2326", "D3C6AA", "DDBB85", "E77D7D"),
	lightPalette("Everforest Light", "FFFBEF", "51585D", "4F585E", "8DA232"),
}

func lightPalette(name, paper, text, title, link string) colorPalette {
	return newColorPalette(name, false, paper, text, title, link)
}
func darkPalette(name, paper, text, title, link string) colorPalette {
	return newColorPalette(name, true, paper, text, title, link)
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

func newColorPalette(name string, dark bool, paper, text, title, link string) colorPalette {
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
	return colorPalette{name, &th}
}

func (s settings) palette(dark bool) colorPalette {
	name := pick(dark, s.DarkPalette, s.LightPalette)
	if name != "" {
		for _, p := range colorPalettes {
			if p.name == name && p.colors.dark == dark {
				return p
			}
		}
	}
	return colorPalette{"", themeFor(dark)}
}
