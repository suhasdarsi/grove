package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestSupertagCommands(t *testing.T) {
	dir := graph(t, map[string]string{
		"pages/Blog Post.md": "- Supertag fields\n  supertag-template:: true\n\t- Status: Draft\n\t- Published:\n",
		"pages/Old post.md":  "- Old post #[[Blog Post]]\n\t- Status: Published\n- Body\n",
		"pages/Ideas.md":     "- A post about outliners #[[Blog Post]] #idea\n\t- Status: Draft\n- `#[[Blog Post]]` in code is not a tag\n- #[[Blog Post]] | Status = Draft\n",
		"pages/New post.md":  "- Body\n",
	})

	var tags []struct {
		Name          string
		Fields        []struct{ Name, Value string }
		Pages, Blocks int
	}
	json.Unmarshal([]byte(grove(t, "", "tags", dir)), &tags)
	if len(tags) != 2 || tags[0].Name != "Blog Post" || tags[0].Blocks != 2 || len(tags[0].Fields) != 2 || tags[0].Fields[0].Value != "Draft" || tags[1].Name != "idea" {
		t.Fatalf("tags %+v", tags)
	}

	out := grove(t, "", "tag", dir, "New post", "#[[blog post]]")
	if !strings.Contains(out, `"backup":"logseq/bak/pages/New post/`) {
		t.Fatalf("tag: %s", out)
	}
	if got := file(t, dir, "pages/New post.md"); got != "#[[Blog Post]]\nStatus: Draft\nPublished:\n\n- Body\n" {
		t.Fatalf("tagged page %q", got)
	}
	grove(t, "", "set", dir, "New post", "status", "Published")
	grove(t, "", "set", dir, "New post", "Published", "[[2026-12-05]]")
	if got := file(t, dir, "pages/New post.md"); got != "#[[Blog Post]]\nStatus: Published\nPublished: [[2026-12-05]]\n\n- Body\n" {
		t.Fatalf("set %q", got)
	}
	var errOut bytes.Buffer
	if err := Run([]string{"set", dir, "New post", "Mood", "happy"}, &errOut, nil); err == nil || !strings.Contains(err.Error(), "no tag of the page defines") {
		t.Fatalf("set of an undefined field: %v", err)
	}

	var tagged []struct {
		Page, Kind, Text string
		Fields           map[string]string
	}
	json.Unmarshal([]byte(grove(t, "", "tagged", dir, "Blog Post", "Status=published")), &tagged)
	if len(tagged) != 2 || tagged[0].Page != "New post" || tagged[0].Kind != "page" || tagged[1].Page != "Old post" || tagged[1].Text != "Old post #[[Blog Post]]" {
		t.Fatalf("tagged %+v", tagged)
	}
	json.Unmarshal([]byte(grove(t, "", "tagged", dir, "#idea")), &tagged)
	if len(tagged) != 1 || tagged[0].Page != "Ideas" || tagged[0].Kind != "block" {
		t.Fatalf("tagged idea %+v", tagged)
	}

	grove(t, "", "untag", dir, "New post", "Blog Post")
	if got := file(t, dir, "pages/New post.md"); got != "Status: Published\nPublished: [[2026-12-05]]\n\n- Body\n" {
		t.Fatalf("untag %q", got)
	}

	plan := grove(t, "", "migrate-tags", dir)
	if !strings.Contains(plan, `"applied":false`) || !strings.Contains(plan, `"page":"Old post"`) || !strings.Contains(plan, `"reason":"its first block's text is not the page's name"`) {
		t.Fatalf("plan %s", plan)
	}
	if got := file(t, dir, "pages/Old post.md"); got != "- Old post #[[Blog Post]]\n\t- Status: Published\n- Body\n" {
		t.Fatal("the preview wrote")
	}
	grove(t, "", "migrate-tags", dir, "--apply")
	if got := file(t, dir, "pages/Old post.md"); got != "#[[Blog Post]]\nStatus: Published\n\n- Body\n" {
		t.Fatalf("migrated %q", got)
	}
	if again := grove(t, "", "migrate-tags", dir, "--apply"); !strings.Contains(again, `"convert":[]`) {
		t.Fatalf("second run %s", again)
	}
}
