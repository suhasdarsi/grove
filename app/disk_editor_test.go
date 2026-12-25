package main

import (
	"regexp"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Each editor and list of fields and types, left open over a change to a
// page listed under the references: how it is opened on Notes, how it is
// finished, and what Notes then holds.
var openEditors = []struct {
	name, notes  string
	open, finish func(*harness)
	want         string
}{
	{
		name:  "empty field row",
		notes: kettle + "- Dune #Book\n  - Press: Ace\n",
		open: func(h *harness) {
			h.click("Set Status")
			h.tt.Frame()
			h.typeEach("rea")
		},
		finish: func(h *harness) {
			h.typeEach("d")
			h.key(0, ui.KeyEnter)
		},
		want: kettle + "- Dune #Book\n  - Press: Ace\n  - Status: read\n",
	},
	{
		name:  "from type field",
		notes: kettle + "- Dune #Book\n  - Status: read\n",
		open: func(h *harness) {
			h.editPress(nil, "Set Press")
			h.typeEach("ac")
		},
		finish: func(h *harness) { h.key(0, ui.KeyEnter) },
		want:   kettle + "- Dune #Book\n  - Status: read\n  - Press: [[Ace]]\n",
	},
	{
		name:  "@ list",
		notes: "- Dune\n",
		open: func(h *harness) {
			h.editAt("Dune", 4)
			h.typeEach(" @Ac")
		},
		finish: func(h *harness) { h.key(0, ui.KeyEnter) },
		want:   "- Dune [[Ace]]\n",
	},
	{
		name:  "> list",
		notes: "- Dune #Book\n  - \n",
		open: func(h *harness) {
			h.emptyChild()
			h.typeEach(">Sta")
		},
		finish: func(h *harness) {
			h.key(0, ui.KeyEnter)
			h.tt.Frame()
			h.typeEach("read")
		},
		want: "- Dune #Book\n  - Status: read\n",
	},
	{
		name:  "property editor",
		notes: "- Dune\n  colour:: red\n",
		open:  editColour,
		finish: func(h *harness) {
			h.typeEach("sh")
			h.key(0, ui.KeyEnter)
		},
		want: "- Dune\n  colour:: reddish\n",
	},
}

// editColour opens the editor of the first block's property and types on.
func editColour(h *harness) {
	b := h.a.cur.doc.Blocks[0]
	h.a.editProp(h.a.cur, b, 0, b.Properties[0])
	h.tt.Frame()
	h.tt.Frame()
	h.key(0, ui.KeyRight)
	h.typeEach("di")
}

// An editor or list open while a page listed under the references is
// changed or removed outside goes on writing its own page only.
func TestAnOpenFieldEditorOrListAfterAReferencingPageChanges(t *testing.T) {
	for _, e := range openEditors {
		for change, act := range referrerChanges {
			t.Run(e.name+" "+change, func(t *testing.T) {
				h := makerGraph(t, e.notes, map[string]string{"pages/q.md": "- see [[Notes]]\n"})
				h.tt.Frame()
				e.open(h)
				act(h)
				e.finish(h)
				h.commit()
				h.wantFileOf("pages/Notes.md", e.want)
				h.unchangedReferrer(change)
			})
		}
	}
}

// A block of the reloaded page chosen from an @ list already open is the
// one referred to.
func TestAnAtListOffersTheBlockOfAReloadedPage(t *testing.T) {
	const pot = "- Red Pot #Maker\n"
	h := makerGraph(t, "- Dune\n", map[string]string{"pages/q.md": "- see [[Notes]]\n" + pot})
	h.tt.Frame()
	h.editAt("Dune", 4)
	h.typeEach(" @Red")
	h.syncedIn("pages/q.md", "- see [[Notes]], synced\n"+pot)
	h.scanDisk()
	h.key(0, ui.KeyEnter)
	h.commit()
	m := regexp.MustCompile(`^- Dune ` + blockLink + `\n$`).FindStringSubmatch(h.fileOf("pages/Notes.md"))
	if m == nil {
		t.Fatalf("Notes: %q", h.fileOf("pages/Notes.md"))
	}
	h.wantFileOf("pages/q.md", "- see [[Notes]], synced\n"+pot+"  id:: "+m[1]+"\n")
}
