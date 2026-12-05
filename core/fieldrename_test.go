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
// any other: nothing changes, and the result says which file.
func TestRenameFieldSkipsWhatChangedSinceTheCount(t *testing.T) {
	for name, change := range map[string]func(dir string){
		"a note edited": func(dir string) {
			os.WriteFile(filepath.Join(dir, "pages", "Ideas.md"), []byte(frGraph["pages/Ideas.md"]+"- more\r\n"), 0o644)
		},
		"a note made": func(dir string) {
			os.WriteFile(filepath.Join(dir, "pages", "Other.md"), []byte("- New #Post\n\t- Status: Done\n"), 0o644)
		},
		"the definition edited": func(dir string) {
			os.WriteFile(filepath.Join(dir, "pages", "Post.md"), []byte(frGraph["pages/Post.md"]+"- more\n"), 0o644)
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := writeGraph(t, frGraph)
			plan, err := PlanFieldRename(dir, "Post", "Status", "State")
			if err != nil {
				t.Fatal(err)
			}
			change(dir)
			before := readAll(t, dir, frGraph)
			res, err := ApplyFieldRename(plan, time.Now())
			if !errors.Is(err, ErrNotRenamed) || len(res.NotWritten) != 1 || len(res.Written) != 0 || res.Definition {
				t.Fatalf("%v %+v", err, res)
			}
			if !strings.Contains(res.NotWritten[0].Error, "changed since it was counted") {
				t.Fatalf("%+v", res.NotWritten)
			}
			sameFiles(t, dir, before)
		})
	}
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
