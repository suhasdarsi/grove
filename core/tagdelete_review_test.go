package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Review findings B10–B13 on tag deletion.

const statusDef = "- Supertag fields\n  supertag-template:: true\n\t- Status:\n"

// B10: what deletion takes off is what the index counts as a use: a
// property's value, every copy on a header line; never another
// definition's defaults.
func TestDeleteTagTakesEveryUseTheIndexCounts(t *testing.T) {
	other := "- Supertag fields\n  supertag-template:: true\n\t- Label: #Post\n"
	dir := deleteGraph(t, map[string]string{
		"pages/Post.md":  statusDef,
		"pages/A.md":     "- body\n  label:: #Post\n",
		"pages/B.md":     "#Post #Post #Other\n\n- b\n",
		"pages/Other.md": other,
	})
	res, err := DeleteTag(dir, "Post", false, false, when)
	if err != nil {
		t.Fatal(err)
	}
	if got := fileAt(t, dir, "pages/A.md"); strings.Contains(got, "#Post") {
		t.Fatalf("A %q", got)
	}
	if got := fileAt(t, dir, "pages/B.md"); got != "#Other\n\n- b\n" {
		t.Fatalf("B %q", got)
	}
	if got := fileAt(t, dir, "pages/Other.md"); got != other {
		t.Fatalf("another definition changed: %q", got)
	}
	if res.Pages != 1 || res.Blocks != 1 {
		t.Fatalf("%+v", res)
	}
	g, _ := LoadGraph(dir)
	if left := g.Tagged("Post"); len(left) != 1 || left[0].File != "pages/Other.md" {
		t.Fatalf("uses left besides the other tag's default: %+v", left)
	}
}

// B11: removing fields takes the field's own line only: prose and
// properties under it stay; a block that would be left odd stays whole.
func TestDeleteTagRemovesOnlyTheFieldLine(t *testing.T) {
	dir := deleteGraph(t, map[string]string{
		"pages/Post.md": statusDef,
		"pages/A.md":    "- note #Post\n\t- Status: Draft\n\t  Keep this prose\n\t  id:: keep-me\n",
		"pages/B.md":    "- other #Post\n\t- Status: Done\n\t  id:: only-this\n",
	})
	res, err := DeleteTag(dir, "Post", true, false, when)
	if err != nil {
		t.Fatal(err)
	}
	if got := fileAt(t, dir, "pages/A.md"); got != "- note\n\t- Keep this prose\n\t  id:: keep-me\n" {
		t.Fatalf("A %q", got)
	}
	if got := fileAt(t, dir, "pages/B.md"); got != "- other\n\t- Status: Done\n\t  id:: only-this\n" {
		t.Fatalf("B %q", got)
	}
	if res.Fields != 1 || res.FieldsKept != 1 {
		t.Fatalf("%+v", res)
	}
}

// B12: a definition page with prose anywhere besides the definition is
// not recycled; prose held inside the definition refuses the deletion;
// a page that gains prose after its backup is not recycled either.
func TestDeleteTagKeepsADefinitionPageWithProse(t *testing.T) {
	dir := deleteGraph(t, map[string]string{
		"pages/Post.md": "- intro\n Some prose\n" + statusDef,
		"pages/A.md":    "- a #Post\n",
	})
	res, err := DeleteTag(dir, "Post", false, false, when)
	if err != nil || res.Recycled != "" {
		t.Fatalf("%+v %v", res, err)
	}
	if got := fileAt(t, dir, "pages/Post.md"); got != "- intro\n Some prose\n" {
		t.Fatalf("%q", got)
	}

	dir = deleteGraph(t, map[string]string{"pages/Post.md": statusDef + "Some prose\n", "pages/A.md": "- a #Post\n"})
	if res, err := DeleteTag(dir, "Post", false, true, when); err == nil {
		t.Fatalf("prose inside the definition: %+v", res)
	}
	if fileAt(t, dir, "pages/Post.md") != statusDef+"Some prose\n" || fileAt(t, dir, "pages/A.md") != "- a #Post\n" {
		t.Fatal("a refused deletion wrote")
	}

	dir = deleteGraph(t, map[string]string{"pages/Post.md": statusDef, "pages/A.md": "- a #Post\n"})
	beforeDeleteWrite = func(rel string) {
		if rel == "pages/Post.md" {
			afterBackup = func() {
				afterBackup = nil
				os.WriteFile(filepath.Join(dir, "pages", "Post.md"), []byte(statusDef+"- added\n"), 0o644)
			}
		}
	}
	defer func() { beforeDeleteWrite, afterBackup = nil, nil }()
	res, err = DeleteTag(dir, "Post", false, false, when)
	if err == nil || res.Recycled != "" {
		t.Fatalf("%+v %v", res, err)
	}
	if got := fileAt(t, dir, "pages/Post.md"); got != statusDef+"- added\n" {
		t.Fatalf("%q", got)
	}
}

// B13: a dry run checks what the run needs: no grove/bak to keep files.
func TestDeleteTagDryRunChecksTheBackups(t *testing.T) {
	dir := deleteGraph(t, map[string]string{"pages/Post.md": statusDef, "pages/A.md": "- a #Post\n", "grove/bak": "a file"})
	if _, err := DeleteTag(dir, "Post", false, true, when); err == nil {
		t.Fatal("the dry run said yes to a run that cannot keep its backups")
	}
}
