package main

import "github.com/egoist/mygo/ui"

// theme holds DESIGN.md 0.13's Stone and Graphite colors. The
// setting or system appearance (Context.Theme().Dark) chooses one.
type theme struct {
	dark         bool
	background   ui.Color // window and left sidebar
	surface      ui.Color // note
	raised       ui.Color // menus, palette and popovers
	text         ui.Color // primary text
	text2        ui.Color // secondary text, including captions
	text3        ui.Color // non-text marks and disabled menu items
	sideText     ui.Color // sidebar row labels
	accent       ui.Color // controls
	accentText   ui.Color // palette matches on raised surfaces
	link         ui.Color
	linkHover    ui.Color
	tag          ui.Color
	tagColors    map[string]tagColor // named supertag colors (tagPalette)
	textSel      ui.Color            // selected text
	selection    ui.Color            // chosen blocks
	calendarDay  ui.Color            // shown day in the calendar
	hover        ui.Color            // row and menu hover; the editing wash
	sideChosen   ui.Color            // the sidebar's row of the page shown
	divider      ui.Color
	border       ui.Color // a popover's rim
	codeBg       ui.Color // code chip and panel
	codeRim      ui.Color // and their rim
	taskRim      ui.Color // an open task's box
	doing        ui.Color
	done         ui.Color
	canceled     ui.Color // box fill and error wash
	canceledText ui.Color // canceled tasks and save errors
	highlight    ui.Color // ==text== and ^^text^^
	shadow       ui.Color // a popover's
}

var (
	stoneAccent    = ui.Hex("#1D63C9")
	graphiteAccent = ui.Hex("#3A85F7")
)

var lightTheme = &theme{
	background: ui.Hex("#D2CEC6"),
	surface:    ui.Hex("#DAD6CD"),
	raised:     ui.Hex("#FBF6ED"),
	text:       ui.Hex("#27241D"),
	text2:      ui.Hex("#56524B"),
	text3:      ui.Hex("#6F6B63"),
	sideText:   ui.Hex("#27241D"),
	accent:     stoneAccent,
	accentText: ui.Hex("#1C60C2"),
	link:       ui.Hex("#105490"),
	linkHover:  ui.Hex("#144571"),
	tag:        ui.Hex("#005F3D"),
	tagColors: map[string]tagColor{
		"teal":   {ui.Hex("#005C56"), ui.Hex("#CEE8E4")},
		"blue":   {ui.Hex("#1A4F8B"), ui.Hex("#D6E3F3")},
		"purple": {ui.Hex("#5B3A8C"), ui.Hex("#E4DCF0")},
		"rose":   {ui.Hex("#8C2341"), ui.Hex("#F3D9E0")},
		"amber":  {ui.Hex("#6B4500"), ui.Hex("#F2E2C2")},
		"slate":  {ui.Hex("#3F4650"), ui.Hex("#DDE0E4")},
	},
	textSel:      stoneAccent.Alpha(0.24),
	selection:    stoneAccent.Alpha(0.13),
	calendarDay:  stoneAccent.Alpha(0.14),
	hover:        ui.Hex("#27241D").Alpha(0.06),
	sideChosen:   ui.Hex("#27241D").Alpha(0.08),
	divider:      ui.Hex("#C1BDB5"),
	border:       ui.Hex("#C1BDB5"),
	codeBg:       ui.Hex("#EFEBE2"),
	codeRim:      ui.Hex("#C1BDB5"),
	taskRim:      ui.Hex("#6F6B63"),
	doing:        ui.Hex("#7C4500"),
	done:         stoneAccent,
	canceled:     ui.Hex("#A3031D"),
	canceledText: ui.Hex("#A3031D"),
	highlight:    ui.Hex("#FFF100").Alpha(0.35),
	shadow:       ui.RGBA(0, 0, 0, 0.10),
}

var darkTheme = &theme{
	dark:       true,
	background: ui.Hex("#252422"),
	surface:    ui.Hex("#1F1E1C"),
	raised:     ui.Hex("#2D2C2A"),
	text:       ui.Hex("#ECEBE8"),
	text2:      ui.Hex("#A3A19F"),
	text3:      ui.Hex("#878683"),
	sideText:   ui.Hex("#ECEBE8"),
	accent:     graphiteAccent,
	accentText: ui.Hex("#69A2F9"),
	link:       ui.Hex("#6EA6DD"),
	linkHover:  ui.Hex("#7FB3E8"),
	tag:        ui.Hex("#34C796"),
	tagColors: map[string]tagColor{
		"teal":   {ui.Hex("#65DCD0"), ui.Hex("#193D3B")},
		"blue":   {ui.Hex("#8DB8EE"), ui.Hex("#1C2E45")},
		"purple": {ui.Hex("#C3A8EE"), ui.Hex("#2E2440")},
		"rose":   {ui.Hex("#F09AB2"), ui.Hex("#42202B")},
		"amber":  {ui.Hex("#E8B862"), ui.Hex("#3D2E12")},
		"slate":  {ui.Hex("#B7BEC8"), ui.Hex("#2C3036")},
	},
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
}

func themeFor(dark bool) *theme {
	if dark {
		return darkTheme
	}
	return lightTheme
}

// textStyle is one step of DESIGN.md 0.12's type scale: four sizes, 24,
// 18, 15 and 13. These are the only sizes Grove draws; TestOneTypeScale
// holds the rest of app/ to them.
type textStyle struct {
	size, line float32
	weight     int
	track      float32 // letter spacing, in em; Paper Mono's headings take -0.01
}

var (
	tsTitle   = textStyle{24, 32, 700, -0.01} // a page's title and a journal day's heading, everywhere
	tsH1      = textStyle{18, 26, 700, -0.01} // # and the zoomed block's title
	tsH2      = textStyle{15, 24, 700, 0}     // ##
	tsH3      = textStyle{15, 24, 600, 0}     // ### and deeper, in text/secondary
	tsBody    = textStyle{15, 24, 400, 0}     // block text, the search field
	tsMono    = textStyle{15, 24, 400, 0}     // code: body size, told apart by its chip
	tsUI      = textStyle{13, 18, 400, 0}     // sidebar, menus, breadcrumb, properties, palette
	tsCaption = textStyle{13, 18, 500, 0}     // section labels, counts: UI size, 500, text/secondary
)

// typeScale is every style, for the test.
var typeScale = []textStyle{tsTitle, tsH1, tsH2, tsH3, tsBody, tsMono, tsUI, tsCaption}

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
	if s.track != 0 {
		el = el.LetterSpacing(s.track * s.size)
	}
	return el
}

// w is the style with another weight (500 for a chosen row, 700 bold).
func (s textStyle) w(weight int) textStyle { s.weight = weight; return s }

// tagColor is a supertag chip's text on its fill; each pair keeps at least
// 4.5:1 (WCAG AA) in both themes.
type tagColor struct{ fg, bg ui.Color }

// tagPalette is the order the supertag definition offers the named colors;
// a definition saves its pick as "supertag-color:: <name>".
var tagPalette = []string{"teal", "blue", "purple", "rose", "amber", "slate"}
