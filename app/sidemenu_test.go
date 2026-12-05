package main

import (
	"slices"
	"testing"
	"time"
)

// rightClickSide right-clicks the sidebar's row for name.
func (h *harness) rightClickSide(name string) {
	h.t.Helper()
	for _, info := range h.tt.AccessAll() {
		if info.Name == name && info.Bounds.X < sidebarW {
			h.tt.RightClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
			h.tt.Frame()
			return
		}
	}
	h.t.Fatalf("no %q in the sidebar", name)
}

func (h *harness) choose(item string) {
	h.t.Helper()
	if err := h.tt.ChooseMenuItem(item); err != nil {
		h.t.Fatalf("%v; menu %q", err, h.tt.Menu())
	}
	h.tt.Frame()
	h.tt.Frame()
}

// A right-click on a tag in the sidebar offers the tag's actions, then
// what its page's More menu does; Delete asks first, and Cancel keeps
// the page.
func TestTheSidebarsPagesHaveAContextMenu(t *testing.T) {
	h := open(t, "pages/a.md", map[string]string{"pages/a.md": "- a body\n- #a #b\n", "pages/b.md": "- b body\n"})
	h.tt.SetSize(1400, 800) // inPane's window
	h.tt.Frame()
	h.rightClickSide("b")
	menu := h.tt.Menu()
	for _, want := range []string{"Open #b", "Configure supertag", "Open", "Open in sidebar", "Add to favorites", "Rename…", "Copy page as Markdown", "Delete page…"} {
		if !slices.Contains(menu, want) {
			t.Fatalf("no %q in %q", want, menu)
		}
	}
	h.choose("Open")
	h.showing("b")

	h.rightClickSide("a")
	h.choose("Add to favorites")
	if !h.a.isFavorite("a") {
		t.Fatal("not a favorite")
	}
	h.rightClickSide("a")
	if !slices.Contains(h.tt.Menu(), "Remove from favorites") {
		t.Fatalf("menu %q", h.tt.Menu())
	}
	h.choose("Remove from favorites")
	if h.a.isFavorite("a") {
		t.Fatal("still a favorite")
	}

	h.rightClickSide("a")
	h.choose("Open in sidebar")
	h.tt.Advance(300 * time.Millisecond) // the sidebar slides in
	if !h.inPane("a body") {
		t.Fatalf("a not in the right sidebar; texts %q", h.tt.Texts())
	}

	h.rightClickSide("a")
	h.choose("Rename…")
	h.showing("a")
	if !h.a.titleEdit {
		t.Fatal("not renaming")
	}
	h.a.titleDone = -1
	h.a.titleCommit()
	h.tt.Frame()

	h.rightClickSide("b")
	h.choose("Delete page…")
	h.shown(`Delete "b"? Its file moves to the graph's recycle folder.`)
	h.click("Cancel")
	h.tt.Frame()
	if !h.exists("pages/b.md") {
		t.Fatal("Cancel deleted it")
	}
	h.notShown(`Delete "b"? Its file moves to the graph's recycle folder.`)

	h.rightClickSide("b")
	h.choose("Delete page…")
	if err := h.tt.Click("Delete"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	if h.exists("pages/b.md") {
		t.Fatal("not deleted")
	}
}
