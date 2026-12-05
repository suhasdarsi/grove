package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

// A deleted page is listed in grove/.recycle and restored where it was;
// never over a file made since.
func TestRecycledAndRestore(t *testing.T) {
	dir := graph(t, map[string]string{"pages/Old.md": "- kept\n"})
	grove(t, "", "delete", dir, "Old")
	var list []struct{ File, From string }
	json.Unmarshal([]byte(grove(t, "", "recycled", dir)), &list)
	if len(list) != 1 || list[0].From != "pages/Old.md" {
		t.Fatalf("recycled %+v", list)
	}
	grove(t, "", "write", dir, "Old", "-")
	if _, err := groveErr(t, "restore", dir, list[0].File); err == nil || !strings.Contains(err.Error(), "exists") {
		t.Fatalf("restored over a file: %v", err)
	}
	grove(t, "", "delete", dir, "Old")
	json.Unmarshal([]byte(grove(t, "", "recycled", dir)), &list)
	for _, r := range list {
		if r.File == "grove/.recycle/pages_Old.md" {
			grove(t, "", "restore", dir, r.File)
		}
	}
	if got := file(t, dir, "pages/Old.md"); got != "- kept\n" {
		t.Fatalf("restored %q", got)
	}
}

// rename-option renames in the definition and the notes.
func TestRenameOptionCommand(t *testing.T) {
	dir := graph(t, map[string]string{
		"pages/Post.md": "- Supertag fields\n  supertag-template:: true\n\t- Status: Draft\n\t\t- type: choice\n\t\t- options: Draft, Done\n",
		"pages/A.md":    "- a #Post\n\t- Status: draft\n",
	})
	out := grove(t, "", "rename-option", dir, "Post", "Status", "Draft", "Writing")
	if !strings.Contains(out, `"definition":true`) {
		t.Fatalf("%s", out)
	}
	if got := file(t, dir, "pages/A.md"); got != "- a #Post\n\t- Status: Writing\n" {
		t.Fatalf("note %q", got)
	}
	if !strings.Contains(file(t, dir, "pages/Post.md"), "options: Writing, Done") {
		t.Fatal("definition not renamed")
	}
}

// favorites lists, adds and removes.
func TestFavoritesCommand(t *testing.T) {
	dir := graph(t, map[string]string{"pages/A.md": "- a\n"})
	grove(t, "", "favorites", dir, "add", "A")
	if out := grove(t, "", "favorites", dir); !strings.Contains(out, `["A"]`) {
		t.Fatalf("%s", out)
	}
	if out := grove(t, "", "favorites", dir, "remove", "a"); !strings.Contains(out, `"favorites":[]`) {
		t.Fatalf("%s", out)
	}
}
