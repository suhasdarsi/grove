package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Review of field types (T1, T5–T8): what a definition edit or an option
// rename may change, and what it must say it did.

func typesGraph(t *testing.T, files map[string]string) (string, func(string) string) {
	t.Helper()
	dir := t.TempDir()
	for rel, body := range files {
		os.MkdirAll(filepath.Join(dir, filepath.Dir(rel)), 0o755)
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir, func(rel string) string { b, _ := os.ReadFile(filepath.Join(dir, rel)); return string(b) }
}

func TestDefinitionEditsKeepWhatIsWrittenUnderThem(t *testing.T) {
	const page = "- Supertag fields\n  supertag-template:: true\n\t- Status: Draft\n\t\t- type: choice\n\t\t  my own words\n\t\t\t- a bullet of mine\n\t\t- options: Draft, Published\n\t\t  more of mine\n"
	doc := ParseBytes([]byte(page))
	tpl := TemplateBlock(doc)
	if err := SetFieldType(doc, tpl, "Status", TypeText); err == nil || !strings.Contains(err.Error(), "more written under it") {
		t.Fatalf("removing a type line with a bullet under it: %v", err)
	}
	if err := SetFieldType(doc, tpl, "Status", TypeDate); err != nil {
		t.Fatal(err)
	}
	if err := SetFieldOptions(doc, tpl, "Status", []string{"Draft", "Done"}); err != nil {
		t.Fatal(err)
	}
	want := strings.NewReplacer("type: choice", "type: date", "Draft, Published", "Draft, Done").Replace(page)
	if got := string(Serialize(doc)); got != want {
		t.Fatalf("only the declarations' first lines change:\n%q\nwant\n%q", got, want)
	}
	if err := SetFieldOptions(doc, tpl, "Status", nil); err == nil {
		t.Fatal("removed an options line with more lines")
	}
}

func TestFieldEditChangesOnlyItsOwnLineEndings(t *testing.T) {
	// The field's line ends CRLF; its continuation and property LF.
	note := "- Idea #[[T]]\n\t- Status: Draft\r\n\t  more\n\t  note:: kept\n\t- Other\r\n"
	doc := ParseBytes([]byte(note))
	defs := func(string) []Field { return []Field{{Name: "Status"}} }
	if err := SetBlockField(doc, doc.Blocks[0], "Status", "Open", defs); err != nil {
		t.Fatal(err)
	}
	if got, want := string(Serialize(doc)), strings.Replace(note, "Draft", "Open", 1); got != want {
		t.Fatalf("%q\nwant %q", got, want)
	}
}

const renameDef = "- Supertag fields\n  supertag-template:: true\n\t- Status: Draft\n\t\t- type: choice\n\t\t- options: Draft, Closed\n"

func TestRenameOptionReadsEachFileOnce(t *testing.T) {
	dir, read := typesGraph(t, map[string]string{
		"pages/Tag.md": renameDef,
		"pages/A.md":   "- a #Tag\n\t- Status: Draft\n",
	})
	changed := strings.Replace(renameDef, "Draft, Closed", "Draft, Closed, External", 1)
	afterBackup = func() {
		afterBackup = nil
		os.WriteFile(filepath.Join(dir, "pages/Tag.md"), []byte(changed), 0o644) // another writer
	}
	defer func() { afterBackup = nil }()
	res, err := RenameOption(dir, "Tag", "Status", "Draft", "Open", true, time.Now())
	if !errors.Is(err, ErrNotRenamed) || res.Definition || len(res.NotWritten) != 1 || res.NotWritten[0].File != "pages/Tag.md" {
		t.Fatalf("%+v %v", res, err)
	}
	if read("pages/Tag.md") != changed {
		t.Fatal("the other writer's option is gone")
	}
	if read("pages/A.md") != "- a #Tag\n\t- Status: Draft\n" { // a stop like any other: the note goes back
		t.Fatalf("A %q", read("pages/A.md"))
	}
}

func TestRenameOptionWritesTheDefinitionOnlyAfterEveryNote(t *testing.T) {
	dir, read := typesGraph(t, map[string]string{
		"pages/Tag.md": renameDef,
		"pages/A.md":   "- a #Tag\n\t- Status: Draft\n",
		"pages/B.md":   "- b #Tag\n\t- Status: Draft\n",
	})
	calls := 0
	afterBackup = func() {
		if calls++; calls == 2 { // B, after its backup
			os.WriteFile(filepath.Join(dir, "pages/B.md"), []byte("- b #Tag\n\t- Status: Draft\n- theirs\n"), 0o644)
		}
	}
	defer func() { afterBackup = nil }()
	res, err := RenameOption(dir, "Tag", "Status", "Draft", "Open", true, time.Now())
	if !errors.Is(err, ErrNotRenamed) {
		t.Fatalf("err %v", err)
	}
	// Stopped partway: A, written, is put back as it was.
	if res.Definition || res.Values != 0 || len(res.Written) != 0 || len(res.RolledBack) != 1 || res.RolledBack[0].File != "pages/A.md" {
		t.Fatalf("%+v", res)
	}
	var not []string
	for _, f := range res.NotWritten {
		not = append(not, f.File+": "+f.Error)
	}
	if strings.Join(not, "; ") != "pages/B.md: it changed since it was read; pages/Tag.md: not every note was written, so the definition keeps the old option" {
		t.Fatalf("not written: %q", not)
	}
	if read("pages/Tag.md") != renameDef || read("pages/A.md") != "- a #Tag\n\t- Status: Draft\n" {
		t.Fatal("files")
	}
}

func TestRenameOptionLeavesOtherDefinitionsAndFollowsItsOwnDefault(t *testing.T) {
	other := "- Supertag fields\n  supertag-template:: true\n\t- Default: #Tag\n\t\t- Status: Draft\n"
	note := "- a #Tag\n\t- Status: Draft\r\n\t  more\n\t  note:: kept\n"
	dir, read := typesGraph(t, map[string]string{
		"pages/Tag.md":   renameDef + "- a note here #Tag\n\t- Status: Draft\n",
		"pages/Other.md": other,
		"pages/A.md":     note,
	})
	res, err := RenameOption(dir, "Tag", "Status", "Draft", "Open", true, time.Now())
	if err != nil || !res.Definition || !res.Default || res.Values != 2 || len(res.Written) != 2 {
		t.Fatalf("%+v %v", res, err)
	}
	if read("pages/Other.md") != other {
		t.Fatal("another definition's template changed")
	}
	if got := read("pages/Tag.md"); got != strings.ReplaceAll(renameDef, "Draft", "Open")+"- a note here #Tag\n\t- Status: Open\n" {
		t.Fatalf("definition: %q", got)
	}
	if got := read("pages/A.md"); got != strings.Replace(note, "Draft", "Open", 1) {
		t.Fatalf("the other lines' endings changed: %q", got)
	}
}

// T4: a choice filter tells Draft from [[Draft]], as the editor and the
// sort do.
func TestAChoiceFilterIsTheEditorsMatch(t *testing.T) {
	f := Field{Name: "Status", Type: TypeChoice, Options: []string{"Draft", "[[Draft]]"}}
	cases := []struct {
		actual, want string
		match        bool
	}{
		{"Draft", "Draft", true},
		{" draft ", "DRAFT", true},
		{"[[Draft]]", "[[Draft]]", true},
		{"Draft", "[[Draft]]", false},
		{"[[Draft]]", "Draft", false},
		{"bogus", "Bogus", true},
		{"", "Draft", false},
	}
	for _, c := range cases {
		if got := f.MatchValue(c.actual, c.want, ""); got != c.match {
			t.Errorf("%q = %q: %v", c.actual, c.want, got)
		}
		if same := f.Key(c.actual, "").ID() == f.Key(c.want, "").ID() && c.actual != ""; same != c.match {
			t.Errorf("%q, %q: the sort's tie is %v, the filter's %v", c.actual, c.want, same, c.match)
		}
	}
}

// S8: an option can't hold a |, which a live query reads as a new part.
func TestAnOptionCantHoldAPipe(t *testing.T) {
	if CheckOption("A | B") == nil {
		t.Fatal("accepted")
	}
}

// S7: text ties, whatever the case; equal numbers are one value.
func TestKeysTieWhereTheValuesAreTheSame(t *testing.T) {
	text, num := Field{}, Field{Type: TypeNumber}
	if CompareKeys(text.Key("apple", ""), text.Key("Apple", "")) != 0 {
		t.Fatal("apple and Apple do not tie")
	}
	if num.Key("-2.5", "").ID() != num.Key("-2.50", "").ID() || num.Key("0", "").ID() != num.Key("-0", "").ID() {
		t.Fatal("equal numbers read as two")
	}
	if text.Key("", "").ID() == text.Key("No Status", "").ID() {
		t.Fatal("empty is a value")
	}
}

// A note changed after it was written: the definition is not written,
// the change is reported (not success), and the other notes go back.
func TestRenameOptionChecksTheNotesBeforeTheDefinition(t *testing.T) {
	dir, read := typesGraph(t, map[string]string{
		"pages/Tag.md": renameDef,
		"pages/A.md":   "- a #Tag\n\t- Status: Draft\n",
		"pages/B.md":   "- b #Tag\n\t- Status: Draft\n",
	})
	beforeDefinitionWrite = func() {
		os.WriteFile(filepath.Join(dir, "pages/B.md"), []byte("- b #Tag\n\t- Status: Draft\n"), 0o644) // the old option is back
	}
	defer func() { beforeDefinitionWrite = nil }()
	res, err := RenameOption(dir, "Tag", "Status", "Draft", "Open", true, time.Now())
	if !errors.Is(err, ErrNotRenamed) {
		t.Fatalf("a stop is not success: %v", err)
	}
	if res.Definition || len(res.Changed) != 1 || res.Changed[0].File != "pages/B.md" || len(res.RolledBack) != 1 || res.RolledBack[0].File != "pages/A.md" ||
		len(res.Written) != 0 || res.Values != 0 { // B, put back by another, is not counted as renamed
		t.Fatalf("%+v", res)
	}
	if read("pages/Tag.md") != renameDef || read("pages/A.md") != "- a #Tag\n\t- Status: Draft\n" {
		t.Fatal("files")
	}
}

// B9: the definition changed outside before its own write: the notes go
// back, and it is an error, not success.
func TestRenameOptionRollsBackWhenTheDefinitionCannotBeWritten(t *testing.T) {
	dir, read := typesGraph(t, map[string]string{
		"pages/Tag.md": renameDef,
		"pages/A.md":   "- a #Tag\n\t- Status: Draft\n",
	})
	beforeDefinitionWrite = func() {
		os.WriteFile(filepath.Join(dir, "pages/Tag.md"), []byte(renameDef+"- outside\n"), 0o644)
	}
	defer func() { beforeDefinitionWrite = nil }()
	res, err := RenameOption(dir, "Tag", "Status", "Draft", "Open", true, time.Now())
	if !errors.Is(err, ErrNotRenamed) {
		t.Fatalf("err %v", err)
	}
	if res.Definition || len(res.RolledBack) != 1 || len(res.Written) != 0 || res.Values != 0 {
		t.Fatalf("%+v", res)
	}
	if read("pages/A.md") != "- a #Tag\n\t- Status: Draft\n" || read("pages/Tag.md") != renameDef+"- outside\n" {
		t.Fatalf("A %q, Tag %q", read("pages/A.md"), read("pages/Tag.md"))
	}
}
