package core

import (
	"strings"
	"testing"
)

func typeDefs(t *testing.T, types map[string]string) Defs {
	t.Helper()
	docs := map[string]*Document{}
	for name, fields := range types {
		src := "- Supertag fields\n  supertag-template:: true\n"
		for _, f := range strings.Fields(fields) {
			src += "\t- " + f + ":\n"
		}
		docs[strings.ToLower(name)] = ParseBytes([]byte(src))
	}
	return func(tag string) []Field { return TemplateFields(tag, docs[strings.ToLower(tag)]) }
}

func tagPage(t *testing.T, src, tag string, add bool, defs Defs) string {
	t.Helper()
	doc := ParseBytes([]byte(src))
	var err error
	if add {
		_, err = AddPageTag(doc, tag, defs)
	} else {
		_, err = RemovePageTag(doc, tag, defs)
	}
	if err != nil {
		t.Fatalf("%q, %s add=%v: %v", src, tag, add, err)
	}
	return string(Serialize(doc))
}

// Taking a type off and putting it back keeps the values where they were.
func TestPutBackATypeKeepsItsValues(t *testing.T) {
	defs := typeDefs(t, map[string]string{"Book": "Author Rating"})
	for _, src := range []string{
		"#Book\nAuthor: Ann\nRating: 5\n\n- note\n",
		"title:: Dune\n#Book\nAuthor: Ann\nRating: 5\n\n- note\n",
		"#Book\nAuthor: Ann\nRating: 5\n",
		"#Book\r\nAuthor: Ann\r\nRating: 5\r\n\r\n- note\r\n",
	} {
		off := tagPage(t, src, "Book", false, defs)
		if strings.Contains(off, "#Book") || !strings.Contains(off, "Author: Ann") {
			t.Fatalf("removed: %q", off)
		}
		if on := tagPage(t, off, "Book", true, defs); on != src {
			t.Fatalf("put back:\n%q\nwant\n%q", on, src)
		}
	}
	// A type that names only a later line picks it up too.
	defs = typeDefs(t, map[string]string{"Film": "Rating Length"})
	got := tagPage(t, "Author: Ann\nRating: 5\n\n- note\n", "Film", true, defs)
	if want := "#Film\nRating: 5\nLength:\nAuthor: Ann\n\n- note\n"; got != want {
		t.Fatalf("partial: %q, want %q", got, want)
	}
}

// Any of a page's types can be taken off; the others' fields stay fields.
func TestRemoveOneOfSeveralTypes(t *testing.T) {
	defs := typeDefs(t, map[string]string{"A": "x z both", "B": "y both", "C": "w"})
	src := "#A #B\nx: 1\ny: 2\nboth: 3\nz: 4\n\n- note\n"
	for _, c := range []struct{ remove, want string }{
		{"A", "#B\ny: 2\nboth: 3\nx: 1\nz: 4\n\n- note\n"},
		{"B", "#A\nx: 1\nboth: 3\nz: 4\ny: 2\n\n- note\n"},
	} {
		got := tagPage(t, src, c.remove, false, defs)
		if got != c.want {
			t.Fatalf("remove %s: %q, want %q", c.remove, got, c.want)
		}
		h := ReadHeader(ParseBytes([]byte(got)), defs)
		n := 3
		if c.remove == "A" {
			n = 2
		}
		if len(h.Fields) != n {
			t.Fatalf("remove %s: fields %v", c.remove, h.Fields)
		}
		// Back again: every value is a field once more.
		back := tagPage(t, got, c.remove, true, defs)
		h = ReadHeader(ParseBytes([]byte(back)), defs)
		if len(h.Fields) != 4 {
			t.Fatalf("put back %s: %q has fields %v", c.remove, back, h.Fields)
		}
		for _, f := range h.Fields {
			if f.Value == "" {
				t.Fatalf("put back %s: %q lost a value", c.remove, back)
			}
		}
	}
	// A third type goes on a page that has lines left over.
	left := tagPage(t, src, "A", false, defs)
	more := tagPage(t, left, "C", true, defs)
	if want := "#B #C\ny: 2\nboth: 3\nw:\nx: 1\nz: 4\n\n- note\n"; more != want {
		t.Fatalf("add C: %q, want %q", more, want)
	}
	// Prose under the fields stays apart from new ones.
	got := tagPage(t, "#C\nw: 1\nplain prose\n", "B", true, defs)
	if want := "#C #B\nw: 1\ny:\nboth:\n\nplain prose\n"; got != want {
		t.Fatalf("prose: %q, want %q", got, want)
	}
}

func TestStarterContentAndMissingFields(t *testing.T) {
	def := ParseBytes([]byte("- Supertag fields\n  supertag-template:: true\n\t- Author:\n\t- Agenda\n\t  id:: 11111111-1111-1111-1111-111111111111\n\t\t- first\n\t- TODO follow up\n"))
	defs := func(string) []Field { return TemplateFields("Book", def) }
	doc := ParseBytes([]byte("- Dune #Book\n\t- mine\n- other #Book\n"))
	b := doc.Blocks[0]
	if m := MissingFields(b, defs); len(m) != 1 || m[0].Name != "Author" {
		t.Fatalf("missing: %v", m)
	}
	if !AddStarter(doc, b, Starter(def)) {
		t.Fatal("nothing added")
	}
	if AddStarter(doc, b, Starter(def)) {
		t.Fatal("added twice")
	}
	if err := SetBlockField(doc, b, "Author", "Ann", defs); err != nil {
		t.Fatal(err)
	}
	want := "- Dune #Book\n\t- Author: Ann\n\t- mine\n\t- Agenda\n\t\t- first\n\t- TODO follow up\n- other #Book\n"
	if got := string(Serialize(doc)); got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	if MissingFields(b, defs) != nil {
		t.Fatal("still missing")
	}
	// A page: its one empty block gives way.
	for _, src := range []string{"", "#Book\n\n- \n"} {
		page := ParseBytes([]byte(src))
		AddStarter(page, nil, Starter(def))
		got := string(Serialize(page))
		if strings.Contains(got, "- \n") || !strings.Contains(got, "- Agenda\n\t- first\n- TODO follow up") {
			t.Fatalf("page %q: %q", src, got)
		}
	}
	if !DefinitionOnly(def) {
		t.Fatal("a definition alone")
	}
	for _, src := range []string{
		"#x\n\n- Supertag fields\n  supertag-template:: true\n",
		"about books\n\n- Supertag fields\n  supertag-template:: true\n",
		"- Supertag fields\n  supertag-template:: true\n- notes\n",
		"- notes\n",
	} {
		if DefinitionOnly(ParseBytes([]byte(src))) {
			t.Fatalf("%q has its own text", src)
		}
	}
}

// Starter content is there already only when all of it is: a code block is
// not another code block, and a parent is not its children.
func TestStarterComparesWholeBlocks(t *testing.T) {
	def := ParseBytes([]byte("- Supertag fields\n  supertag-template:: true\n\t- ```sh\n\t  make test\n\t  ```\n\t- Agenda\n\t\t- open questions\n"))
	starter := Starter(def)
	for _, tc := range []struct {
		name, page string
		adds       []string
	}{
		{"another code block", "- ```go\n  x := 1\n  ```\n", []string{"make test", "open questions"}},
		{"a parent without the child", "- Agenda\n\t- mine\n", []string{"make test", "open questions"}},
		{"both there, written on since", "- ```sh\n  make test\n  ```\n- Agenda\n  collapsed:: true\n\t- open questions\n\t\t- one\n\t- mine\n", nil},
	} {
		doc := ParseBytes([]byte(tc.page))
		added := AddStarter(doc, nil, starter)
		got := string(Serialize(doc))
		if added != (tc.adds != nil) || !strings.HasPrefix(got, tc.page) {
			t.Fatalf("%s: added %v:\n%s", tc.name, added, got)
		}
		for _, want := range tc.adds {
			if !strings.Contains(got[len(tc.page):], want) {
				t.Fatalf("%s: no %q added:\n%s", tc.name, want, got)
			}
		}
		if again := AddStarter(doc, nil, starter); again {
			t.Fatalf("%s: added twice:\n%s", tc.name, Serialize(doc))
		}
	}
}
