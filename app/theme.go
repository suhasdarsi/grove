package main

import "github.com/egoist/mygo/ui"

// theme is DESIGN.md section 2's token table: one struct, a light and a
// dark value of it, chosen each frame from the system's appearance
// (Context.Theme().Dark), so the app follows the setting as it changes.
type theme struct {
	dark       bool
	background ui.Color // the window; the sidebar sits on it
	surface    ui.Color // the note
	text       ui.Color // text/primary
	text2      ui.Color // text/secondary
	text3      ui.Color // text/tertiary
	accent     ui.Color
	link       ui.Color
	tag        ui.Color
	selection  ui.Color // accent @ 14% light, 18% dark
	hover      ui.Color // black @ 4% light, white @ 8% dark
	divider    ui.Color
	doing      ui.Color
	done       ui.Color
	canceled   ui.Color
	highlight  ui.Color // ^^highlight^^: not in DESIGN.md, see highlightNote
	noteShadow ui.Color
}

// highlightNote: DESIGN.md names no color for ^^highlighted^^ text. It is
// drawn as task/doing at 22% (light) / 30% (dark) behind the words: a
// marker-pen amber from the token set rather than a new color.
const highlightNote = "highlight = task/doing @ 22%/30%"

var lightTheme = &theme{
	background: ui.Hex("#FAFAF9"),
	surface:    ui.Hex("#FFFFFF"),
	text:       ui.Hex("#18181B"),
	text2:      ui.Hex("#52525B"),
	text3:      ui.Hex("#A1A1AA"),
	accent:     ui.Hex("#4F46E5"),
	link:       ui.Hex("#2563EB"),
	tag:        ui.Hex("#0D9488"),
	selection:  ui.Hex("#4F46E5").Alpha(0.14),
	hover:      ui.RGBA(0, 0, 0, 0.04),
	divider:    ui.Hex("#E4E4E7"),
	doing:      ui.Hex("#D97706"),
	done:       ui.Hex("#059669"),
	canceled:   ui.Hex("#F43F5E"),
	highlight:  ui.Hex("#D97706").Alpha(0.22),
	noteShadow: ui.RGBA(0, 0, 0, 0.06),
}

var darkTheme = &theme{
	dark:       true,
	background: ui.Hex("#19191C"),
	surface:    ui.Hex("#222226"),
	text:       ui.Hex("#F4F4F5"),
	text2:      ui.Hex("#B4B4BC"),
	text3:      ui.Hex("#71717A"),
	accent:     ui.Hex("#818CF8"),
	link:       ui.Hex("#60A5FA"),
	tag:        ui.Hex("#2DD4BF"),
	selection:  ui.Hex("#818CF8").Alpha(0.18),
	hover:      ui.RGBA(255, 255, 255, 0.08),
	divider:    ui.Hex("#38383C"),
	doing:      ui.Hex("#FBBF24"),
	done:       ui.Hex("#34D399"),
	canceled:   ui.Hex("#FB7185"),
	highlight:  ui.Hex("#FBBF24").Alpha(0.30),
	noteShadow: ui.RGBA(0, 0, 0, 0.5),
}

func themeFor(dark bool) *theme {
	if dark {
		return darkTheme
	}
	return lightTheme
}
