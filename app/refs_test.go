package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

func gardening(t *testing.T) *harness {
	return open(t, "pages/Gardening.md", map[string]string{
		"pages/Gardening.md":     "- my own [[Gardening]] notes\n",
		"pages/apples.md":        "- see [[gardening]]\n  - child under it\n- no link here\n",
		"pages/bees.md":          "- #Gardening here\n  - [[Gardening]] again, inside\n",
		"pages/cider.md":         "- all about gardening tips\n",
		"journals/2026_11_29.md": "- [[Gardening]] daily\n",
	})
}

// refRows are the rows under the references, as "page: text".
func (h *harness) refRows() []string {
	h.a.flatten()
	var out []string
	for _, r := range h.a.rows {
		if r.ref {
			out = append(out, r.p.name+": "+r.b.Content)
		}
	}
	return out
}

func TestLinkedReferencesAreGroupedByPage(t *testing.T) {
	h := gardening(t)
	h.tt.Frame()
	h.shown("3 linked references", "Unlinked references")
	got := strings.Join(h.refRows(), " | ")
	want := "Nov 29th, 2026: [[Gardening]] daily | apples: see [[gardening]] | apples: child under it | bees: #Gardening here | bees: [[Gardening]] again, inside"
	if got != want {
		t.Fatalf("references:\n%s\nwant\n%s", got, want)
	}
	h.notShown("no link here", "all about gardening tips")
	// The pages in order, journals first.
	j, _ := h.tt.Find("From Nov 29th, 2026")
	ap, _ := h.tt.Find("From apples")
	be, _ := h.tt.Find("From bees")
	if !(j.Y < ap.Y && ap.Y < be.Y) || j.H == 0 {
		t.Fatalf("groups at %v %v %v", j, ap, be)
	}
	// In body type.
	box, _ := h.tt.Find("child under it")
	if box.H != tsBody.line {
		t.Fatalf("reference text %v, want %v tall", box, tsBody.line)
	}
}

func TestEditingAReferenceWritesItsPage(t *testing.T) {
	h := gardening(t)
	h.editAt("child under it", len("child under it"))
	if h.a.cur.name != "apples" || h.a.shown.name != "Gardening" {
		t.Fatalf("editing on %q, showing %q", h.a.cur.name, h.a.shown.name)
	}
	h.tt.Type(", edited")
	h.wantFileOf("pages/apples.md", "- see [[gardening]]\n  - child under it, edited\n- no link here\n")
	// Undo stays here.
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	h.showing("Gardening")
	h.wantFileOf("pages/apples.md", "- see [[gardening]]\n  - child under it\n- no link here\n")
}

func TestAReferenceEditedOutStaysWhileEdited(t *testing.T) {
	h := gardening(t)
	h.editAt("see [[gardening]]", len("see [[gardening]]"))
	for range "[[gardening]]" {
		h.tt.Key(0, ui.KeyBackspace)
		h.tt.Frame()
	}
	if h.a.ac != nil {
		t.Fatal("the list stayed open with no brackets left")
	}
	h.typeEach("nothing")
	h.wantFileOf("pages/apples.md", "- see nothing\n  - child under it\n- no link here\n")
	h.tt.Frame()
	if got := strings.Join(h.refRows(), " | "); !strings.Contains(got, "apples: see nothing") {
		t.Fatalf("the block went away while edited: %s", got)
	}
	h.shown("2 linked references")
	// Shown again, it is gone.
	h.a.stopEditing()
	h.click("apples")
	h.click("Gardening")
	if got := strings.Join(h.refRows(), " | "); strings.Contains(got, "see nothing") {
		t.Fatalf("still listed: %s", got)
	}
}

func TestEnterInAReferenceKeepsTheNewBlockListed(t *testing.T) {
	h := gardening(t)
	h.editAt("#Gardening here", len("#Gardening here"))
	h.tt.Key(0, ui.KeyEnter) // it has children: the new block is its first child
	h.tt.Frame()
	h.tt.Type("new one")
	h.tt.Frame()
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Frame()
	h.tt.Key(ui.Shift, ui.KeyTab)
	h.tt.Frame()
	h.tt.Type("a sibling")
	h.wantFileOf("pages/bees.md", "- #Gardening here\n  - new one\n- a sibling\n  - [[Gardening]] again, inside\n")
	h.tt.Frame()
	if got := strings.Join(h.refRows(), " | "); !strings.Contains(got, "bees: a sibling") {
		t.Fatalf("the new block is not listed: %s", got)
	}
	if h.a.editing == nil || h.a.editing.Content != "a sibling" {
		t.Fatal("not editing the new block")
	}
}

func TestBackspaceDoesNotMergeAReferenceIntoTheRowAbove(t *testing.T) {
	h := gardening(t)
	h.editAt("#Gardening here", 0)
	h.tt.Key(0, ui.KeyBackspace)
	h.tt.Frame()
	h.tt.Advance(saveDelay * 3)
	h.wantFileOf("pages/apples.md", "- see [[gardening]]\n  - child under it\n- no link here\n")
	h.wantFileOf("pages/bees.md", "- #Gardening here\n  - [[Gardening]] again, inside\n")
}

func TestUnlinkedReferencesOpenWhenClicked(t *testing.T) {
	h := gardening(t)
	h.tt.Frame()
	h.notShown("all about gardening tips")
	h.click("Unlinked references")
	h.shown("1 unlinked reference", "all about gardening tips")
	if got := strings.Join(h.refRows(), " | "); !strings.HasSuffix(got, "cider: all about gardening tips") {
		t.Fatalf("references %s", got)
	}
	h.editAt("all about gardening tips", 0)
	h.tt.Type("Read ")
	h.wantFileOf("pages/cider.md", "- Read all about gardening tips\n")
	h.click("1 unlinked reference")
	h.notShown("Read all about gardening tips")
}

func TestReferencesFollowChangesToOtherPages(t *testing.T) {
	h := gardening(t)
	h.tt.Frame()
	h.shown("3 linked references")
	c := h.a.g.find("cider")
	if err := core.ApplyOps(c.doc, []core.Op{{Op: "set_content", At: []int{0}, Content: "now [[Gardening]] cider"}}); err != nil {
		t.Fatal(err)
	}
	h.a.markDirty(c)
	h.a.save(c)
	h.tt.Frame()
	h.shown("4 linked references")
}

func TestAReferencePageNameOpensIt(t *testing.T) {
	h := gardening(t)
	h.tt.Frame()
	h.click("From bees")
	h.tt.Frame()
	h.showing("bees")
}

func TestAPageWithNoReferencesShowsOnlyTheUnlinkedSection(t *testing.T) {
	h := links(t, "- nothing links here\n", nil)
	h.tt.Frame()
	h.shown("Unlinked references")
	for _, s := range h.tt.Texts() {
		if strings.Contains(s, "linked reference") && !strings.Contains(strings.ToLower(s), "unlinked") {
			t.Fatalf("label %q on a page nothing links to", s)
		}
	}
}
