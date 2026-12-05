package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

func linkTypeFixture(t *testing.T) *harness {
	t.Helper()
	h := links(t, "- Met with \n", map[string]string{
		"pages/Organization.md": organizationTag,
		"pages/People.md":       "- Supertag fields\n  supertag-template:: true\n  supertag-icon:: user\n  - Role:\n",
		"pages/Existing.md":     "#Organization\n\n- Already created\n",
		"pages/Other.md":        "- An earlier mention of [[Mentioned before]]\n",
	})
	h.editAt("Met with ", runeLen("Met with "))
	return h
}

func TestNewLinkChoosesATypeWithoutOpeningItsFields(t *testing.T) {
	for _, how := range []string{"typed closing brackets", "complete new page"} {
		t.Run(how, func(t *testing.T) {
			h := linkTypeFixture(t)
			source, block := h.a.shown, h.a.editing
			h.typeEach("[[Auvik Labs")
			if how == "typed closing brackets" {
				h.typeEach("]]")
			} else {
				h.key(0, ui.KeyEnter)
				h.tt.Frame()
			}
			h.shown("Choose type for Auvik Labs", "Organization", "People", "Just link")
			if h.input() != "Met with [[Auvik Labs]]" || h.a.tagIconName("Organization") != "shop" {
				t.Fatalf("link or configured icon missing: %q", h.input())
			}
			h.notShown("Category", "Website")
			if how == "typed closing brackets" {
				renderSupertag(t, h, "GROVE_LINK_TYPE_PREVIEW")
				h.key(0, ui.KeyDown) // from Just link to Organization
				h.key(0, ui.KeyEnter)
			} else {
				h.clickLinkType("Organization")
			}
			h.tt.Frame()
			if h.a.shown != source || h.a.editing != block || !h.tt.Focused("block") || h.a.ac != nil {
				t.Fatal("picking a type did not return to the same outline editor")
			}
			h.tt.Type(" today")
			h.wantFileOf("pages/p.md", "- Met with [[Auvik Labs]] today\n")
			file := h.fileOf("pages/Auvik Labs.md")
			if strings.TrimSpace(file) != "#Organization" {
				t.Fatalf("the note should contain only its type, got %q", file)
			}
			p := h.a.g.find("Auvik Labs")
			if tags := core.PreHeader(p.doc.Pre(), h.a.tagDefs).Tags; len(tags) != 1 || tags[0] != "Organization" {
				t.Fatalf("missing page tag: %v", tags)
			}
			h.a.follow(nil, "Auvik Labs", tokLink)
			h.tt.Frame()
			h.shown("Auvik Labs", "Category", "Website", "Topics", "Related")
			field := findIn(h, "Category", sidebarW+1)
			h.tt.ClickAt(field.X+field.W+20, field.Y+field.H/2)
			h.tt.Frame()
			if !h.tt.Focused("Category") {
				t.Fatal("the deferred field could not be opened for editing")
			}
			h.tt.Type("Networking")
			h.key(0, ui.KeyEnter)
			h.tt.Frame()
			h.flushAll()
			if got := h.fileOf("pages/Auvik Labs.md"); !strings.Contains(got, "Category: Networking") {
				t.Fatalf("the deferred field value did not save: %q", got)
			}
		})
	}
}

func TestExistingAndUntypedLinksStayPlain(t *testing.T) {
	h := linkTypeFixture(t)
	h.typeEach("[[Existing]]")
	h.notShown("Choose type for Existing")
	h.typeEach(" and [[Mentioned before]]")
	h.notShown("Choose type for Mentioned before")
	h.typeEach(" and [[No type]]")
	h.shown("Choose type for No type")
	h.key(0, ui.KeyEscape)
	h.typeEach(" and [[No type]]")
	h.notShown("Choose type for No type")
	h.typeEach(" and [[Keep it plain]]")
	h.key(0, ui.KeyEnter) // Just link is the safe default.
	h.wantFileOf("pages/p.md", "- Met with [[Existing]] and [[Mentioned before]] and [[No type]] and [[No type]] and [[Keep it plain]]\n")
	for _, name := range []string{"No type", "Keep it plain"} {
		if _, err := os.Stat(filepath.Join(h.a.dir, "pages", name+".md")); !os.IsNotExist(err) {
			t.Fatalf("a plain link to %s wrote a page, stat error %v", name, err)
		}
	}
}

func TestTypedLinkKeepsAPageThatAppearedWhileChoosing(t *testing.T) {
	h := linkTypeFixture(t)
	h.typeEach("[[New page]]")
	h.shown("Choose type for New page")
	const outside = "- Written by another editor\n"
	path := filepath.Join(h.a.dir, "pages", "New page.md")
	if err := os.WriteFile(path, []byte(outside), 0o644); err != nil {
		t.Fatal(err)
	}
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if got := h.fileOf("pages/New page.md"); got != outside {
		t.Fatalf("the external page changed: %q", got)
	}
	if h.a.ac != nil || !strings.Contains(h.a.notice, "Could not set the link's type") {
		t.Fatalf("the picker did not report that the new title was already in use: picker=%t, notice=%q", h.a.ac != nil, h.a.notice)
	}
}

func TestNewTypeCanBeCreatedFromTheFirstLink(t *testing.T) {
	h := links(t, "- Met with \n", nil)
	h.editAt("Met with ", runeLen("Met with "))
	h.typeEach("[[Orbit Labs]]")
	h.shown("New type…", "Just link")
	h.key(0, ui.KeyUp)
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if !h.tt.Focused("Type name") {
		t.Fatal("New type did not focus its name")
	}
	h.tt.Type("Vendor Profile")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	typ := h.a.g.find("Vendor Profile")
	if templateBlock(typ) == nil {
		t.Fatal("the new type has no template for later fields")
	}
	if got := strings.TrimSpace(h.fileOf("pages/Orbit Labs.md")); got != "#[[Vendor Profile]]" {
		t.Fatalf("linked note tagged as %q", got)
	}
	if !h.tt.Focused("block") || h.input() != "Met with [[Orbit Labs]]" {
		t.Fatal("the type form did not return to the original editor")
	}
	h.tt.Type(" today")
	h.wantFileOf("pages/p.md", "- Met with [[Orbit Labs]] today\n")
}

func TestNewTypeReusesAnExistingTypeAndKeepsNameCollisionsSafe(t *testing.T) {
	h := linkTypeFixture(t)
	h.typeEach("[[Orbit Labs]]")
	h.clickLinkType("New type…")
	h.tt.Frame()
	h.tt.Type("Orbit Labs")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.shown("Give the type a different name from the linked note.")
	if _, err := os.Stat(filepath.Join(h.a.dir, "pages", "Orbit Labs.md")); !os.IsNotExist(err) {
		t.Fatalf("a rejected type created the linked page: %v", err)
	}
	h.key(ui.Cmd, ui.KeyA)
	h.tt.Type("organization")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if got := strings.TrimSpace(h.fileOf("pages/Orbit Labs.md")); got != "#Organization" {
		t.Fatalf("existing type was not reused: %q", got)
	}
	h.wantFileOf("pages/Organization.md", organizationTag)
}

func TestCancelNewTypeReturnsToJustLink(t *testing.T) {
	h := linkTypeFixture(t)
	h.typeEach("[[Orbit Labs]]")
	h.key(0, ui.KeyUp)
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.tt.Type("Vendor Profile")
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	h.shown("Choose type for Orbit Labs", "Just link")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.wantFileOf("pages/p.md", "- Met with [[Orbit Labs]]\n")
	for _, name := range []string{"Orbit Labs", "Vendor Profile"} {
		if _, err := os.Stat(filepath.Join(h.a.dir, "pages", name+".md")); !os.IsNotExist(err) {
			t.Fatalf("canceling created %q, stat error %v", name, err)
		}
	}
}

func TestSavingALiteralTypeHashtagKeepsTheLinkPickerOpen(t *testing.T) {
	h := linkTypeFixture(t)
	h.tt.Type("#Organization and ")
	h.tt.Frame()
	h.typeEach("[[Orbit Labs]]")
	h.wantFileOf("pages/p.md", "- Met with \\#Organization and [[Orbit Labs]]\n")
	h.shown("Choose type for Orbit Labs")
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if got := strings.TrimSpace(h.fileOf("pages/Orbit Labs.md")); got != "#Organization" {
		t.Fatalf("picker did not assign the linked page's type: %q", got)
	}
}

func (h *harness) clickLinkType(name string) {
	h.t.Helper()
	row, ok := h.tt.AccessByRole(ui.RoleButton, name)
	if !ok {
		h.t.Fatalf("no type choice %q", name)
	}
	h.tt.ClickAt(row.Bounds.X+row.Bounds.W/2, row.Bounds.Y+row.Bounds.H/2)
}
