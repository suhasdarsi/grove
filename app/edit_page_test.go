package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// sideEntry puts the page named name in the right sidebar, in a window
// wide enough to show it.
func (h *harness) sideEntry(name string) *pageState {
	h.t.Helper()
	p := h.a.g.find(name)
	h.a.pushPane(paneEntry{p: p})
	h.tt.SetSize(1600, 900)
	h.tt.Advance(time.Second)
	return p
}

// scanDisk takes in what another program did to the notes, as the watcher
// does.
func (h *harness) scanDisk() {
	h.t.Helper()
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	h.tt.Frame()
}

// syncedIn is a sync tool writing a file.
func (h *harness) syncedIn(rel, content string) {
	h.t.Helper()
	path := filepath.Join(h.a.dir, filepath.FromSlash(rel))
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		h.t.Fatal(err)
	}
	later := time.Now().Add(time.Minute)
	os.Chtimes(path, later, later)
}

// A page whose blocks the note lists under its references, changed on disk
// while a block of the note is edited, does not take what is typed next.
func TestAReferencingPageReloadedKeepsTypingOnTheEditedBlock(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- main\n", "pages/q.md": "- see [[p]]\n"})
	h.tt.Frame()
	h.editAt("main", 4)
	h.syncedIn("pages/q.md", "- see [[p]], synced\n")
	h.scanDisk()
	h.tt.Type(" typed")
	h.tt.Frame()
	h.a.flushNow()
	h.wantFileOf("pages/p.md", "- main typed\n")
	h.wantFileOf("pages/q.md", "- see [[p]], synced\n")
}

// The source page of a task Today carries, changed on disk while a block
// of today is edited, does not take what is typed next.
func TestACarriedTasksPageReloadedKeepsTypingOnToday(t *testing.T) {
	h := dailyHarness(t, map[string]string{
		"journals/2026_12_01.md": "- note\n",
		"journals/2026_11_30.md": "- TODO carried\n  due:: 2026-11-30\n",
	})
	h.tt.Frame()
	h.editAt("note", 4)
	h.syncedIn("journals/2026_11_30.md", "- TODO carried, synced\n  due:: 2026-11-30\n")
	h.scanDisk()
	h.tt.Type(" typed")
	h.tt.Frame()
	h.a.flushNow()
	h.wantFileOf("journals/2026_12_01.md", "- note typed\n")
	h.wantFileOf("journals/2026_11_30.md", "- TODO carried, synced\n  due:: 2026-11-30\n")
}

// A sidebar page changed on disk while one of its blocks is edited keeps
// the editor in the sidebar, and says the page changed.
func TestASidebarPageReloadedKeepsItsEditor(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- main\n", "pages/q.md": "- side\n"})
	h.sideEntry("q")
	side := h.a.pane[0].s
	h.click("side")
	h.tt.Frame()
	h.tt.Key(0, ui.KeyEnd)
	if h.a.editIn != side || !h.tt.Focused("block") {
		t.Fatal("not editing in the sidebar")
	}
	h.syncedIn("pages/q.md", "- side\n- two\n")
	h.scanDisk()
	if h.a.editing == nil || h.a.editIn != side {
		t.Fatalf("the editor left the sidebar: editing %v", h.a.editing != nil)
	}
	h.tt.Type(" typed")
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Frame()
	h.a.flushNow()
	h.wantFileOf("pages/p.md", "- main\n")
	h.wantFileOf("pages/q.md", "- side typed\n- \n- two\n")
}

// A quiet undo step (a tag's colour) keeps the editor of the page it puts
// back, though something else moved the current page.
func TestAQuietUndoKeepsTheEditorOfItsPage(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- main\n", "pages/q.md": "- side\n"})
	h.editAt("main", 4)
	p := h.a.shown
	before := p.doc.Clone()
	h.a.cur = h.a.g.find("q")
	h.a.restore(snapshot{s: h.a.sheet, p: p, doc: before, quiet: true})
	h.tt.Frame()
	h.tt.Type(" typed")
	h.tt.Frame()
	h.a.flushNow()
	h.wantFileOf("pages/p.md", "- main typed\n")
}
