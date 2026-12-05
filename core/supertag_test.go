package core

import (
	"reflect"
	"testing"
)

func TestTagLine(t *testing.T) {
	for line, want := range map[string][]string{
		"#idea":                      {"idea"},
		"#[[Blog Post]] #idea":       {"Blog Post", "idea"},
		"  #a/b   #[[x y]]  ":        {"a/b", "x y"},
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

func TestPageHeaderTagsAndFields(t *testing.T) {
	doc := parseText("title:: Post\n\nSome intro.\n\n- First block\n")
	if !AddPageTag(doc, "Blog Post", []Field{{"Status", "Draft"}, {"Title", ""}}) {
		t.Fatal("not added")
	}
	if AddPageTag(doc, "blog post", nil) {
		t.Fatal("added twice")
	}
	// Title has a property already: no line for it; the property is its value.
	want := "title:: Post\n#[[Blog Post]]\nStatus: Draft\n\nSome intro.\n\n- First block\n"
	if got := doc.text(); got != want {
		t.Fatalf("after tag:\n%q\nwant\n%q", got, want)
	}
	SetPageField(doc, "status", "Published")
	SetPageField(doc, "Title", "New")
	SetPageField(doc, "Due", "[[2026-12-05]]")
	want = "title:: New\n#[[Blog Post]]\nStatus: Published\nDue: [[2026-12-05]]\n\nSome intro.\n\n- First block\n"
	if got := doc.text(); got != want {
		t.Fatalf("after set:\n%q\nwant\n%q", got, want)
	}
	again := parseText(doc.text())
	h := ReadHeader(again)
	if !reflect.DeepEqual(h.Tags, []string{"Blog Post"}) || len(h.Lines) != 2 || h.Rest != "Some intro." {
		t.Fatalf("read back %+v", h)
	}
	if v, ok := HeaderField(again, "STATUS"); !ok || v != "Published" {
		t.Fatalf("status %q %v", v, ok)
	}
	if !RemovePageTag(again, "blog post") {
		t.Fatal("not removed")
	}
	want = "title:: New\nStatus: Published\nDue: [[2026-12-05]]\n\nSome intro.\n\n- First block\n"
	if got := again.text(); got != want {
		t.Fatalf("after untag:\n%q\nwant\n%q", got, want)
	}
}

func TestPageHeaderOnPageWithoutOne(t *testing.T) {
	doc := parseText("- First\n")
	AddPageTag(doc, "idea", nil)
	if got := doc.text(); got != "#idea\n\n- First\n" {
		t.Fatalf("got %q", got)
	}
	RemovePageTag(doc, "idea")
	if got := doc.text(); got != "- First\n" {
		t.Fatalf("got %q", got)
	}
}

func TestTemplateFields(t *testing.T) {
	doc := parseText("- Supertag fields\n  supertag-template:: true\n\t- Status: Draft\n\t- not a field\n\t- status: dup\n")
	got := TemplateFields("Blog Post", doc)
	if !reflect.DeepEqual(got, []Field{{"Status", "Draft"}}) {
		t.Fatalf("%v", got)
	}
	if got := TemplateFields("action item", nil); len(got) != 3 || got[0].Name != "Due" {
		t.Fatalf("%v", got)
	}
}

func parseText(s string) *Document { return ParseBytes([]byte(s)) }
func (d *Document) text() string   { return string(Serialize(d)) }
