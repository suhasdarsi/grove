package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"grove/core"
)

const blogDef = "- Supertag fields\n  supertag-template:: true\n\t- Status: Draft\n\t- Published:\n"

// groveErr runs a command that must fail, and returns its output and error.
func groveErr(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := Run(args, &out, strings.NewReader(""))
	if err == nil {
		t.Fatalf("grove %q succeeded: %s", args, out.String())
	}
	return out.String(), err
}

func stat(t *testing.T, dir, rel string) (uint64, int64) {
	t.Helper()
	info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return info.Sys().(*syscall.Stat_t).Ino, info.ModTime().UnixNano()
}

func TestSupertagCommands(t *testing.T) {
	dir := graph(t, map[string]string{
		"pages/Blog Post.md": blogDef,
		"pages/Ideas.md":     "- A post about outliners #[[Blog Post]] #idea\n\t- Status: Draft\n- `#[[Blog Post]]` in code is not a tag\n- #[[Blog Post]] | Status = Draft\n- Mention #[[Blog Post]],\n",
		"pages/New post.md":  "- Body\n",
	})

	var tags []struct {
		Name          string
		Fields        []struct{ Name, Value string }
		Pages, Blocks int
	}
	json.Unmarshal([]byte(grove(t, "", "tags", dir)), &tags)
	if len(tags) != 2 || tags[0].Name != "Blog Post" || tags[0].Blocks != 2 || len(tags[0].Fields) != 2 || tags[0].Fields[0].Value != "Draft" || tags[1].Name != "idea" {
		t.Fatalf("tags %+v", tags)
	}

	out := grove(t, "", "tag", dir, "New post", "#[[blog post]]")
	if !strings.Contains(out, `"backup":"grove/bak/pages/New post/`) {
		t.Fatalf("tag: %s", out)
	}
	if got := file(t, dir, "pages/New post.md"); got != "#[[Blog Post]]\nStatus: Draft\nPublished:\n\n- Body\n" {
		t.Fatalf("tagged page %q", got)
	}
	grove(t, "", "set", dir, "New post", "status", "Published")
	grove(t, "", "set", dir, "New post", "Published", "[[2026-12-05]]")
	if got := file(t, dir, "pages/New post.md"); got != "#[[Blog Post]]\nStatus: Published\nPublished: [[2026-12-05]]\n\n- Body\n" {
		t.Fatalf("set %q", got)
	}
	// Writing what is there already writes nothing: same file, same time.
	ino, mod := stat(t, dir, "pages/New post.md")
	out = grove(t, "", "set", dir, "New post", "Status", "Published")
	grove(t, "", "tag", dir, "New post", "Blog Post")
	if ino2, mod2 := stat(t, dir, "pages/New post.md"); ino2 != ino || mod2 != mod || strings.Contains(out, "backup") {
		t.Fatalf("a no-op set rewrote the file: %s", out)
	}
	if _, err := groveErr(t, "set", dir, "New post", "Mood", "happy"); !strings.Contains(err.Error(), "no tag of the page defines") {
		t.Fatalf("set of an undefined field: %v", err)
	}

	var tagged []struct {
		Page, Kind, Text string
		Fields           map[string]string
	}
	json.Unmarshal([]byte(grove(t, "", "tagged", dir, "Blog Post", "Status=published")), &tagged)
	if len(tagged) != 1 || tagged[0].Page != "New post" || tagged[0].Kind != "page" {
		t.Fatalf("tagged %+v", tagged)
	}
	// The same tags the app reads: "#[[Blog Post]]," is a tag, code is not.
	json.Unmarshal([]byte(grove(t, "", "tagged", dir, "Blog Post")), &tagged)
	if len(tagged) != 3 || tagged[0].Text != "A post about outliners #[[Blog Post]] #idea" || tagged[1].Text != "Mention #[[Blog Post]]," || tagged[2].Page != "New post" {
		t.Fatalf("tagged all %+v", tagged)
	}

	grove(t, "", "untag", dir, "New post", "Blog Post")
	if got := file(t, dir, "pages/New post.md"); got != "Status: Published\nPublished: [[2026-12-05]]\n\n- Body\n" {
		t.Fatalf("untag %q", got)
	}
}

// grove set writes only fields: not prose a tag doesn't define, not lines
// inside a fence under the tag line, never bookkeeping.
func TestSetWritesOnlyFields(t *testing.T) {
	const memo = "#[[Blog Post]]\nMemo: ordinary prose\n\n- body\n"
	const fence = "#[[Blog Post]]\n```\nStatus: example\n```\n\n- body\n"
	const id = "id:: 6566b2a0-0000-4000-8000-000000000001\n\n- body\n"
	dir := graph(t, map[string]string{
		"pages/Blog Post.md": blogDef, "pages/Memo.md": memo, "pages/Fence.md": fence, "pages/Id.md": id,
	})
	groveErr(t, "set", dir, "Memo", "Memo", "Overwritten")
	groveErr(t, "set", dir, "Id", "id", "new")
	groveErr(t, "set", dir, "Fence", "Status", "Set") // it would sit on the fence
	if got := file(t, dir, "pages/Memo.md"); got != memo {
		t.Fatalf("memo %q", got)
	}
	if got := file(t, dir, "pages/Id.md"); got != id {
		t.Fatalf("id %q", got)
	}
	if got := file(t, dir, "pages/Fence.md"); got != fence {
		t.Fatalf("fence %q", got)
	}
	// A tag that defines Memo makes the line its field, and says so.
	os.WriteFile(filepath.Join(dir, "pages", "Note.md"), []byte("- Supertag fields\n  supertag-template:: true\n\t- Memo:\n"), 0o644)
	if out := grove(t, "", "tag", dir, "Memo", "Note"); !strings.Contains(out, `"became_fields":["Memo: ordinary prose"]`) {
		t.Fatalf("tag: %s", out)
	}
	os.WriteFile(filepath.Join(dir, "pages", "Memo.md"), []byte(memo), 0o644)
	var tagged []json.RawMessage
	json.Unmarshal([]byte(grove(t, "", "tagged", dir, "Blog Post", "Memo=prose")), &tagged)
	if len(tagged) != 0 {
		t.Fatalf("matched prose as a field: %s", tagged)
	}
}

// A name finds the page whose file it would have, under that page's real
// name, and every write keeps a backup; a page that is a symbolic link is
// written through.
func TestPagesResolveOneWay(t *testing.T) {
	dir := graph(t, map[string]string{
		"pages/Blog Post.md":        blogDef,
		"pages/Namespace___Real.md": "- body\n",
	})
	out := grove(t, "", "tag", dir, "namespace/real", "Blog Post")
	if !strings.Contains(out, `"page":"Namespace/Real"`) || strings.Contains(out, `"created":true`) || !strings.Contains(out, `"backup":"grove/bak/pages/Namespace___Real/`) {
		t.Fatalf("tag: %s", out)
	}
	if got := grove(t, "", "read", dir, "Namespace/Real"); got != file(t, dir, "pages/Namespace___Real.md") {
		t.Fatalf("read disagrees: %q", got)
	}
	// The literal name is another page, with a file of its own.
	before := file(t, dir, "pages/Namespace___Real.md")
	out = grove(t, "", "tag", dir, "Namespace___Real", "Blog Post")
	if !strings.Contains(out, `"page":"Namespace___Real"`) || !strings.Contains(out, `"file":"pages/Namespace%5F%5F%5FReal.md"`) {
		t.Fatalf("literal: %s", out)
	}
	if file(t, dir, "pages/Namespace___Real.md") != before {
		t.Fatal("the literal name wrote Namespace/Real")
	}

	// A link to a file in the graph is written through; one leading out
	// of it is refused, by every command that writes.
	os.MkdirAll(filepath.Join(dir, "notes"), 0o755)
	target := filepath.Join(dir, "notes", "elsewhere.md")
	os.WriteFile(target, []byte("- linked\n"), 0o644)
	if err := os.Symlink(target, filepath.Join(dir, "pages", "Linked.md")); err != nil {
		t.Skip(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.md")
	os.WriteFile(outside, []byte("- outside\n"), 0o644)
	os.Symlink(outside, filepath.Join(dir, "pages", "Out.md"))
	for _, args := range [][]string{
		{"tag", dir, "Out", "Blog Post"}, {"append", dir, "Out", "more"}, {"write", dir, "Out"}, {"rename", dir, "Out", "Moved"},
	} {
		var out bytes.Buffer
		if err := Run(args, &out, strings.NewReader("- new\n")); err == nil || !strings.Contains(err.Error(), "outside the graph") {
			t.Fatalf("%q: %v", args, err)
		}
	}
	if data, _ := os.ReadFile(outside); string(data) != "- outside\n" {
		t.Fatalf("wrote outside the graph: %q", data)
	}
	grove(t, "", "tag", dir, "Linked", "Blog Post")
	if st, _ := os.Lstat(filepath.Join(dir, "pages", "Linked.md")); st.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the link became a file")
	}
	if data, _ := os.ReadFile(target); !strings.HasPrefix(string(data), "#[[Blog Post]]\n") {
		t.Fatalf("target %q", data)
	}
}

func TestFlagsAreChecked(t *testing.T) {
	dir := graph(t, map[string]string{"pages/Blog Post.md": blogDef, "pages/Old.md": "- Old #[[Blog Post]]\n\t- Status: Draft\n- Body\n"})
	planFile := filepath.Join(t.TempDir(), "plan.json")
	os.WriteFile(planFile, []byte(grove(t, "", "migrate-tags", dir)), 0o644)
	for _, args := range [][]string{
		{"migrate-tags", dir, "--apply", "--dry-run"},
		{"migrate-tags", dir, "--dry-run"},
		{"migrate-tags", dir, "--apply", "--apply"},
		{"migrate-tags", dir, "--", "--apply", planFile},
		{"where", "--plian"},
		{"read", dir, "Old", "--raw"},
		{"append", dir, "Old", "--force"},
	} {
		groveErr(t, args...)
	}
	if got := file(t, dir, "pages/Old.md"); got != "- Old #[[Blog Post]]\n\t- Status: Draft\n- Body\n" {
		t.Fatalf("a refused command wrote: %q", got)
	}
	grove(t, "", "append", dir, "Old", "--", "--not a flag")
	if got := file(t, dir, "pages/Old.md"); !strings.HasSuffix(got, "- --not a flag\n") {
		t.Fatalf("append after --: %q", got)
	}
}

// migrate-tags previews; --apply converts exactly what a saved preview
// lists, and reports converted, skipped, failed and untouched pages even
// when it stops.
func TestMigrateTagsAppliesThePreview(t *testing.T) {
	post := func(title string) string { return "- " + title + " #[[Blog Post]]\n\t- Status: Draft\n- Body\n" }
	dir := graph(t, map[string]string{
		"pages/Blog Post.md": blogDef,
		"pages/A.md":         post("A"),
		"pages/B.md":         post("B"),
		"pages/C.md":         post("C"),
		"pages/D.md":         post("D"),
	})
	plan := grove(t, "", "migrate-tags", dir)
	if file(t, dir, "pages/A.md") != post("A") {
		t.Fatal("the preview wrote")
	}
	os.WriteFile(filepath.Join(dir, "pages", "D.md"), []byte(post("D")+"- edited after the preview\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "pages", "E.md"), []byte(post("E")), 0o644)
	bak := filepath.Join(dir, "grove", "bak", "pages", "C")
	os.MkdirAll(filepath.Dir(bak), 0o755)
	os.WriteFile(bak, []byte("in the way"), 0o644) // C can't be backed up

	var out bytes.Buffer
	err := Run([]string{"migrate-tags", dir, "--apply", "-"}, &out, strings.NewReader(plan))
	if err == nil {
		t.Fatal("a failed page did not fail the command")
	}
	var res struct {
		Applied   bool
		Converted []struct{ Page, Backup string }
		Skipped   []struct{ Page, Reason string }
		Failed    []struct{ Page, Error string }
		Untouched []struct{ Page string }
	}
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("no JSON report: %q", out.String())
	}
	if len(res.Converted) != 2 || res.Converted[0].Page != "A" || res.Converted[1].Page != "B" || res.Converted[0].Backup == "" ||
		len(res.Failed) != 1 || res.Failed[0].Page != "C" || len(res.Untouched) != 1 || res.Untouched[0].Page != "D" {
		t.Fatalf("report %+v", res)
	}
	if got := file(t, dir, "pages/E.md"); got != post("E") {
		t.Fatalf("a page the preview never listed was converted: %q", got)
	}
	if got := file(t, dir, "pages/A.md"); got != "#[[Blog Post]]\nStatus: Draft\n\n- Body\n" {
		t.Fatalf("A %q", got)
	}
}

// Every command that writes works on a graph given as ".".
func TestRelativeGraph(t *testing.T) {
	dir := graph(t, map[string]string{"pages/Blog Post.md": blogDef, "pages/P.md": "- body\n", "pages/Old.md": "- Old #[[Blog Post]]\n\t- Status: Draft\n"})
	t.Chdir(dir)
	grove(t, "", "tag", ".", "P", "Blog Post")
	grove(t, "", "set", ".", "P", "Status", "Done")
	grove(t, "", "untag", ".", "P", "Blog Post")
	grove(t, "", "append", ".", "P", "more")
	grove(t, "- new\n", "write", ".", "P")
	grove(t, "", "rename", ".", "P", "Q")
	plan := grove(t, "", "migrate-tags", ".")
	if strings.Contains(plan, "outside") || !strings.Contains(plan, `"page":"Old"`) {
		t.Fatalf("plan %s", plan)
	}
	var out bytes.Buffer
	if err := Run([]string{"migrate-tags", ".", "--apply", "-"}, &out, strings.NewReader(plan)); err != nil || !strings.Contains(out.String(), `"converted":[{`) {
		t.Fatalf("apply: %v %s", err, out.String())
	}
}

func TestTypedFieldsInTheCommands(t *testing.T) {
	const def = "- Supertag fields\n  supertag-template:: true\n" +
		"\t- Status: Draft\n\t\t- type: choice\n\t\t- options: Draft, In review, Published\n" +
		"\t- Published:\n\t\t- type: date\n\t- Words:\n\t\t- type: number\n\t- Featured:\n\t\t- type: checkbox\n\t- Notes:\n"
	dir := graph(t, map[string]string{
		"pages/Blog Post.md": def,
		"pages/Post.md":      "#[[Blog Post]]\nStatus: Draft\n\n- body\n",
		"pages/Old.md":       "#[[Blog Post]]\nStatus:  in REVIEW \n\n- body\n",
	})

	// tags: each field's type, and a choice's options.
	out := grove(t, "", "tags", dir)
	for _, want := range []string{
		`{"name":"Status","value":"Draft","type":"choice","options":["Draft","In review","Published"]}`,
		`{"name":"Published","value":"","type":"date"}`, `{"name":"Words","value":"","type":"number"}`,
		`{"name":"Featured","value":"","type":"checkbox"}`, `{"name":"Notes","value":"","type":"text"}`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("tags lacks %s:\n%s", want, out)
		}
	}

	// set: refuses what doesn't fit, saying what does; writes the option's spelling.
	before := file(t, dir, "pages/Post.md")
	for _, c := range [][2]string{{"Status", "Drafty"}, {"Words", "many"}, {"Featured", "maybe"}, {"Published", "soon"}} {
		_, err := groveErr(t, "set", dir, "Post", c[0], c[1])
		if !strings.Contains(err.Error(), "is not a value "+c[0]+" takes: it takes ") {
			t.Fatalf("set %s %q: %v", c[0], c[1], err)
		}
	}
	if _, err := groveErr(t, "set", dir, "Post", "Status", "Drafty"); !strings.Contains(err.Error(), "one of: Draft, In review, Published") {
		t.Fatal(err)
	}
	if file(t, dir, "pages/Post.md") != before {
		t.Fatal("a refused set wrote")
	}
	grove(t, "", "set", dir, "Post", "status", "in review")
	grove(t, "", "set", dir, "Post", "Words", "1200")
	grove(t, "", "set", dir, "Post", "Featured", "yes")
	grove(t, "", "set", dir, "Post", "Published", "[[Dec 5th, 2026]]")
	grove(t, "", "set", dir, "Post", "Notes", "anything goes")
	if got := file(t, dir, "pages/Post.md"); got != "#[[Blog Post]]\nStatus: In review\nWords: 1200\nFeatured: Yes\nPublished: [[Dec 5th, 2026]]\nNotes: anything goes\n\n- body\n" {
		t.Fatalf("%q", got)
	}

	// tagged: a choice filter matches whatever the case; a value that
	// doesn't fit is listed as written.
	var tagged []struct {
		Page   string
		Fields map[string]string
	}
	json.Unmarshal([]byte(grove(t, "", "tagged", dir, "Blog Post", "Status=IN REVIEW")), &tagged)
	if len(tagged) != 2 || tagged[0].Fields["Status"] != "in REVIEW" {
		t.Fatalf("%+v", tagged)
	}
	json.Unmarshal([]byte(grove(t, "", "tagged", dir, "Blog Post", "Published=2026-12-05")), &tagged)
	if len(tagged) != 1 || tagged[0].Page != "Post" {
		t.Fatalf("a date filter matches the day: %+v", tagged)
	}
	if file(t, dir, "pages/Old.md") != "#[[Blog Post]]\nStatus:  in REVIEW \n\n- body\n" {
		t.Fatal("reading changed a value that doesn't fit")
	}
}

func TestTagIconCommand(t *testing.T) {
	dir := graph(t, map[string]string{
		"pages/Blog Post.md": blogDef,
		"pages/Ideas.md":     "- A post #[[Blog Post]] #idea\n",
	})
	out := grove(t, "", "tag-icon", dir, "#[[blog post]]", "book-open")
	if !strings.Contains(out, `"icon":"book-open"`) || !strings.Contains(out, `"backup":`) {
		t.Fatalf("tag-icon: %s", out)
	}
	want := strings.Replace(blogDef, "true\n", "true\n  supertag-icon:: book-open\n", 1)
	if got := file(t, dir, "pages/Blog Post.md"); got != want {
		t.Fatalf("written %q", got)
	}
	// A tag without a page gets one.
	grove(t, "", "tag-icon", dir, "idea", "star")
	if got := file(t, dir, "pages/idea.md"); got != "- Supertag fields\n  supertag-template:: true\n  supertag-icon:: star\n" {
		t.Fatalf("new page %q", got)
	}
	var tags []struct{ Name, Icon string }
	json.Unmarshal([]byte(grove(t, "", "tags", dir)), &tags)
	if len(tags) != 2 || tags[0].Icon != "book-open" || tags[1].Icon != "star" {
		t.Fatalf("tags %+v", tags)
	}
	// An unknown icon is refused, with names like it.
	if _, err := groveErr(t, "tag-icon", dir, "idea", "boook"); err == nil || !strings.Contains(err.Error(), "no icon") {
		t.Fatalf("unknown: %v", err)
	}
	if _, err := groveErr(t, "tag-icon", dir, "idea", "book"+"-ope"); !strings.Contains(err.Error(), "did you mean book-open") {
		t.Fatalf("suggestions: %v", err)
	}
	grove(t, "", "tag-icon", dir, "Blog Post", "none")
	if got := file(t, dir, "pages/Blog Post.md"); got != blogDef {
		t.Fatalf("none left %q", got)
	}
	if !strings.Contains(grove(t, "", "tags", dir), `"name":"Blog Post","fields"`) || strings.Contains(grove(t, "", "tags", dir), `"icon":"book-open"`) {
		t.Fatal("tags after none")
	}
}

// tag-color: only the colour's line changes; none is kept; default takes
// the line off; an unknown name is refused; tags shows the colour drawn.
func TestTagColorCommand(t *testing.T) {
	dir := graph(t, map[string]string{
		"pages/Blog Post.md": blogDef,
		"pages/Ideas.md":     "- A post #[[Blog Post]] #idea\n",
	})
	out := grove(t, "", "tag-color", dir, "#[[blog post]]", "Teal")
	if !strings.Contains(out, `"color":"teal"`) {
		t.Fatalf("tag-color: %s", out)
	}
	want := strings.Replace(blogDef, "true\n", "true\n  supertag-color:: teal\n", 1)
	if got := file(t, dir, "pages/Blog Post.md"); got != want {
		t.Fatalf("written %q", got)
	}
	grove(t, "", "tag-icon", dir, "Blog Post", "book-open") // beside it, neither touched
	grove(t, "", "tag-color", dir, "Blog Post", "none")
	if got := file(t, dir, "pages/Blog Post.md"); !strings.Contains(got, "supertag-color:: none\n") || !strings.Contains(got, "supertag-icon:: book-open\n") || strings.Count(got, "supertag-color") != 1 {
		t.Fatalf("none %q", got)
	}
	var tags []struct{ Name, Icon, Color string }
	json.Unmarshal([]byte(grove(t, "", "tags", dir)), &tags)
	if len(tags) != 2 || tags[0].Color != "none" || tags[1].Color != core.DefaultTagColor("idea") {
		t.Fatalf("tags %+v", tags)
	}
	if _, err := groveErr(t, "tag-color", dir, "idea", "mauve"); err == nil || !strings.Contains(err.Error(), "no colour") {
		t.Fatalf("unknown: %v", err)
	}
	grove(t, "", "tag-color", dir, "Blog Post", "default")
	if got := file(t, dir, "pages/Blog Post.md"); strings.Contains(got, "supertag-color") {
		t.Fatalf("default left %q", got)
	}
}

// Review: tag-icon wrote through a file another page owns, made an empty
// file for none, and took Today for a journal.
func TestTagIconTargetsOnlyTheTagsPage(t *testing.T) {
	dir := graph(t, map[string]string{
		"pages/A___B.md": "- Existing irreplaceable data\n",
		"pages/Notes.md": "- Work #[[A___B]] #Missing\n",
		"pages/today.md": "- Supertag fields\n  supertag-template:: true\n",
	})
	// A___B.md is A/B's file; the literal name A___B has its own.
	if out := grove(t, "", "tag-icon", dir, "A___B", "star"); !strings.Contains(out, `"file":"pages/A%5F%5F%5FB.md"`) {
		t.Fatalf("literal: %s", out)
	}
	if got := file(t, dir, "pages/A___B.md"); got != "- Existing irreplaceable data\n" {
		t.Fatalf("overwritten %q", got)
	}
	grove(t, "", "tag-icon", dir, "Missing", "none")
	if _, err := os.Stat(filepath.Join(dir, "pages", "Missing.md")); err == nil {
		t.Fatal("none made a file")
	}
	out := grove(t, "", "tag-icon", dir, "Today", "star")
	if !strings.Contains(out, `"file":"pages/today.md"`) || file(t, dir, "pages/today.md") != "- Supertag fields\n  supertag-template:: true\n  supertag-icon:: star\n" {
		t.Fatalf("today: %s", out)
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "journals")); len(entries) != 0 {
		t.Fatal("a journal was written")
	}
}

// Review round 2: tag-icon built its edit from one read and checked it
// against another, so a change made between them was written over.
func TestTagIconEditsTheBytesItChecks(t *testing.T) {
	dir := graph(t, map[string]string{"pages/Topic.md": blogDef})
	path := filepath.Join(dir, "pages", "Topic.md")
	beforeRead = func() {
		beforeRead = nil
		os.WriteFile(path, []byte(blogDef+"- Added meanwhile\n"), 0o644)
	}
	defer func() { beforeRead = nil }()
	grove(t, "", "tag-icon", dir, "Topic", "star")
	if got := file(t, dir, "pages/Topic.md"); !strings.Contains(got, "- Added meanwhile\n") || !strings.Contains(got, "supertag-icon:: star\n") {
		t.Fatalf("file %q", got)
	}
}

// tag-delete takes the tag off its uses and deletes its definition;
// --dry-run prints the same and writes nothing.
func TestTagDeleteCommand(t *testing.T) {
	files := map[string]string{
		"pages/Blog Post.md": blogDef,
		"pages/Ideas.md":     "- A post #[[Blog Post]] #idea\n\t- Status: Draft\n",
		"pages/Essay.md":     "#[[Blog Post]]\nStatus: Done\n\n- body\n",
	}
	dir := graph(t, files)
	dry := grove(t, "", "tag-delete", dir, "blog post", "--dry-run", "--remove-fields")
	for rel, s := range files {
		if file(t, dir, rel) != s {
			t.Fatalf("the dry run wrote %s", rel)
		}
	}
	out := grove(t, "", "tag-delete", dir, "#[[Blog Post]]", "--remove-fields")
	var a, b map[string]any
	json.Unmarshal([]byte(dry), &a)
	json.Unmarshal([]byte(out), &b)
	delete(a, "dry_run")
	delete(b, "dry_run")
	delete(a, "recycled")
	delete(b, "recycled")
	if a["pages"] != float64(1) || a["blocks"] != float64(1) || a["fields"] != float64(2) || a["definition"] != true {
		t.Fatalf("dry %s", dry)
	}
	if ja, _ := json.Marshal(a); string(ja) != func() string { jb, _ := json.Marshal(b); return string(jb) }() {
		t.Fatalf("dry %s\nreal %s", dry, out)
	}
	if got := file(t, dir, "pages/Ideas.md"); got != "- A post #idea\n" {
		t.Fatalf("ideas %q", got)
	}
	if got := file(t, dir, "pages/Essay.md"); got != "\n- body\n" && got != "- body\n" {
		t.Fatalf("essay %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "pages", "Blog Post.md")); err == nil {
		t.Fatal("the definition page is still there")
	}
}
