package core

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const postDef = "- Supertag fields\n  supertag-template:: true\n  supertag-icon:: book-open\n\t- Status: Draft\n\t\t- type: choice\n\t\t- options: Draft, Done\n\t- Words:\n"

func deleteGraph(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, s := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func fileAt(t *testing.T, dir, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		return "<none>"
	}
	return string(b)
}

var when = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

func deleteFixture() map[string]string {
	return map[string]string{
		"pages/Post.md":  postDef,
		"pages/Essay.md": "#Post #idea\nStatus: Done\nWords: 300\n\n- The essay\n",
		"pages/Solo.md":  "#[[Post]]\nStatus: Draft\n\n- solo\n",
		"journals/2026_12_01.md": "- Ship it #Post\r\n\t- Status: Draft\n\t- Note: kept\n" +
			"- `#Post` in code and #Postman stay\n- ```\n  #Post\n  ```\n- #Post | Status = Draft\n",
	}
}

// Tags come off page headers and blocks; the field lines stay as text;
// the definition-only page goes to grove/.recycle (and grove/bak).
func TestDeleteTagKeepsFieldsAsText(t *testing.T) {
	dir := deleteGraph(t, deleteFixture())
	res, err := DeleteTag(dir, "post", false, false, when)
	if err != nil {
		t.Fatal(err)
	}
	if res.Pages != 2 || res.Blocks != 1 || res.Fields != 0 || !res.Definition || !strings.HasPrefix(res.Recycled, RecycleDir+"/") {
		t.Fatalf("%+v", res)
	}
	for rel, want := range map[string]string{
		"pages/Essay.md":         "#idea\nStatus: Done\nWords: 300\n\n- The essay\n",
		"pages/Solo.md":          "Status: Draft\n\n- solo\n",
		"journals/2026_12_01.md": "- Ship it\r\n\t- Status: Draft\n\t- Note: kept\n- `#Post` in code and #Postman stay\n- ```\n  #Post\n  ```\n- #Post | Status = Draft\n",
		"pages/Post.md":          "<none>",
	} {
		if got := fileAt(t, dir, rel); got != want {
			t.Fatalf("%s: %q\nwant %q", rel, got, want)
		}
	}
	if fileAt(t, dir, res.Recycled) != postDef {
		t.Fatal("the recycled page is not the definition")
	}
	n := 0
	filepath.WalkDir(filepath.Join(dir, "grove", "bak"), func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n++
		}
		return nil
	})
	if n != len(res.Written) {
		t.Fatalf("%d backups for %d files", n, len(res.Written))
	}
}

// With fields: the lines of fields only the tag defined go too.
func TestDeleteTagRemovesItsFields(t *testing.T) {
	files := deleteFixture()
	files["pages/idea.md"] = "- Supertag fields\n  supertag-template:: true\n\t- Words:\n"
	dir := deleteGraph(t, files)
	res, err := DeleteTag(dir, "Post", true, false, when)
	if err != nil {
		t.Fatal(err)
	}
	// Essay: Words is #idea's too, so it stays; Status goes.
	if got := fileAt(t, dir, "pages/Essay.md"); got != "#idea\nWords: 300\n\n- The essay\n" {
		t.Fatalf("essay %q", got)
	}
	if got := fileAt(t, dir, "journals/2026_12_01.md"); !strings.HasPrefix(got, "- Ship it\r\n\t- Note: kept\n") {
		t.Fatalf("journal %q", got)
	}
	if res.Fields != 3 {
		t.Fatalf("%d fields", res.Fields)
	}
}

// A tag page with more than the definition keeps the rest.
func TestDeleteTagKeepsAPageWithMore(t *testing.T) {
	files := deleteFixture()
	files["pages/Post.md"] = "- About posts\n" + postDef + "- See #Post\n"
	dir := deleteGraph(t, files)
	res, err := DeleteTag(dir, "Post", false, false, when)
	if err != nil {
		t.Fatal(err)
	}
	if got := fileAt(t, dir, "pages/Post.md"); got != "- About posts\n- See\n" || res.Recycled != "" {
		t.Fatalf("page %q %+v", got, res)
	}
}

// A plain tag, with no page: its uses go.
func TestDeleteAPlainTag(t *testing.T) {
	dir := deleteGraph(t, map[string]string{"pages/A.md": "- one #loose two\n- #loose\n"})
	res, err := DeleteTag(dir, "loose", false, false, when)
	if err != nil || res.Blocks != 2 || res.Definition {
		t.Fatalf("%+v %v", res, err)
	}
	if got := fileAt(t, dir, "pages/A.md"); got != "- one two\n- \n" {
		t.Fatalf("%q", got)
	}
}

// A file changed after it was planned: it is skipped and left as it is,
// the other notes are written, and the definition stays (not every note
// lost the tag); it says what was and was not written.
func TestDeleteTagSkipsAChangedFile(t *testing.T) {
	dir := deleteGraph(t, deleteFixture())
	plan, _ := DeleteTag(dir, "Post", false, true, when)
	second := plan.Written[1].File
	beforeDeleteWrite = func(rel string) {
		if rel == second {
			os.WriteFile(filepath.Join(dir, filepath.FromSlash(rel)), []byte("changed\n"), 0o644)
		}
	}
	defer func() { beforeDeleteWrite = nil }()
	res, err := DeleteTag(dir, "Post", false, false, when)
	if err == nil || len(res.Written) != len(plan.Written)-2 || res.NotWritten[0].File != second || res.NotWritten[0].Error == "" {
		t.Fatalf("%+v %v", res, err)
	}
	if last := res.NotWritten[len(res.NotWritten)-1]; last.File != "pages/Post.md" || !last.Definition {
		t.Fatalf("not written %+v", res.NotWritten)
	}
	if fileAt(t, dir, second) != "changed\n" || fileAt(t, dir, "pages/Post.md") != postDef {
		t.Fatal("wrote over the change, or deleted the definition")
	}
}

// A dry run reports what the run does, and writes nothing.
func TestDeleteTagDryRunIsTheRun(t *testing.T) {
	a := deleteGraph(t, deleteFixture())
	b := deleteGraph(t, deleteFixture())
	dry, err := DeleteTag(a, "Post", true, true, when)
	if err != nil {
		t.Fatal(err)
	}
	for rel, s := range deleteFixture() {
		if fileAt(t, a, rel) != s {
			t.Fatalf("the dry run wrote %s", rel)
		}
	}
	real, err := DeleteTag(b, "Post", true, false, when)
	if err != nil {
		t.Fatal(err)
	}
	dry.DryRun, dry.Recycled, real.Recycled = false, "", ""
	if !reflect.DeepEqual(dry, real) {
		t.Fatalf("dry %+v\nreal %+v", dry, real)
	}
}

// Another tag's relation to the deleted tag takes any page from then on:
// its tag and reverse lines go, its other lines and other relations stay.
func TestDeleteTagFreesRelationsToIt(t *testing.T) {
	files := deleteFixture()
	files["pages/Company.md"] = "- Supertag fields\n  supertag-template:: true\n" +
		"\t- Posts:\n\t\t- type: relation\n\t\t- relation-tag: post\n\t\t- relation-limit: one\n\t\t- relation-reverse: Firm\n" +
		"\t- Staff:\n\t\t- type: relation\n\t\t- relation-tag: Person\n"
	dir := deleteGraph(t, files)
	res, err := DeleteTag(dir, "Post", false, false, when)
	if err != nil {
		t.Fatal(err)
	}
	want := "- Supertag fields\n  supertag-template:: true\n" +
		"\t- Posts:\n\t\t- type: relation\n\t\t- relation-limit: one\n" +
		"\t- Staff:\n\t\t- type: relation\n\t\t- relation-tag: Person\n"
	if got := fileAt(t, dir, "pages/Company.md"); got != want {
		t.Fatalf("company %q", got)
	}
	if res.Relations != 1 {
		t.Fatalf("%d relations", res.Relations)
	}
}

// A relation with two tag lines is not guessed at: the delete refuses
// and writes nothing.
func TestDeleteTagRefusesARelationWithTwoTagLines(t *testing.T) {
	files := deleteFixture()
	company := "- Supertag fields\n  supertag-template:: true\n\t- Posts:\n\t\t- type: relation\n\t\t- relation-tag: Other\n\t\t- relation-tag: Post\n"
	files["pages/Company.md"] = company
	dir := deleteGraph(t, files)
	if _, err := DeleteTag(dir, "Post", false, false, when); err == nil || !strings.Contains(err.Error(), "two") {
		t.Fatalf("err %v", err)
	}
	if got := fileAt(t, dir, "pages/Company.md"); got != company {
		t.Fatalf("company %q", got)
	}
}

// Action Item is never deleted, by any way in: nothing is written.
func TestDeleteTagRefusesActionItem(t *testing.T) {
	files := deleteFixture()
	files["pages/Calls.md"] = "- call #[[Action Item]]\n"
	dir := deleteGraph(t, files)
	os.WriteFile(filepath.Join(dir, "pages", "Action%20Item.md"), []byte("- Supertag fields\n  supertag-template:: true\n"), 0o644)
	for _, name := range []string{"action item", "Action%20Item"} {
		for _, dry := range []bool{true, false} {
			if _, err := DeleteTag(dir, name, false, dry, when); err == nil {
				t.Fatalf("%s dry %v: deleted", name, dry)
			}
		}
	}
	if got := fileAt(t, dir, "pages/Calls.md"); got != "- call #[[Action Item]]\n" {
		t.Fatalf("calls %q", got)
	}
}
