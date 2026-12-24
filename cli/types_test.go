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
