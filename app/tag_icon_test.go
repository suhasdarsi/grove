package main

import (
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"grove/core"
	"grove/reicon"
)

// A tag's icon, chosen from a picker of the Reicon outline set, kept on
// the tag's page as one hidden line.

const projectDef = "- Supertag fields\n  supertag-template:: true\n\t- Owner:\n"

func TestTagIconIsStoredAsOneLine(t *testing.T) {
	h := tagsHarness(t)
	if h.fileOf("pages/project.md") != projectDef {
		t.Fatal("fixture")
	}
	h.a.setTagIcon("project", "book-open")
	h.tt.Frame()
	h.flushAll()
	want := strings.Replace(projectDef, "true\n", "true\n  supertag-icon:: book-open\n", 1)
	if got := h.fileOf("pages/project.md"); got != want {
		t.Fatalf("written %q", got)
	}
	if h.a.tagIconName("project") != "book-open" {
		t.Fatal("not read back")
	}
	// Never a field, never text: not on the tag's page, not in its table.
	h.a.openPage(h.a.g.find("project"))
	h.tt.Frame()
	h.notShown("supertag-icon", "book-open")
	for _, f := range h.a.supertagFields("project") {
		if strings.Contains(strings.ToLower(f.name), "icon") {
			t.Fatalf("the icon is a field: %v", f)
		}
	}
	// A tag with no page gets one: just its definition block.
	h.a.setTagIcon("Ideas", "star")
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/Ideas.md"); got != "- Supertag fields\n  supertag-template:: true\n  supertag-icon:: star\n" {
		t.Fatalf("new page %q", got)
	}
	// None takes the line out again, and nothing else.
	h.a.setTagIcon("project", "")
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/project.md"); got != projectDef {
		t.Fatalf("removed %q", got)
	}
}

func TestAnUnknownIconShowsHash(t *testing.T) {
	h := open(t, "journals/2026_12_01.md", map[string]string{
		"journals/2026_12_01.md": "- Ship it #project\n",
		"pages/project.md":       strings.Replace(projectDef, "true\n", "true\n  supertag-icon:: no-such-icon\n", 1),
	})
	h.tt.SetSize(1200, 800)
	h.tt.Frame()
	if p := h.a.g.find("project"); p == nil || !strings.Contains(string(core.Serialize(p.doc)), "no-such-icon") {
		t.Fatal("the file was not read")
	}
	if n := h.a.tagIconName("project"); n != "" {
		t.Fatalf("drew %q", n)
	}
	if reiconSVG("no-such-icon") != nil || reiconSVG("") != nil {
		t.Fatal("an unknown name has an SVG")
	}
	h.click("Tag project")
	h.tt.Frame()
	h.notShown("no-such-icon")
	h.shown("Ship it")
}

// pickerOpen opens the picker for project from the sidebar's menu.
func pickerOpen(t *testing.T) *harness {
	h := tagsHarness(t)
	h.rightClickSide("Tag project")
	h.choose("Change icon and colour…")
	if h.a.picker == nil || h.a.picker.tag != "project" {
		t.Fatal("no picker")
	}
	return h
}

func TestIconPickerSearchAndKeys(t *testing.T) {
	h := pickerOpen(t)
	pk := h.a.picker
	if len(pk.items) != len(reicon.All()) || pk.chosen != -1 {
		t.Fatalf("%d icons, chosen %d", len(pk.items), pk.chosen)
	}
	if _, ok := h.tt.Access("No icon"); !ok {
		t.Fatal("no No icon")
	}
	// Arrows move in the grid, by group: a row is pickCols, and the first
	// group (Writing) has two rows.
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.key(0, ui.KeyDown)
	h.tt.Frame()
	if pk.chosen != 1+pickCols || pk.items[pk.chosen].Group != pk.items[0].Group {
		t.Fatalf("chosen %d", pk.chosen)
	}
	h.key(0, ui.KeyUp)
	h.key(0, ui.KeyUp)
	h.tt.Frame()
	if pk.chosen != -1 || pk.swatch {
		t.Fatalf("up past the first row: %d", pk.chosen)
	}
	// Typing searches, with no group labels; the first match is chosen.
	h.tt.Type("book")
	h.tt.Frame()
	if len(pk.items) == 0 || len(pk.items) == len(reicon.All()) || pk.chosen != 0 || !strings.HasPrefix(pk.items[0].Name, "book") {
		t.Fatalf("search: %d, chosen %d", len(pk.items), pk.chosen)
	}
	if _, ok := h.tt.Access(pk.items[0].Name); !ok {
		t.Fatal("the match is not in the grid")
	}
	for _, r := range pk.rows {
		if r.n == 0 {
			t.Fatalf("a group label while searching: %+v", pk.rows)
		}
	}
	h.key(0, ui.KeyUp)
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.tt.Frame()
	want := pk.items[1].Name
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if h.a.picker != nil || h.a.tagIconName("project") != want {
		t.Fatalf("Enter set %q, want %q", h.a.tagIconName("project"), want)
	}
	h.flushAll()
	if got := h.fileOf("pages/project.md"); !strings.Contains(got, "supertag-icon:: "+want+"\n") {
		t.Fatalf("file %q", got)
	}

	// Again from the tag view's menu: it opens on the icon set; Esc
	// closes and changes nothing.
	h.click("Tag project")
	h.tt.Frame()
	h.click("Supertag options")
	h.chooseMenu("Change icon and colour…")
	h.tt.Frame()
	if h.a.picker == nil || h.a.picker.items[h.a.picker.chosen].Name != want {
		t.Fatal("the picker did not open on the icon set")
	}
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	if h.a.picker != nil || h.a.tagIconName("project") != want {
		t.Fatal("Esc changed something")
	}
	// No search matches: just No icon.
	h.click("Supertag options")
	h.chooseMenu("Change icon and colour…")
	h.tt.Frame()
	h.tt.Type("zzzqqq")
	h.tt.Frame()
	h.shown("No icons match")
	h.click("No icon")
	h.tt.Frame()
	h.flushAll()
	if h.a.tagIconName("project") != "" || h.fileOf("pages/project.md") != projectDef {
		t.Fatalf("No icon left %q", h.fileOf("pages/project.md"))
	}
}

func TestIconPickerFromTheDefinition(t *testing.T) {
	h := tagsHarness(t)
	h.rightClickSide("Tag project")
	h.choose("Configure supertag")
	h.tt.Frame()
	var n int
	for _, a := range h.tt.AccessAll() {
		if a.Name == "Change icon and colour for #project" {
			n++
		}
	}
	if n != 1 { // the definition's (the tag view has it in its menu)
		t.Fatalf("%d icon buttons", n)
	}
}

// TestRenderTagIcons writes the sidebar with icons and the picker, light
// and dark, to $GROVE_RENDER_DIR.
func TestRenderTagIcons(t *testing.T) {
	if os.Getenv("GROVE_RENDER_DIR") == "" {
		t.Skip("GROVE_RENDER_DIR not set")
	}
	for _, dark := range []bool{false, true} {
		h := tagsHarness(t)
		h.tt.SetDark(dark)
		h.tt.SetTitleBar(lightsBar)
		h.a.setTagIcon("project", "rocket")
		h.a.setTagIcon("Reading List", "book-open")
		h.a.setTagIcon("Ideas", "bulb")
		h.tt.Frame()
		h.flushAll()
		h.click("Tag project")
		h.tt.Frame()
		renderTo(t, h, "sidebar-icons"+pick(dark, "-dark", "-light")+".png")
		h.click("Change icon and colour for #project")
		h.tt.Frame()
		renderTo(t, h, "icon-picker"+pick(dark, "-dark", "-light")+".png")
		h.tt.Type("book")
		h.tt.Frame()
		renderTo(t, h, "icon-picker-search"+pick(dark, "-dark", "-light")+".png")
	}
}
