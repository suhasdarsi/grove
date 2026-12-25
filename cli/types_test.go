package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tag writes a type's fields and starter content; a page can have two,
// and untag takes either off keeping the other's fields.
func TestTagAndUntagSeveralTypes(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "pages"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, "pages", name+".md"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func() string {
		data, err := os.ReadFile(filepath.Join(dir, "pages", "P.md"))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	write("Book", "- Supertag fields\n  supertag-template:: true\n\t- Press:\n\t- Agenda\n")
	write("Film", "- Supertag fields\n  supertag-template:: true\n\t- Studio:\n")
	write("P", "- body\n")
	grove(t, "", "tag", dir, "P", "Book")
	grove(t, "", "set", dir, "P", "Press", "Ace")
	grove(t, "", "tag", dir, "P", "Film")
	grove(t, "", "set", dir, "P", "Studio", "Legendary")
	if got, want := read(), "#Book #Film\nPress: Ace\nStudio: Legendary\n\n- body\n- Agenda\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	grove(t, "", "untag", dir, "P", "Book")
	if got, want := read(), "#Film\nStudio: Legendary\nPress: Ace\n\n- body\n- Agenda\n"; got != want {
		t.Fatalf("untag: %q, want %q", got, want)
	}
	if out := grove(t, "", "tagged", dir, "Film"); !strings.Contains(out, `"Studio":"Legendary"`) {
		t.Fatal(out)
	}
	out := grove(t, "", "tag", dir, "P", "Book")
	if !strings.Contains(out, `"became_fields":["Press: Ace"]`) {
		t.Fatal(out)
	}
	if got, want := read(), "#Film #Book\nStudio: Legendary\nPress: Ace\n\n- body\n- Agenda\n"; got != want {
		t.Fatalf("tag again: %q, want %q", got, want)
	}
}

// A reference field is listed with its type; set writes a page of that
// type as a link and anything else as given; a filter matches by name,
// of a page or of a block.
func TestReferenceFields(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "pages"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, "pages", name+".md"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func() string {
		data, err := os.ReadFile(filepath.Join(dir, "pages", "Dune.md"))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	const id = "0e8b2b1c-9d3a-4a43-9c52-1a2b3c4d5e6f"
	write("Book", "- Supertag fields\n  supertag-template:: true\n\t- Press:\n\t\t- type: reference\n\t\t- from: Maker\n")
	write("Maker", "- Supertag fields\n  supertag-template:: true\n\t- Town:\n")
	write("Ace", "#Maker\n\n- x\n")
	write("Loose", "- not a maker\n")
	write("Notes", "- Blue Kettle #Maker\n  id:: "+id+"\n- Ubik #Book\n  - Press: (("+id+"))\n")
	write("Dune", "#Book\n\n- body\n")
	if out := grove(t, "", "tags", dir); !strings.Contains(out, `"type":"reference","from":"Maker"`) {
		t.Fatal(out)
	}
	for _, tc := range [][2]string{{"ace", "[[Ace]]"}, {"Loose", "Loose"}, {"[[Loose]]", "[[Loose]]"}, {"nobody", "nobody"}, {"((" + id + "))", "((" + id + "))"}, {"Ace", "[[Ace]]"}} {
		grove(t, "", "set", dir, "Dune", "Press", tc[0])
		if got, want := read(), "#Book\nPress: "+tc[1]+"\n\n- body\n"; got != want {
			t.Fatalf("set %q: %q, want %q", tc[0], got, want)
		}
	}
	if out := grove(t, "", "tagged", dir, "Book", "Press=Ace"); !strings.Contains(out, `"page":"Dune"`) || strings.Contains(out, "Ubik") {
		t.Fatal(out)
	}
	if out := grove(t, "", "tagged", dir, "Book", "Press=Blue Kettle"); !strings.Contains(out, "Ubik") || strings.Contains(out, "Dune") {
		t.Fatal(out)
	}
	// With the type's definition gone the field is text: set as given.
	write("Maker", "- no definition now\n")
	grove(t, "", "set", dir, "Dune", "Press", "Ace")
	if got, want := read(), "#Book\nPress: Ace\n\n- body\n"; got != want {
		t.Fatalf("set with no definition: %q, want %q", got, want)
	}
}
