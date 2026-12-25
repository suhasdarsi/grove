package main

import (
	"os"
	"strings"
	"testing"
	"time"

	"grove/core"
)

// A tag's icon, of the Reicon outline set, kept on the tag's page as one
// hidden line. The app shows it; the grove command sets it.

const projectDef = "- Supertag fields\n  supertag-template:: true\n\t- Owner:\n"

func TestAnIconLineIsShownAndNeverAField(t *testing.T) {
	src := strings.Replace(projectDef, "true\n", "true\n  supertag-icon:: book-open\n", 1)
	h := open(t, "journals/2026_12_01.md", map[string]string{
		"journals/2026_12_01.md": "- Ship it #project\n",
		"pages/project.md":       src,
	})
	h.tt.SetSize(1200, 800)
	h.tt.Frame()
	if h.a.tagIconName("project") != "book-open" {
		t.Fatal("not read")
	}
	h.a.openPage(h.a.g.find("project"))
	h.tt.Frame()
	h.notShown("supertag-icon", "book-open")
	for _, f := range h.a.tagDefs("project") {
		if strings.Contains(strings.ToLower(f.Name), "icon") {
			t.Fatalf("the icon is a field: %v", f)
		}
	}
	// A new colour leaves the icon line as written.
	h.a.setTagColor("project", "teal")
	h.tt.Frame()
	h.flushAll()
	got := h.fileOf("pages/project.md")
	if !strings.Contains(got, "  supertag-icon:: book-open\n") || !strings.Contains(got, "  supertag-color:: teal\n") {
		t.Fatalf("written %q", got)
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

// The definition's title offers the tag's colour.
func TestTheDefinitionTitleChangesTheColour(t *testing.T) {
	h := tagsHarness(t)
	h.rightClickSide("Tag project")
	h.choose("Configure supertag")
	h.tt.Frame()
	var n int
	for _, a := range h.tt.AccessAll() {
		if a.Name == "Colour for #project" {
			n++
		}
	}
	if n != 1 { // the definition's (the tag view has it in its menu)
		t.Fatalf("%d colour buttons", n)
	}
	h.tt.Advance(time.Second) // the sidebar slides in
	h.click("Colour for #project")
	h.tt.Frame()
	h.chooseMenu("Teal")
	h.flushAll()
	if h.a.tagColorName("project") != "teal" {
		t.Fatalf("colour %q (%s)", h.a.tagColorName("project"), h.a.notice)
	}
}

// TestRenderTagIcons writes the sidebar with icons, light and dark, to
// $GROVE_RENDER_DIR.
func TestRenderTagIcons(t *testing.T) {
	if os.Getenv("GROVE_RENDER_DIR") == "" {
		t.Skip("GROVE_RENDER_DIR not set")
	}
	withIcon := func(name string) string {
		return "- Supertag fields\n  supertag-template:: true\n  supertag-icon:: " + name + "\n"
	}
	for _, dark := range []bool{false, true} {
		h := open(t, "journals/2026_12_01.md", map[string]string{
			"journals/2026_12_01.md": "- Ship it #project #[[Reading List]] #Ideas\n",
			"pages/project.md":       withIcon("rocket"),
			"pages/Reading List.md":  withIcon("book-open"),
			"pages/Ideas.md":         withIcon("bulb"),
		})
		h.tt.SetSize(1200, 800)
		h.tt.SetDark(dark)
		h.tt.SetTitleBar(lightsBar)
		h.tt.Frame()
		h.click("Tag project")
		h.tt.Frame()
		renderTo(t, h, "sidebar-icons"+pick(dark, "-dark", "-light")+".png")
	}
}
