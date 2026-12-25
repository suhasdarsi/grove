package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const referenceDefinition = "- Supertag fields\n  supertag-template:: true\n" +
	"\t- Author:\n\t\t- type: reference\n\t\t- from: Person\n" +
	"\t- Editor:\n\t\t- type: relation\n\t\t- relation-tag: Person\n\t\t- relation-limit: one\n" +
	"\t- Anyone:\n\t\t- type: relation\n" +
	"\t- Staff:\n\t\t- type: rollup\n\t\t- rollup-via: People\n" +
	"\t- Loose:\n\t\t- type: reference\n" +
	"\t- Old:\n\t\t- type: text\n\t\t- from: Person\n"

func TestReferenceFieldsReadFromTheDefinition(t *testing.T) {
	doc := parseText(referenceDefinition)
	var got []string
	for _, f := range TemplateFields("Book", doc) {
		got = append(got, f.Name+" "+f.TypeOf()+" "+f.From)
	}
	want := []string{"Author reference Person", "Editor reference Person", "Anyone text ", "Staff text ", "Loose text ", "Old text "}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("%q", got)
	}
	if string(Serialize(doc)) != referenceDefinition {
		t.Fatal("reading a definition changed it")
	}
	f := TemplateFields("Book", doc)[0]
	for _, v := range []string{"[[Ada]]", "plain words", "((nothing))", "[[Ace]], [[Tor]]"} {
		if got, ok := f.Fit(v, ""); !ok || got != v {
			t.Fatalf("%q was refused or changed: %q", v, got)
		}
	}
}

func TestReferenceValuesMatchByName(t *testing.T) {
	block := &Block{Content: "Blue Kettle #Thing\nmore"}
	find := func(id string) *Block {
		if id == "abc" {
			return block
		}
		return nil
	}
	f := Field{Name: "Uses", Type: TypeRef, From: "Thing"}
	for _, tc := range []struct {
		actual, want string
		match        bool
	}{
		{"[[Ace]]", "ace", true}, {"[[Ace]]", "[[Ace]]", true}, {"((abc))", "Blue Kettle", true},
		{"((abc))", "((abc))", true}, {"[[Ace]], [[Tor]]", "tor", true}, {"((zzz))", "((zzz))", true},
		{"[[Ace]]", "Tor", false}, {"", "Ace", false}, {"see [[Ace]]", "Ace", false},
	} {
		if got := f.MatchRef(tc.actual, tc.want, "", find); got != tc.match {
			t.Errorf("%q matches %q: %v", tc.actual, tc.want, got)
		}
	}
	if got := RefName("[[B, C]], ((abc))", find); got != "B, C, Blue Kettle" {
		t.Fatalf("%q", got)
	}
}

// Renaming the type renames it in the definitions that take it, and only
// there.
func TestRenamingATypeFollowsIntoReferenceFields(t *testing.T) {
	const notes = "- from: Person\n- relation-tag: Person\n"
	for _, end := range []string{"\n", "\r\n"} {
		dir := t.TempDir()
		write := func(rel, content string) {
			path := filepath.Join(dir, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(strings.ReplaceAll(content, "\n", end)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		write("pages/Person.md", "- Supertag fields\n  supertag-template:: true\n\t- Born:\n")
		write("pages/Book.md", referenceDefinition+"\t- Tagged:\n\t\t- type: reference\n\t\t- from: #Person\n")
		write("pages/Notes.md", notes)
		g, err := LoadGraph(dir)
		if err != nil {
			t.Fatal(err)
		}
		if err := g.Rename("Person", "Human Being"); err != nil {
			t.Fatal(err)
		}
		read := func(rel string) string {
			data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
			if err != nil {
				t.Fatal(err)
			}
			return string(data)
		}
		want := strings.Replace(referenceDefinition, "from: Person\n\t- Editor", "from: Human Being\n\t- Editor", 1)
		want = strings.Replace(want, "relation-tag: Person", "relation-tag: Human Being", 1)
		want += "\t- Tagged:\n\t\t- type: reference\n\t\t- from: #[[Human Being]]\n"
		if got := read("pages/Book.md"); got != strings.ReplaceAll(want, "\n", end) {
			t.Fatalf("%q", got)
		}
		if got := read("pages/Notes.md"); got != strings.ReplaceAll(notes, "\n", end) {
			t.Fatalf("%q", got)
		}
	}
}
