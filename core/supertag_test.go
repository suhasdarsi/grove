package core

import (
	"errors"
	"fmt"
	"math/rand"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestTagLine(t *testing.T) {
	for line, want := range map[string][]string{
		"#idea":                      {"idea"},
		"#[[Blog Post]] #idea":       {"Blog Post", "idea"},
		"#a/b   #[[x y]]  ":          {"a/b", "x y"},
		"  #indented":                nil,
		"\t#indented":                nil,
		"# Heading":                  nil,
		"#idea and more":             nil,
		"Status: Draft":              nil,
		"#[[open":                    nil,
		"#idea, #other":              nil,
		"":                           nil,
		"#[[]]":                      nil,
		"#[[Blog Post]]#idea":        nil,
		"see #[[Blog Post]]":         nil,
		"#[[Blog Post]] [[not tag]]": nil,
	} {
		got, ok := TagLine(line)
		if ok != (want != nil) || !reflect.DeepEqual(got, want) {
			t.Errorf("TagLine(%q) = %q, %v; want %q", line, got, ok, want)
		}
	}
}

// blogDefs defines fields as tag pages would.
func blogDefs(tag string) []Field {
	switch strings.ToLower(tag) {
	case "blog post":
		return []Field{{Name: "Status", Value: "Draft"}, {Name: "Published"}}
	case "book":
		return []Field{{Name: "Author"}}
	}
	return nil
}

func TestPageHeaderTagsAndFields(t *testing.T) {
	doc := parseText("title:: Post\n\nSome intro.\n\n- First block\n")
	if ok, err := AddPageTag(doc, "Blog Post", blogDefs); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if ok, _ := AddPageTag(doc, "blog post", blogDefs); ok {
		t.Fatal("added twice")
	}
	want := "title:: Post\n#[[Blog Post]]\nStatus: Draft\nPublished:\n\nSome intro.\n\n- First block\n"
	if got := doc.text(); got != want {
		t.Fatalf("after tag:\n%q\nwant\n%q", got, want)
	}
	SetPageField(doc, "status", "Published", blogDefs)
	SetPageField(doc, "Title", "New", blogDefs) // a property: a plain field
	if _, err := SetPageField(doc, "Mood", "x", blogDefs); err == nil {
		t.Fatal("set a field no tag defines")
	}
	want = "title:: New\n#[[Blog Post]]\nStatus: Published\nPublished:\n\nSome intro.\n\n- First block\n"
	if got := doc.text(); got != want {
		t.Fatalf("after set:\n%q\nwant\n%q", got, want)
	}
	again := parseText(doc.text())
	h := ReadHeader(again, blogDefs)
	if !reflect.DeepEqual(h.Tags, []string{"Blog Post"}) || len(h.Fields) != 2 || HeaderText(again.Pre(), h) != "Some intro." {
		t.Fatalf("read back %+v", h)
	}
	if v, ok := HeaderField(again, "STATUS", blogDefs); !ok || v != "Published" {
		t.Fatalf("status %q %v", v, ok)
	}
	if ok, _ := RemovePageTag(again, "blog post", blogDefs); !ok {
		t.Fatal("not removed")
	}
	want = "title:: New\nStatus: Published\nPublished:\n\nSome intro.\n\n- First block\n"
	if got := again.text(); got != want {
		t.Fatalf("after untag:\n%q\nwant\n%q", got, want)
	}
}

func TestPageHeaderOnPageWithoutOne(t *testing.T) {
	doc := parseText("- First\n")
	AddPageTag(doc, "idea", blogDefs)
	if got := doc.text(); got != "#idea\n\n- First\n" {
		t.Fatalf("got %q", got)
	}
	RemovePageTag(doc, "idea", blogDefs) // only the tag line goes: the blank line may be the person's
	if got := doc.text(); got != "\n- First\n" {
		t.Fatalf("got %q", got)
	}
}

// The header is the tag line and the defined fields right after it; it
// ends at the first other line. Nothing past it, and no bookkeeping, is
// ever read or written as a field.
func TestHeaderEndsAtTheFirstLineThatIsNotAField(t *testing.T) {
	doc := parseText("#[[Blog Post]]\nStatus: Ready\nMemo: ordinary prose\nPublished: later\n\n- body\n")
	h := ReadHeader(doc, blogDefs)
	if len(h.Fields) != 1 || fmt.Sprint(h.Fields[0]) != fmt.Sprint(Field{Name: "Status", Value: "Ready"}) {
		t.Fatalf("fields %+v", h.Fields)
	}
	if v, ok := HeaderField(doc, "Published", blogDefs); ok {
		t.Fatalf("Published after prose read as a field: %q", v)
	}
	if _, err := SetPageField(doc, "Memo", "Overwritten", blogDefs); err == nil {
		t.Fatal("set prose no tag defines")
	}
	// Published is defined but not in the header. It may go above a
	// "Name: value" line no tag defines (which stays text, as a type taken
	// off leaves its lines), but never right onto prose.
	if _, err := SetPageField(doc, "Published", "now", blogDefs); err != nil {
		t.Fatal(err)
	}
	if got := doc.text(); got != "#[[Blog Post]]\nStatus: Ready\nPublished: now\nMemo: ordinary prose\nPublished: later\n\n- body\n" {
		t.Fatalf("got %q", got)
	}
	const prose = "#[[Blog Post]]\nStatus: Ready\nordinary prose\n\n- body\n"
	doc = parseText(prose)
	if _, err := SetPageField(doc, "Published", "now", blogDefs); !errors.Is(err, ErrHeader) || doc.text() != prose {
		t.Fatalf("wrote on prose: %v %q", err, doc.text())
	}

	// A fence right under the tag line ends the header; its lines are
	// code, and no field is written onto it.
	const fence = "#[[Blog Post]]\n```\nStatus: example\n```\n\n- body\n"
	doc = parseText(fence)
	if f := ReadHeader(doc, blogDefs).Fields; len(f) != 0 {
		t.Fatalf("fields in a fence: %+v", f)
	}
	if _, err := SetPageField(doc, "Status", "Set", blogDefs); !errors.Is(err, ErrHeader) || doc.text() != fence {
		t.Fatalf("fence: %v %q", err, doc.text())
	}

	// Bookkeeping is never a field.
	const idPage = "id:: 6566b2a0-0000-4000-8000-000000000001\n\n- body\n"
	doc = parseText(idPage)
	if _, err := SetPageField(doc, "id", "new", blogDefs); err == nil {
		t.Fatal("set id")
	}
	if _, ok := HeaderField(doc, "id", blogDefs); ok {
		t.Fatal("id read as a field")
	}
	if got := doc.text(); got != idPage {
		t.Fatalf("id page changed: %q", got)
	}
}

// An edit changes only its own line; writing the value a field has
// changes nothing at all.
// An edit never changes what a line it did not write means: untagging
// can't make text bookkeeping, and it keeps the blank lines; a new tag
// that defines a header line's name makes it a field, and says so.
func TestHeaderEditsKeepTheMeaningOfOtherLines(t *testing.T) {
	const idPage = "#[[Blog Post]]\nid:: 6566b2a0-0000-4000-8000-000000000001\n- body\n"
	doc := parseText(idPage)
	if _, err := RemovePageTag(doc, "Blog Post", blogDefs); !errors.Is(err, ErrHeader) || doc.text() != idPage || doc.Pre().ID != "" {
		t.Fatalf("untag made text an id: %v %q", err, doc.text())
	}
	doc = parseText("#Tag\r\n \t\r\n\n- body\n")
	RemovePageTag(doc, "Tag", blogDefs)
	if got := doc.text(); got != " \t\r\n\n- body\n" {
		t.Fatalf("untag took blank lines: %q", got)
	}
	doc = parseText("#Tag\nAuthor: someone\n\n- body\n")
	_, adopted, err := AddPageTagAdopting(doc, "Book", blogDefs)
	if err != nil || len(adopted) != 1 || adopted[0] != "Author: someone" || doc.text() != "#Tag #Book\nAuthor: someone\n\n- body\n" {
		t.Fatalf("adopting: %v %q %q", err, adopted, doc.text())
	}
}

// An existing field changes in place beside prose; a hand-written blank
// line after the tag line stays when the tag goes.
func TestFieldBesideProseChangesInPlace(t *testing.T) {
	doc := parseText("#[[Blog Post]]\nStatus: Ready\nordinary prose\n\n- body\n")
	if ok, err := SetPageField(doc, "Status", "Edited", blogDefs); !ok || err != nil {
		t.Fatalf("refused: %v", err)
	}
	if got := doc.text(); got != "#[[Blog Post]]\nStatus: Edited\nordinary prose\n\n- body\n" {
		t.Fatalf("got %q", got)
	}
	doc = parseText("#Tag\r\n\r\n- body\n")
	RemovePageTag(doc, "Tag", blogDefs)
	if got := doc.text(); got != "\r\n- body\n" {
		t.Fatalf("untag took the blank line: %q", got)
	}
}

// A field edit on a page with a long preamble costs time and memory in
// proportion to the page, not its square.
func TestHeaderEditOnALongPreambleAllocatesLittle(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("#[[Blog Post]]\nStatus: Ready\n\n")
	for i := range 20_000 {
		fmt.Fprintf(&sb, "prose line %d\n", i)
	}
	sb.WriteString("- body\n")
	doc := parseText(sb.String())
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if ok, err := SetPageField(doc, "Status", "Edited", blogDefs); !ok || err != nil {
		t.Fatalf("refused: %v", err)
	}
	runtime.ReadMemStats(&after)
	if mb := (after.TotalAlloc - before.TotalAlloc) >> 20; mb > 64 { // an LCS matrix: 3.2 GB
		t.Fatalf("one field edit allocated %d MB", mb)
	}
}

func TestHeaderEditsKeepEveryOtherByte(t *testing.T) {
	src := "\ufeff#[[Blog Post]]  \t\r\nStatus: Ready\r\n\r\n\r\nMy prose  \r\n- body \r\n\t- child\r\n"
	doc := parseText(src)
	if ok, err := SetPageField(doc, "Status", "Ready", blogDefs); ok || err != nil {
		t.Fatalf("no-op set changed: %v %v", ok, err)
	}
	if got := doc.text(); got != src {
		t.Fatalf("no-op rewrote:\n%q", got)
	}
	SetPageField(doc, "Status", "Done", blogDefs)
	if got, want := doc.text(), strings.Replace(src, "Status: Ready", "Status: Done", 1); got != want {
		t.Fatalf("set:\n%q\nwant\n%q", got, want)
	}
	AddPageTag(doc, "Book", blogDefs)
	if got, want := doc.text(), strings.Replace(src, "#[[Blog Post]]  \t\r\nStatus: Ready\r\n", "#[[Blog Post]] #Book\r\nStatus: Done\r\nAuthor:\r\n", 1); got != want {
		t.Fatalf("tag:\n%q\nwant\n%q", got, want)
	}
}

// A field whose line would read as something else (a bullet, a heading, a
// fence, a tag line, a property) is never written: for random names and
// values, a header edit either reads back as written or is refused, and
// the outline below keeps its bytes.
func TestHeaderEditsReadBackOrAreRefused(t *testing.T) {
	tmpl := parseText("- Supertag fields\n  supertag-template:: true\n  - - List: default\n  - # H: x\n  - Good: y\n")
	if f := TemplateFields("T", tmpl); len(f) != 1 || f[0].Name != "Good" {
		t.Fatalf("template fields %+v", f)
	}
	pieces := []string{"- ", "#", "# ", "```", "a", "Z", "1", " ", ":", "::", "[[", "]]", "\t", "é", "x y", "*", ">", "|", "id", "-", "`", "\\", "\r", "\n"}
	rnd := rand.New(rand.NewSource(1))
	word := func() string {
		var b strings.Builder
		for range 1 + rnd.Intn(4) {
			b.WriteString(pieces[rnd.Intn(len(pieces))])
		}
		return b.String()
	}
	const body = "- body\n\t- child  \n"
	written, refused := 0, 0
	for i := 0; i < 3000; i++ {
		name, value := word(), word()
		defs := func(string) []Field { return []Field{{Name: name, Value: value}} }
		set := parseText("#T\n\n" + body)
		_, setErr := SetPageField(set, name, value, defs)
		tag := parseText(body)
		_, tagErr := AddPageTag(tag, "T", defs)
		for k, d := range []*Document{set, tag} {
			out := d.text()
			if !strings.HasSuffix(out, body) {
				t.Fatalf("%q=%q: body changed: %q", name, value, out)
			}
			re := parseText(out)
			want, got := ReadHeader(d, defs), ReadHeader(re, defs)
			if fmt.Sprint(got.Tags, got.Fields) != fmt.Sprint(want.Tags, want.Fields) || len(re.Blocks) != len(d.Blocks) {
				t.Fatalf("%q=%q: wrote %q, which reads back as %+v", name, value, out, got)
			}
			if err := []error{setErr, tagErr}[k]; err == nil && ValidFieldName(name) && !strings.ContainsAny(value, "\r\n") {
				if v, ok := HeaderField(re, name, defs); !ok || v != strings.TrimSpace(value) {
					t.Fatalf("%q=%q: wrote %q, reads %q %v", name, value, out, v, ok)
				}
				written++
			} else if err != nil && errors.Is(err, ErrHeader) && ValidFieldName(name) && !strings.ContainsAny(value, "\r\n") {
				t.Fatalf("%q=%q: a valid field was refused", name, value)
			} else if err != nil {
				refused++
			}
		}
	}
	if written < 300 || refused < 300 {
		t.Fatalf("written %d, refused %d: the cases don't cover both", written, refused)
	}
}

func TestTemplateFields(t *testing.T) {
	doc := parseText("- Supertag fields\n  supertag-template:: true\n\t- Status: Draft\n\t- not a field\n\t- status: dup\n")
	got := TemplateFields("Blog Post", doc)
	if !reflect.DeepEqual(got, []Field{{Name: "Status", Value: "Draft", Type: TypeText}}) {
		t.Fatalf("%v", got)
	}
	if got := TemplateFields("action item", nil); len(got) != 3 || got[0].Name != "Due" || !got[0].Legacy {
		t.Fatalf("%v", got)
	}
	// Read, never added: tagging a page writes none of them.
	doc = parseText("- body\n")
	if _, err := AddPageTag(doc, "Action Item", func(tag string) []Field { return TemplateFields(tag, nil) }); err != nil {
		t.Fatal(err)
	}
	if got := doc.text(); got != "#[[Action Item]]\n\n- body\n" {
		t.Fatalf("%q", got)
	}
}

func parseText(s string) *Document { return ParseBytes([]byte(s)) }
func (d *Document) text() string   { return string(Serialize(d)) }

// A block's "Name: value" child is a field only when a tag of the block
// defines Name, as on a page.
func TestBlockFieldsAreOnlyDefinedOnes(t *testing.T) {
	doc := parseText("- Thing #[[Blog Post]]\n\t- Memo: prose\n\t- Status: Ready\n")
	b := doc.Blocks[0]
	if v, ok := BlockField(b, "Memo", blogDefs); ok {
		t.Fatalf("Memo read as a field: %q", v)
	}
	if v, ok := BlockField(b, "Status", blogDefs); !ok || v != "Ready" {
		t.Fatalf("Status %q %v", v, ok)
	}
}
