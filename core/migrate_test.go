package core

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func writeTagGraph(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, text := range files {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// fileState is a file's bytes, inode and modification time.
type fileState struct {
	data string
	ino  uint64
	mod  time.Time
}

func readGraph(t *testing.T, dir string) map[string]fileState {
	t.Helper()
	out := map[string]fileState{}
	filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && !sidecar(info.Name()) {
			rel, _ := filepath.Rel(dir, path)
			data, _ := os.ReadFile(path)
			out[filepath.ToSlash(rel)] = fileState{string(data), inode(info), info.ModTime()}
		}
		return nil
	})
	return out
}

const blogDef = "- Supertag fields\n  supertag-template:: true\n\t- Status: Draft\n\t- Published:\n"

func names(moves []TagMove) string {
	var out []string
	for _, m := range moves {
		out = append(out, m.Page)
	}
	sort.Strings(out)
	return strings.Join(out, "|")
}

func TestPageTagMigration(t *testing.T) {
	post := func(title, status string) string {
		return "- " + title + " #[[Blog Post]]\n\t- Status: " + status + "\n- First paragraph.\n"
	}
	files := map[string]string{
		"pages/Blog Post.md":            blogDef,
		"pages/Idea.md":                 "- Supertag fields\n  supertag-template:: true\n\t- Mood:\n",
		"pages/Why plain text lasts.md": post("Why plain text lasts", "Draft"),
		// Case and repeated spaces, two tags, an unreferenced id, CRLF, and
		// blank lines in and after the block, which stay.
		"pages/Notes on writing.md": "- notes on   WRITING #[[Blog Post]] #idea\r\n  id:: 0000-unused\r\n\t- Status: Published\r\n\r\n\t- Published: [[2026-12-01]]\r\n  \r\n- Body\r\n",
		// The only block: converts, the tag has a definition.
		"pages/Only.md": "- Only #[[Blog Post]]\n\t- Status: Draft",
		// Left alone, each for its reason.
		"pages/Referenced.md":     "- Referenced #[[Blog Post]]\n  id:: 6566b2a0-0000-4000-8000-000000000001\n\t- Status: Draft\n",
		"pages/Linker.md":         "- see ((6566b2a0-0000-4000-8000-000000000001))\n",
		"pages/Raw ref.md":        "- Raw ref #[[Blog Post]]\n  id:: 6566b2a0-0000-4000-8000-000000000002\n- other\nprose naming ((6566b2a0-0000-4000-8000-000000000002)) unindented\n",
		"pages/Padded id.md":      "- Padded id #[[Blog Post]]\n  id:: 6566b2a0-0000-4000-8000-000000000003  \n",
		"pages/Two ids.md":        "- Two ids #[[Blog Post]]\n  id:: 6566b2a0-0000-4000-8000-000000000004\n  id:: 6566b2a0-0000-4000-8000-000000000005\n",
		"pages/Id linker.md":      "- ((6566b2a0-0000-4000-8000-000000000003)) ((6566b2a0-0000-4000-8000-000000000004))\n",
		"pages/Other title.md":    post("Not the title", "Draft"),
		"pages/Prose under.md":    "- Prose under #[[Blog Post]]\n\t- Status: Draft\n\t- Remember the milk\n",
		"pages/Unknown.md":        "- Unknown #[[Blog Post]]\n\t- Mood: happy\n",
		"pages/Deep.md":           "- Deep #[[Blog Post]]\n\t- Status: Draft\n\t\t- more\n",
		"pages/Intro.md":          "An intro.\n\n- Intro #[[Blog Post]]\n\t- Status: Draft\n",
		"pages/Property.md":       "title:: Property\n- Property #[[Blog Post]]\n\t- Status: Draft\n",
		"pages/TODO Plan.md":      "- TODO Plan #[[Blog Post]]\n",
		"pages/Middle.md":         "- Middle #[[Blog Post]] words\n",
		"pages/Leading.md":        "- #[[Blog Post]] Leading\n",
		"pages/Undefined.md":      "- Undefined #nodefinition\n",
		"pages/Comma.md":          "- Comma #[[Blog Post]],\n",
		"pages/`a b`.md":          "- `a #Tag b`\n",
		"pages/Fenced.md":         "- Fenced\n  ```\n  #[[Blog Post]]\n  ```\n",
		"pages/Untagged.md":       "- Untagged\n\t- Status: Draft\n",
		"journals/2026_12_03.md":  "- Dec 3rd, 2026 #[[Blog Post]]\n\t- Status: Draft\n",
		"pages/Bad field name.md": "- Bad field name #[[Weird]]\n\t- - List: abc\n",
		"pages/Weird.md":          "- Supertag fields\n  supertag-template:: true\n  - - List: default\n",
	}
	dir := writeTagGraph(t, files)
	before := readGraph(t, dir)

	plan, err := PlanPageTags(dir)
	if err != nil {
		t.Fatal(err)
	}
	for rel, st := range readGraph(t, dir) {
		if before[rel] != st {
			t.Fatalf("the plan touched %s", rel)
		}
	}
	if got := names(plan.Convert); got != "Notes on writing|Only|Why plain text lasts" {
		t.Fatalf("convert %q", got)
	}
	reasons := map[string]string{}
	for _, s := range plan.Skip {
		reasons[s.Page] = s.Reason
	}
	for page, want := range map[string]string{
		"Referenced":     "other text names its first block's id",
		"Raw ref":        "other text names its first block's id",
		"Padded id":      "its first block's id is unusual (more than one, or spaced)",
		"Two ids":        "its first block's id is unusual (more than one, or spaced)",
		"Other title":    "its first block's text is not the page's name",
		"Prose under":    `"Remember the milk" under its first block is not a field`,
		"Unknown":        `no tag of its first block defines the field "Mood"`,
		"Deep":           `the field "Status" has more under it`,
		"Intro":          "it has properties or text above its first block",
		"Property":       "it has properties or text above its first block",
		"TODO Plan":      "its first block is a task",
		"Middle":         "a tag is inside its first block's text, not after it",
		"Leading":        "a tag is inside its first block's text, not after it",
		"Comma":          "a tag is inside its first block's text, not after it",
		"Undefined":      "#nodefinition has no definition (a tag page with fields)",
		"Dec 3rd, 2026":  "journal days stay as they are",
		"Bad field name": `"- List: abc" under its first block is not a field`,
	} {
		if reasons[page] != want {
			t.Errorf("%s: reason %q, want %q", page, reasons[page], want)
		}
	}
	if len(plan.Skip) != 17 { // not "`a b`", "Fenced" or "Untagged": their tags are code, or none
		t.Errorf("skips %+v", plan.Skip)
	}

	now := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	res, err := ApplyPageTags(dir, plan, now)
	if err != nil || res.Err() != nil {
		t.Fatal(err, res.Err())
	}
	if names(res.Converted) != names(plan.Convert) || len(res.Skipped)+len(res.Failed)+len(res.Untouched) != 0 {
		t.Fatalf("result %+v", res)
	}
	got := readGraph(t, dir)
	for rel, want := range map[string]string{
		"pages/Why plain text lasts.md": "#[[Blog Post]]\nStatus: Draft\n\n- First paragraph.\n",
		"pages/Notes on writing.md":     "#[[Blog Post]] #idea\r\nStatus: Published\r\nPublished: [[2026-12-01]]\r\n\r\n  \r\n- Body\r\n",
		"pages/Only.md":                 "#[[Blog Post]]\nStatus: Draft",
	} {
		if got[rel].data != want {
			t.Errorf("%s:\n%q\nwant\n%q", rel, got[rel].data, want)
		}
	}
	for _, m := range res.Converted {
		if m.Backup == "" || got[m.Backup].data != files[m.File] {
			t.Fatalf("%s: backup %q holds %q", m.Page, m.Backup, got[m.Backup].data)
		}
	}
	for rel, st := range before {
		if rel != "pages/Why plain text lasts.md" && rel != "pages/Notes on writing.md" && rel != "pages/Only.md" && got[rel] != st {
			t.Fatalf("%s changed:\n%q", rel, got[rel].data)
		}
	}
	doc := ParseBytes([]byte(got["pages/Notes on writing.md"].data))
	defs := func(tag string) []Field { return TemplateFields(tag, ParseBytes([]byte(blogDef))) }
	if h := ReadHeader(doc, defs); len(h.Tags) != 2 || h.Tags[0] != "Blog Post" || len(h.Fields) != 2 {
		t.Fatalf("header %+v", h)
	}

	// A second run changes nothing: no file is even rewritten.
	settled := readGraph(t, dir)
	plan2, _ := PlanPageTags(dir)
	res2, err := ApplyPageTags(dir, plan2, now.Add(time.Minute))
	if err != nil || len(plan2.Convert) != 0 || len(res2.Converted) != 0 {
		t.Fatalf("second run %+v %+v", plan2.Convert, res2)
	}
	for rel, st := range readGraph(t, dir) {
		if settled[rel] != st {
			t.Fatalf("second run touched %s", rel)
		}
	}
}

// Apply converts exactly the pages the preview listed, as they were then:
// a page that changed since, or appeared since, is not converted.
func TestApplyConvertsOnlyWhatWasPreviewed(t *testing.T) {
	post := func(title string) string { return "- " + title + " #[[Blog Post]]\n\t- Status: Draft\n- Body\n" }
	dir := writeTagGraph(t, map[string]string{
		"pages/Blog Post.md": blogDef,
		"pages/A.md":         post("A"),
		"pages/B.md":         post("B"),
	})
	plan, _ := PlanPageTags(dir)
	if names(plan.Convert) != "A|B" {
		t.Fatalf("plan %q", names(plan.Convert))
	}
	os.WriteFile(filepath.Join(dir, "pages", "B.md"), []byte("- B #[[Blog Post]]\n\t- Status: Published\n- Body\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "pages", "Surprise.md"), []byte(post("Surprise")), 0o644)
	res, err := ApplyPageTags(dir, plan, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if names(res.Converted) != "A" || len(res.Skipped) != 1 || res.Skipped[0].Page != "B" || res.Skipped[0].Reason != "it changed since the preview" {
		t.Fatalf("result %+v", res)
	}
	for _, rel := range []string{"pages/B.md", "pages/Surprise.md"} {
		if data, _ := os.ReadFile(filepath.Join(dir, rel)); !strings.HasPrefix(string(data), "- ") {
			t.Fatalf("%s converted: %q", rel, data)
		}
	}
}

// A page that can't be written stops the conversion, and the result still
// says which pages were converted (with their backups), which failed and
// which were not tried.
func TestApplyReportsWhatItDidWhenItStops(t *testing.T) {
	post := func(title string) string { return "- " + title + " #[[Blog Post]]\n\t- Status: Draft\n- Body\n" }
	dir := writeTagGraph(t, map[string]string{
		"pages/Blog Post.md": blogDef,
		"pages/A.md":         post("A"),
		"pages/B.md":         post("B"),
		"pages/C.md":         post("C"),
	})
	plan, _ := PlanPageTags(dir)
	bak := filepath.Join(dir, "grove", "bak", "pages", "B")
	os.MkdirAll(filepath.Dir(bak), 0o755)
	os.WriteFile(bak, []byte("in the way"), 0o644) // B's backup folder can't be made
	res, err := ApplyPageTags(dir, plan, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if names(res.Converted) != "A" || res.Converted[0].Backup == "" || len(res.Failed) != 1 || res.Failed[0].Page != "B" ||
		names(res.Untouched) != "C" || res.Err() == nil {
		t.Fatalf("result %+v", res)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "pages", "B.md")); string(data) != post("B") {
		t.Fatalf("B changed: %q", data)
	}
}

// The plan only names files: apply makes each conversion again from the
// file and converts it only if it is one, and the one the plan describes.
// A forged plan converts nothing.
func TestApplyRefusesAForgedPlan(t *testing.T) {
	const plain = "- Irreplaceable untagged text\n"
	post := "- A #[[Blog Post]]\n\t- Status: Draft\n- Body\n"
	dir := writeTagGraph(t, map[string]string{"pages/Blog Post.md": blogDef, "pages/Plain.md": plain, "pages/A.md": post})
	real, _ := PlanPageTags(dir)
	good := real.Convert[0]
	forged := []TagMove{
		{Page: "Plain", File: "pages/Plain.md", SHA256: sum([]byte(plain)), Tags: []string{}, Fields: []Field{}},
		{File: "pages/Plain.md", SHA256: sum([]byte(plain))},
		{Page: "A", File: "pages/A.md", SHA256: good.SHA256, Tags: []string{"Other"}, Fields: good.Fields},
		{Page: "A", File: "pages/A.md", SHA256: good.SHA256, Tags: good.Tags, Fields: []Field{{Name: "Status", Value: "Published"}}},
		{Page: "", File: "pages/A.md", SHA256: good.SHA256, Tags: good.Tags, Fields: good.Fields},
		{},
	}
	// The title block changed since the preview, and the digest in the
	// plan was made to match: what it removes is not what was agreed to.
	retitled := "- a #[[Blog Post]]\n\t- Status: Draft\n- Body\n"
	os.WriteFile(filepath.Join(dir, "pages", "A.md"), []byte(retitled), 0o644)
	m := good
	m.SHA256 = sum([]byte(retitled))
	res, _ := ApplyPageTags(dir, &TagPlan{Convert: []TagMove{m}}, time.Now())
	if len(res.Converted) != 0 {
		t.Fatalf("converted a changed title block: %+v", res)
	}
	os.WriteFile(filepath.Join(dir, "pages", "A.md"), []byte(post), 0o644)
	for i, m := range forged {
		res, err := ApplyPageTags(dir, &TagPlan{Convert: []TagMove{m}}, time.Now())
		if err != nil || len(res.Converted) != 0 || len(res.Skipped) != 1 {
			t.Fatalf("forged %d %+v: %+v %v", i, m, res, err)
		}
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "pages", "Plain.md")); string(data) != plain {
		t.Fatalf("Plain changed: %q", data)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "pages", "A.md")); string(data) != post {
		t.Fatalf("A changed: %q", data)
	}
	if _, err := os.Stat(filepath.Join(dir, "grove", "bak")); err == nil {
		t.Fatal("a forged plan made backups")
	}
}

// A page backed up but not replaced reports its backup.
func TestApplyReportsTheBackupOfAFailedPage(t *testing.T) {
	dir := writeTagGraph(t, map[string]string{"pages/Blog Post.md": blogDef, "pages/A.md": "- A #[[Blog Post]]\n\t- Status: Draft\n"})
	plan, _ := PlanPageTags(dir)
	pages := filepath.Join(dir, "pages")
	os.Chmod(pages, 0o555)
	defer os.Chmod(pages, 0o755)
	res, _ := ApplyPageTags(dir, plan, time.Now())
	if len(res.Failed) != 1 || res.Failed[0].Backup == "" {
		t.Fatalf("result %+v", res)
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(res.Failed[0].Backup))); err != nil {
		t.Fatal(err)
	}
}

func TestTrailingTags(t *testing.T) {
	for line, want := range map[string]string{
		"Why plain text lasts #[[Blog Post]]": "Why plain text lasts|Blog Post",
		"Title #idea   #a/b  ":                "Title|idea,a/b",
		"Issue#42":                            "Issue#42|",
		"#[[Blog Post]] Title":                "#[[Blog Post]] Title|",
		"Title #[[Blog Post]],":               "Title #[[Blog Post]],|",
	} {
		title, tags := trailingTags(line)
		if got := title + "|" + strings.Join(tags, ","); got != want {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
	}
}
