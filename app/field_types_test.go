package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

const moreTypesDef = "- Supertag fields\n  supertag-template:: true\n" +
	"\t- Status: Draft\n\t\t- type: choice\n\t\t- options: Draft, Published\n" +
	"\t- Topic:\n\t\t- type: multi-select\n\t\t- options: AI, Building, Personal\n" +
	"\t- Site:\n\t\t- type: url\n" +
	"\t- Contact:\n\t\t- type: email\n"

// moreTypesGraph has one page with an empty Topic (to choose in) and one
// with values of every new type.
func moreTypesGraph(t *testing.T) *harness {
	listByDefault(t)
	h := open(t, "pages/Blog Post.md", map[string]string{
		"pages/Blog Post.md": moreTypesDef,
		"pages/Fresh.md":     "#[[Blog Post]]\nStatus: Draft\n\n- body\n",
		"pages/Full.md":      "#[[Blog Post]]\nStatus: Published\nTopic: personal, ai\nSite: example.com/notes\nContact: sam@example.com\n\n- body\n",
		"pages/Odd.md":       "#[[Blog Post]]\nStatus: Draft\nSite: not a link\n\n- body\n",
	})
	h.a.clock = func() time.Time { return time.Date(2026, 12, 7, 10, 0, 0, 0, time.Local) }
	h.tt.SetSize(1400, 760)
	h.tt.Frame()
	h.openTagTable("Blog Post")
	return h
}

// editTopicOf opens the Topic cell in a page's row: the cell level with
// the page's title.
func editTopicOf(h *harness, page string) {
	h.t.Helper()
	title, ok := h.tt.Find(page)
	if !ok {
		h.t.Fatalf("no row %q", page)
	}
	mid := title.Y + title.H/2
	for _, info := range h.tt.AccessAll() {
		if b := info.Bounds; info.Name == "Edit Topic" && b.Y <= mid && mid <= b.Y+b.H {
			h.tt.ClickAt(b.X+b.W/2, mid)
			h.tt.Frame()
			return
		}
	}
	h.t.Fatalf("no Topic cell in %q's row", page)
}

// A multi-select takes several options: a click on each adds it and the
// list stays open; Enter is done. Written in the field's order.
func TestMultiSelectPicksSeveralOptions(t *testing.T) {
	h := moreTypesGraph(t)
	editTopicOf(h, "Fresh")
	edit := h.a.supertagEdit
	if edit == nil || !edit.multi {
		t.Fatalf("no multi-select editor: %+v", edit)
	}
	if edit.p.name != "Fresh" {
		t.Fatalf("editing %s", edit.p.name)
	}
	pickOption(h, "Personal")
	pickOption(h, "AI")
	if h.a.supertagEdit == nil {
		t.Fatal("the list closed after one option")
	}
	if got := h.a.supertagEdit.text; got != "AI, Personal, " {
		t.Fatalf("chosen %q", got)
	}
	pickOption(h, "Personal") // again: out
	if got := h.a.supertagEdit.text; got != "AI, " {
		t.Fatalf("after taking one out %q", got)
	}
	// Typing filters; Enter adds the option it reaches and keeps going.
	h.tt.Type("buil") // after the ", " left to type on
	h.tt.Frame()
	if shown := h.a.supertagEdit.shown(); len(shown) != 1 || shown[0] != "Building" {
		t.Fatalf("typing leaves %q (text %q)", shown, h.a.supertagEdit.text)
	}
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if e := h.a.supertagEdit; e == nil || e.text != "AI, Building, " {
		t.Fatalf("Enter on a typed option: %+v", e)
	}
	h.key(0, ui.KeyEnter) // nothing typed: done
	h.tt.Frame()
	h.flushAll()
	if h.a.supertagEdit != nil {
		t.Fatal("Enter with nothing typed did not finish")
	}
	if got := h.fileOf("pages/Fresh.md"); !strings.Contains(got, "\nTopic: AI, Building\n") {
		t.Fatalf("written %q", got)
	}
}

// A multi-select shows a pill for each option; a URL or email in the link
// colour with a button that opens it; a value that doesn't fit is marked.
func TestNewTypesShowAsTheirType(t *testing.T) {
	var opened []string
	old := openExternal
	openExternal = func(u string) { opened = append(opened, u) }
	t.Cleanup(func() { openExternal = old })
	h := moreTypesGraph(t)
	h.shown("AI", "Personal", "example.com/notes", "sam@example.com")
	h.click("Open example.com/notes")
	h.click("Email sam@example.com")
	if strings.Join(opened, " ") != "https://example.com/notes mailto:sam@example.com" {
		t.Fatalf("opened %q", opened)
	}
	if _, ok := h.tt.Access("Open not a link"); ok {
		t.Error("a value that is no address has an open button")
	}
	h.a.navigate(place{p: h.a.g.find("Odd")})
	h.tt.Frame()
	if _, ok := h.tt.Access("Doesn't match Site: it takes a web address, such as https://example.com or example.com/page"); !ok {
		t.Error("an unfit URL is not marked")
	}
	if h.fileOf("pages/Full.md") != "#[[Blog Post]]\nStatus: Published\nTopic: personal, ai\nSite: example.com/notes\nContact: sam@example.com\n\n- body\n" {
		t.Fatal("showing values rewrote a note")
	}
}

// The type menu names each type as people know it and writes Grove's word.
func TestTypeMenuOffersEveryType(t *testing.T) {
	h := moreTypesGraph(t)
	h.a.navigate(place{p: h.a.g.find("Blog Post")})
	h.tt.Frame()
	h.click("More")
	h.click("Configure supertag")
	h.tt.Advance(time.Second)
	h.shown("Single select", "Multi-select", "URL", "Email")
	h.click("Type of Site")
	for _, want := range []string{"Text", "Number", "Single select", "Multi-select", "Date", "Checkbox", "URL", "Email"} {
		if !strings.Contains(strings.Join(menuLabels(h), "|"), want) {
			t.Fatalf("menu %v has no %q", menuLabels(h), want)
		}
	}
	h.chooseMenu("Multi-select")
	h.flushAll()
	if got := h.fileOf("pages/Blog Post.md"); !strings.Contains(got, "\t- Site:\n\t\t- type: multi-select\n") {
		t.Fatalf("type written %q", got)
	}
}

// Typing after an option opens the editor on is a new part, and a part
// that is no option stays when another is clicked.
func TestMultiSelectTypesOnAndKeepsUnknownParts(t *testing.T) {
	h := moreTypesGraph(t)
	editTopicOf(h, "Full")
	if got := h.a.supertagEdit.text; got != "personal, ai, " {
		t.Fatalf("opened on %q", got)
	}
	h.tt.Type("bu")
	h.tt.Frame()
	if shown := h.a.supertagEdit.shown(); len(shown) != 1 || shown[0] != "Building" {
		t.Fatalf("typing on leaves %q (text %q)", shown, h.a.supertagEdit.text)
	}
	h.a.supertagEdit.text = "AI, Legacy, "
	h.tt.Frame()
	pickOption(h, "Personal")
	if got := h.a.supertagEdit.text; got != "AI, Personal, Legacy, " {
		t.Fatalf("a part that is no option: %q", got)
	}
}

// After a click rewrites the text, typing goes on at its end, even when
// the option went in before the others.
func TestMultiSelectTypesAfterAClick(t *testing.T) {
	h := moreTypesGraph(t)
	editTopicOf(h, "Full") // "personal, ai, ", caret at the end
	pickOption(h, "Building")
	h.tt.Type("x")
	h.tt.Frame()
	if got := h.a.supertagEdit.text; got != "AI, Building, Personal, x" {
		t.Fatalf("typed into %q", got)
	}
}

// Renaming an option of a multi-select counts the notes holding it among
// others, and renames it inside their values and the default.
func TestRenamingAMultiSelectOptionFindsItInsideValues(t *testing.T) {
	h := moreTypesGraph(t)
	h.a.navigate(place{p: h.a.g.find("Blog Post")})
	h.tt.Frame()
	h.click("More")
	h.click("Configure supertag")
	h.tt.Advance(time.Second)
	h.click("Option AI")
	h.tt.Type("ML")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.shown(`1 note has Topic "AI". Change it to "ML" too? Each file is kept in grove/bak first.`)
	h.click("Update 1 note")
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/Full.md"); !strings.Contains(got, "\nTopic: personal, ML\n") && !strings.Contains(got, "\nTopic: Personal, ML\n") {
		t.Fatalf("Full %q", got)
	}
}

// On a page, an address has its open button beside it; a click on the
// address, or the space after it, edits the value.
func TestPageAddressOpensAndEdits(t *testing.T) {
	var opened []string
	old := openExternal
	openExternal = func(u string) { opened = append(opened, u) }
	t.Cleanup(func() { openExternal = old })
	h := moreTypesGraph(t)
	h.a.navigate(place{p: h.a.g.find("Full")})
	h.tt.Frame()
	btn, ok := h.tt.Access("Open example.com/notes")
	text, ok2 := h.tt.Find("example.com/notes")
	if !ok || !ok2 || btn.Bounds.X-(text.X+text.W) > 24 {
		t.Fatalf("button %v beside text %v", btn.Bounds, text)
	}
	h.click("Open example.com/notes")
	if strings.Join(opened, " ") != "https://example.com/notes" {
		t.Fatalf("opened %q", opened)
	}
	h.tt.ClickAt(text.X+text.W/2, text.Y+text.H/2)
	h.tt.Frame()
	if e := h.a.supertagEdit; e == nil || e.field != "Site" {
		t.Fatalf("a click on the address: %+v", e)
	}
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	h.tt.ClickAt(btn.Bounds.X+btn.Bounds.W+60, text.Y+text.H/2)
	h.tt.Frame()
	if e := h.a.supertagEdit; e == nil || e.field != "Site" {
		t.Fatalf("a click after the address: %+v", e)
	}
}

func menuLabels(h *harness) []string { return h.tt.Menu() }

// pickOption clicks an option in the open list (not a pill of the same
// name in another row).
func pickOption(h *harness, o string) {
	h.t.Helper()
	for _, info := range h.tt.AccessAll() {
		if info.Role == ui.RoleOption && info.Name == o {
			b := info.Bounds
			h.tt.ClickAt(b.X+b.W/2, b.Y+b.H/2)
			h.tt.Frame()
			return
		}
	}
	h.t.Fatalf("no option %q", o)
}
