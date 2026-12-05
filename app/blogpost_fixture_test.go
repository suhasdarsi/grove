package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// blogFixture is a temporary graph shaped like the owner's: Blog Post
// pages whose first block repeats the title with the tag and a Status
// field, and a page of live queries over them.
func blogFixture() map[string]string {
	post := func(title, status string) string {
		return "- " + title + " #[[Blog Post]]\n\t- Status: " + status + "\n- First paragraph of the post.\n"
	}
	return map[string]string{
		"pages/Blog Post.md":                                               "- Supertag fields\n  supertag-template:: true\n\t- Status: Draft\n\t- Published:\n",
		"pages/Why plain text outlives every app.md":                       post("Why plain text outlives every app", "Draft"),
		"pages/A field guide to slow software that respects your time.md":  post("A field guide to slow software that respects your time", "Draft"),
		"pages/Notes on writing in public.md":                              post("Notes on writing in public", "Published"),
		"pages/How I keep a daily log without it becoming a second job.md": post("How I keep a daily log without it becoming a second job", "Published"),
		"pages/Blog.md": "- Drafts\n\t- #[[Blog Post]] | Status = Draft\n- Published\n\t- #[[Blog Post]] | Status = Published\n" +
			"- Ideas\n\t- A post about outliners #[[Blog Post]] #idea\n\t\t- Status: Draft\n",
	}
}

// TestRenderBlogPostQueries writes the Blog page's queries in every theme,
// light and dark, to $GROVE_RENDER_DIR (nothing without it).
func TestRenderBlogPostQueries(t *testing.T) {
	dir := os.Getenv("GROVE_RENDER_DIR")
	if dir == "" {
		t.Skip("GROVE_RENDER_DIR not set")
	}
	for _, spec := range themeSpecs {
		for _, dark := range []bool{false, true} {
			h := open(t, "pages/Blog.md", blogFixture())
			h.a.prefs.Look = spec.id
			h.tt.SetSize(1100, 640)
			h.tt.SetScale(1)
			h.tt.SetTitleBar(lightsBar)
			h.tt.SetDark(dark)
			h.tt.Frame()
			h.tt.Advance(400 * time.Millisecond)
			h.tt.Frame()
			name := "query-" + pick(spec.id == "", "classic", spec.id) + pick(dark, "-dark", "") + ".png"
			writePNG(t, h, filepath.Join(dir, name))
		}
	}
}

func writePNG(t *testing.T, h *harness, path string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, h.tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// Each result of a live query reads once: its title (a page's name, or a
// block's text without the queried tag), its other tags, its page only
// where that adds something, and the tag's other fields in columns that
// the title never runs into, at any width.
func TestQueryResultsReadOnce(t *testing.T) {
	h := open(t, "pages/Blog.md", blogFixture())
	h.click("Hide sidebar")
	for _, w := range []int{640, 900, 1400} {
		h.tt.SetSize(w, 900)
		h.tt.Advance(400 * time.Millisecond)
		texts := h.tt.Texts()
		count := func(s string) int {
			n := 0
			for _, x := range texts {
				if x == s {
					n++
				}
			}
			return n
		}
		for _, title := range []string{"Why plain text outlives every app", "Notes on writing in public", "A field guide to slow software that respects your time"} {
			if n := count(title); n != 1 {
				t.Fatalf("width %v: %q shown %d times; texts %q", w, title, n, texts)
			}
		}
		// The two queries and the Ideas block: never once per result.
		if n := count("#Blog Post | Status = Draft") + count("#Blog Post | Status = Published"); n != 2 {
			t.Fatalf("width %v: queries %d; texts %q", w, n, texts)
		}
		for _, x := range texts {
			if x == "#Blog Post" || x == "Blog Post" {
				t.Fatalf("width %v: the queried tag repeated in a row; texts %q", w, texts)
			}
		}
		// A block result names its page when the page is another; a
		// result whose text is its page's name doesn't.
		if count("A post about outliners #idea") != 1 || count("Blog") != 3 { // the result; the header, the title and the result's page
			t.Fatalf("width %v: the Ideas result: %q", w, texts)
		}
		title, _ := h.tt.Find("A field guide to slow software that respects your time")
		col, ok := h.tt.Find("Empty") // its Published value
		if !ok || title.X+title.W > col.X+0.5 {
			t.Fatalf("width %v: title %v runs into the column at %v", w, title, col)
		}
		if w == 640 && title.H < 30 {
			t.Fatalf("width %v: a long title should wrap within its column: %v", w, title)
		}
		chip, _ := h.tt.Find("#idea")
		if chip.H > 26 {
			t.Fatalf("width %v: a chip split across lines: %v", w, chip)
		}
	}
}
