package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestMultiSelectDropdownColor(t *testing.T) {
	h := moreTypesGraph(t)
	editTopicOf(h, "Fresh")
	h.tt.Frame()
	item, ok := h.tt.AccessByRole(ui.RoleOption, "AI")
	if !ok {
		t.Fatal("missing option")
	}
	b := item.Bounds
	h.tt.RightClickAt(b.X+12, b.Y+b.H/2)
	h.tt.Frame()
	h.tt.Frame()
	if err := h.tt.ChooseMenuItem("Color", "Teal"); err != nil {
		t.Fatalf("%v %v", err, h.tt.Menu())
	}
	h.tt.Frame()
	h.tt.Frame()
	h.flushAll()
	if got := h.a.fieldDefOf("Blog Post", "Topic").OptionColor("ai"); got != "teal" || !strings.Contains(h.fileOf("pages/Blog Post.md"), "ai=teal") {
		t.Fatalf("color %q, %s", got, h.fileOf("pages/Blog Post.md"))
	}
	if strings.Contains(h.fileOf("pages/Fresh.md"), "Topic:") {
		t.Fatal("setting color selected the option")
	}
}

func TestSelectDefinitionColor(t *testing.T) {
	h := typedGraph(t)
	h.a.navigate(place{p: h.a.g.find("Blog Post")})
	h.tt.Frame()
	h.click("More")
	h.click("Configure supertag")
	h.tt.Advance(time.Second)
	if err := h.tt.RightClick("Option Draft"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	if err := h.tt.ChooseMenuItem("Color", "Teal"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	h.tt.Frame()
	if got := h.a.fieldDefOf("Blog Post", "Status").OptionColor("Draft"); got != "teal" {
		t.Fatal(got)
	}
}

func TestSidebarMenuUsesThemedPopover(t *testing.T) {
	h := open(t, "pages/Work.md", map[string]string{"pages/Work.md": "- #Work\n"})
	h.tt.SetSize(1200, 780)
	h.tt.Frame()
	h.rightClickSide("Tag Work")
	h.tt.Frame()
	if _, ok := h.tt.AccessByRole(ui.RoleMenuItem, "Configure supertag"); !ok {
		t.Fatal("sidebar menu was not drawn in the window")
	}
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	if len(h.tt.Menu()) != 0 {
		t.Fatal("Escape did not dismiss the menu")
	}
}
