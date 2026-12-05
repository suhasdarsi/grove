package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Review round 1 on the tag colours (d72099a..ce43406).

// A blank colour or icon is a mistake, not "default" or "none": refused,
// naming what is allowed, and nothing written.
func TestBlankColorOrIconIsRefused(t *testing.T) {
	src := "- Supertag fields\n  supertag-template:: true\n  supertag-icon:: book\n  supertag-color:: teal\n"
	dir := graph(t, map[string]string{"pages/Project.md": src})
	for _, c := range []struct{ cmd, arg, says string }{
		{"tag-color", "   ", "blue, teal"},
		{"tag-color", "", "default"},
		{"tag-icon", " ", "or none"},
		{"tag-icon", "", "or none"},
	} {
		_, err := groveErr(t, c.cmd, dir, "Project", c.arg)
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Fatalf("%s %q: %v", c.cmd, c.arg, err)
		}
	}
	if got := file(t, dir, "pages/Project.md"); got != src {
		t.Fatalf("written %q", got)
	}
}

// The grove command reads a file's name as the app does: %XX escapes
// decoded. "Project Work" is pages/Project%20Work.md; its colour and icon
// go there, no second file is made, and tags lists it once.
func TestCommandsFindAnEscapedPageFile(t *testing.T) {
	def := "- Supertag fields\n  supertag-template:: true\n  supertag-color:: teal\n"
	dir := graph(t, map[string]string{
		"pages/Project%20Work.md": def,
		"pages/Notes.md":          "- Test #[[Project Work]]\n",
	})
	var tags []struct{ Name, Color string }
	json.Unmarshal([]byte(grove(t, "", "tags", dir)), &tags)
	if len(tags) != 1 || tags[0].Name != "Project Work" || tags[0].Color != "teal" {
		t.Fatalf("tags %+v", tags)
	}
	grove(t, "", "tag-color", dir, "Project Work", "orange")
	grove(t, "", "tag-icon", dir, "Project Work", "book")
	grove(t, "", "append", dir, "Project Work", "a line")
	if _, err := os.Stat(filepath.Join(dir, "pages", "Project Work.md")); err == nil {
		t.Fatal("a second file was made")
	}
	got := file(t, dir, "pages/Project%20Work.md")
	if !strings.Contains(got, "supertag-color:: orange\n") || !strings.Contains(got, "supertag-icon:: book\n") || !strings.Contains(got, "a line") {
		t.Fatalf("written %q", got)
	}
	json.Unmarshal([]byte(grove(t, "", "tags", dir)), &tags)
	if len(tags) != 1 || tags[0].Color != "orange" {
		t.Fatalf("tags after %+v", tags)
	}
}
