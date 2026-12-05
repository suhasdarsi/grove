package core

import (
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
	if err != nil || res.Definition || len(res.NotWritten) != 1 || res.NotWritten[0].File != "pages/Tag.md" {
		t.Fatalf("%+v %v", res, err)
	}
	if read("pages/Tag.md") != changed {
		t.Fatal("the other writer's option is gone")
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
	if err != nil {
		t.Fatal(err)
	}
	if res.Definition || res.Values != 1 || len(res.Written) != 1 || res.Written[0].File != "pages/A.md" {
		t.Fatalf("%+v", res)
	}
	var not []string
	for _, f := range res.NotWritten {
		not = append(not, f.File+": "+f.Error)
	}
	if strings.Join(not, "; ") != "pages/B.md: it changed since it was read; pages/Tag.md: not every note was written, so the definition keeps the old option" {
		t.Fatalf("not written: %q", not)
	}
	if read("pages/Tag.md") != renameDef || read("pages/A.md") != "- a #Tag\n\t- Status: Open\n" {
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
