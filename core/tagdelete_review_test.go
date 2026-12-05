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
	if left := g.Tagged("Post"); len(left) != 0 { // a default is no use (R2.4)
		t.Fatalf("uses left: %+v", left)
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

// R2.4: only supertag-template:: true marks a definition; what is under
// one is never a use of a tag: not in the index, its counts, nor for
// deletion. Under a false marker, a tag is a use like any other.
func TestOnlyATrueTemplateHidesItsDescendants(t *testing.T) {
	other := "- Supertag fields\n  supertag-template:: true\n\t- Label: #Post\n"
	dir := deleteGraph(t, map[string]string{
		"pages/Post.md":  statusDef,
		"pages/A.md":     "- ordinary parent\n  supertag-template:: false\n\t- live note #Post\n",
		"pages/Other.md": other,
	})
	g, _ := LoadGraph(dir)
	if got := g.Tagged("Post"); len(got) != 1 || got[0].File != "pages/A.md" {
		t.Fatalf("tagged %+v", got)
	}
	for _, info := range g.Tags() {
		if info.Name == "Post" && info.Blocks != 1 {
			t.Fatalf("counted %+v", info)
		}
	}
	res, err := DeleteTag(dir, "Post", false, false, when)
	if err != nil || res.Blocks != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if got := fileAt(t, dir, "pages/A.md"); got != "- ordinary parent\n  supertag-template:: false\n\t- live note\n" {
		t.Fatalf("%q", got)
	}
	if fileAt(t, dir, "pages/Other.md") != other {
		t.Fatal("a default changed")
	}
}

// R2.8: taking a tag off a property value leaves the value's other
// spaces as they were.
func TestDeleteTagKeepsAValuesSpaces(t *testing.T) {
	dir := deleteGraph(t, map[string]string{"pages/A.md": "- A\n  label:: prefix #Post   \n"})
	if _, err := DeleteTag(dir, "Post", false, false, when); err != nil {
		t.Fatal(err)
	}
	if got := fileAt(t, dir, "pages/A.md"); got != "- A\n  label:: prefix   \n" {
		t.Fatalf("%q", got)
	}
}

// R2.5: a dry run checks each file's own backup folder: one blocked
// fails the dry run, as it would stop the run.
func TestDeleteTagDryRunChecksEachFilesBackupFolder(t *testing.T) {
	dir := deleteGraph(t, map[string]string{"pages/A.md": "- A #Post\n", "grove/bak/pages/A": "a file"})
	if res, err := DeleteTag(dir, "Post", false, true, when); err == nil {
		t.Fatalf("the dry run promised %+v", res)
	}
}

// R2.5: migrate-tags' preview lists a page whose backup folder is
// blocked as skipped, with why: its plan converts only what can be kept.
func TestPageTagsPreviewSkipsAPageItCannotKeep(t *testing.T) {
	dir := deleteGraph(t, map[string]string{
		"pages/Post.md":         statusDef,
		"pages/Essay.md":        "- Essay #Post\n\t- Status: Draft\n",
		"grove/bak/pages/Essay": "a file",
	})
	plan, err := PlanPageTags(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Convert) != 0 || len(plan.Skip) != 1 || !strings.Contains(plan.Skip[0].Reason, "not a folder") {
		t.Fatalf("%+v", plan)
	}
}

// R3.3: a page header's tags are the page's, whatever its properties
// say; of two template markers on a block the first counts, for the
// definition lookup and the index alike.
func TestTheTemplateRuleIsOneRule(t *testing.T) {
	dir := deleteGraph(t, map[string]string{
		"pages/Post.md": statusDef,
		"pages/A.md":    "supertag-template:: true\n\n#Post\n\n- ordinary body\n",
		"pages/Keep.md": "- Supertag fields\n  supertag-template:: false\n  supertag-template:: true\n\t- Label: #Keep\n",
	})
	g, _ := LoadGraph(dir)
	if got := g.Tagged("Post"); len(got) != 1 || got[0].Kind != "page" || got[0].File != "pages/A.md" {
		t.Fatalf("tagged %+v", got)
	}
	posts := 0
	for _, info := range g.Tags() {
		if info.Name == "Post" {
			posts = info.Pages
		}
	}
	if posts != 1 {
		t.Fatalf("tags: %d pages", posts)
	}
	if def := TemplateBlock(ParseBytes([]byte(fileAt(t, dir, "pages/Keep.md")))); def != nil {
		t.Fatal("a false first marker read as a definition")
	}
	if got := g.Tagged("Keep"); len(got) != 1 {
		t.Fatalf("Keep %+v", got)
	}
	plan, err := DeleteTag(dir, "Keep", false, true, when)
	if err != nil || plan.Blocks != 1 {
		t.Fatalf("%+v %v", plan, err)
	}
}

// R2.8: a value that was only the tag (spaces and all) is left empty:
// the property stays as "label:: ".
func TestDeleteTagLeavesAnEmptyValue(t *testing.T) {
	dir := deleteGraph(t, map[string]string{"pages/A.md": "- A\n  label:: #Post   \n  next:: kept\n"})
	if _, err := DeleteTag(dir, "Post", false, false, when); err != nil {
		t.Fatal(err)
	}
	if got := fileAt(t, dir, "pages/A.md"); got != "- A\n  label:: \n  next:: kept\n" {
		t.Fatalf("%q", got)
	}
	doc := ParseBytes([]byte(fileAt(t, dir, "pages/A.md")))
	if p := doc.Blocks[0].Properties; len(p) != 2 || p[0] != [2]string{"label", ""} {
		t.Fatalf("%q", p)
	}
}
