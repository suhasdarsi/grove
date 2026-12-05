package main

import (
	"github.com/egoist/mygo/ui"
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
		// Not the shape the conversion takes: a note under the title block.
		"pages/Reading notes.md": "- Reading notes #[[Blog Post]]\n\t- Status: Draft\n\t- Remember to cite the sources\n",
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

// Settings › Library previews the conversion of the fixture's posts, and
// converts them only when asked; the Blog page's queries then list the
// pages by title.
func TestConvertPageTagsFromSettings(t *testing.T) {
	h := open(t, "pages/Blog.md", blogFixture())
	h.tt.SetSize(1100, 900)
	h.a.openSettingsAt("Library")
	h.tt.Frame()
	h.click("Preview")
	h.tt.Frame()
	h.shown("Will convert 4 pages", "Why plain text outlives every app", "Leaves 1 as it is", "Reading notes", `"Remember to cite the sources" under its first block is not a field`, "Convert 4", "Cancel")
	if got := h.fileOf("pages/Why plain text outlives every app.md"); got != blogFixture()["pages/Why plain text outlives every app.md"] {
		t.Fatalf("the preview wrote: %q", got)
	}
	renderTo(t, h, "migration-preview.png")
	h.click("Convert 4")
	h.tt.Frame()
	if got := h.fileOf("pages/Why plain text outlives every app.md"); got != "#[[Blog Post]]\nStatus: Draft\n\n- First paragraph of the post.\n" {
		t.Fatalf("converted: %q", got)
	}
	if got := h.fileOf("pages/Blog.md"); got != blogFixture()["pages/Blog.md"] {
		t.Fatalf("the Blog page changed: %q", got)
	}
	h.shown("Converted 4 pages; the files as they were are in logseq/bak.")
	h.a.closeSettings()
	h.a.navigate(place{p: h.a.g.find("Blog")})
	h.tt.Advance(400 * time.Millisecond)
	h.shown("Open Why plain text outlives every app", "Open Notes on writing in public", "A post about outliners #idea", "Open original in Reading notes")
	if got := h.fileOf("pages/Reading notes.md"); got != blogFixture()["pages/Reading notes.md"] {
		t.Fatalf("a page left alone changed: %q", got)
	}
	if os.Getenv("GROVE_RENDER_DIR") != "" {
		h.a.prefs.Look = "moon"
		h.tt.SetDark(true)
		h.tt.SetSize(1100, 640)
		renderTo(t, h, "query-converted-moon-dark.png")
		h.a.navigate(place{p: h.a.g.find("Why plain text outlives every app")})
		renderTo(t, h, "page-tags-moon-dark.png")
		h.tt.SetDark(false)
		h.a.prefs.Look = ""
		renderTo(t, h, "page-tags-classic.png")
		h.tt.SetSize(1100, 900)
	}
	// Preview again: nothing left to convert.
	h.a.openSettingsAt("Library")
	h.tt.Frame()
	h.click("Preview")
	h.tt.Frame()
	h.shown("Nothing to convert.")
}

// renderTo writes the window to $GROVE_RENDER_DIR/name, when it is set.
func renderTo(t *testing.T, h *harness, name string) {
	t.Helper()
	if dir := os.Getenv("GROVE_RENDER_DIR"); dir != "" {
		h.tt.Advance(400 * time.Millisecond)
		writePNG(t, h, filepath.Join(dir, name))
	}
}

// fileOf is the file at rel as it is now.
func (h *harness) fileOf(rel string) string {
	h.t.Helper()
	data, err := os.ReadFile(filepath.Join(h.a.dir, filepath.FromSlash(rel)))
	if err != nil {
		h.t.Fatal(err)
	}
	return string(data)
}

// The same query page in the note and the right sidebar: editing a
// result's field in one draws one editor, and the value lands once.
func TestQueryFieldEditInTheNoteAndTheSidebar(t *testing.T) {
	h := open(t, "pages/Blog.md", blogFixture())
	h.tt.SetSize(1900, 900)
	h.tt.Frame()
	h.a.paneW = 700
	h.a.openBeside("Blog", tokLink)
	h.tt.Frame()
	h.tt.Advance(400 * time.Millisecond)
	h.clickNth("Published of Why plain text outlives every app", 1) // the sidebar's
	if e := h.a.supertagEdit; e == nil || !h.tt.Focused("Published of Why plain text outlives every app") {
		t.Fatalf("no editor: %+v; texts %q", e, h.tt.Texts())
	}
	h.tt.Type("[[2026-12-05]]")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.tt.Frame()
	h.wantFileOf("pages/Why plain text outlives every app.md",
		"- Why plain text outlives every app #[[Blog Post]]\n\t- Status: Draft\n\t- Published: [[2026-12-05]]\n- First paragraph of the post.\n")
}
