package main

import (
	"math"
	"os"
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
	for _, f := range h.a.tagDefs("project") {
		if strings.Contains(strings.ToLower(f.Name), "color") {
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

// The sidebar's Colour menu lists every colour, ticks the tag's own, and
// writes the line; choosing its default colour again takes the line off.
func TestChoosingATagColourFromTheMenu(t *testing.T) {
	h := tagsHarness(t)
	def := core.DefaultTagColor("project")
	other := pick(def == "teal", "pink", "teal")
	choose := func(name string) {
		t.Helper()
		h.rightClickSide("Tag project")
		if err := h.tt.ChooseMenuItem("Colour", colorTitle(name)); err != nil {
			t.Fatalf("%v; menu %q", err, h.tt.Menu())
		}
		h.tt.Frame()
		h.flushAll()
	}
	steps := len(h.a.undo)
	choose(def) // the one it has: nothing to write
	if got := h.fileOf("pages/project.md"); got != projectDef || len(h.a.undo) != steps {
		t.Fatalf("its own colour wrote %q", got)
	}
	choose(other)
	if got := h.fileOf("pages/project.md"); !strings.Contains(got, "supertag-color:: "+other+"\n") || len(h.a.undo) != steps+1 {
		t.Fatalf("file %q (notice %q)", got, h.a.notice)
	}
	choose(core.NoColor)
	if h.a.tagInk("project", h.a.th.text) != h.a.th.text {
		t.Fatal("no colour is not the text colour")
	}
	choose(def)
	if got := h.fileOf("pages/project.md"); got != projectDef {
		t.Fatalf("default: %q", got)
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
	for _, th := range []*theme{lightTheme, darkTheme} {
		for i, hue := range th.tagHues {
			for _, bg := range []ui.Color{th.background, th.surface, th.raised} {
				if r := ratio(hue, bg); r < 3 {
					t.Errorf("dark=%v %s: %.2f on %v", th.dark, core.TagColors[i], r, bg)
				}
			}
		}
	}
}

// TestRenderTagColors writes, light and dark:
// the sidebar with tags in colour, a tag view, and a page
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
	for _, tg := range tags {
		if tg.icon != "" {
			files["pages/"+tg.name+".md"] = "- Supertag fields\n  supertag-template:: true\n  supertag-icon:: " + tg.icon + "\n"
		}
	}
	for _, dark := range []bool{false, true} {
		sfx := pick(dark, "-dark", "-light") + ".png"
		h := open(t, "journals/2026_12_01.md", files)
		h.tt.SetSize(1200, 800)
		h.tt.SetDark(dark)
		h.tt.SetTitleBar(lightsBar)
		h.tt.Frame()
		for _, tg := range tags {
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
	}
}

// A new page's first save: the disk scan that runs before its writer has
// put the file down must not take the page for one removed on disk (it
// did: the colours set on new tag pages went, at random).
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
		h.a.setTagColor(n, core.TagColors[i])
	}
	h.tt.Frame()
	h.flushAll()
	for i := 0; i < 5; i++ {
		h.tt.Frame()
	}
	h.flushAll()
	for i, n := range names {
		if h.a.tagColorName(n) != core.TagColors[i] {
			t.Fatalf("%s: colour %q", n, h.a.tagColorName(n))
		}
		if got := h.fileOf("pages/" + n + ".md"); !strings.Contains(got, "supertag-color:: "+core.TagColors[i]) {
			t.Fatalf("%s: %q", n, got)
		}
	}
}
