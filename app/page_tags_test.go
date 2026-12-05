package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

const blogPostTag = "- Supertag fields\n  supertag-template:: true\n  - Status: Draft\n  - Published:\n"

// A page takes a tag from its menu: the tag and its fields, with their
// defaults, go under the title and into the file as plain lines; a field
// edits in place; removing the tag keeps the values as text.
func TestPageTagsAndFieldsUnderTheTitle(t *testing.T) {
	h := open(t, "pages/Post.md", map[string]string{
		"pages/Post.md":      "- Body\n",
		"pages/Blog Post.md": blogPostTag,
	})
	h.tt.Frame()
	h.more("Add tag to page")
	if !h.tt.Focused("Tag name") {
		t.Fatalf("no tag input; texts %q", h.tt.Texts())
	}
	h.tt.Type("blog post")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.tt.Frame()
	h.wantFileOf("pages/Post.md", "#[[Blog Post]]\nStatus: Draft\nPublished:\n\n- Body\n")
	h.shown("#Blog Post", "Status", "Draft", "Published", "Body")
	h.notShown("Empty") // an empty value shows nothing at rest
	if h.tt.HasText("Status: Draft") || h.tt.HasText("#[[Blog Post]]") {
		t.Fatalf("raw header shown: %q", h.tt.Texts())
	}
	if rows := h.a.g.taggedBlocks("Blog Post"); len(rows) != 1 || !rows[0].b.Pre || rows[0].p.name != "Post" {
		t.Fatalf("page not indexed as tagged: %+v", rows)
	}

	h.click("Draft")
	h.tt.Frame()
	if !h.tt.Focused("Status") {
		t.Fatalf("Status not being edited; texts %q", h.tt.Texts())
	}
	h.key(ui.Cmd, ui.KeyA)
	h.tt.Type("Published")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.tt.Frame()
	h.wantFileOf("pages/Post.md", "#[[Blog Post]]\nStatus: Published\nPublished:\n\n- Body\n")
	q, _ := parseSupertagQuery("#[[Blog Post]] | Status = Published")
	if got := h.a.querySupertags(q); len(got) != 1 || got[0].p.name != "Post" {
		t.Fatalf("query %+v", got)
	}

	if err := h.tt.RightClick("#Blog Post"); err != nil {
		t.Fatal(err)
	}
	h.chooseMenu("Remove from page")
	h.tt.Frame()
	h.wantFileOf("pages/Post.md", "Status: Published\nPublished:\n\n- Body\n")
	if len(h.a.g.taggedBlocks("Blog Post")) != 0 {
		t.Fatal("still tagged")
	}
	h.shown("Status: Published")
}

// A "Name: value" child line, or a header line, is a field only when a
// tag on its block or page defines that name: other such lines are the
// person's text and stay as they are.
func TestFieldLinesNeedATagThatDefinesThem(t *testing.T) {
	h := open(t, "pages/Post.md", map[string]string{
		"pages/Post.md": "#[[Blog Post]]\nStatus: Done\nNote: bring snacks\n\n" +
			"- Meeting #[[Blog Post]]\n  - Status: Draft\n  - Agenda: plan the week\n" +
			"- Untagged\n  - Status: Draft\n",
		"pages/Blog Post.md": blogPostTag,
	})
	h.tt.Frame()
	doc := h.a.shown.doc
	pre := doc.Pre()
	fields, text := h.a.pageFields(pre)
	if len(fields) != 2 || fields[0] != (pageField{"Status", "Done"}) || fields[1] != (pageField{"Published", ""}) || text != "Note: bring snacks" {
		t.Fatalf("page fields %+v, text %q", fields, text)
	}
	h.shown("Note: bring snacks")
	meeting := doc.Blocks[1]
	untagged := doc.Blocks[2]
	is := func(parent, child *core.Block) bool {
		_, ok := h.a.outlineSupertagField(row{b: child, parent: parent})
		return ok
	}
	if !is(meeting, meeting.Children[0]) {
		t.Fatal("Status under a tagged block is not a field")
	}
	if is(meeting, meeting.Children[1]) {
		t.Fatal("Agenda, which the tag does not define, was read as a field")
	}
	if is(untagged, untagged.Children[0]) {
		t.Fatal("a colon line under an untagged block was read as a field")
	}
	h.notShown("Agenda: plan the week")
	h.a.zoomTo(meeting)
	h.tt.Frame()
	h.shown("Agenda: plan the week")
	h.wantFileOf("pages/Post.md", "#[[Blog Post]]\nStatus: Done\nNote: bring snacks\n\n"+
		"- Meeting #[[Blog Post]]\n  - Status: Draft\n  - Agenda: plan the week\n"+
		"- Untagged\n  - Status: Draft\n")
}

// Adding a tag that defines a name an existing header line has makes
// that line its field, by the rule; a notice names the line.
func TestAddingATagNamesTheLinesItMakesFields(t *testing.T) {
	h := open(t, "pages/Post.md", map[string]string{
		"pages/Post.md":      "#idea\nStatus: written by hand\n\n- Body\n",
		"pages/Blog Post.md": blogPostTag,
	})
	h.tt.Frame()
	h.a.addPageTag(h.a.shown, "Blog Post")
	h.tt.Frame()
	if h.a.notice != "#Blog Post made these lines its fields: Status: written by hand" {
		t.Fatalf("notice %q", h.a.notice)
	}
}
