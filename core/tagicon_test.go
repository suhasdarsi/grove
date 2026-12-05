package core

import (
	"strings"
	"testing"
)

func TestTagIconChangesOnlyItsLine(t *testing.T) {
	src := "type:: tag\r\n\r\n- Notes up top   \n- Supertag fields\n  supertag-template:: true\n\t- Status:\n\t  type:: choice\n- after\n"
	doc := ParseBytes([]byte(src))
	if TagIcon(doc) != "" {
		t.Fatal("an icon before any was set")
	}
	set := func(name, want string) {
		t.Helper()
		if _, err := SetTagIcon(doc, name); err != nil {
			t.Fatal(err)
		}
		if got := string(Serialize(doc)); got != want {
			t.Fatalf("set %q:\n%q\nwant\n%q", name, got, want)
		}
		doc = ParseBytes([]byte(want))
		if TagIcon(doc) != name {
			t.Fatalf("read back %q, want %q", TagIcon(doc), name)
		}
	}
	withIcon := strings.Replace(src, "supertag-template:: true\n", "supertag-template:: true\n  supertag-icon:: book-open\n", 1)
	set("book-open", withIcon)
	set("star", strings.Replace(withIcon, "book-open", "star", 1))
	set("", src)
	if _, err := SetTagIcon(doc, "Not An Icon"); err == nil {
		t.Fatal("a bad name was written")
	}
}

func TestTagIconMakesTheDefinitionBlock(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"", "- Supertag fields\n  supertag-template:: true\n  supertag-icon:: star\n"},
		{"- Some note\n", "- Some note\n- Supertag fields\n  supertag-template:: true\n  supertag-icon:: star\n"},
	} {
		doc := ParseBytes([]byte(c.src))
		if _, err := SetTagIcon(doc, "star"); err != nil {
			t.Fatal(err)
		}
		if got := string(Serialize(doc)); got != c.want {
			t.Fatalf("%q -> %q", c.src, got)
		}
		if f := TemplateFields("x", ParseBytes([]byte(c.want))); len(f) != 0 {
			t.Fatalf("the icon reads as a field: %v", f)
		}
	}
}

// Review: replacing or clearing an icon rewrote the rest of the block
// (tabs to spaces, the detail moved, endings changed).
func TestTagIconLeavesTheOtherLinesAsWritten(t *testing.T) {
	src := "- Definition\r\n\tsupertag-template:: true\n\tbefore::  keep exactly\r\n\tDetail after properties\n\tsupertag-icon:: book-open\r\n- untouched\n"
	doc := ParseBytes([]byte(src))
	if _, err := SetTagIcon(doc, "star"); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(src, "book-open", "star", 1)
	if got := string(Serialize(doc)); got != want {
		t.Fatalf("set:\n%q\nwant\n%q", got, want)
	}
	doc = ParseBytes([]byte(want))
	if _, err := SetTagIcon(doc, ""); err != nil {
		t.Fatal(err)
	}
	if got, want := string(Serialize(doc)), strings.Replace(src, "\tsupertag-icon:: book-open\r\n", "", 1); got != want {
		t.Fatalf("clear:\n%q\nwant\n%q", got, want)
	}
	// A new line goes under the template line, as it is indented and ended.
	doc = ParseBytes([]byte(strings.Replace(src, "\tsupertag-icon:: book-open\r\n", "", 1)))
	SetTagIcon(doc, "star")
	if got, want := string(Serialize(doc)), "- Definition\r\n\tsupertag-template:: true\n\tsupertag-icon:: star\n\tbefore::  keep exactly\r\n\tDetail after properties\n- untouched\n"; got != want {
		t.Fatalf("add:\n%q\nwant\n%q", got, want)
	}
}

// Review: with two icon lines, clearing left the second one.
func TestTagIconDuplicateLines(t *testing.T) {
	src := "- Supertag fields\n  supertag-template:: true\n  supertag-icon:: star\n  supertag-icon:: book-open\n"
	doc := ParseBytes([]byte(src))
	SetTagIcon(doc, "")
	if got := string(Serialize(doc)); got != "- Supertag fields\n  supertag-template:: true\n" {
		t.Fatalf("clear %q", got)
	}
	doc = ParseBytes([]byte(src))
	SetTagIcon(doc, "bolt")
	if got := string(Serialize(doc)); got != "- Supertag fields\n  supertag-template:: true\n  supertag-icon:: bolt\n" {
		t.Fatalf("set %q", got)
	}
	if TagIcon(ParseBytes([]byte(src))) != "star" {
		t.Fatal("the first line is the icon")
	}
}

// Review: a page holding just a blank bullet lost it.
func TestTagIconKeepsABlankBullet(t *testing.T) {
	doc := ParseBytes([]byte("- \n"))
	SetTagIcon(doc, "star")
	if got := string(Serialize(doc)); got != "- \n- Supertag fields\n  supertag-template:: true\n  supertag-icon:: star\n" {
		t.Fatalf("%q", got)
	}
}

// Review: an icon property's value made a tag use (and a link).
func TestAnIconValueIsNeverATagOrLink(t *testing.T) {
	doc := ParseBytes([]byte("- a note\n  supertag-icon:: #ghost [[Phantom]]\n"))
	b := doc.Blocks[0]
	if tags := BlockTags(b); len(tags) != 0 {
		t.Fatalf("tags %v", tags)
	}
	if len(b.PageRefs) != 0 {
		t.Fatalf("links %v", b.PageRefs)
	}
}

// Review round 2: a definition in the page's properties showed its icon
// but could not change it.
func TestTagIconInPageProperties(t *testing.T) {
	src := "supertag-template:: true\r\nsupertag-icon:: star\nalias:: x\n\n- a note\n"
	doc := ParseBytes([]byte(src))
	if TagIcon(doc) != "star" {
		t.Fatal("not read")
	}
	if _, err := SetTagIcon(doc, "bolt"); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(src, "star", "bolt", 1)
	if got := string(Serialize(doc)); got != want {
		t.Fatalf("set %q", got)
	}
	doc = ParseBytes([]byte(want))
	SetTagIcon(doc, "")
	if got := string(Serialize(doc)); got != "supertag-template:: true\r\nalias:: x\n\n- a note\n" {
		t.Fatalf("clear %q", got)
	}
	doc = ParseBytes([]byte("supertag-template:: true\r\nalias:: x\n\n- a note\n"))
	SetTagIcon(doc, "star")
	if got := string(Serialize(doc)); got != "supertag-template:: true\r\nsupertag-icon:: star\r\nalias:: x\n\n- a note\n" {
		t.Fatalf("add %q", got)
	}
}

// Review round 2: only the supertag markers are left out of tag and link
// scanning; another hidden property's value is read as before.
func TestOtherPropertiesStillLinkAndTag(t *testing.T) {
	b := ParseBytes([]byte("- a highlight\n  hl-source:: [[Target]] #topic\n")).Blocks[0]
	if tags := BlockTags(b); len(tags) != 1 || tags[0] != "topic" {
		t.Fatalf("tags %v", tags)
	}
	if len(b.PageRefs) != 2 || b.PageRefs[0] != "Target" { // the tag is a link too
		t.Fatalf("links %v", b.PageRefs)
	}
}
