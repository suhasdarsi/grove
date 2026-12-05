package core

import (
	"os"
	"path/filepath"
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

func readGraph(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			rel, _ := filepath.Rel(dir, path)
			data, _ := os.ReadFile(path)
			out[filepath.ToSlash(rel)] = string(data)
		}
		return nil
	})
	return out
}

const blogDef = "- Supertag fields\n  supertag-template:: true\n\t- Status: Draft\n\t- Published:\n"

func TestPageTagMigration(t *testing.T) {
	post := func(title, status string) string {
		return "- " + title + " #[[Blog Post]]\n\t- Status: " + status + "\n- First paragraph.\n"
	}
	files := map[string]string{
		"pages/Blog Post.md":            blogDef,
		"pages/Why plain text lasts.md": post("Why plain text lasts", "Draft"),
		"pages/Notes on writing.md":     "title:: Notes on writing\n- notes on   WRITING #[[Blog Post]] #idea\n  id:: 0000-unused\n\t- Status: Published\n\t- Published: [[2026-12-01]]\n",
		// Left alone, each for its reason.
		"pages/Referenced.md":    "- Referenced #[[Blog Post]]\n  id:: 6566b2a0-0000-4000-8000-000000000001\n\t- Status: Draft\n",
		"pages/Linker.md":        "- see ((6566b2a0-0000-4000-8000-000000000001))\n",
		"pages/Other title.md":   "- Not the title #[[Blog Post]]\n\t- Status: Draft\n",
		"pages/Prose under.md":   "- Prose under #[[Blog Post]]\n\t- Status: Draft\n\t- Remember the milk\n",
		"pages/Unknown.md":       "- Unknown #[[Blog Post]]\n\t- Mood: happy\n",
		"pages/Deep.md":          "- Deep #[[Blog Post]]\n\t- Status: Draft\n\t\t- more\n",
		"pages/Intro.md":         "An intro.\n\n- Intro #[[Blog Post]]\n\t- Status: Draft\n",
		"pages/Task.md":          "- TODO Task #[[Blog Post]]\n",
		"pages/Untagged.md":      "- Untagged\n\t- Status: Draft\n",
		"journals/2026_12_01.md": "- A post idea #[[Blog Post]]\n",
	}
	dir := writeTagGraph(t, files)

	plan, err := PlanPageTags(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := readGraph(t, dir); len(got) != len(files) {
		t.Fatalf("the plan wrote files: %v", got)
	}
	var converts []string
	for _, m := range plan.Convert {
		converts = append(converts, m.Page)
	}
	if strings.Join(converts, "|") != "Notes on writing|Why plain text lasts" {
		t.Fatalf("convert %q", converts)
	}
	reasons := map[string]string{}
	for _, s := range plan.Skip {
		reasons[s.Page] = s.Reason
	}
	for page, want := range map[string]string{
		"Referenced":    "other blocks refer to its first block",
		"Other title":   "its first block's text is not the page's name",
		"Prose under":   `"Remember the milk" under its first block is not a field`,
		"Unknown":       `no tag of its first block defines the field "Mood"`,
		"Deep":          `the field "Status" has more under it`,
		"Intro":         "it has text before its first block",
		"Task":          "its first block's text is not the page's name",
		"Dec 1st, 2026": "its first block's text is not the page's name",
	} {
		if reasons[page] != want {
			t.Errorf("%s: reason %q, want %q", page, reasons[page], want)
		}
	}
	if len(plan.Skip) != 8 {
		t.Errorf("skips %+v", plan.Skip)
	}

	now := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	applied, err := ApplyPageTags(dir, now)
	if err != nil {
		t.Fatal(err)
	}
	got := readGraph(t, dir)
	if want := "#[[Blog Post]]\nStatus: Draft\n\n- First paragraph.\n"; got["pages/Why plain text lasts.md"] != want {
		t.Fatalf("converted:\n%q\nwant\n%q", got["pages/Why plain text lasts.md"], want)
	}
	if want := "title:: Notes on writing\n#[[Blog Post]] #idea\nStatus: Published\nPublished: [[2026-12-01]]\n"; got["pages/Notes on writing.md"] != want {
		t.Fatalf("converted:\n%q\nwant\n%q", got["pages/Notes on writing.md"], want)
	}
	for _, m := range applied.Convert {
		if m.Backup == "" || got[m.Backup] != files[m.File] {
			t.Fatalf("%s: backup %q holds %q", m.Page, m.Backup, got[m.Backup])
		}
	}
	for rel, text := range files {
		if rel != "pages/Why plain text lasts.md" && rel != "pages/Notes on writing.md" && got[rel] != text {
			t.Fatalf("%s changed:\n%q", rel, got[rel])
		}
	}
	// The converted pages read as tagged, with their fields.
	doc := ParseBytes([]byte(got["pages/Notes on writing.md"]))
	if h := ReadHeader(doc); len(h.Tags) != 2 || h.Tags[0] != "Blog Post" {
		t.Fatalf("header %+v", h)
	}
	if v, _ := HeaderField(doc, "Published"); v != "[[2026-12-01]]" {
		t.Fatalf("published %q", v)
	}

	// A second run changes nothing.
	again, err := ApplyPageTags(dir, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Convert) != 0 {
		t.Fatalf("second run converts %+v", again.Convert)
	}
	after := readGraph(t, dir)
	if len(after) != len(got) {
		t.Fatalf("second run wrote files")
	}
	for rel, text := range got {
		if after[rel] != text {
			t.Fatalf("second run changed %s", rel)
		}
	}
}

func TestTitleAndTags(t *testing.T) {
	for line, want := range map[string]string{
		"Why plain text lasts #[[Blog Post]]": "Why plain text lasts|Blog Post",
		"#idea   Title  #a/b":                 "Title|idea,a/b",
		"Issue#42 is not a tag":               "Issue#42 is not a tag|",
		"C# notes":                            "C# notes|",
	} {
		title, tags := titleAndTags(line)
		if got := title + "|" + strings.Join(tags, ","); got != want {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
	}
}
