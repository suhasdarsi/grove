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
