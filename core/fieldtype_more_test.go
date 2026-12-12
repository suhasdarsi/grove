package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Type lines may use the words people know from elsewhere; Grove writes
// its own.
func TestTypeLinesTakeCommonNames(t *testing.T) {
	for word, want := range map[string]string{
		"string": TypeText, "Select": TypeChoice, "single select": TypeChoice, "choice": TypeChoice,
		"multi-select": TypeMulti, "Multi Select": TypeMulti, "multiselect": TypeMulti,
		"url": TypeURL, "URL": TypeURL, "email": TypeEmail, "e-mail": TypeEmail, "number": TypeNumber,
	} {
		if got, ok := TypeNamed(word); !ok || got != want {
			t.Errorf("%q: %q %v, want %q", word, got, ok, want)
		}
	}
	if _, ok := TypeNamed("colour"); ok {
		t.Error("an unknown word names a type")
	}
	if _, ok := TypeNamed("link"); ok { // a page link in other tools: not a web address
		t.Error("an unknown word names a type")
	}
	doc := ParseBytes([]byte("- Supertag fields\n  supertag-template:: true\n\t- Topic:\n\t\t- type: multi select\n\t\t- options: AI, Personal\n\t- Site:\n\t\t- type: URL\n"))
	fields := TemplateFields("x", doc)
	if len(fields) != 2 || fields[0].Type != TypeMulti || len(fields[0].Options) != 2 || fields[1].Type != TypeURL {
		t.Fatalf("%+v", fields)
	}
	if err := SetFieldType(doc, TemplateBlock(doc), "Site", "single select"); err != nil {
		t.Fatal(err)
	}
	if got := string(Serialize(doc)); !strings.Contains(got, "\t- Site:\n\t\t- type: choice\n") {
		t.Fatalf("an alias is written as the type's own word: %q", got)
	}
}

func TestMultiSelectURLAndEmailValues(t *testing.T) {
	multi := Field{Name: "Topic", Type: TypeMulti, Options: []string{"AI", "Building", "Personal"}}
	for value, want := range map[string]string{
		"":                       "",
		"ai":                     "AI",
		"personal,  ai":          "AI, Personal", // in the field's order, spelled as the options are
		"AI, ai, Building":       "AI, Building",
		" Building , , Personal": "Building, Personal",
	} {
		if got, ok := multi.Fit(value, ""); !ok || got != want {
			t.Errorf("multi %q: %q %v, want %q", value, got, ok, want)
		}
	}
	if _, ok := multi.Fit("AI, Gardening", ""); ok {
		t.Error("an option the field doesn't list fits")
	}
	if !multi.MatchValue("AI, Personal", "personal", "") || !multi.MatchValue("AI, Personal", "Personal, AI", "") || multi.MatchValue("AI", "Personal", "") {
		t.Error("a multi-select matches a filter by having the option")
	}
	a, b, c := multi.Key("Building, AI", ""), multi.Key("AI", ""), multi.Key("Gardening", "")
	if CompareKeys(b, a) >= 0 || CompareKeys(a, c) >= 0 {
		t.Errorf("multi keys: AI before Building before an unfit value: %v %v %v", b, a, c)
	}
	if multi.Key("AI, Personal", "").ID() != multi.Key("personal, ai", "").ID() {
		t.Error("the same options in another order and case are one group")
	}

	link := Field{Name: "Site", Type: TypeURL}
	for _, v := range []string{"https://example.com", "http://a.b/c?d=1", "example.com", "www.example.org/path", "mailto:sam@example.com", "example.com:8080/x", "https://ex.com/a?b=c#d"} {
		if _, ok := link.Fit(v, ""); !ok {
			t.Errorf("url %q does not fit", v)
		}
	}
	for _, v := range []string{"not a link", "example", "sam@example.com", ".com", "https://", "a b.com", "TODO:fix", "ISBN:123", "localhost:3000", "3.5", "v1.2", "[[a.b]]", "mailto:sam", "sam@example.com/x"} {
		if _, ok := link.Fit(v, ""); ok {
			t.Errorf("url %q fits", v)
		}
	}
	if URLOf(TypeURL, "example.com/x") != "https://example.com/x" || URLOf(TypeURL, "http://a.b") != "http://a.b" ||
		URLOf(TypeURL, "example.com:8080/x") != "https://example.com:8080/x" {
		t.Error("URLOf: a bare host gains https://, a scheme stays")
	}

	mail := Field{Name: "Contact", Type: TypeEmail}
	for _, v := range []string{"sam@example.com", "a.b+c@mail.example.co.uk"} {
		if _, ok := mail.Fit(v, ""); !ok {
			t.Errorf("email %q does not fit", v)
		}
	}
	for _, v := range []string{"sam", "sam@", "@example.com", "sam@example", "sam @example.com", "a@b@c.com"} {
		if _, ok := mail.Fit(v, ""); ok {
			t.Errorf("email %q fits", v)
		}
	}
	if URLOf(TypeEmail, "sam@example.com") != "mailto:sam@example.com" {
		t.Error("URLOf: an email opens as mailto:")
	}
	if !strings.Contains(multi.Allowed(""), "any of: AI, Building, Personal") || !strings.Contains(link.Allowed(""), "web address") ||
		!strings.Contains(mail.Allowed(""), "email address") {
		t.Error("Allowed says what each type takes")
	}
}

// Renaming an option of a multi-select renames it inside every value that
// holds it, leaving the other options of that value as they are.
func TestRenameOptionInsideMultiSelectValues(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"pages/Blog Post.md": "- Supertag fields\n  supertag-template:: true\n\t- Topic: AI\n\t\t- type: multi-select\n\t\t- options: AI, Personal\n",
		"pages/One.md":       "#[[Blog Post]]\nTopic: Personal, ai\n\n- body\n",
		"pages/Two.md":       "#[[Blog Post]]\nTopic: Personal\n\n- body\n",
	}
	for rel, body := range files {
		os.MkdirAll(filepath.Join(dir, filepath.Dir(rel)), 0o755)
		os.WriteFile(filepath.Join(dir, rel), []byte(body), 0o644)
	}
	read := func(rel string) string { b, _ := os.ReadFile(filepath.Join(dir, rel)); return string(b) }
	res, err := RenameOption(dir, "Blog Post", "Topic", "AI", "Machine learning", true, time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC))
	if err != nil || res.Values != 1 || !res.Default {
		t.Fatalf("%+v %v", res, err)
	}
	if got := read("pages/One.md"); !strings.Contains(got, "\nTopic: Personal, Machine learning\n") {
		t.Fatalf("one: %q", got)
	}
	if read("pages/Two.md") != files["pages/Two.md"] {
		t.Fatal("a value without the option changed")
	}
	if got := read("pages/Blog Post.md"); !strings.Contains(got, "- Topic: Machine learning\n") || !strings.Contains(got, "options: Machine learning, Personal") {
		t.Fatalf("definition: %q", got)
	}
}

func TestRenamedValue(t *testing.T) {
	if v, ok := RenamedValue(TypeMulti, "AI, Personal", "ai", "ML"); !ok || v != "ML, Personal" {
		t.Errorf("multi: %q %v", v, ok)
	}
	if _, ok := RenamedValue(TypeMulti, "Personal", "AI", "ML"); ok {
		t.Error("a multi value without the option holds it")
	}
	if v, ok := RenamedValue(TypeChoice, " draft ", "Draft", "Idea"); !ok || v != "Idea" {
		t.Errorf("choice: %q %v", v, ok)
	}
	if _, ok := RenamedValue(TypeChoice, "Draft, Idea", "Draft", "X"); ok {
		t.Error("a single select holds an option only as its whole value")
	}
}
