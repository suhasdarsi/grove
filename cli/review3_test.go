package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Review round 3 on the tag colours (1a1c8dd..c93ec39).

// A write that reads a tag's fields refuses when that tag's definition
// is two files: the reviewer's State field, Plain in one, Encoded in the
// other. Reading the name refuses too, naming both files to open.
func TestAFieldOfATwoFileTagIsNotWritten(t *testing.T) {
	def := func(option string) string {
		return "- Supertag fields\n  supertag-template:: true\n\t- State:\n\t\t- type: choice\n\t\t- options: " + option + "\n"
	}
	files := map[string]string{
		"pages/A B.md":   def("Plain"),
		"pages/A%20B.md": def("Encoded"),
		"pages/Use.md":   "#[[A B]]\n\n- body\n",
		"pages/Plain.md": "- Title #[[A B]]\n\t- State: Plain\n",
		"pages/Other.md": "- Supertag fields\n  supertag-template:: true\n\t- Kind:\n\t\t- type: choice\n\t\t- options: X, Y\n",
		"pages/Both.md":  "- n #[[A B]] #Other\n\t- Kind: X\n",
	}
	dir := graph(t, files)
	for _, args := range [][]string{
		{"set", dir, "Use", "State", "Encoded"},
		{"set", dir, "Use", "State", "Plain"},
		{"tag", dir, "Plain", "A B"},
		{"untag", dir, "Use", "A B"},
		{"rename-option", dir, "Other", "Kind", "X", "Z"}, // Both.md reads A B's fields too
		{"tag-delete", dir, "Other", "--remove-fields"},
	} {
		out, err := groveErr(t, args...)
		if err != nil {
			out += err.Error() // rename-option says which note was not written, and why
		}
		if err == nil || !strings.Contains(out, "pages/A B.md") || !strings.Contains(out, "pages/A%20B.md") {
			t.Errorf("%v: %v", args[:1], err)
		}
	}
	for rel, want := range files {
		if got := file(t, dir, rel); got != want {
			t.Errorf("%s changed: %q", rel, got)
		}
	}
	_, err := groveErr(t, "read", dir, "A B")
	if err == nil || !strings.Contains(err.Error(), "pages/A B.md") || !strings.Contains(err.Error(), "pages/A%20B.md") {
		t.Fatalf("read: %v", err)
	}
}

// A file Grove 0.16 wrote under a literal-percent name is found by that
// name: read reads it, append goes to it, and no second file is made.
func TestAnOldLiteralPercentNameFindsItsFile(t *testing.T) {
	dir := graph(t, map[string]string{
		"pages/Release%20Notes.md": "- original content\n",
		"pages/Index.md":           "- see [[Release%20Notes]]\n",
	})
	if got := grove(t, "", "read", dir, "Release%20Notes"); got != "- original content\n" {
		t.Fatalf("read %q", got)
	}
	out := grove(t, "", "append", dir, "Release%20Notes", "new note")
	if strings.Contains(out, `"created":true`) || !strings.Contains(out, `"file":"pages/Release%20Notes.md"`) {
		t.Fatalf("append: %s", out)
	}
	if got := file(t, dir, "pages/Release%20Notes.md"); !strings.Contains(got, "original content") || !strings.Contains(got, "new note") {
		t.Fatalf("file %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "pages", "Release%2520Notes.md")); err == nil {
		t.Fatal("a second file")
	}
	// Its new name finds it too, and a page that has the literal name is
	// its own.
	if got := grove(t, "", "read", dir, "Release Notes"); !strings.Contains(got, "new note") {
		t.Fatalf("by name %q", got)
	}
}
