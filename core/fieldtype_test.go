package core

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const typedDefinition = "- Supertag fields\n  supertag-template:: true\n" +
	"\t- Status: Draft\n\t\t- type: choice\n\t\t- options: Draft, In review, Published, draft,  \n" +
	"\t- Published:\n\t\t- type: Date\n" +
	"\t- Words:\n\t\t- type: number\n" +
	"\t- Featured: No\n\t\t- type: checkbox\n" +
	"\t- Mood:\n\t\t- type: colour\n" +
	"\t- Notes:\n"

func TestOldDefinitionsStayTextFields(t *testing.T) {
	const old = "- Supertag fields\n  supertag-template:: true\n\t- Status: Draft\n\t- Owner:\n"
	doc := parseText(old)
	got := TemplateFields("Blog Post", doc)
	if fmt.Sprint(got) != fmt.Sprint([]Field{{Name: "Status", Value: "Draft", Type: TypeText}, {Name: "Owner", Type: TypeText}}) {
		t.Fatalf("an old definition reads as %v", got)
	}
	for _, v := range []string{"draft", "anything at all", "[[2026-12-05]]"} {
		if w, ok := got[0].Fit(v, ""); !ok || w != v {
			t.Fatalf("a text field refused or changed %q: %q", v, w)
		}
	}
	if string(Serialize(doc)) != old {
		t.Fatal("reading a definition changed it")
	}
}

func TestFieldTypesReadFromTheDefinition(t *testing.T) {
	got := map[string]Field{}
	for _, f := range TemplateFields("Blog Post", parseText(typedDefinition)) {
		got[f.Name] = f
	}
	want := map[string]string{"Status": TypeChoice, "Published": TypeDate, "Words": TypeNumber,
		"Featured": TypeCheckbox, "Mood": TypeText, "Notes": TypeText}
	for name, typ := range want {
		if got[name].Type != typ {
			t.Errorf("%s is %q, want %q", name, got[name].Type, typ)
		}
	}
	if o := got["Status"].Options; !slices.Equal(o, []string{"Draft", "In review", "Published"}) {
		t.Fatalf("options %q", o)
	}
}

func TestEachTypeReadsAndRefusesValues(t *testing.T) {
	defs := map[string]Field{}
	for _, f := range TemplateFields("Blog Post", parseText(typedDefinition)) {
		defs[f.Name] = f
	}
	cases := []struct {
		field, value, written string
		fits                  bool
	}{
		{"Status", "  in REVIEW ", "In review", true},
		{"Status", "draft", "Draft", true},
		{"Status", "Drafty", "Drafty", false},
		{"Status", "", "", true},
		{"Words", "1200", "1200", true},
		{"Words", "-4.5", "-4.5", true},
		{"Words", "many", "many", false},
		{"Words", "NaN", "NaN", false},
		{"Featured", "yes", "Yes", true},
		{"Featured", "FALSE", "No", true},
		{"Featured", "maybe", "maybe", false},
		{"Published", "2026-12-05", "2026-12-05", true},
		{"Published", "[[2026-12-05]]", "[[2026-12-05]]", true},
		{"Published", "[[Dec 5th, 2026]]", "[[Dec 5th, 2026]]", true},
		{"Published", "next week", "next week", false},
		{"Published", "2026-13-01", "2026-13-01", false},
		{"Notes", "anything", "anything", true},
	}
	for _, c := range cases {
		got, ok := defs[c.field].Fit(c.value, "")
		if got != c.written || ok != c.fits {
			t.Errorf("%s %q: got %q %v, want %q %v", c.field, c.value, got, ok, c.written, c.fits)
		}
	}
	err := defs["Status"].Refusal("Drafty", "").Error()
	if !strings.Contains(err, "one of: Draft, In review, Published") {
		t.Fatalf("refusal %q", err)
	}
	if d, _ := DateOf("[[05.12.2026]]", "dd.MM.yyyy"); d != "2026-12-05" {
		t.Fatalf("a journal link in the graph's format is a date: %q", d)
	}
	if !defs["Status"].MatchValue("  DRAFT ", "draft", "") || !defs["Published"].MatchValue("[[Dec 5th, 2026]]", "2026-12-05", "") ||
		!defs["Words"].MatchValue("3.0", "3", "") || defs["Status"].MatchValue("", "draft", "") {
		t.Fatal("filters match a typed value however it is written")
	}
}

func TestSortKeysFollowTheFieldType(t *testing.T) {
	defs := map[string]Field{}
	for _, f := range TemplateFields("Blog Post", parseText(typedDefinition)) {
		defs[f.Name] = f
	}
	sorted := func(field string, values ...string) string {
		f := defs[field]
		slices.SortStableFunc(values, func(a, b string) int { return CompareKeys(f.Key(a, ""), f.Key(b, "")) })
		return strings.Join(values, "|")
	}
	cases := []struct{ field, got, want string }{
		{"Status", sorted("Status", "", "Published", "bogus", "draft", "In review"), "draft|In review|Published|bogus|"},
		{"Words", sorted("Words", "10", "", "9", "x", "-1", "2.5"), "-1|2.5|9|10|x|"},
		{"Published", sorted("Published", "[[Dec 5th, 2026]]", "", "2026-01-02", "[[2025-12-31]]", "soon"), "[[2025-12-31]]|2026-01-02|[[Dec 5th, 2026]]|soon|"},
		{"Featured", sorted("Featured", "Yes", "", "No", "yes", "no"), "No|no|Yes|yes|"},
		{"Notes", sorted("Notes", "banana", "", "Apple", "cherry"), "Apple|banana|cherry|"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s sorted %q, want %q", c.field, c.got, c.want)
		}
	}
	if !defs["Notes"].Key(" ", "").Empty() {
		t.Fatal("a blank value is empty")
	}
}

func TestSetFieldTypeWritesReadableLines(t *testing.T) {
	doc := parseText("Intro\n\n- Supertag fields\n  supertag-template:: true\n\t- Status: Draft\n\t- Owner:\n- After\n")
	tpl := TemplateBlock(doc)
	if err := SetFieldType(doc, tpl, "status", TypeChoice); err != nil {
		t.Fatal(err)
	}
	if err := SetFieldOptions(doc, tpl, "Status", []string{"Draft", " In review", "Published"}); err != nil {
		t.Fatal(err)
	}
	want := "Intro\n\n- Supertag fields\n  supertag-template:: true\n\t- Status: Draft\n\t\t- type: choice\n\t\t- options: Draft, In review, Published\n\t- Owner:\n- After\n"
	if got := string(Serialize(doc)); got != want {
		t.Fatalf("got\n%s", got)
	}
	re := TemplateFields("x", ParseBytes(Serialize(doc)))
	if re[0].Type != TypeChoice || len(re[0].Options) != 3 {
		t.Fatalf("does not read back: %v", re)
	}
	if err := SetFieldType(doc, tpl, "Status", TypeText); err != nil {
		t.Fatal(err)
	}
	if got := string(Serialize(doc)); strings.Contains(got, "type:") || !strings.Contains(got, "options: Draft") {
		t.Fatalf("text drops only the type line:\n%s", got)
	}
	for _, bad := range [][]string{{"A, B"}, {"A", "a"}, {""}} {
		if SetFieldOptions(doc, tpl, "Status", bad) == nil {
			t.Errorf("options %q accepted", bad)
		}
	}
	if SetFieldType(doc, tpl, "Status", "colour") == nil || SetFieldType(doc, tpl, "Nope", TypeDate) == nil {
		t.Fatal("an unknown type or field was accepted")
	}
}

func TestRenameOptionRewritesNotesWithBackups(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"pages/Blog Post.md":     "- Supertag fields\n  supertag-template:: true\n\t- Status: Draft\n\t\t- type: choice\n\t\t- options: Draft, Published\n",
		"pages/First.md":         "#[[Blog Post]]\nStatus: draft\n\n- body\n",
		"journals/2026_12_01.md": "- Idea #[[Blog Post]]\n\t- Status:  DRAFT\n- Other #[[Blog Post]]\n\t- Status: Published\n- Untagged\n\t- Status: Draft\n",
		"pages/Untouched.md":     "- nothing here\n",
	}
	for rel, body := range files {
		os.MkdirAll(filepath.Join(dir, filepath.Dir(rel)), 0o755)
		os.WriteFile(filepath.Join(dir, rel), []byte(body), 0o644)
	}
	read := func(rel string) string { b, _ := os.ReadFile(filepath.Join(dir, rel)); return string(b) }
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

	// The option only: the notes keep their values, which no longer match;
	// the definition's own default is the option, so it follows.
	res, err := RenameOption(dir, "blog post", "status", "draft", "Drafting", false, now)
	if err != nil || len(res.Written) != 1 || res.Values != 0 || !res.Definition || !res.Default {
		t.Fatalf("%+v %v", res, err)
	}
	if !strings.Contains(read("pages/Blog Post.md"), "options: Drafting, Published") || read("pages/First.md") != files["pages/First.md"] {
		t.Fatal("renaming only the option changed a note")
	}

	// And the notes.
	res, err = RenameOption(dir, "Blog Post", "Status", "Drafting", "Writing", true, now.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if res.Values != 0 || len(res.Written) != 1 || !res.Default { // no note says Drafting
		t.Fatalf("%+v", res)
	}
	os.WriteFile(filepath.Join(dir, "pages/Blog Post.md"), []byte(files["pages/Blog Post.md"]), 0o644)
	res, err = RenameOption(dir, "Blog Post", "Status", "Draft", "Writing", true, now.Add(2*time.Second))
	if err != nil || res.Values != 2 || len(res.Written) != 3 || len(res.NotWritten) != 0 || !res.Definition {
		t.Fatalf("%+v %v", res, err)
	}
	if got := read("pages/Blog Post.md"); got != "- Supertag fields\n  supertag-template:: true\n\t- Status: Writing\n\t\t- type: choice\n\t\t- options: Writing, Published\n\t\t- option-colors: writing=yellow\n" {
		t.Fatalf("definition: %q", got)
	}
	if got := read("pages/First.md"); got != "#[[Blog Post]]\nStatus: Writing\n\n- body\n" {
		t.Fatalf("page header: %q", got)
	}
	if got := read("journals/2026_12_01.md"); got != "- Idea #[[Blog Post]]\n\t- Status: Writing\n- Other #[[Blog Post]]\n\t- Status: Published\n- Untagged\n\t- Status: Draft\n" {
		t.Fatalf("journal: %q", got)
	}
	if read("pages/Untouched.md") != files["pages/Untouched.md"] {
		t.Fatal("a page without the tag changed")
	}
	baks, _ := filepath.Glob(filepath.Join(dir, "grove", "bak", "*", "*", "*.md"))
	var kept []string
	for _, b := range baks {
		data, _ := os.ReadFile(b)
		kept = append(kept, string(data))
	}
	if !slices.Contains(kept, files["pages/First.md"]) || !slices.Contains(kept, files["journals/2026_12_01.md"]) {
		t.Fatalf("no backup of the notes as they were: %d backups", len(baks))
	}
	if _, err := RenameOption(dir, "Blog Post", "Status", "Writing", "published", true, now); err == nil {
		t.Fatal("renamed onto another option")
	}
	if _, err := RenameOption(dir, "Blog Post", "Status", "Nope", "X", true, now); err == nil {
		t.Fatal("renamed an option that isn't one")
	}
}
