package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func (h *harness) noPage(name string) {
	h.t.Helper()
	if _, err := os.Stat(filepath.Join(h.a.dir, "pages", name+".md")); !os.IsNotExist(err) {
		h.t.Fatalf("%q was written (stat error %v)", name, err)
	}
}

// A new link is only a link: nothing is asked and no page is made.
func TestANewLinkAsksNothing(t *testing.T) {
	h := links(t, "- Met with \n", map[string]string{"pages/Organization.md": organizationTag})
	h.editAt("Met with ", runeLen("Met with "))
	h.typeEach("[[Auvik Labs]]")
	h.notShown("Choose type for Auvik Labs", "New type…", "Just link")
	h.typeEach(" and [[Orbit Labs")
	h.key(0, ui.KeyEnter) // the "New page" suggestion
	h.tt.Frame()
	h.notShown("Choose type for Orbit Labs", "Just link")
	h.wantFileOf("pages/p.md", "- Met with [[Auvik Labs]] and [[Orbit Labs]]\n")
	h.noPage("Auvik Labs")
	h.noPage("Orbit Labs")
}

func newTypeHarness(t *testing.T) *harness {
	t.Helper()
	h := open(t, "pages/Acme.md", map[string]string{
		"pages/Acme.md":         "- A note\n",
		"pages/Organization.md": organizationTag,
		"pages/Plain.md":        "- Not a type\n",
	})
	h.tt.Frame()
	h.click("Add type")
	h.chooseMenu("New type…")
	h.tt.Frame()
	if !h.tt.Focused("Type name") {
		t.Fatal("New type did not focus its name")
	}
	return h
}

func (h *harness) enter(s string) {
	h.t.Helper()
	h.tt.Type(s)
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.flushAll()
}

func TestAddTypeCanCreateANewType(t *testing.T) {
	h := newTypeHarness(t)
	h.enter("Vendor Profile")
	if templateBlock(h.a.g.find("Vendor Profile")) == nil {
		t.Fatal("the new type has no definition for later fields")
	}
	h.wantFileOf("pages/Acme.md", "#[[Vendor Profile]]\n\n- A note\n")
	h.shown("#Vendor Profile")
	h.notShown("Add type")
}

func TestNewTypeReusesAnExistingType(t *testing.T) {
	h := newTypeHarness(t)
	h.enter("organization")
	if got := h.fileOf("pages/Acme.md"); !strings.HasPrefix(got, "#Organization\n") {
		t.Fatalf("existing type was not used: %q", got)
	}
	h.wantFileOf("pages/Organization.md", organizationTag)
}

func TestNewTypeRefusesAPageThatIsNotAType(t *testing.T) {
	for _, name := range []string{"Plain", "Acme"} {
		h := newTypeHarness(t)
		h.enter(name)
		if !strings.Contains(h.a.notice, "Could not create the type") {
			t.Fatalf("%s: notice %q", name, h.a.notice)
		}
		h.wantFileOf("pages/Acme.md", "- A note\n")
		h.wantFileOf("pages/Plain.md", "- Not a type\n")
	}
}

func TestCancellingANewTypeWritesNothing(t *testing.T) {
	h := newTypeHarness(t)
	h.tt.Type("Vendor Profile")
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	h.flushAll()
	h.shown("Add type")
	h.noPage("Vendor Profile")
	h.wantFileOf("pages/Acme.md", "- A note\n")
}

// Typing a type's #tag in a block is tagging it, like any other tag.
func TestTypingATypesHashtagMakesANormalTag(t *testing.T) {
	const old = "- Kept \\#Organization as written\n"
	h := open(t, "pages/p.md", map[string]string{
		"pages/p.md":            old + "- New\n",
		"pages/Organization.md": organizationTag,
	})
	h.editAt("New", runeLen("New"))
	h.tt.Type(" ")
	h.typeEach("#Organ")
	h.shown("#Organization") // suggested like any tag
	h.typeEach("ization ")
	h.key(0, ui.KeyEscape)
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	h.flushAll()
	got := h.fileOf("pages/p.md")
	if !strings.HasPrefix(got, old+"- New #Organization") || strings.Count(got, "\\#") != 1 {
		t.Fatalf("typed tag escaped, or old text changed: %q", got)
	}
	if !strings.Contains(got, "\t- Website:") {
		t.Fatalf("the block did not get the tag's fields: %q", got)
	}
	if h.a.notice != "" {
		t.Fatalf("notice %q", h.a.notice)
	}
}

// With no type anywhere, "+ Add type" is there all the same, and its
// "New type…" makes the first.
func TestAddTypeMakesTheFirstType(t *testing.T) {
	h := open(t, "pages/Acme.md", map[string]string{"pages/Acme.md": "- A note\n"})
	h.tt.Frame()
	h.click("Add type")
	h.chooseMenu("New type…")
	h.tt.Frame()
	h.enter("Vendor")
	if templateBlock(h.a.g.find("Vendor")) == nil {
		t.Fatal("no first type")
	}
	h.wantFileOf("pages/Acme.md", "#Vendor\n\n- A note\n")
}

// Closing brackets typed over the ones Grove paired leave no extras, for
// a tag as for a link.
func TestTypingABracketedTagLeavesNoExtraBrackets(t *testing.T) {
	for _, typed := range []string{"#[[Some Tag]]", "#[[Organization]]", "[[Some Page]]"} {
		h := open(t, "pages/p.md", map[string]string{
			"pages/p.md":            "- New\n",
			"pages/Organization.md": organizationTag,
		})
		h.editAt("New", runeLen("New"))
		h.tt.Type(" ")
		h.typeEach(typed)
		if got := h.a.text; got != "New "+typed {
			t.Fatalf("typing %s gave %q", typed, got)
		}
		h.typeEach(" after")
		h.key(0, ui.KeyEscape)
		h.key(0, ui.KeyEscape)
		h.tt.Frame()
		h.flushAll()
		if got := h.fileOf("pages/p.md"); !strings.HasPrefix(got, "- New "+typed+" after\n") {
			t.Fatalf("typing %s wrote %q", typed, got)
		}
	}
}
