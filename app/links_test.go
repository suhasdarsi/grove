package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/egoist/mygo/ui"
)

// at returns the point in the middle of the text part shown in the row
// whose source is src, as drawn at rest at size and line height lh.
func (h *harness) at(src, part string, size, lh float32) (x, y float32) {
	h.t.Helper()
	return h.atRuns(restRuns(src, h.a.th, h.a.g.resolve), part, size, lh)
}

// atRuns is at for text drawn from runs.
func (h *harness) atRuns(runs []run, part string, size, lh float32) (x, y float32) {
	h.t.Helper()
	var sb strings.Builder
	for _, r := range runs {
		sb.WriteString(r.span.Text)
	}
	shown := sb.String()
	box, ok := h.tt.Find(shown)
	if !ok {
		h.t.Fatalf("no text %q; texts %q", shown, h.tt.Texts())
	}
	i := strings.Index(shown, part)
	if i < 0 {
		h.t.Fatalf("%q is not in %q", part, shown)
	}
	mid := len(utf16.Encode([]rune(shown[:i+len(part)/2])))
	l := ui.ShapeRichText(spansOf(runs), ui.Font{Family: fontText, Size: size, LineHeight: lh}, box.W)
	c := l.Caret(mid)
	return box.X + c.X + 1, box.Y + c.Y + c.H/2
}

// clickPart clicks the middle of part in the row whose source is src.
func (h *harness) clickPart(mods ui.Modifiers, src, part string) {
	h.t.Helper()
	x, y := h.at(src, part, 15, 1.5)
	h.tt.ClickAtWith(mods, x, y)
	h.tt.Frame()
}

func (h *harness) showing(name string) {
	h.t.Helper()
	if h.a.shown.name != name {
		h.t.Fatalf("showing %q, want %q", h.a.shown.name, name)
	}
}

func (h *harness) noFile(rel string) {
	h.t.Helper()
	if _, err := os.Stat(filepath.Join(h.a.dir, filepath.FromSlash(rel))); err == nil {
		h.t.Fatalf("%s was written", rel)
	}
}

func links(t *testing.T, src string, more map[string]string) *harness {
	files := map[string]string{"pages/p.md": src}
	for k, v := range more {
		files[k] = v
	}
	return open(t, "pages/p.md", files)
}

func TestClickingALinkAtRestOpensItsPage(t *testing.T) {
	h := links(t, "- see [[Other]] here\n", map[string]string{"pages/Other.md": "- other body\n"})
	h.clickPart(0, "see [[Other]] here", "Other")
	h.showing("Other")
	h.shown("other body")
	h.noInput()
}

func TestClickingElsewhereInTheRowEdits(t *testing.T) {
	h := links(t, "- see [[Other]] here\n", map[string]string{"pages/Other.md": "- other body\n"})
	h.clickPart(0, "see [[Other]] here", "here")
	h.showing("p")
	if got := h.input(); got != "see [[Other]] here" {
		t.Fatalf("input %q", got)
	}
}

func TestCmdClickingALinkAtRestOpensIt(t *testing.T) {
	h := links(t, "- see [[Other]] here\n", map[string]string{"pages/Other.md": "- other body\n"})
	h.clickPart(ui.Cmd, "see [[Other]] here", "Other")
	h.showing("Other")
}

func TestHoveringALinkUnderlinesItWithAPointingHand(t *testing.T) {
	h := links(t, "- see [[Other]] here\n", map[string]string{"pages/Other.md": "- other body\n"})
	x, y := h.at("see [[Other]] here", "Other", 15, 1.5)
	h.tt.Move(x, y)
	h.tt.Frame()
	if h.tt.Cursor() != ui.CursorPointer {
		t.Fatalf("cursor %v over a link", h.tt.Cursor())
	}
	if h.a.hover.run < 0 || h.a.hover.id == nil {
		t.Fatalf("hover %+v", h.a.hover)
	}
	runs := restRuns("see [[Other]] here", h.a.th, h.a.g.resolve)
	if r := runs[h.a.hover.run]; r.target != "Other" {
		t.Fatalf("hovered run %+v", r)
	}
	x, y = h.at("see [[Other]] here", "here", 15, 1.5)
	h.tt.Move(x, y)
	h.tt.Frame()
	if h.tt.Cursor() != ui.CursorText {
		t.Fatalf("cursor %v over plain text", h.tt.Cursor())
	}
	if h.a.hover.run >= 0 {
		t.Fatalf("still hovering a link: %+v", h.a.hover)
	}
}

func TestCmdOWithTheCaretInALinkOpensIt(t *testing.T) {
	h := links(t, "- see [[Other]] here\n", map[string]string{"pages/Other.md": "- other body\n"})
	h.editAt("see [[Other]] here", 8)
	h.tt.Key(ui.Cmd, ui.KeyO)
	h.tt.Frame()
	h.showing("Other")
}

func TestCmdClickingALinkWhileEditingOpensIt(t *testing.T) {
	h := links(t, "- see [[Other]] here\n", map[string]string{"pages/Other.md": "- other body\n"})
	h.editAt("see [[Other]] here", 0)
	box, ok := h.tt.TextCaret()
	if !ok {
		t.Fatal("no caret")
	}
	// The input shows the source with the same font: "see [[Ot" is 8
	// characters in; measure it.
	l := ui.ShapeRichText([]ui.Span{{Text: "see [[Other]] here"}}, ui.Font{Family: fontText, Size: 15, LineHeight: 1.5}, 1000)
	c := l.Caret(8)
	h.tt.ClickAtWith(ui.Cmd, box.X+c.X, box.Y+box.H/2)
	h.tt.Frame()
	h.showing("Other")
}

func TestAPageWithNoFileOpensEmptyAndIsWrittenOnlyWhenWritten(t *testing.T) {
	h := links(t, "- see [[Nowhere Yet]]\n", nil)
	h.clickPart(0, "see [[Nowhere Yet]]", "Nowhere")
	h.showing("Nowhere Yet")
	h.a.flatten()
	if len(h.a.rows) != 2 || h.a.rows[0].b.Content != "" || !h.a.rows[1].ref { // its block, then the reference
		t.Fatalf("rows %d", len(h.a.rows))
	}
	h.tt.Advance(saveDelay * 3)
	h.a.closeAll()
	h.noFile("pages/Nowhere Yet.md")
	for _, p := range h.a.g.files() {
		if p.name == "Nowhere Yet" {
			t.Fatal("listed with the pages that have files")
		}
	}
}

func TestWritingOnAPageWithNoFileWritesIt(t *testing.T) {
	h := links(t, "- see [[Nowhere]]\n", nil)
	h.clickPart(0, "see [[Nowhere]]", "Nowhere")
	h.showing("Nowhere")
	h.a.flatten()
	h.a.edit(h.a.rows[0].b, 0)
	h.tt.Frame()
	h.tt.Type("first words")
	h.wantFile("- first words\n")
	if h.a.shown.rel != "pages/Nowhere.md" {
		t.Fatalf("rel %q", h.a.shown.rel)
	}
}

func TestLinkNamesCompareWithoutCase(t *testing.T) {
	h := links(t, "- see [[other PAGE]]\n", map[string]string{"pages/Other Page.md": "- body\n"})
	h.clickPart(0, "see [[other PAGE]]", "other")
	h.showing("Other Page")
	h.shown("body")
}

func TestNamespaceLinkOpensItsFile(t *testing.T) {
	h := links(t, "- read [[books/Dune]]\n", map[string]string{"pages/books___Dune.md": "- spice\n"})
	h.clickPart(0, "read [[books/Dune]]", "Dune")
	h.showing("books/Dune")
	h.shown("spice")
}

func TestTagsOpenTaggedBlocks(t *testing.T) {
	listByDefault(t) // a test of the list
	h := links(t, "- a #tag and #[[two words]]\n", map[string]string{"pages/tag.md": "- tagged\n"})
	h.clickPart(0, "a #tag and #[[two words]]", "tag")
	h.showing("tag")
	h.shown("Title", "Supertag options", "a and #two\u00a0words")
	h.notShown("tagged")
	h.tagDefinitionMenu()
	h.tt.Advance(time.Second)
	h.shown("Definition", "Default value", "a and #two\u00a0words")
	h.click("Close definition")
	h.tt.Key(ui.Cmd, ui.KeyBracketLeft)
	h.tt.Frame()
	h.showing("p")
	h.clickPart(0, "a #tag and #[[two words]]", "words")
	h.showing("two words")
}

func TestALinkInsideBoldOpens(t *testing.T) {
	h := links(t, "- **see [[Deep]] now**\n", map[string]string{"pages/Deep.md": "- deep\n"})
	h.clickPart(0, "**see [[Deep]] now**", "Deep")
	h.showing("Deep")
}

func TestALinkInATaskOpens(t *testing.T) {
	h := links(t, "- TODO call [[Bob]]\n", map[string]string{"pages/Bob.md": "- bob\n"})
	h.clickPart(0, "TODO call [[Bob]]", "Bob")
	h.showing("Bob")
}

func TestALinkInADeepChildOpens(t *testing.T) {
	h := links(t, "- a\n  - b\n    - c\n      - d has [[Far]]\n", map[string]string{"pages/Far.md": "- far\n"})
	h.clickPart(0, "d has [[Far]]", "Far")
	h.showing("Far")
}

func TestALinkInAPropertyValueOpens(t *testing.T) {
	h := links(t, "type:: [[Project]] work\n\n- body\n", map[string]string{"pages/Project.md": "- projects\n"})
	x, y := h.atRuns(propRuns("[[Project]] work", h.a.th, nil), "Project", 13, 1.3)
	h.tt.ClickAt(x, y)
	h.tt.Frame()
	h.showing("Project")
}

func TestLinksInCodeAreNotLinks(t *testing.T) {
	h := links(t, "- code `[[Nope]]` here\n- ```\n  [[Fenced]]\n  ```\n", nil)
	h.clickPart(0, "code `[[Nope]]` here", "Nope")
	h.showing("p")
	if got := h.input(); got != "code `[[Nope]]` here" {
		t.Fatalf("input %q", got)
	}
	if h.a.g.find("Nope") != nil || h.a.g.find("Fenced") != nil {
		t.Fatal("a page was made for code")
	}
	for _, tk := range tokenize("```\n[[Fenced]]\n```") {
		if tk.kind == tokLink {
			t.Fatalf("link in a fence: %+v", tk)
		}
	}
}

func TestABlockReferenceOpensItsBlockZoomed(t *testing.T) {
	id := "6513e7c4-0000-4000-8000-000000000009"
	h := links(t, "- see (("+id+"))\n", map[string]string{"pages/q.md": "- parent\n  - target text\n    id:: " + id + "\n- other\n"})
	h.clickPart(0, "see (("+id+"))", "target")
	h.showing("q")
	if h.a.zoom == nil || h.a.zoom.Content != "target text" {
		t.Fatalf("zoom %v", h.a.zoom)
	}
}

func TestBackAndForward(t *testing.T) {
	h := links(t, "- see [[Other]] here\n", map[string]string{"pages/Other.md": "- go [[Third]]\n", "pages/Third.md": "- third\n"})
	h.clickPart(0, "see [[Other]] here", "Other")
	h.clickPart(0, "go [[Third]]", "Third")
	h.showing("Third")
	h.tt.Key(ui.Cmd, ui.KeyBracketLeft)
	h.tt.Frame()
	h.showing("Other")
	h.tt.Key(ui.Cmd, ui.KeyBracketLeft)
	h.tt.Frame()
	h.showing("p")
	h.tt.Key(ui.Cmd, ui.KeyBracketLeft) // nothing further back
	h.tt.Frame()
	h.showing("p")
	h.tt.Key(ui.Cmd, ui.KeyBracketRight)
	h.tt.Frame()
	h.showing("Other")
	h.tt.Key(ui.Cmd, ui.KeyBracketRight)
	h.tt.Frame()
	h.showing("Third")
}

func TestBackRestoresTheCaret(t *testing.T) {
	h := links(t, "- see [[Other]] here\n", map[string]string{"pages/Other.md": "- other body\n"})
	h.editAt("see [[Other]] here", 8)
	h.tt.Key(ui.Cmd, ui.KeyO)
	h.tt.Frame()
	h.showing("Other")
	h.tt.Key(ui.Cmd, ui.KeyBracketLeft)
	h.tt.Frame()
	h.showing("p")
	if got := h.input(); got != "see [[Other]] here" || h.a.caret != 8 {
		t.Fatalf("input %q caret %d", got, h.a.caret)
	}
}

func TestClickingPutsTheCaretWhereClicked(t *testing.T) {
	src := "plain words then **bold** end"
	h := links(t, "- "+src+"\n", nil)
	// "the|n": the click lands inside "then", between "the" and "n" or
	// next to it: the caret goes to the nearest character boundary.
	runs := restRuns(src, h.a.th, h.a.g.resolve)
	var shown string
	for _, r := range runs {
		shown += r.span.Text
	}
	box, _ := h.tt.Find(shown)
	l := ui.ShapeRichText(spansOf(runs), ui.Font{Family: fontText, Size: 15, LineHeight: 1.5}, box.W)
	at := strings.Index(shown, "then") + 3
	c := l.Caret(at)
	h.tt.ClickAt(box.X+c.X, box.Y+c.H/2)
	h.tt.Frame()
	if want := strings.Index(src, "then") + 3; h.a.caret != want {
		t.Fatalf("caret %d, want %d", h.a.caret, want)
	}
	// Past the hidden ** the caret maps back into the source.
	h.a.editing = nil
	h.a.outline.Focus()
	h.tt.Frame()
	at = strings.Index(shown, "end") + 1
	c = l.Caret(at)
	h.tt.ClickAt(box.X+c.X, box.Y+c.H/2)
	h.tt.Frame()
	if want := strings.Index(src, "end") + 1; h.a.caret != want {
		t.Fatalf("caret %d, want %d", h.a.caret, want)
	}
}

// A page property at rest has no "::" and no brackets; clicking its text
// edits its value, and Enter writes it through core.
func TestAPagePropertyEditsAsAField(t *testing.T) {
	h := links(t, "type:: [[Project]] work\n\n- body\n", map[string]string{"pages/Project.md": "- projects\n"})
	if h.tt.HasText("type::") || h.tt.HasText("[[Project]]") {
		t.Fatalf("raw text at rest: %q", h.tt.Texts())
	}
	x, y := h.atRuns(propRuns("[[Project]] work", h.a.th, nil), "work", 13, 1.3)
	h.tt.ClickAt(x, y)
	h.tt.Frame()
	if !h.tt.Focused("type") || h.a.supertagEdit == nil || h.a.supertagEdit.text != "[[Project]] work" {
		t.Fatalf("not editing the value: %+v", h.a.supertagEdit)
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("[[Area]]")
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Frame()
	h.tt.Frame()
	h.wantFile("type:: [[Area]]\n\n- body\n")
	if !h.tt.HasText("Area") || h.tt.HasText("[[Area]]") {
		t.Fatalf("after: %q", h.tt.Texts())
	}
	h.key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	h.wantFile("type:: [[Project]] work\n\n- body\n")
}
