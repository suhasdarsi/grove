package core

import (
	"strings"
	"testing"
)

// The default colour comes from the name alone: the same on every run and
// machine (these are pinned), case ignored.
func TestDefaultTagColorIsStable(t *testing.T) {
	for name, want := range map[string]string{"Blog Post": "red", "blog post": "red", "idea": "green", "Person": "blue", "Project": "pink"} {
		if got := DefaultTagColor(name); got != want {
			t.Fatalf("%s: %s, want %s", name, got, want)
		}
	}
}

// The colour is one line on the definition: set, replaced and taken off
// with nothing else changed; a name Grove does not know falls back to the
// default; none is kept as none.
func TestTagColorLine(t *testing.T) {
	src := "- Notes before\n- Supertag fields\n  supertag-template:: true\n  supertag-icon:: book\n\t- Status: Draft\n- After\n"
	doc := ParseBytes([]byte(src))
	if TagColor(doc, "Blog Post") != DefaultTagColor("Blog Post") {
		t.Fatal("no line: not the default")
	}
	if ok, err := SetTagColor(doc, "teal"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	want := strings.Replace(src, "true\n", "true\n  supertag-color:: teal\n", 1)
	if got := string(Serialize(doc)); got != want {
		t.Fatalf("%q", got)
	}
	if TagColor(ParseBytes([]byte(want)), "Blog Post") != "teal" {
		t.Fatal("not read back")
	}
	SetTagColor(doc, "none")
	if got := string(Serialize(doc)); got != strings.Replace(want, "teal", "none", 1) || TagColor(doc, "x") != "none" {
		t.Fatalf("none: %q", got)
	}
	if _, err := SetTagColor(doc, "mauve"); err == nil {
		t.Fatal("an unknown colour set")
	}
	odd := ParseBytes([]byte(strings.Replace(want, "teal", "Mauve", 1)))
	if TagColor(odd, "Blog Post") != DefaultTagColor("Blog Post") {
		t.Fatal("an unknown colour not the default")
	}
	SetTagColor(doc, "")
	if got := string(Serialize(doc)); got != src {
		t.Fatalf("off: %q", got)
	}
	// Its value is never a tag or a link.
	b := ParseBytes([]byte("- Supertag fields\n  supertag-template:: true\n  supertag-color:: #red\n")).Blocks[0]
	if !HiddenProperty("supertag-color") || len(BlockTags(b)) != 0 {
		t.Fatal("the colour line reads as a tag or shows")
	}
}
