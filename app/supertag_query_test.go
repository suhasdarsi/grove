package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSupertagQueryOutlineUsesLiveOriginals(t *testing.T) {
	h := open(t, "pages/Queries.md", map[string]string{
		"pages/Queries.md": "- #projects | Status = active\n- #[[Reading list]] | Author = [[Asha]]\n" +
			"- #projects | Status\n- Update the #projects | then write the release notes.\n",
		"pages/Work.md":         "- Ship the release #projects\n  - Status: Active\n- Archive the brief #projects\n  - Status: Done\n",
		"pages/projects.md":     "- Supertag fields\n  supertag-template:: true\n\t- Status:\n",
		"pages/Reading list.md": "- Supertag fields\n  supertag-template:: true\n\t- Author:\n",
		"pages/Book.md":         "- Read an essay #[[Reading list]]\n  - Author: [[Asha]]\n- Read a novel #[[Reading list]]\n  - Author: [[Morgan]]\n",
	})
	a := h.a
	h.tt.SetSize(1190, 960)
	h.tt.Frame()
	h.shown("Ship the release", "Read an essay", "Use #tag | Field = value")
	h.notShown("Archive the brief", "Read a novel")
	if rows := a.g.taggedBlocks("projects"); len(rows) != 3 {
		t.Fatalf("queries were indexed or the prose was lost: %+v", rows)
	}
	queryPage := a.shown
	branch := queryPage.doc.Blocks[0]
	a.toggleLater(queryPage, branch, a.now, true)
	h.tt.Advance(time.Second)
	h.notShown("Ship the release")
	h.shown("Read an essay")
	a.toggleLater(queryPage, branch, a.now, true)
	h.tt.Frame()
	h.tabTo("Open original in Work")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	source := a.g.find("Work")
	if a.shown != source || a.zoom != source.doc.Blocks[0] {
		t.Fatal("the main query did not open the original outline block")
	}
	h.editAt("Status: Active", len("Status: Active"))
	h.key(ui.Cmd, ui.KeyA)
	h.tt.Type("Status: Done")
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	a.goBack()
	h.tt.Frame()
	h.notShown("Ship the release")
	h.shown("Read an essay")
	if len(branch.Children) != 0 {
		t.Fatal("query materialized results in Markdown")
	}
}

func (h *harness) tabTo(label string) {
	h.t.Helper()
	for range 40 {
		for _, control := range h.tt.AccessAll() {
			if control.Name == label && control.Focused {
				return
			}
		}
		h.key(0, ui.KeyTab)
		h.tt.Frame()
	}
	h.t.Fatalf("could not focus %q from the keyboard", label)
}
