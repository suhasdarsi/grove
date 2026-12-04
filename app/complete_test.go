package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// typeEach types s a character at a time, a frame each, as a person does.
func (h *harness) typeEach(s string) {
	for _, r := range s {
		h.tt.Type(string(r))
		h.tt.Frame()
	}
}

func (h *harness) caretIs(want int) {
	h.t.Helper()
	if h.a.caret != want {
		h.t.Fatalf("caret %d, want %d (text %q)", h.a.caret, want, h.input())
	}
}

func (h *harness) suggestions() []string {
	if h.a.ac == nil {
		return nil
	}
	var out []string
	for _, it := range h.a.ac.items {
		if it.create {
			prefix := pick(h.a.ac.kind == tokTag, "New supertag ", "New page ")
			out = append(out, prefix+it.name)
		} else {
			out = append(out, it.name)
		}
	}
	return out
}

func completing(t *testing.T) *harness {
	h := links(t, "- x\n", map[string]string{
		"pages/Other.md":     "- other body\n",
		"pages/Otherwise.md": "- more\n",
		"pages/two words.md": "- spaced\n",
		"pages/q.md":         "- the target block\n- another\n",
	})
	h.editAt("x", 1)
	return h
}

func TestTypingBracketsClosesThemAndListsPages(t *testing.T) {
	h := completing(t)
	h.typeEach(" [[")
	if got := h.input(); got != "x [[]]" {
		t.Fatalf("input %q", got)
	}
	h.caretIs(4)
	if _, ok := h.tt.Find("Suggestions"); !ok {
		t.Fatalf("no list; texts %q", h.tt.Texts())
	}
	h.typeEach("oth")
	if got := strings.Join(h.suggestions(), "|"); got != "Other|Otherwise|New page oth" {
		t.Fatalf("suggestions %q", got)
	}
	if !h.tt.HasText("Otherwise") || !h.tt.HasText("New page oth") {
		t.Fatalf("texts %q", h.tt.Texts())
	}
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Frame()
	if got := h.input(); got != "x [[Other]]" {
		t.Fatalf("input %q", got)
	}
	h.caretIs(11)
	if h.a.ac != nil {
		t.Fatal("list still open")
	}
	h.wantFileOf("pages/p.md", "- x [[Other]]\n")
}

func TestDownChoosesAndANewNameIsOffered(t *testing.T) {
	h := completing(t)
	h.typeEach("[[othe")
	h.tt.Key(0, ui.KeyDown)
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Frame()
	if got := h.input(); got != "x[[Otherwise]]" {
		t.Fatalf("input %q", got)
	}
	h.tt.Key(0, ui.KeyEnter) // a new block
	h.tt.Frame()
	h.typeEach("[[Brand new")
	if got := strings.Join(h.suggestions(), "|"); got != "New page Brand new" {
		t.Fatalf("suggestions %q", got)
	}
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Frame()
	if got := h.input(); got != "[[Brand new]]" {
		t.Fatalf("input %q", got)
	}
}

func TestSupertagsComplete(t *testing.T) {
	h := links(t, "- x\n", map[string]string{
		"pages/Other.md":   "- Other body\n",
		"pages/twofold.md": "- Ordinary page\n",
		"pages/Already.md": "- Existing #Other and #[[two words]]\n",
	})
	h.editAt("x", 1)
	h.typeEach(" #two")
	if got := strings.Join(h.suggestions(), "|"); got != "two words|New supertag two" {
		t.Fatalf("suggestions %q", got)
	}
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Frame()
	if got := h.input(); got != "x #[[two words]]" {
		t.Fatalf("input %q", got)
	}
	h.typeEach(" #oth")
	h.tt.Key(0, ui.KeyTab)
	h.tt.Frame()
	if got := h.input(); got != "x #[[two words]] #Other" {
		t.Fatalf("input %q", got)
	}
	if h.a.ac != nil {
		t.Fatal("list open after the tag went in")
	}
}

func TestEscapeClosesTheListUntilTheTextChanges(t *testing.T) {
	h := completing(t)
	h.typeEach("[[ot")
	h.tt.Key(0, ui.KeyEscape)
	h.tt.Frame()
	if h.a.ac != nil {
		t.Fatal("still open")
	}
	h.input() // still editing
	h.typeEach("h")
	if h.a.ac == nil {
		t.Fatal("did not reopen")
	}
}

func TestClickingASuggestionPutsItIn(t *testing.T) {
	h := completing(t)
	h.typeEach("[[other")
	box, ok := h.tt.Find("Suggestions")
	if !ok || h.suggestions()[1] != "Otherwise" {
		t.Fatalf("list %v %q", ok, h.suggestions())
	}
	h.tt.ClickAt(box.X+40, box.Y+acPadding+1*acRowH+acRowH/2)
	h.tt.Frame()
	if got := h.input(); got != "x[[Otherwise]]" {
		t.Fatalf("input %q", got)
	}
}

func TestTheListIs280WideWith32Rows(t *testing.T) {
	h := completing(t)
	h.typeEach("[[o")
	h.tt.Advance(popMotion.Duration) // opened: no longer scaled
	box, ok := h.tt.Find("Suggestions")
	if !ok {
		t.Fatal("no list")
	}
	n := len(h.a.ac.items)
	want := float32(n*acRowH + 2*acPadding)
	if near := func(x, y float32) bool { return x-y < 0.01 && y-x < 0.01 }; !near(box.W, acWidth) || !near(box.H, want+1) && !near(box.H, want) {
		t.Fatalf("list %v for %d rows", box, n)
	}
	caret, _ := h.tt.TextCaret()
	if box.Y < caret.Y+caret.H {
		t.Fatalf("list at %v, caret at %v: not under it", box, caret)
	}
}

func TestBlockReferencesComplete(t *testing.T) {
	h := completing(t)
	h.typeEach(" ((")
	if got := h.input(); got != "x (())" {
		t.Fatalf("input %q", got)
	}
	h.typeEach("target")
	if got := strings.Join(h.suggestions(), "|"); got != "the target block" {
		t.Fatalf("suggestions %q", got)
	}
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Frame()
	q := h.a.g.find("q")
	id := q.doc.Blocks[0].ID
	if len(id) != 36 {
		t.Fatalf("id %q", id)
	}
	if got := h.input(); got != "x (("+id+"))" {
		t.Fatalf("input %q", got)
	}
	h.wantFileOf("pages/q.md", "- the target block\n  id:: "+id+"\n- another\n")
	// The reference shows the block's text, as a chip.
	h.a.stopEditing()
	h.tt.Frame()
	h.shown("x the target block")
}

func TestNoCompletionInCode(t *testing.T) {
	h := completing(t)
	h.typeEach(" `[[")
	if h.a.ac != nil {
		t.Fatal("list in code")
	}
	if got := h.input(); got != "x `[[" {
		t.Fatalf("input %q", got)
	}
}

// wantFileOf lets the save delay pass and checks the file at rel.
func (h *harness) wantFileOf(rel, want string) {
	h.t.Helper()
	h.tt.Advance(time.Second)
	for _, p := range h.a.g.byName {
		if p.st != nil {
			p.st.flush()
		}
	}
	data, err := os.ReadFile(filepath.Join(h.a.dir, filepath.FromSlash(rel)))
	if err != nil {
		h.t.Fatal(err)
	}
	if string(data) != want {
		h.t.Fatalf("%s:\ngot:  %q\nwant: %q", rel, data, want)
	}
}

// A caret put inside a link, by a click or by going back, opens no list;
// typing there does.
func TestACaretInALinkOpensNoListUntilTyping(t *testing.T) {
	h := links(t, "- see [[Other]] now\n", map[string]string{"pages/Other.md": "- o\n"})
	h.editAt("see [[Other]] now", 8)
	if h.a.ac != nil {
		t.Fatalf("list open: %q", h.suggestions())
	}
	h.typeEach("t")
	if h.a.ac == nil {
		t.Fatal("typing opened no list")
	}
}

// sel selects runes lo to hi of the block being edited.
func (h *harness) sel(lo, hi int) {
	h.a.wantAnchor, h.a.wantCaret = lo, hi
	h.tt.Frame()
	h.tt.Frame()
}

func TestBracketOverASelectionWrapsItIntoAPageLink(t *testing.T) {
	h := openPage(t, "- read the soil notes today\n- `soil notes` in code\n")
	h.editAt("read the soil notes today", 0)
	h.sel(9, 19) // soil notes
	h.typeEach("[")
	if got := h.input(); got != "read the [soil notes] today" {
		t.Fatalf("one bracket: %q", got)
	}
	if h.a.anchor != 10 || h.a.caret != 20 {
		t.Fatalf("selection %d–%d, want the words still selected", h.a.anchor, h.a.caret)
	}
	h.typeEach("[")
	if got := h.input(); got != "read the [[soil notes]] today" {
		t.Fatalf("two brackets: %q", got)
	}
	h.typeEach("x") // typing over the selection is still plain typing
	if got := h.input(); got != "read the [[x]] today" {
		t.Fatalf("typing over: %q", got)
	}

	h.editAt("`soil notes` in code", 0)
	h.sel(1, 5)
	h.typeEach("[")
	if got := h.input(); got != "`[ notes` in code" {
		t.Fatalf("in code: %q", got)
	}

	h.editAt("read the [[x]] today", 0)
	h.sel(0, 4)
	h.typeEach("(")
	if got := h.input(); got != "(read) the [[x]] today" {
		t.Fatalf("parenthesis: %q", got)
	}
}
