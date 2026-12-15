package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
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
		col, ok := h.tt.Find("Published of A field guide to slow software that respects your time")
		if !ok || title.X+title.W > col.X+0.5 {
			t.Fatalf("width %v: title %v runs into the column at %v", w, title, col)
		}
		// The column's name sits on the first result's line, flush; an
		// empty value shows nothing until the pointer is on it.
		head, _ := h.tt.Find("Published")
		first, _ := h.tt.Find("Open original in A field guide to slow software that respects your time")
		if gap := first.Y - (head.Y + head.H); head.H > tsCaption.lh()*tsCaption.size+0.5 || gap < -0.5 || gap > 1 {
			t.Fatalf("width %v: the heading %v floats above the first row %v", w, head, first)
		}
		if count("Empty") == 0 {
			t.Fatalf("width %v: an empty value shows a faint Empty", w)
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

// A result shows once even when it is under the query block itself, at
// any depth; a page result shows its other tags; and a query nested deep
// in a narrow window drops its columns, never its title.
func TestQueryResultsUnderTheQueryAndDeep(t *testing.T) {
	deep := ""
	for i := range 16 {
		deep += strings.Repeat("\t", i) + "- level\n"
	}
	deep += strings.Repeat("\t", 16) + "- #[[Blog Post]] | Status = Draft\n"
	h := open(t, "pages/Q.md", map[string]string{
		"pages/Blog Post.md": blogFixture()["pages/Blog Post.md"],
		"pages/P.md":         "#[[Blog Post]] #essay\nStatus: Draft\n\n- body\n",
		"pages/Q.md":         "- #[[Blog Post]] | Status = Draft\n\t- child\n\t\t- grandchild #[[Blog Post]]\n\t\t\t- Status: Draft\n",
		"pages/Deep.md":      deep,
	})
	h.click("Hide sidebar")
	h.tt.SetSize(1100, 900)
	h.tt.Advance(400 * time.Millisecond)
	n := 0
	for _, x := range h.tt.Texts() {
		if strings.HasPrefix(x, "grandchild") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("the grandchild shows %d times: %q", n, h.tt.Texts())
	}
	h.shown("P #essay")

	h.a.navigate(place{p: h.a.g.find("Deep")})
	h.tt.SetSize(640, 900)
	h.tt.Advance(400 * time.Millisecond)
	h.tt.Frame() // the width is the last layout's: one frame takes in the new one
	title, ok := h.tt.Find("Open P")
	if !ok || title.W < 40 {
		t.Fatalf("a deep result's title has %v; texts %q", title, h.tt.Texts())
	}
	h.notShown("Published")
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
	h.a.tagConverting = 1 // as "Convert 4" sets it (the tester's click draws on through both frames)
	h.tt.Frame()
	h.shown("Converting 4 pages… Grove waits until it is done.") // drawn before the window waits
	h.notShown("Convert 4")
	if got := h.fileOf("pages/Why plain text outlives every app.md"); got != blogFixture()["pages/Why plain text outlives every app.md"] {
		t.Fatalf("converted before it said so: %q", got)
	}
	h.tt.Advance(50 * time.Millisecond)
	h.tt.Frame()
	if got := h.fileOf("pages/Why plain text outlives every app.md"); got != "#[[Blog Post]]\nStatus: Draft\n\n- First paragraph of the post.\n" {
		t.Fatalf("converted: %q", got)
	}
	if got := h.fileOf("pages/Blog.md"); got != blogFixture()["pages/Blog.md"] {
		t.Fatalf("the Blog page changed: %q", got)
	}
	h.shown("Converted 4 pages; the files as they were are in grove/bak.")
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
	h.shown("Converted 4 pages", "Done")
	h.click("Done")
	h.tt.Frame()
	h.click("Preview")
	h.tt.Frame()
	h.shown("Nothing to convert.")
}

// Convert converts the pages the preview listed and no others, each only
// as the preview read it, and lists what it did; it refuses while an edit
// could not be saved, and never loses that edit.
func TestConvertAppliesThePreviewOnly(t *testing.T) {
	const why = "pages/Why plain text outlives every app.md"
	h := open(t, "pages/Blog.md", blogFixture())
	h.tt.SetSize(1100, 1400)
	p := h.a.g.find("Why plain text outlives every app")
	h.a.navigate(place{p: p})
	h.tt.Frame()
	h.a.openSettingsAt("Library")
	h.tt.Frame()
	h.click("Preview")
	h.tt.Frame()
	h.shown("Convert 4")

	// A post written after the preview, and a previewed one changed since.
	late := "- Late post #[[Blog Post]]\n\t- Status: Draft\n- Body\n"
	os.WriteFile(filepath.Join(h.a.dir, "pages", "Late post.md"), []byte(late), 0o644)
	notes := blogFixture()["pages/Notes on writing in public.md"] + "- Added elsewhere.\n"
	os.WriteFile(filepath.Join(h.a.dir, "pages", "Notes on writing in public.md"), []byte(notes), 0o644)

	// An edit whose save fails: Convert refuses, and the page stays unsaved.
	pages := filepath.Join(h.a.dir, "pages")
	os.Chmod(pages, 0o555)
	defer os.Chmod(pages, 0o755)
	h.a.cur = p
	h.a.do(core.Op{Op: "set_content", At: []int{1}, Content: "Edited here."})
	h.a.save(p)
	p.st.flush()
	h.click("Convert 4")
	h.tt.Frame()
	if !strings.Contains(h.a.notice, "could not be saved") || !p.unsaved() {
		t.Fatalf("converted over a failed save: %q, unsaved %v", h.a.notice, p.unsaved())
	}
	if _, err := os.Stat(filepath.Join(h.a.dir, "grove", "bak")); err == nil {
		t.Fatal("refused, but backed up files")
	}

	// Saving works again: Convert saves the edit, then converts the rest.
	os.Chmod(pages, 0o755)
	h.click("Convert 4")
	h.tt.Frame()
	h.shown("Converted 2 pages", "Skipped 2 pages", "it changed since the preview")
	if got := h.fileOf(why); !strings.Contains(got, "Edited here.") {
		t.Fatalf("the edit was lost: %q", got)
	}
	if got := h.fileOf("pages/Late post.md"); got != late {
		t.Fatalf("a page the preview never listed was converted: %q", got)
	}
	if got := h.fileOf("pages/Notes on writing in public.md"); got != notes {
		t.Fatalf("a page changed since the preview was converted: %q", got)
	}
	if got := h.fileOf("pages/How I keep a daily log without it becoming a second job.md"); !strings.HasPrefix(got, "#[[Blog Post]]\nStatus: Published\n") {
		t.Fatalf("not converted: %q", got)
	}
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

// A live query matches only fields the tag defines: a "Memo:" child of a
// tagged block is text when no tag of it defines Memo.
func TestQueryMatchesOnlyDefinedBlockFields(t *testing.T) {
	h := open(t, "pages/Q.md", map[string]string{
		"pages/Blog Post.md": blogFixture()["pages/Blog Post.md"],
		"pages/Q.md":         "- Thing #[[Blog Post]]\n\t- Memo: prose\n- #[[Blog Post]] | Memo = prose\n",
	})
	h.tt.SetSize(1100, 900)
	h.tt.Advance(400 * time.Millisecond)
	h.shown("Nothing matches")
}
