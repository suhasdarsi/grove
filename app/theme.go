package main

import "github.com/egoist/mygo/ui"

// theme is DESIGN.md section 0's colors (Quiet's "Craft" look): one
// struct, a light and a dark value of it, chosen each frame from the
// setting or the system's appearance (Context.Theme().Dark).
type theme struct {
	dark       bool
	background ui.Color // the window; the sidebar sits on it
	surface    ui.Color // the note
	raised     ui.Color // menus, the palette, popovers
	text       ui.Color // text
	text2      ui.Color // caption: secondary text
	text3      ui.Color // placeholder: bullets, dimmed punctuation
	sideText   ui.Color // a sidebar row's label
	accent     ui.Color // accent, caret, a done task
	link       ui.Color
	linkHover  ui.Color
	tag        ui.Color
	textSel    ui.Color // selected text
	selection  ui.Color // chosen blocks
	hover      ui.Color // row and menu hover; the editing wash
	sideChosen ui.Color // the sidebar's row of the page shown
	divider    ui.Color
	border     ui.Color // a popover's rim
	codeBg     ui.Color // code's chip
	codeRim    ui.Color // and its rim
	taskRim    ui.Color // an open task's box
	doing      ui.Color
	done       ui.Color
	canceled   ui.Color
	highlight  ui.Color // ==text== and ^^text^^
	shadow     ui.Color // a popover's
}

var lightTheme = &theme{
	background: ui.Hex("#EFF0F1"),
	surface:    ui.Hex("#FFFFFF"),
	raised:     ui.Hex("#FAFAFA"),
	text:       ui.Hex("#1F2225"),
	text2:      ui.Hex("#737477"),
	text3:      ui.Hex("#9C9FA0"),
	sideText:   ui.Hex("#1F2225").Alpha(0.85),
	accent:     ui.Hex("#3A85F7"),
	link:       ui.Hex("#105592"),
	linkHover:  ui.Hex("#144571"),
	tag:        ui.Hex("#008658"),
	textSel:    ui.Hex("#3A85F7").Alpha(0.24),
	selection:  ui.Hex("#3A85F7").Alpha(0.14),
	hover:      ui.RGBA(0, 0, 0, 0.045),
	sideChosen: ui.RGBA(0, 0, 0, 0.072),
	divider:    ui.RGBA(0, 0, 0, 0.06),
	border:     ui.RGBA(0, 0, 0, 0.08),
	codeBg:     ui.Hex("#F8F8F8"),
	codeRim:    ui.Hex("#E2E3E3"),
	taskRim:    ui.RGBA(0, 0, 0, 0.22),
	doing:      ui.Hex("#D97C00"),
	done:       ui.Hex("#3A85F7"),
	canceled:   ui.Hex("#CB0424"),
	highlight:  ui.Hex("#FFF100").Alpha(0.35),
	shadow:     ui.RGBA(0, 0, 0, 0.10),
}

// darkTheme is DESIGN.md 0.9's table with 0.10's revision, measured on
// the owner's Quiet screenshot: the window and sidebar (#242525) a step
// lighter than the note (#1D1D1D). The two fills meeting is the whole
// seam: no line is drawn between them.
var darkTheme = &theme{
	dark:       true,
	background: ui.Hex("#242525"),
	surface:    ui.Hex("#1D1D1D"),
	raised:     ui.Hex("#2C2C2E"),
	text:       ui.Hex("#E8E8E8"),
	text2:      ui.Hex("#9A9A9D"),
	text3:      ui.Hex("#6E6E71"),
	sideText:   ui.Hex("#E8E8E8"),
	accent:     ui.Hex("#3A85F7"),
	link:       ui.Hex("#5B9BD9"),
	linkHover:  ui.Hex("#7FB3E8"),
	tag:        ui.Hex("#34C796"),
	textSel:    ui.Hex("#3A85F7").Alpha(0.28),
	selection:  ui.Hex("#3A85F7").Alpha(0.18),
	hover:      ui.RGBA(255, 255, 255, 0.06),
	sideChosen: ui.RGBA(255, 255, 255, 0.07),
	divider:    ui.RGBA(255, 255, 255, 0.08),
	border:     ui.RGBA(255, 255, 255, 0.10),
	codeBg:     ui.Hex("#262626"),
	codeRim:    ui.Hex("#3A3A3C"),
	taskRim:    ui.RGBA(255, 255, 255, 0.28),
	doing:      ui.Hex("#E0983A"),
	done:       ui.Hex("#3A85F7"),
	canceled:   ui.Hex("#E24C5E"),
	highlight:  ui.Hex("#4A3F00"),
	shadow:     ui.RGBA(0, 0, 0, 0.45),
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
	tsCaption = textStyle{13, 18, 500, 0}     // section labels, counts: UI size, 500, text/tertiary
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
