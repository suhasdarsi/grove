package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A tag Post with a Status field: its definition, a page tagged in its
// header, blocks with a child line and a property, a multi-line value,
// CRLF lines, live queries, and lines that are not the field.
const frDef = "- Supertag fields\n  supertag-template:: true\n\t- Status: Draft\n\t\t- type: choice\n\t\t- options: Draft, Done\n\t- Owner:\n"

var frGraph = map[string]string{
	"pages/Post.md": frDef + "- On the tag's page #Post\n\t- Status: Done\n",
	"pages/Essay.md": "#Post\nStatus:  Draft\nOwner: me\n\nIntro text. Status: words\n\n- first\n" +
		"- #Post | status = Draft | sort Status desc | group  Status\n" +
		"- #Post | Owner = \"a | b\" | sort status asc\n" +
		"- #Other | Status = x\n",
	"pages/Ideas.md": "- Idea one #Post\r\n\t- Status : Done\r\n\t  a second line\r\n\t- Notes: Status: stays\r\n- Idea two #Post\r\n  status:: Draft\r\n- Not tagged\r\n\t- Status: x\r\n",
	"pages/Other.md": "- x\n",
}

var frRenamed = map[string]string{
	"pages/Post.md": strings.Replace(frDef, "\t- Status: Draft", "\t- State: Draft", 1) + "- On the tag's page #Post\n\t- State: Done\n",
	"pages/Essay.md": "#Post\nState:  Draft\nOwner: me\n\nIntro text. Status: words\n\n- first\n" +
		"- #Post | State = Draft | sort State desc | group  State\n" +
		"- #Post | Owner = \"a | b\" | sort State asc\n" +
		"- #Other | Status = x\n",
	"pages/Ideas.md": "- Idea one #Post\r\n\t- State : Done\r\n\t  a second line\r\n\t- Notes: Status: stays\r\n- Idea two #Post\r\n  State:: Draft\r\n- Not tagged\r\n\t- Status: x\r\n",
	"pages/Other.md": "- x\n",
}

func readAll(t *testing.T, dir string, files map[string]string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for rel := range files {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		out[rel] = string(data)
	}
	return out
}

func sameFiles(t *testing.T, dir string, want map[string]string) {
	t.Helper()
	for rel, got := range readAll(t, dir, want) {
		if got != want[rel] {
			t.Errorf("%s:\n%q\nwant\n%q", rel, got, want[rel])
		}
	}
}

// Headers, blocks (a child line, a property, CRLF, a second line under
// it) and queries are renamed; every other byte stays, each file is kept
// in grove/bak first, and the counts say what was found.
func TestRenameFieldInHeadersBlocksAndQueries(t *testing.T) {
	dir := writeGraph(t, frGraph)
	plan, err := PlanFieldRename(dir, "post", "status", "State")
	if err != nil {
		t.Fatal(err)
	}
	if plan.Tag != "Post" || plan.From != "Status" || plan.To != "State" || plan.Pages != 1 || plan.Blocks != 3 || plan.Queries != 2 || plan.Definition != "pages/Post.md" {
		t.Fatalf("plan %+v", plan)
	}
	if len(plan.Files) != 3 || plan.Files[len(plan.Files)-1].File != "pages/Post.md" {
		t.Fatalf("files %+v", plan.Files)
	}
	sameFiles(t, dir, frGraph) // counting writes nothing
	res, err := ApplyFieldRename(plan, time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("%v %+v", err, res)
	}
	if !res.Definition || res.Values != 4 || res.Queries != 2 || len(res.Written) != 3 || len(res.NotWritten) != 0 {
		t.Fatalf("%+v", res)
	}
	sameFiles(t, dir, frRenamed)
	baks, _ := filepath.Glob(filepath.Join(dir, BackupDir, "pages", "*"))
	if len(baks) != 3 {
		t.Fatalf("backups: %v", baks)
	}
	// The notes read under the new name.
	g, _ := LoadGraph(dir)
	got := map[string]string{}
	for _, e := range g.Tagged("Post") {
		if _, old := e.Fields["Status"]; old {
			t.Errorf("%s %q still has Status", e.Page, e.Text)
		}
		got[e.Page+"|"+e.Text] = e.Fields["State"]
	}
	want := map[string]string{"Essay|": "Draft", "Ideas|Idea one #Post": "Done", "Ideas|Idea two #Post": "Draft", "Post|On the tag's page #Post": "Done"}
	if len(got) != len(want) {
		t.Fatalf("%q", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %q, want %q (all %q)", k, got[k], v, got)
		}
	}
}

// A file changed between the count and the rename is not written, nor is
// any other: nothing changes, and the result says which file and why,
// whichever way the file differs from the plan: changed, no longer a
// candidate (its tag or field removed, the file deleted, its only query
// removed), or a new candidate.
func TestRenameFieldSkipsWhatChangedSinceTheCount(t *testing.T) {
	write := func(dir, rel, text string) {
		os.WriteFile(filepath.Join(dir, filepath.FromSlash(rel)), []byte(text), 0o644)
	}
	for _, c := range []struct {
		name, file, why string
		change          func(dir string)
	}{
		{"a note edited", "pages/Ideas.md", "it changed since it was counted",
			func(dir string) { write(dir, "pages/Ideas.md", frGraph["pages/Ideas.md"]+"- more\r\n") }},
		{"a note made", "pages/Other.md", "it was not counted",
			func(dir string) { write(dir, "pages/Other.md", "- New #Post\n\t- Status: Done\n") }},
		{"the definition edited", "pages/Post.md", "it changed since it was counted",
			func(dir string) { write(dir, "pages/Post.md", frGraph["pages/Post.md"]+"- more\n") }},
		{"the tag and field removed", "pages/Ideas.md", "it no longer has the field",
			func(dir string) { write(dir, "pages/Ideas.md", "- I removed the tag and field\n") }},
		{"the file deleted", "pages/Ideas.md", "it no longer has the field",
			func(dir string) { os.Remove(filepath.Join(dir, "pages", "Ideas.md")) }},
		{"its queries removed", "pages/Essay.md", "it changed since it was counted",
			func(dir string) {
				write(dir, "pages/Essay.md", strings.Replace(frGraph["pages/Essay.md"], "- #Post | status = Draft | sort Status desc | group  Status\n", "", 1))
			}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := writeGraph(t, frGraph)
			plan, err := PlanFieldRename(dir, "Post", "Status", "State")
			if err != nil {
				t.Fatal(err)
			}
			c.change(dir)
			before := map[string]string{}
			for rel, text := range readAllPresent(dir, frGraph) {
				before[rel] = text
			}
			res, err := ApplyFieldRename(plan, time.Now())
			if !errors.Is(err, ErrNotRenamed) || len(res.NotWritten) != 1 || len(res.Written) != 0 || res.Definition {
				t.Fatalf("%v %+v", err, res)
			}
			if res.NotWritten[0].File != c.file || !strings.Contains(res.NotWritten[0].Error, c.why) {
				t.Fatalf("%+v", res.NotWritten)
			}
			if got := readAllPresent(dir, frGraph); len(got) != len(before) {
				t.Fatal("files came or went")
			} else {
				for rel := range got {
					if got[rel] != before[rel] {
						t.Errorf("%s written", rel)
					}
				}
			}
		})
	}
}

// readAllPresent is readAll of the files that exist.
func readAllPresent(dir string, files map[string]string) map[string]string {
	out := map[string]string{}
	for rel := range files {
		if data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel))); err == nil {
			out[rel] = string(data)
		}
	}
	return out
}

// A note with the old name that appears after the notes are written, just
// before the definition's write, stops the rename: the notes go back.
func TestRenameFieldStopsForANoteMadeBeforeTheDefinitionWrite(t *testing.T) {
	dir := writeGraph(t, frGraph)
	plan, err := PlanFieldRename(dir, "Post", "Status", "State")
	if err != nil {
		t.Fatal(err)
	}
	beforeDefinitionWrite = func() {
		os.WriteFile(filepath.Join(dir, "pages", "New.md"), []byte("- New #Post\n  - Status: Draft\n"), 0o644)
	}
	defer func() { beforeDefinitionWrite = nil }()
	res, err := ApplyFieldRename(plan, time.Now())
	if !errors.Is(err, ErrNotRenamed) || res.Definition || len(res.RolledBack) != 2 || len(res.Written) != 0 {
		t.Fatalf("%v %+v", err, res)
	}
	if n := res.NotWritten[len(res.NotWritten)-1]; n.File != "pages/New.md" || !strings.Contains(n.Error, "it was not counted") {
		t.Fatalf("%+v", res.NotWritten)
	}
	sameFiles(t, dir, frGraph)
}

// Stopped partway, after notes were written: each goes back as it was,
// but one changed after it was written, which stays as it is now; the
// definition keeps the old name.
func TestRenameFieldRollsBackWhenItStops(t *testing.T) {
	dir := writeGraph(t, frGraph)
	plan, err := PlanFieldRename(dir, "Post", "Status", "State")
	if err != nil {
		t.Fatal(err)
	}
	edited := frRenamed["pages/Ideas.md"] + "- mine\r\n"
	beforeDefinitionWrite = func() { os.WriteFile(filepath.Join(dir, "pages", "Ideas.md"), []byte(edited), 0o644) }
	defer func() { beforeDefinitionWrite = nil }()
	res, err := ApplyFieldRename(plan, time.Now())
	if !errors.Is(err, ErrNotRenamed) || res.Definition || len(res.Written) != 0 || len(res.RolledBack) != 1 || len(res.Changed) != 1 || res.Values != 0 {
		t.Fatalf("%v %+v", err, res)
	}
	want := map[string]string{}
	for k, v := range frGraph {
		want[k] = v
	}
	want["pages/Ideas.md"] = edited
	sameFiles(t, dir, want)

	// The definition itself changed before its write: the notes go back.
	dir = writeGraph(t, frGraph)
	plan, _ = PlanFieldRename(dir, "Post", "Status", "State")
	beforeDefinitionWrite = func() {
		os.WriteFile(filepath.Join(dir, "pages", "Post.md"), []byte(frGraph["pages/Post.md"]+"- x\n"), 0o644)
	}
	res, err = ApplyFieldRename(plan, time.Now())
	if !errors.Is(err, ErrNotRenamed) || res.Definition || len(res.RolledBack) != 2 {
		t.Fatalf("%v %+v", err, res)
	}
	want = map[string]string{}
	for k, v := range frGraph {
		want[k] = v
	}
	want["pages/Post.md"] += "- x\n"
	sameFiles(t, dir, want)
}

// What would change another field, or could not be the field's name, is
// refused before anything is written, and says which notes.
func TestRenameFieldRefusals(t *testing.T) {
	other := "- Supertag fields\n  supertag-template:: true\n\t- State:\n\t- Status:\n"
	for _, c := range []struct {
		name      string
		files     map[string]string
		tag, from string
		to, want  string
	}{
		{"a name the tag has", nil, "Post", "Status", "owner", "has a field Owner already"},
		{"not a field's name", nil, "Post", "Status", "a: b", "can't be a field's name"},
		{"no such field", nil, "Post", "Stage", "State", "no field"},
		{"another tag of a note defines the new name",
			map[string]string{"pages/Review.md": other, "pages/Ideas.md": "- Idea #Post #Review\n\t- Status: Done\n"},
			"Post", "Status", "State", "a block on Ideas (#Review has a field State too)"},
		{"another tag of a note has the old name's line",
			map[string]string{"pages/Review.md": "- Supertag fields\n  supertag-template:: true\n\t- Status:\n", "pages/Essay.md": "#Post #Review\nStatus: Draft\n\n- x\n"},
			"Post", "Status", "State", "Essay (#Review has a field Status too)"},
		{"a note has a line of the new name",
			map[string]string{"pages/Ideas.md": "- Idea #Post\n\t- Status: Done\n\t- State: mine\n"},
			"Post", "Status", "State", "a block on Ideas (it has a State line already)"},
		{"a two-file tag",
			map[string]string{"pages/A B.md": frDef, "pages/A%20B.md": frDef},
			"A B", "Status", "State", "is 2 files"},
		{"a built-in field", map[string]string{"pages/Action Item.md": "- x\n"}, "Action Item", "Due", "When", "built-in field"},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := map[string]string{"pages/Post.md": frDef, "pages/Essay.md": "#Post\nStatus: Draft\n\n- x\n"}
			for k, v := range c.files {
				files[k] = v
			}
			dir := writeGraph(t, files)
			_, err := PlanFieldRename(dir, c.tag, c.from, c.to)
			if !errors.Is(err, ErrFieldRefused) || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("%v, want %q", err, c.want)
			}
			sameFiles(t, dir, files)
		})
	}
	// A case-only rename is a rename.
	dir := writeGraph(t, map[string]string{"pages/Post.md": frDef, "pages/Essay.md": "#Post\nStatus: Draft\n\n- x\n"})
	plan, err := PlanFieldRename(dir, "Post", "Status", "status")
	if err != nil || plan.Pages != 1 {
		t.Fatalf("%v %+v", err, plan)
	}
}

// A query's condition, sort and group name the field: only those names
// change, whatever spaces, case, quotes or direction surround them.
func TestRenameQueryField(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"#Post | Status = Draft", "#Post | State = Draft"},
		{"#[[Post]] |status=Draft|sort Status|group status", "#[[Post]] |State=Draft|sort State|group State"},
		{"#Post | Owner = \"x | Status\" | sort Status DESC", "#Post | Owner = \"x | Status\" | sort State DESC"},
		{"#Post | Owner = me | sort Statuses", ""},
		{"#Other | Status = x", ""},
		{"#Post | Status = Status", "#Post | State = Status"},
	} {
		got, ok := renameQueryField(c.in, "post", "Status", "State")
		if c.want == "" && ok || c.want != "" && got != c.want {
			t.Errorf("%q: %q %v, want %q", c.in, got, ok, c.want)
		}
	}
}

// Lines inside a ~~~ fence, as inside a ``` fence, are code: never a
// field, a tag's use, a query or a rename's line (the reviewer's case),
// and a file with one reads and writes back byte for byte.
func TestRenameFieldLeavesTildeFences(t *testing.T) {
	note := "- Examples #Post\n  ~~~markdown\n  - Status: documentation\n  - #Post | Status = x\n  ~~~\n  - Status: real\n"
	dir := writeGraph(t, map[string]string{
		"pages/Post.md": "- Fields\n  supertag-template:: true\n  - Status:\n",
		"pages/Note.md": note,
		"pages/Code.md": "- Code\n  ~~~\n  #Post in code\n  ```\n  still code #Post\n  ~~~\n",
	})
	for _, text := range []string{note, "- a\n  ~~~\n  - not a block\n  ``` not a close\n  ~~~\n- b\n", "- a\n  ```\n  ~~~\n  - text\n  ```\n"} {
		if got := string(Serialize(ParseBytes([]byte(text)))); got != text {
			t.Fatalf("round trip %q: %q", text, got)
		}
	}
	doc := ParseBytes([]byte(note))
	if len(doc.Blocks[0].Children) != 1 || doc.Blocks[0].Children[0].Content != "Status: real" {
		t.Fatalf("children %+v", doc.Blocks[0].Children)
	}
	g, _ := LoadGraph(dir)
	for _, e := range g.Tagged("Post") {
		if e.Page == "Code" {
			t.Fatal("a tag in a ~~~ fence is a use")
		}
	}
	plan, err := PlanFieldRename(dir, "Post", "Status", "State")
	if err != nil || plan.Blocks != 1 || plan.Queries != 0 {
		t.Fatalf("%v %+v", err, plan)
	}
	if _, err := ApplyFieldRename(plan, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, dir, map[string]string{"pages/Note.md": ""})["pages/Note.md"]; got != strings.Replace(note, "- Status: real", "- State: real", 1) {
		t.Fatalf("%q", got)
	}
}

// A new name a query could not hold is refused, saying why; only queries
// the app reads as valid one-line queries are rewritten; the rest that
// mention the name are left and listed with their pages.
func TestRenameFieldNamesAndQueriesLeftAlone(t *testing.T) {
	for name, why := range map[string]string{
		"State = phase": "a live query could not name it",
		"A|B":           "a live query could not name it",
		`Say "x"`:       "a live query could not name it",
		" State":        "spaces at its ends",
		"State ":        "spaces at its ends",
		"Two\nlines":    "one line",
		"":              "needs a name",
		"a:b":           "can't be a field's name",
	} {
		if err := CheckNewFieldName(name); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%q: %v", name, err)
		}
	}
	def := "- Fields\n  supertag-template:: true\n  - Status:\n"
	dir := writeGraph(t, map[string]string{"pages/Post.md": def, "pages/Note.md": "- x\n"})
	if _, err := PlanFieldRename(dir, "Post", "Status", "State = phase"); !errors.Is(err, ErrFieldRefused) {
		t.Fatalf("%v", err)
	}
	note := "- #Post | Status = draft\n- #Post | Status = \"unfinished\n- #Post | Status = x\n  more text\n- #Post | Owner = Status\n"
	dir = writeGraph(t, map[string]string{"pages/Post.md": def, "pages/Note.md": note})
	plan, err := PlanFieldRename(dir, "Post", "Status", "State")
	if err != nil || plan.Queries != 1 || len(plan.QueriesNotUpdated) != 2 {
		t.Fatalf("%v %+v", err, plan)
	}
	if q := plan.QueriesNotUpdated[0]; q.Page != "Note" || q.File != "pages/Note.md" || q.Text != `#Post | Status = "unfinished` {
		t.Fatalf("%+v", plan.QueriesNotUpdated)
	}
	res, err := ApplyFieldRename(plan, time.Now())
	if err != nil || len(res.QueriesNotUpdated) != 2 {
		t.Fatalf("%v %+v", err, res)
	}
	if got := readAll(t, dir, map[string]string{"pages/Note.md": ""})["pages/Note.md"]; got != strings.Replace(note, "- #Post | Status = draft", "- #Post | State = draft", 1) {
		t.Fatalf("%q", got)
	}
}

// A case-only rename where some lines are spelled so already renames
// the rest; a property line the new name can't be is refused up front,
// naming the note.
func TestRenameFieldCaseOnlyAndPropertyNames(t *testing.T) {
	def := "- Fields\n  supertag-template:: true\n  - Status:\n"
	note := "- Example #Post\n  - status: draft\n- Other #Post\n  - Status: done\n"
	dir := writeGraph(t, map[string]string{"pages/Post.md": def, "pages/Note.md": note})
	plan, err := PlanFieldRename(dir, "Post", "Status", "status")
	if err != nil || plan.Blocks != 1 {
		t.Fatalf("%v %+v", err, plan)
	}
	if _, err := ApplyFieldRename(plan, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := readAll(t, dir, map[string]string{"pages/Note.md": ""})["pages/Note.md"]; got != strings.Replace(note, "Status: done", "status: done", 1) {
		t.Fatalf("%q", got)
	}
	dir = writeGraph(t, map[string]string{"pages/Post.md": def, "pages/Note.md": "- Example #Post\n  status:: draft\n", "pages/Page.md": "status:: x\n#Post\n\n- y\n"})
	_, err = PlanFieldRename(dir, "Post", "Status", "Current state!")
	if !errors.Is(err, ErrFieldRefused) || !strings.Contains(err.Error(), `a block on Note (its status:: property can't be named "Current state!"`) ||
		!strings.Contains(err.Error(), `Page (its status:: property can't be named`) {
		t.Fatalf("%v", err)
	}
}

// A case-only rename leaves every line already spelled the new way (a
// query's field, sort or group, a field line, a property, a page's
// header) and changes the rest: an identical line is not a change.
func TestCaseOnlyRenameLeavesWhatIsSpelledSo(t *testing.T) {
	def := "- Fields\n  supertag-template:: true\n  - Status:\n"
	files := map[string]string{
		"pages/Post.md":   def,
		"pages/Query.md":  "- #Post | status = draft\n",
		"pages/Mixed.md":  "- #Post | status = draft | sort Status desc\n",
		"pages/Sorted.md": "- #Post | Status = draft | group status\n",
		"pages/Note.md":   "- A #Post\n  - status: draft\n- B #Post\n  status:: done\n",
		"pages/Head.md":   "status:: x\n#Post\n\n- y\n",
	}
	dir := writeGraph(t, files)
	plan, err := PlanFieldRename(dir, "Post", "Status", "status")
	if err != nil || plan.Queries != 2 || plan.Notes() != 0 || len(plan.QueriesNotUpdated) != 0 {
		t.Fatalf("%v %+v", err, plan)
	}
	if _, err := ApplyFieldRename(plan, time.Now()); err != nil {
		t.Fatal(err)
	}
	got := readAll(t, dir, files)
	want := map[string]string{
		"pages/Post.md":   strings.Replace(def, "Status:", "status:", 1),
		"pages/Mixed.md":  "- #Post | status = draft | sort status desc\n",
		"pages/Sorted.md": "- #Post | status = draft | group status\n",
	}
	for f, text := range files {
		if w, ok := want[f]; ok {
			text = w
		}
		if got[f] != text {
			t.Errorf("%s: %q, want %q", f, got[f], text)
		}
	}
}
