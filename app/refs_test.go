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
	h.shown("3 linked references", "1 unlinked reference") // shut, with its count
	got := strings.Join(h.refRows(), " | ")
	want := "Nov 29th, 2026: [[Gardening]] daily | apples: see [[gardening]] | apples: child under it | bees: #Gardening here | bees: [[Gardening]] again, inside"
	if got != want {
		t.Fatalf("references:\n%s\nwant\n%s", got, want)
	}
	h.notShown("no link here", "all about gardening tips")
	// The pages in order, journals first.
	j, _ := h.tt.Find("From Nov 29, 2026")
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
	h.a.openPage(h.a.g.find("apples"))
	h.tt.Frame()
	h.a.openPage(h.a.g.find("Gardening"))
	h.tt.Frame()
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
	h.click("1 unlinked reference")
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

// A page nothing links to or mentions has no references section at all,
// the unlinked one included: it is hidden when empty.
func TestAPageWithNoReferencesShowsNoReferencesSection(t *testing.T) {
	h := links(t, "- nothing links here\n", nil)
	h.tt.Frame()
	for _, s := range h.tt.Texts() {
		if strings.Contains(strings.ToLower(s), "linked reference") {
			t.Fatalf("label %q on a page nothing links to", s)
		}
	}
}

func TestTodaysReferencesStayVisibleWhenCarriedTasksAreCollapsed(t *testing.T) {
	const linked = "Draft notes for [[Dec 1st, 2026]]"
	const linkedShown = "Draft notes for Dec 1st, 2026" // brackets hidden at rest
	const unlinked = "Review the Dec 1st, 2026 agenda"
	h := dailyHarness(t, map[string]string{
		"journals/2026_12_01.md": "- Today's notes\n- [[Action Item]]\n  collapsed:: true\n",
		"pages/Project.md": "- TODO " + linked + "\n  due:: 2026-12-01\n" +
			"- TODO " + unlinked + "\n  due:: 2026-12-01\n",
	})
	h.a.goDay(todayDaily)
	h.tt.SetSize(1360, 1050)
	h.tt.Frame()

	h.shown("1 linked reference", linkedShown)
	h.notShown(unlinked)
	h.click("1 unlinked reference")
	h.shown("1 unlinked reference", unlinked)

	refs := []string{"Project: TODO " + linked, "Project: TODO " + unlinked}
	check := func(wantProjections int) {
		t.Helper()
		got := h.refRows()
		// Each regular reference appears once, including when the same task
		// is rendered as a separate carried occurrence.
		for _, want := range refs {
			count := 0
			for _, row := range got {
				if row == want {
					count++
				}
			}
			if count != 1 {
				t.Fatalf("expected one regular reference to %q, got %v", want, got)
			}
		}
		projected := 0
		for _, it := range h.a.items {
			if it.kind == itemProjection && marker(it.projection.b.Content) == "TODO" {
				projected++
			}
		}
		if projected != wantProjections {
			t.Fatalf("got %d carried tasks, want %d", projected, wantProjections)
		}
	}
	check(0)
	h.click("Expand")
	h.shown("1 linked reference", "1 unlinked reference")
	check(2)
}
