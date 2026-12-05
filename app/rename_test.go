package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func renaming(t *testing.T) *harness {
	h := open(t, "pages/Old name.md", map[string]string{
		"pages/Old name.md": "- the page body\n",
		"pages/a.md":        "- see [[old name]] and #[[Old name]]\n",
		"pages/b.md":        "- `[[Old name]]` in code stays\n- plain Old name stays\n",
	})
	h.tt.Frame()
	return h
}

// retitle clicks the title, puts name in and ends with key.
func (h *harness) retitle(old, name string, key ui.Key) {
	h.t.Helper()
	h.clickTitle()
	if !h.tt.Focused("title") {
		h.t.Fatalf("the title is not being edited; texts %q", h.tt.Texts())
	}
	for range old {
		h.tt.Key(0, ui.KeyBackspace)
	}
	h.tt.Type(name)
	h.tt.Key(0, key)
	h.tt.Frame()
	h.tt.Frame()
}

// clickTitle clicks the page's title: 48 from the note's top, 64 from its
// left (DESIGN.md section 4); the sidebar lists the same name.
func (h *harness) clickTitle() {
	h.tt.ClickAt(columnLeft(h)+12, headerH+24+tsTitle.line/2)
	h.tt.Frame()
}

// columnLeft is the content column's left edge: the note's item,
// centered, plus its gutter.
func columnLeft(h *harness) float32 {
	w := float32(h.tt.Image().Bounds().Dx())
	note := w - pick(h.a.sideHidden, 0, float32(sidebarW))
	item := min(note, itemMaxW)
	return w - note + (note-item)/2 + colLeft
}

func (h *harness) exists(rel string) bool {
	_, err := os.Stat(filepath.Join(h.a.dir, filepath.FromSlash(rel)))
	return err == nil
}

func TestRenamingFromTheTitleMovesTheFileAndEveryLink(t *testing.T) {
	h := renaming(t)
	h.retitle("Old name", "New name", ui.KeyEnter)
	h.showing("New name")
	if h.exists("pages/Old name.md") || !h.exists("pages/New name.md") {
		t.Fatal("the file did not move")
	}
	h.wantFileOf("pages/New name.md", "- the page body\n")
	h.wantFileOf("pages/a.md", "- see [[New name]] and #[[New name]]\n")
	h.wantFileOf("pages/b.md", "- `[[Old name]]` in code stays\n- plain Old name stays\n")
	h.shown("1 linked reference", "New name")
	if h.a.g.find("old name") != nil {
		t.Fatal("the old name is still a page")
	}
	// Grove's copy is the disk's: editing a.md now keeps the new link.
	h.a.openPage(h.a.g.find("a"))
	h.tt.Frame()
	h.editAt("see [[New name]] and #[[New name]]", 0)
	h.tt.Type("I ")
	h.wantFileOf("pages/a.md", "- I see [[New name]] and #[[New name]]\n")
	if h.a.notice != "" && strings.Contains(h.a.notice, "changed on disk") {
		t.Fatalf("notice %q", h.a.notice)
	}
}

func TestUndoRenamesBack(t *testing.T) {
	h := renaming(t)
	h.retitle("Old name", "New name", ui.KeyEnter)
	if !strings.Contains(h.a.notice, "⌘Z") {
		t.Fatalf("notice %q", h.a.notice)
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	h.showing("Old name")
	if !h.exists("pages/Old name.md") || h.exists("pages/New name.md") {
		t.Fatal("the file did not move back")
	}
	h.wantFileOf("pages/a.md", "- see [[Old name]] and #[[Old name]]\n")
}

func TestEscapeKeepsTheName(t *testing.T) {
	h := renaming(t)
	h.retitle("Old name", "Other", ui.KeyEscape)
	h.showing("Old name")
	if !h.exists("pages/Old name.md") {
		t.Fatal("renamed")
	}
}

func TestLeavingTheTitleRenames(t *testing.T) {
	h := renaming(t)
	h.clickTitle()
	h.tt.Type("!")
	h.click("the page body") // elsewhere
	h.tt.Frame()
	h.tt.Frame()
	h.showing("Old name!")
	h.wantFileOf("pages/a.md", "- see [[Old name!]] and #[[Old name!]]\n")
}

func TestRenamingOnlyTheCase(t *testing.T) {
	h := renaming(t)
	h.retitle("Old name", "OLD NAME", ui.KeyEnter)
	h.showing("OLD NAME")
	h.wantFileOf("pages/OLD NAME.md", "- the page body\n")
	entries, _ := os.ReadDir(filepath.Join(h.a.dir, "pages"))
	for _, e := range entries {
		if e.Name() == "Old name.md" {
			t.Fatal("the old file is still listed")
		}
	}
}

func TestANameInUseIsRefused(t *testing.T) {
	h := renaming(t)
	h.retitle("Old name", "a", ui.KeyEnter)
	h.showing("Old name")
	if !strings.Contains(h.a.notice, "exists already") {
		t.Fatalf("notice %q", h.a.notice)
	}
	h.wantFileOf("pages/a.md", "- see [[old name]] and #[[Old name]]\n")
}

func TestAJournalTitleIsNotRenamed(t *testing.T) {
	h := openJournal(t, map[string]string{"journals/2026_11_29.md": "- yesterday\n"})
	h.a.goDay("2026-11-29")
	h.tt.Frame()
	h.clickTitle()
	if h.tt.Focused("title") {
		t.Fatal("a journal's title is editable")
	}
}

func TestRenamingAPageWithNoFile(t *testing.T) {
	h := links(t, "- see [[Nowhere]]\n", nil)
	h.clickPart(0, "see [[Nowhere]]", "Nowhere")
	h.showing("Nowhere")
	h.retitle("Nowhere", "Somewhere", ui.KeyEnter)
	h.showing("Somewhere")
	h.wantFileOf("pages/p.md", "- see [[Somewhere]]\n")
	h.a.closeAll()
	h.noFile("pages/Somewhere.md")
}
