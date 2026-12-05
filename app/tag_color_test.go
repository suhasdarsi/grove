package main

import (
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"grove/core"
	"grove/reicon"
)

// A tag's colour: one of a few hues each theme draws in its own shade,
// kept on the tag's page as one hidden line beside its icon; by default
// one its name picks.

func TestTagColorIsStoredAsOneLine(t *testing.T) {
	h := tagsHarness(t)
	if got := h.a.tagColorName("project"); got != core.DefaultTagColor("project") {
		t.Fatalf("no line: %q", got)
	}
	h.a.setTagColor("project", "teal")
	h.tt.Frame()
	h.flushAll()
	want := strings.Replace(projectDef, "true\n", "true\n  supertag-color:: teal\n", 1)
	if got := h.fileOf("pages/project.md"); got != want {
		t.Fatalf("written %q", got)
	}
	if h.a.tagColorName("project") != "teal" || h.a.tagInk("project", h.a.th.text) != h.a.th.tagHues[1] {
		t.Fatal("not read back")
	}
	// Never a field, never text.
	h.a.openPage(h.a.g.find("project"))
	h.tt.Frame()
	h.notShown("supertag-color", "teal")
	for _, f := range h.a.supertagFields("project") {
		if strings.Contains(strings.ToLower(f.name), "color") {
			t.Fatalf("the colour is a field: %v", f)
		}
	}
	// One undo step takes it off again.
	h.key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/project.md"); got != projectDef {
		t.Fatalf("undone %q", got)
	}
	// None draws the tag in the text colour.
	h.a.setTagColor("project", core.NoColor)
	h.tt.Frame()
	if h.a.tagInk("project", h.a.th.text) != h.a.th.text {
		t.Fatal("none is not the text colour")
	}
	// A tag with no page gets one: just its definition block.
	h.a.setTagColor("Ideas", "pink")
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/Ideas.md"); got != "- Supertag fields\n  supertag-template:: true\n  supertag-color:: pink\n" {
		t.Fatalf("new page %q", got)
	}
}

// A colour Grove does not know draws the tag's default; the line stays as
// written.
func TestAnUnknownColorFallsBack(t *testing.T) {
	src := strings.Replace(projectDef, "true\n", "true\n  supertag-color:: mauve\n", 1)
	h := open(t, "journals/2026_12_01.md", map[string]string{
		"journals/2026_12_01.md": "- Ship it #project\n",
		"pages/project.md":       src,
	})
	h.tt.SetSize(1200, 800)
	h.tt.Frame()
	if got := h.a.tagColorName("project"); got != core.DefaultTagColor("project") {
		t.Fatalf("drew %q", got)
	}
	h.flushAll()
	if h.fileOf("pages/project.md") != src {
		t.Fatal("the line was changed")
	}
}

// The picker sets icon and colour together: ↑ from No icon reaches the
// swatches, ←→ choose, ↓ goes back to the icons, Enter sets both in one
// undo step.
func TestIconPickerKeysAcrossSwatchesAndGrid(t *testing.T) {
	h := pickerOpen(t)
	pk := h.a.picker
	start := slices.Index(pickColors, pk.color)
	if start < 0 || pk.color != core.DefaultTagColor("project") {
		t.Fatalf("opened on %q", pk.color)
	}
	for _, name := range append(slices.Clone(core.TagColors), core.NoColor) {
		if _, ok := h.tt.Access(colorTitle(name)); !ok {
			t.Fatalf("no swatch %q", colorTitle(name))
		}
	}
	h.key(0, ui.KeyUp) // No icon → the swatches
	h.tt.Frame()
	if !pk.swatch {
		t.Fatal("up from No icon did not reach the swatches")
	}
	right := 2
	if start+right >= len(pickColors) {
		right = -2
	}
	for i := 0; i < max(right, -right); i++ {
		h.key(0, pick(right > 0, ui.KeyRight, ui.KeyLeft))
	}
	h.tt.Frame()
	want := pickColors[start+right]
	if pk.color != want || pk.chosen != -1 {
		t.Fatalf("colour %q, icon %d", pk.color, pk.chosen)
	}
	h.shown(colorTitle(want) + " · ←→ for the colour, ↓ for the icon, Enter to set")
	h.key(0, ui.KeyDown) // back to No icon
	h.key(0, ui.KeyDown) // the first icon
	h.key(0, ui.KeyRight)
	h.tt.Frame()
	if pk.swatch || pk.chosen != 1 || pk.color != want {
		t.Fatalf("swatch %v chosen %d colour %q", pk.swatch, pk.chosen, pk.color)
	}
	icon := pk.items[1].Name
	steps := len(h.a.undo)
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.flushAll()
	got := h.fileOf("pages/project.md")
	if h.a.picker != nil || !strings.Contains(got, "supertag-icon:: "+icon+"\n") || !strings.Contains(got, "supertag-color:: "+want+"\n") {
		t.Fatalf("file %q", got)
	}
	if len(h.a.undo) != steps+1 {
		t.Fatalf("%d undo steps", len(h.a.undo)-steps)
	}
	// Choosing its default colour again takes the line off.
	h.a.openIconPicker("project")
	h.a.picker.color, h.a.picker.colorSet = core.DefaultTagColor("project"), true
	h.a.picker.done = 1
	h.a.iconPickerCommit()
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/project.md"); strings.Contains(got, "supertag-color") || !strings.Contains(got, "supertag-icon:: "+icon) {
		t.Fatalf("default: %q (notice %q)", got, h.a.notice)
	}
	// A click on a swatch chooses it; the picker stays open.
	h.a.openIconPicker("project")
	h.tt.Frame()
	h.click(colorTitle("purple"))
	h.tt.Frame()
	if h.a.picker == nil || h.a.picker.color != "purple" {
		t.Fatal("the swatch click")
	}
}

// Every icon shipped parses; a stored name no longer in the set draws #.
func TestEveryShippedIconParsesAndADroppedOneIsHash(t *testing.T) {
	for _, ic := range reicon.All() {
		if reiconSVG(ic.Name) == nil {
			t.Fatalf("%s does not parse", ic.Name)
		}
	}
	h := open(t, "journals/2026_12_01.md", map[string]string{
		"journals/2026_12_01.md": "- Ship it #project\n",
		"pages/project.md":       strings.Replace(projectDef, "true\n", "true\n  supertag-icon:: bolt\n", 1), // in the old set
	})
	h.tt.SetSize(1200, 800)
	h.tt.Frame()
	if reicon.Has("bolt") || h.a.tagIconName("project") != "" {
		t.Fatal("a dropped icon still draws")
	}
}

// Each theme's tag colours read as marks on the sidebar, the note and a
// popover: 3:1 or better against each.
func TestTagHuesContrast(t *testing.T) {
	lum := func(c ui.Color) float64 {
		f := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*f(c.R) + 0.7152*f(c.G) + 0.0722*f(c.B)
	}
	ratio := func(a, b ui.Color) float64 {
		x, y := lum(a), lum(b)
		return (max(x, y) + 0.05) / (min(x, y) + 0.05)
	}
	for _, sp := range themeSpecs {
		for _, th := range []*theme{sp.light, sp.dark} {
			for i, hue := range th.tagHues {
				for _, bg := range []ui.Color{th.background, th.surface, th.raised} {
					if r := ratio(hue, bg); r < 3 {
						t.Errorf("%s dark=%v %s: %.2f on %v", sp.name, th.dark, core.TagColors[i], r, bg)
					}
				}
			}
		}
	}
}

// TestRenderTagColors writes, light and dark, in Classic and Moon haze:
// the sidebar with tags in colour, the picker, a tag view, and a page
// with its tags' chips, to $GROVE_RENDER_DIR.
func TestRenderTagColors(t *testing.T) {
	if os.Getenv("GROVE_RENDER_DIR") == "" {
		t.Skip("GROVE_RENDER_DIR not set")
	}
	files := map[string]string{
		"journals/2026_12_01.md": "- Ship it #project\n",
		"pages/Garden.md":        "#Project #Person #Book\n\n- beds\n",
	}
	tags := []struct{ name, icon, color string }{
		{"Project", "box", ""}, {"Person", "user", ""}, {"Book", "book-open", ""}, {"Meeting", "calendar", ""},
		{"Idea", "bulb", ""}, {"Recipe", "chef-hat", ""}, {"Trip", "airplane", ""}, {"Blog Post", "feather", ""},
		{"Inbox", "", ""}, {"Archive", "", core.NoColor},
	}
	var journal strings.Builder
	for _, tg := range tags {
		journal.WriteString("- One #[[" + tg.name + "]]\n")
	}
	files["journals/2026_12_01.md"] = journal.String()
	for _, look := range []string{"", "moon"} {
		for _, dark := range []bool{false, true} {
			sfx := pick(look == "", "classic", look) + pick(dark, "-dark", "-light") + ".png"
			h := open(t, "journals/2026_12_01.md", files)
			h.a.prefs.Look = look
			h.tt.SetSize(1200, 800)
			h.tt.SetDark(dark)
			h.tt.SetTitleBar(lightsBar)
			h.tt.Frame()
			for _, tg := range tags {
				if tg.icon != "" {
					h.a.setTagIcon(tg.name, tg.icon)
				}
				if tg.color != "" {
					h.a.setTagColor(tg.name, tg.color)
				}
			}
			h.tt.Frame()
			h.flushAll()
			h.a.navigate(place{p: h.a.g.find("Garden")})
			h.tt.Frame()
			renderTo(t, h, "tagcolors-page-"+sfx)
			h.click("Tag Project")
			h.tt.Frame()
			renderTo(t, h, "tagcolors-view-"+sfx)
			h.a.openIconPicker("Project")
			h.tt.Frame()
			renderTo(t, h, "tagcolors-picker-"+sfx)
		}
	}
}

// A new page's first save: the disk scan that runs before its writer has
// put the file down must not take the page for one removed on disk (it
// did: the icons and colours set on new tag pages went, at random).
func TestNewTagPagesKeepTheirFirstSave(t *testing.T) {
	names := []string{"Project", "Person", "Book", "Meeting", "Idea", "Recipe", "Trip", "Blog Post"}
	var j strings.Builder
	for _, n := range names {
		j.WriteString("- One #[[" + n + "]]\n")
	}
	h := open(t, "journals/2026_12_01.md", map[string]string{"journals/2026_12_01.md": j.String()})
	h.tt.SetSize(1200, 800)
	h.tt.Frame()
	for i, n := range names {
		h.a.setTagIcon(n, reicon.All()[i].Name)
		h.a.setTagColor(n, core.TagColors[i])
	}
	h.tt.Frame()
	h.flushAll()
	for i := 0; i < 5; i++ {
		h.tt.Frame()
	}
	h.flushAll()
	for i, n := range names {
		if h.a.tagIconName(n) != reicon.All()[i].Name || h.a.tagColorName(n) != core.TagColors[i] {
			t.Fatalf("%s: icon %q colour %q", n, h.a.tagIconName(n), h.a.tagColorName(n))
		}
		if got := h.fileOf("pages/" + n + ".md"); !strings.Contains(got, "supertag-color:: "+core.TagColors[i]) {
			t.Fatalf("%s: %q", n, got)
		}
	}
}
