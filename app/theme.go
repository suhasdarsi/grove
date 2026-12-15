package main

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// theme holds DESIGN.md 0.13's Stone and Graphite colors. The
// setting or system appearance (Context.Theme().Dark) chooses one.
type theme struct {
	dark         bool
	background   ui.Color // window and left sidebar
	surface      ui.Color // note
	raised       ui.Color // menus, palette and popovers
	text         ui.Color // primary text
	dangerInk    ui.Color // optional override for destructive actions
	titleInk     ui.Color // optional color for titles and headings
	text2        ui.Color // secondary text, including captions
	text3        ui.Color // non-text marks and disabled menu items
	sideText     ui.Color // sidebar row labels
	accent       ui.Color // controls
	accentText   ui.Color // palette matches on raised surfaces
	link         ui.Color
	linkHover    ui.Color
	tag          ui.Color
	textSel      ui.Color // selected text
	selection    ui.Color // chosen blocks
	calendarDay  ui.Color // shown day in the calendar
	hover        ui.Color // row and menu hover; the editing wash
	sideChosen   ui.Color // the sidebar's row of the page shown
	divider      ui.Color
	border       ui.Color // a popover's rim
	codeBg       ui.Color // code chip and panel
	codeRim      ui.Color // and their rim
	taskRim      ui.Color // an open task's box
	doing        ui.Color
	done         ui.Color
	canceled     ui.Color    // box fill and error wash
	canceledText ui.Color    // canceled tasks and save errors
	highlight    ui.Color    // ==text== and ^^text^^
	shadow       ui.Color    // a popover's
	bullet       ui.Color    // a block's dot at rest
	guide        ui.Color    // the indent guide
	checkInk     ui.Color    // the tick and cross on a filled task box
	tagBg        ui.Color    // a #tag chip's fill
	tagHues      [8]ui.Color // the tag colours, core.TagColors' order: icons and a chip's mark, 3:1 or better on background, surface and raised
}

// hues is a theme's tag colours, in core.TagColors' order.
func hues(hex ...string) (out [8]ui.Color) {
	for i, h := range hex {
		out[i] = ui.Hex(h)
	}
	return out
}

var (
	stoneAccent    = ui.Hex("#1D63C9")
	graphiteAccent = ui.Hex("#3A85F7")
)

var lightTheme = &theme{
	tagHues:      hues("#2669B7", "#107878", "#187D35", "#846304", "#9E5109", "#AA413D", "#A14074", "#7652AC"),
	background:   ui.Hex("#F1ECE2"),
	surface:      ui.Hex("#F9F6F0"),
	raised:       ui.Hex("#FFFDF8"),
	text:         ui.Hex("#27241D"),
	text2:        ui.Hex("#56524B"),
	text3:        ui.Hex("#6F6B63"),
	sideText:     ui.Hex("#27241D"),
	accent:       stoneAccent,
	accentText:   ui.Hex("#1C60C2"),
	link:         ui.Hex("#105490"),
	linkHover:    ui.Hex("#144571"),
	tag:          ui.Hex("#005F3D"),
	textSel:      stoneAccent.Alpha(0.24),
	selection:    stoneAccent.Alpha(0.13),
	calendarDay:  stoneAccent.Alpha(0.14),
	hover:        ui.Hex("#27241D").Alpha(0.06),
	sideChosen:   ui.Hex("#27241D").Alpha(0.08),
	divider:      ui.Hex("#E2D8C7"),
	border:       ui.Hex("#E2D8C7"),
	codeBg:       ui.Hex("#EFE8DA"),
	codeRim:      ui.Hex("#E2D8C7"),
	taskRim:      ui.Hex("#6F6B63"),
	doing:        ui.Hex("#7C4500"),
	done:         stoneAccent,
	canceled:     ui.Hex("#A3031D"),
	canceledText: ui.Hex("#A3031D"),
	highlight:    ui.Hex("#FFF100").Alpha(0.35),
	shadow:       ui.RGBA(0, 0, 0, 0.10),
	bullet:       ui.Hex("#6F6B63"),
	guide:        ui.Hex("#E2D8C7").Alpha(0.4),
	checkInk:     ui.RGB(255, 255, 255),
	tagBg:        ui.Hex("#D9E5D9"),
}

var darkTheme = &theme{
	tagHues:      hues("#6AA7F4", "#16BBBC", "#67BB75", "#CA9D33", "#E28D4F", "#EB827B", "#E181B0", "#B191EA"),
	dark:         true,
	background:   ui.Hex("#252422"),
	surface:      ui.Hex("#1F1E1C"),
	raised:       ui.Hex("#2D2C2A"),
	text:         ui.Hex("#ECEBE8"),
	text2:        ui.Hex("#A3A19F"),
	text3:        ui.Hex("#878683"),
	sideText:     ui.Hex("#ECEBE8"),
	accent:       graphiteAccent,
	accentText:   ui.Hex("#69A2F9"),
	link:         ui.Hex("#6EA6DD"),
	linkHover:    ui.Hex("#7FB3E8"),
	tag:          ui.Hex("#34C796"),
	textSel:      graphiteAccent.Alpha(0.28),
	selection:    graphiteAccent.Alpha(0.18),
	calendarDay:  graphiteAccent.Alpha(0.18),
	hover:        ui.Hex("#F8F7F4").Alpha(0.06),
	sideChosen:   ui.Hex("#F8F7F4").Alpha(0.07),
	divider:      ui.Hex("#3B3A38"),
	border:       ui.Hex("#3B3A38"),
	codeBg:       ui.Hex("#2D2C2A"),
	codeRim:      ui.Hex("#3B3A38"),
	taskRim:      ui.Hex("#878683"),
	doing:        ui.Hex("#E0983A"),
	done:         graphiteAccent,
	canceled:     ui.Hex("#EB6676"),
	canceledText: ui.Hex("#EF818E"),
	highlight:    ui.Hex("#423800"),
	shadow:       ui.RGBA(0, 0, 0, 0.45),
	bullet:       ui.Hex("#878683"),
	guide:        ui.Hex("#3B3A38").Alpha(0.4),
	checkInk:     ui.RGB(255, 255, 255),
	tagBg:        ui.Hex("#26392F"),
}

func (th *theme) headingColor() ui.Color {
	if th.titleInk.A > 0 {
		return th.titleInk
	}
	return th.text
}

// danger uses the palette's contrast-adjusted error color where available.
func (th *theme) danger() ui.Color {
	if th.dangerInk.A != 0 {
		return th.dangerInk
	}
	if th.dark {
		return ui.Hex("#EF818E")
	}
	return ui.Hex("#A3031D")
}

// themeFor is the chosen theme's palette for dark or light.
func themeFor(dark bool) *theme {
	if dark {
		return look.dark
	}
	return look.light
}

// textStyle is one step of a theme's type scale; Classic's is DESIGN.md
// 0.12's, four sizes, 24, 18, 15 and 13. Only the scale (here) and the
// sizes Settings derives from it (applyType) are drawn; TestOneTypeScale
// holds the rest of app/ to them.
type textStyle struct {
	size, line float32
	weight     int
	track      float32 // letter spacing, in em; Paper Mono's headings take -0.01
	face       face    // whose family it takes: the interface's (inherited), the text's or code's
}

// A face is one of the three families Settings chooses: the interface's,
// the notes' text and code.
type face uint8

const (
	faceUI face = iota
	faceText
	faceCode
	faceSans // the system's proportional sans: titles and cards, whatever Settings chooses
)

// typeSet is a theme's type scale.
type typeSet struct {
	title, h1, h2, h3, body, mono, ui, caption textStyle
}

// classicType is DESIGN.md 0.12's scale.
var classicType = typeSet{
	title:   textStyle{26, 34, 600, -0.01, faceSans}, // a page's title and a journal day's heading, everywhere
	h1:      textStyle{18, 26, 700, -0.01, faceText}, // # and the zoomed block's title
	h2:      textStyle{15, 24, 700, 0, faceText},     // ##
	h3:      textStyle{15, 24, 600, 0, faceText},     // ### and deeper, in text/secondary
	body:    textStyle{15, 24, 400, 0, faceText},     // block text, the search field
	mono:    textStyle{15, 24, 400, 0, faceCode},     // code: body size, told apart by its chip
	ui:      textStyle{13, 18, 400, 0, faceUI},       // sidebar, menus, breadcrumb, properties, palette
	caption: textStyle{13, 18, 500, 0, faceUI},       // section labels, counts: UI size, 500, text/secondary
}

// The other themes' scales (themes.go): Moon haze a lighter, larger title;
// Ink a big heavy one; Reading a book's measure, 17 on 29.
var (
	moonType = classicType.with(func(t *typeSet) {
		t.title = textStyle{26, 34, 600, -0.01, faceSans}
		t.h1 = textStyle{18, 26, 600, -0.01, faceText}
	})
	inkType = classicType.with(func(t *typeSet) {
		t.title = textStyle{36, 44, 800, -0.03, faceSans}
		t.h1 = textStyle{20, 28, 700, -0.02, faceText}
		t.h2 = textStyle{15, 24, 800, 0, faceText}
	})
	readingType = classicType.with(func(t *typeSet) {
		t.title = textStyle{32, 40, 600, -0.01, faceSans}
		t.h1 = textStyle{22, 30, 600, 0, faceText}
		t.h2 = textStyle{19, 28, 600, 0, faceText}
		t.h3 = textStyle{17, 28, 600, 0, faceText}
		t.body = textStyle{17, 29, 400, 0, faceText}
		t.mono = textStyle{15, 29, 400, 0, faceCode}
	})
)

func (t typeSet) with(fn func(*typeSet)) typeSet { fn(&t); return t }

// The styles drawn this frame: the theme's scale as Settings sizes it.
var (
	tsTitle   = classicType.title
	tsH1      = classicType.h1
	tsH2      = classicType.h2
	tsH3      = classicType.h3
	tsBody    = classicType.body
	tsMono    = classicType.mono
	tsUI      = classicType.ui
	tsCaption = classicType.caption
)

// List values and search results sit one step above interface labels.
// Recompute after size changes, independent of document zoom.
func listText() textStyle {
	st := tsUI
	st.size++
	st.line += 2
	return st
}

func sectionTitle() textStyle {
	st := listText().w(600)
	st.size += 4
	st.line += 4
	return st
}

// typeScale is Classic's every style, for the test.
var typeScale = []textStyle{tsTitle, tsH1, tsH2, tsH3, tsBody, tsMono, tsUI, tsCaption}

// textSizes are the text sizes Settings and the zoom keys step through;
// uiSizes the interface's: small, standard, large.
var (
	textSizes = []float32{12, 13, 14, 15, 16, 17, 18, 20, 22, 24, 28}
	uiSizes   = map[string]textStyle{
		"small": {12, 16, 400, 0, faceUI},
		"":      {13, 18, 400, 0, faceUI},
		"large": {14, 20, 400, 0, faceUI},
	}
)

// applyType sets the styles drawn from the theme's scale and the
// settings: the text size moves the notes' styles in proportion, lines
// to whole points; the title size picks a smaller or larger title; the
// interface size the interface's two.
func applyType(t typeSet, s settings) {
	if n := float32(s.TextSize); n > 0 && n != t.body.size {
		n = min(max(n, textSizes[0]), textSizes[len(textSizes)-1]) // a hand-edited 1 or 5000 is not drawn
		f := n / t.body.size
		for _, st := range []*textStyle{&t.title, &t.h1, &t.h2, &t.h3, &t.body, &t.mono} {
			st.size = float32(math.Round(float64(st.size * f)))
			st.line = float32(math.Round(float64(st.line * f)))
		}
	}
	switch s.TitleSize {
	case "small":
		t.title.size, t.title.line = t.h1.size, t.h1.line
	case "large":
		t.title.size = float32(math.Round(float64(t.title.size * 1.25)))
		t.title.line = float32(math.Round(float64(t.title.line * 1.25)))
	}
	if u, ok := uiSizes[s.UISize]; ok {
		t.ui.size, t.ui.line = u.size, u.line
		t.caption.size, t.caption.line = u.size, u.line
	}
	tsTitle, tsH1, tsH2, tsH3, tsBody, tsMono, tsUI, tsCaption = t.title, t.h1, t.h2, t.h3, t.body, t.mono, t.ui, t.caption
	tsCrumbHere = tsUI.w(500)
}

// Heading blocks stand apart from the rows around them (DESIGN.md 0.12):
// 16 above and 4 below, so that a 15pt ## reads as a heading.
const (
	headAbove = 16
	headBelow = 4
)

// lh is the line height as a multiple of the size, as MyGo takes it.
func (s textStyle) lh() float32 { return s.line / s.size }

// on gives el the style's size, line height, weight (at the chosen text
// weight) and tracking.
func (s textStyle) on(el ui.Element) ui.Element {
	el = el.FontSize(s.size).LineHeight(s.lh()).FontWeight(wt(s.weight))
	if s.face != faceUI {
		el = el.Font(faceName(s.face))
	}
	if s.track != 0 {
		el = el.LetterSpacing(s.track * s.size)
	}
	return el
}

// w is the style with another weight (500 for a chosen row, 700 bold).
func (s textStyle) w(weight int) textStyle { s.weight = weight; return s }

// A gentle tint groups content even on palettes where raised and surface match.
func (th *theme) panelFill() ui.Color {
	return th.surface.Mix(th.text, pick[float32](th.dark, .055, .035))
}

var workspaceLight = func() *theme {
	t := *lightTheme
	t.accent = ui.Hex("#28684F")
	t.background = ui.Hex("#F3F4F1")
	t.surface = ui.Hex("#FFFFFF")
	t.raised = ui.Hex("#FFFFFF")
	t.text = ui.Hex("#242925")
	t.text2 = ui.Hex("#565F58")
	t.text3 = ui.Hex("#606D65")
	t.sideText = ui.Hex("#242925")
	t.accentText = ui.Hex("#28684F")
	t.link = ui.Hex("#28684F")
	t.linkHover = ui.Hex("#174432")
	t.tag = ui.Hex("#28684F")
	t.hover = ui.Hex("#242925").Alpha(0.06)
	t.sideChosen = ui.Hex("#242925").Alpha(0.08)
	t.divider = ui.Hex("#DFE4DD")
	t.border = ui.Hex("#DFE4DD")
	t.codeRim = ui.Hex("#DFE4DD")
	t.taskRim = ui.Hex("#606D65")
	t.bullet = ui.Hex("#606D65")
	t.guide = ui.Hex("#DFE4DD").Alpha(0.4)
	return &t
}()

// The journal masthead sits above the outline and scales with the chosen theme.
func todayHeading() textStyle {
	s := tsTitle.w(500)
	s.size *= 1.65
	s.line = s.size * 1.18
	return s
}
