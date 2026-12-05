package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Review round 2 on the tag colours (ce43406..1a1c8dd).

// Two files that are one page ("A B.md", "A%20B.md"): every write to it
// is refused, naming both, and nothing changes; tags says there is a
// clash.
func TestTwoFilesForOnePageAreRefused(t *testing.T) {
	blue := "- Supertag fields\n  supertag-template:: true\n  supertag-color:: blue\n\t- Status:\n\t\t- type: choice\n\t\t- options: Draft, Done\n"
	teal := strings.Replace(blue, "blue", "teal", 1)
	files := map[string]string{
		"pages/A B.md":   blue,
		"pages/A%20B.md": teal,
		"pages/Notes.md": "- One #[[A B]]\n",
		"pages/Plain.md": "- p\n",
	}
	dir := graph(t, files)
	for _, args := range [][]string{
		{"tag-color", dir, "a b", "orange"},
		{"tag-icon", dir, "A B", "book"},
		{"append", dir, "A B", "more"},
		{"set", dir, "A B", "Status", "Done"},
		{"tag", dir, "Plain", "A B"},
		{"rename-option", dir, "A B", "Status", "Draft", "Writing"},
		{"tag-delete", dir, "A B"},
		{"rename", dir, "A B", "C"},
		{"delete", dir, "A B"},
	} {
		_, err := groveErr(t, args...)
		if err == nil || !strings.Contains(err.Error(), "pages/A B.md") || !strings.Contains(err.Error(), "pages/A%20B.md") {
			t.Errorf("%s: %v", args[0], err)
		}
	}
	for rel, want := range files {
		if got := file(t, dir, rel); got != want {
			t.Fatalf("%s changed: %q", rel, got)
		}
	}
	var tags []struct {
		Name  string
		Clash []string
	}
	json.Unmarshal([]byte(grove(t, "", "tags", dir)), &tags)
	if len(tags) != 1 || len(tags[0].Clash) != 2 {
		t.Fatalf("tags %+v", tags)
	}
	if _, err := groveErr(t, "read", dir, "A B"); err == nil || !strings.Contains(err.Error(), "2 files") {
		t.Fatalf("read: %v", err)
	}
}

// A name that looks like an escape is written so it reads back as itself.
func TestEscapeLikeNamesRoundTrip(t *testing.T) {
	dir := graph(t, map[string]string{"pages/Notes.md": "- x\n"})
	for _, name := range []string{"Literal%2FTag", "Literal%20Tag", "a___b"} {
		grove(t, "", "tag-color", dir, name, "blue")
		grove(t, "", "tag-color", dir, name, "orange") // the same file again
	}
	var tags []struct{ Name, Color string }
	json.Unmarshal([]byte(grove(t, "", "tags", dir)), &tags)
	got := map[string]string{}
	for _, tg := range tags {
		got[tg.Name] = tg.Color
	}
	for _, name := range []string{"Literal%2FTag", "Literal%20Tag", "a___b"} {
		if got[name] != "orange" {
			t.Fatalf("%s: %v", name, got)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "pages", "Literal%252FTag.md")); err != nil {
		t.Fatal(err)
	}
}
