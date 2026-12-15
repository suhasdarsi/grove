package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A page renamed to a name a bare #tag cannot hold keeps its tags
// pointing at it: #node becomes #[[Node.js]], never #Node.js (read #Node).
func TestRenameToANameATagCannotHoldBracketsIt(t *testing.T) {
	for name, want := range map[string]string{"Node.js": "- x #[[Node.js]]", "C#": "- x #[[C#]]", "Nodes": "- x #Nodes", "x's": "- x #[[x's]]"} {
		if got := rewriteText("- x #node", "node", name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

// A relation names its tag plainly: renaming the tag's page renames it
// there too (a tab after the bullet, CRLF). Another tag's relation, and a
// line or property outside the definition that looks like one, stay.
func TestRenameCarriesARelationsTag(t *testing.T) {
	in := "- Supertag fields\n  supertag-template:: true\n\t- People:\n\t\t- type: relation\n\t\t-\trelation-tag:  person\r\n\t- Firms:\n\t\t- type: relation\n\t\t- relation-tag:: Company\n" +
		"- relation-tag: Person\n- an example\n  relation-tag:: Person\n"
	want := "- Supertag fields\n  supertag-template:: true\n\t- People:\n\t\t- type: relation\n\t\t-\trelation-tag:  Human Being\r\n\t- Firms:\n\t\t- type: relation\n\t\t- relation-tag:: Company\n" +
		"- relation-tag: Person\n- an example\n  relation-tag:: Person\n"
	if got := rewriteText(in, "Person", "Human Being"); got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}

// Renaming a page whose own file cannot be read writes nothing: the
// links to it in other files stay as they were.
func TestRenamingAnUnreadablePageWritesNothing(t *testing.T) {
	dir := writeGraph(t, map[string]string{"pages/A.md": "- see [[Z]]\n"})
	os.Symlink(filepath.Join(dir, "gone.md"), filepath.Join(dir, "pages", "Z.md"))
	g, err := LoadGraph(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Rename("Z", "New"); err == nil {
		t.Fatal("renamed an unreadable page")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "pages", "A.md")); string(got) != "- see [[Z]]\n" {
		t.Fatalf("A.md %q", got)
	}
}

// A tag in a script with combining marks (Devanagari's vowel signs, an
// accent written apart) is read whole.
func TestATagWithCombiningMarksIsWhole(t *testing.T) {
	for _, name := range []string{"हिंदी", "café"} {
		if got := BlockTags(&Block{Content: "- x #" + name + " y"}); len(got) != 1 || got[0] != name {
			t.Errorf("%q read as %q", name, got)
		}
	}
}

// "[[ Foo ]]" links to Foo, as the app shows it, and is renamed with it;
// "[[ ]]" links to nothing.
func TestBracketedNamesAreTrimmed(t *testing.T) {
	var got []string
	scanLine("see [[ Foo ]] and #[[ Bar ]] and [[ ]]", func(s string) { got = append(got, s) }, func(string) {})
	if strings.Join(got, "|") != "Foo|Bar" {
		t.Fatalf("refs %q", got)
	}
	if r := rewriteText("- [[ foo ]]\n", "Foo", "Baz"); r != "- [[Baz]]\n" {
		t.Fatalf("renamed %q", r)
	}
}

// Only a field's row is a relation: a template child that is no field
// keeps its lines. A real relation-tag line with a property under it is
// renamed, its property kept.
func TestRenameReadsRelationRowsAsTheDefinitionDoes(t *testing.T) {
	in := "- Supertag fields\n  supertag-template:: true\n\t- Not a field\n\t\t- type: relation\n\t\t- relation-tag: Person\n" +
		"\t- People:\n\t\t- type: relation\n\t\t- relation-tag: Person\n\t\t  id:: 6750a1b2-0000-4000-8000-000000000001\n"
	want := "- Supertag fields\n  supertag-template:: true\n\t- Not a field\n\t\t- type: relation\n\t\t- relation-tag: Person\n" +
		"\t- People:\n\t\t- type: relation\n\t\t- relation-tag: Human\n\t\t  id:: 6750a1b2-0000-4000-8000-000000000001\n"
	if got := rewriteText(in, "Person", "Human"); got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}
