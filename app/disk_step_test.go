package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The ways another program changes q, which the references of the page on
// screen list.
var referrerChanges = map[string]func(h *harness){
	"removed": func(h *harness) { h.removedOutside("pages/q.md") },
	"reloaded": func(h *harness) {
		h.syncedIn("pages/q.md", h.referrer()+", synced\n")
		h.scanDisk()
	},
}

// referrer is q's one block as the tests write it.
func (h *harness) referrer() string { return "- see [[" + h.a.shown.name + "]]" }

// unchangedReferrer checks q is as the other program left it.
func (h *harness) unchangedReferrer(change string) {
	h.t.Helper()
	if change == "reloaded" {
		h.wantFileOf("pages/q.md", h.referrer()+", synced\n")
		return
	}
	if _, err := os.Stat(filepath.Join(h.a.dir, "pages", "q.md")); !os.IsNotExist(err) {
		h.t.Fatalf("q was written back: %v", err)
	}
}

// A page listed only under the references, changed or removed outside,
// does not become the current page: keys on the chosen block act on it.
func TestKeysOnAChosenBlockAfterAReferencingPageChanges(t *testing.T) {
	for change, act := range referrerChanges {
		for _, key := range []string{"delete", "paste"} {
			t.Run(change+" "+key, func(t *testing.T) {
				h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- one\n- two\n", "pages/q.md": "- see [[p]]\n"})
				h.tt.Frame()
				h.editAt("one", 0)
				h.key(0, ui.KeyEscape)
				h.tt.Frame()
				act(h)
				want := "- two\n"
				if key == "paste" {
					h.tt.SetClipboard("- pasted\n")
					h.key(ui.Cmd, ui.KeyV)
					want = "- one\n- pasted\n- two\n"
				} else {
					h.key(0, ui.KeyBackspace)
				}
				h.tt.Frame()
				h.a.flushNow()
				h.wantFileOf("pages/p.md", want)
				h.unchangedReferrer(change)
			})
		}
	}
}

// A task box ticked in the sidebar leaves the keys on the blocks chosen in
// the note acting on the note.
func TestKeysOnAChosenBlockAfterASidebarTick(t *testing.T) {
	for _, key := range []string{"delete", "paste"} {
		t.Run(key, func(t *testing.T) {
			h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- one\n- two\n", "pages/q.md": "- TODO side\n"})
			h.sideEntry("q")
			h.editAt("one", 0)
			h.key(0, ui.KeyEscape)
			h.tt.Frame()
			h.clickNamed("TODO")
			h.tt.Frame()
			h.a.outline.Focus()
			h.tt.Frame()
			want := "- two\n"
			if key == "paste" {
				h.tt.SetClipboard("- pasted\n")
				h.key(ui.Cmd, ui.KeyV)
				want = "- one\n- pasted\n- two\n"
			} else {
				h.key(0, ui.KeyBackspace)
			}
			h.tt.Frame()
			h.a.flushNow()
			h.wantFileOf("pages/p.md", want)
			h.wantFileOf("pages/q.md", "- DONE side\n")
		})
	}
}

// A paste for a block that is not on the current page is refused, not a
// crash.
func TestPasteForABlockNotOnThePageDoesNothing(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- one\n", "pages/q.md": "- side\n"})
	b := h.a.shown.doc.Blocks[0]
	h.a.cur = h.a.g.find("q")
	if h.a.pasteAfter(b, "- pasted\n", false) || h.a.pasteAfter(b, "- pasted\n", true) {
		t.Fatal("pasted")
	}
}

// A file that arrives for a page on screen that had none is not a step of
// undo: there is nothing to go back to but an empty file.
func TestUndoNeverEmptiesAFileThatJustArrived(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- see [[new]]\n"})
	h.a.navigate(place{p: h.a.g.page("new")})
	h.tt.Frame()
	h.syncedIn("pages/new.md", "- arrived\n")
	h.scanDisk()
	h.tt.Frame()
	for range 2 {
		h.key(ui.Cmd, ui.KeyZ)
		h.tt.Frame()
	}
	h.a.flushNow()
	h.wantFileOf("pages/new.md", "- arrived\n")
}

// Nor is one made again for a removed page gone back to: no undo writes an
// empty file, or what the removed one held, over it.
func TestUndoNeverWritesOverARemovedPageMadeAgain(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- old\n", "pages/o.md": "- other\n"})
	h.editAt("old", 3)
	h.tt.Type(" edited")
	h.key(0, ui.KeyEscape)
	h.a.flushNow()
	h.removedOutside("pages/p.md")
	h.a.navigate(place{p: h.a.g.find("o")})
	h.tt.Frame()
	h.a.goBack() // to the removed page, watched again
	h.tt.Frame()
	h.syncedIn("pages/p.md", "- recreated\n")
	h.scanDisk()
	for range 3 {
		h.key(ui.Cmd, ui.KeyZ)
		h.tt.Frame()
	}
	h.a.flushNow()
	h.wantFileOf("pages/p.md", "- recreated\n")
}

// The same when the file made again is read as the page is opened, before
// any check of the disk.
func TestUndoNeverWritesOverAPageMadeAgainAndReadOnOpen(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- old\n", "pages/o.md": "- other\n"})
	h.removedOutside("pages/p.md")
	h.a.navigate(place{p: h.a.g.find("o")})
	h.tt.Frame()
	h.syncedIn("pages/p.md", "- recreated\n")
	h.a.goBack()
	h.tt.Frame()
	h.key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	h.a.flushNow()
	h.wantFileOf("pages/p.md", "- recreated\n")
}

// Redo after undoing an outside removal does nothing: it could only write
// an empty file.
func TestRedoNeverEmptiesARestoredPage(t *testing.T) {
	h := openPage(t, "- old\n")
	h.removedOutside("pages/p.md")
	h.key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	h.a.flushNow()
	h.key(ui.Cmd|ui.Shift, ui.KeyZ)
	h.tt.Frame()
	h.a.flushNow()
	h.wantFileOf("pages/p.md", "- old\n")
}

// After undo writes a removed page back, undo keeps working, whether the
// page was the one edited or one listed under its references.
func TestUndoGoesOnAfterRestoringARemovedPage(t *testing.T) {
	for _, gone := range []string{"p", "q"} {
		t.Run(gone, func(t *testing.T) {
			h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- main\n", "pages/q.md": "- see [[p]]\n"})
			h.tt.Frame()
			h.editAt("main", 4)
			h.tt.Type(" typed")
			h.tt.Frame()
			h.a.flushNow()
			h.removedOutside("pages/" + gone + ".md")
			for range 2 {
				h.key(ui.Cmd, ui.KeyZ)
				h.tt.Frame()
			}
			h.a.flushNow()
			h.wantFileOf("pages/p.md", "- main\n")
			h.wantFileOf("pages/q.md", "- see [[p]]\n")
		})
	}
}

// Undoing an outside removal leaves redo for the edits made since on other
// pages; what was redoable on the removed page is let go of, so it cannot
// write over what was brought back.
func TestRedoOfAnotherPageSurvivesUndoingARemoval(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- one\n", "pages/q.md": "- see [[p]]\n"})
	h.tt.Frame()
	h.removedOutside("pages/q.md")
	h.editAt("one", 3)
	h.tt.Type(" more")
	h.tt.Frame()
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	press := func(mods ui.Modifiers) {
		h.key(mods, ui.KeyZ)
		h.tt.Frame()
		h.a.flushNow()
	}
	press(ui.Cmd) // the typing
	h.wantFileOf("pages/p.md", "- one\n")
	press(ui.Cmd) // the removal
	h.wantFileOf("pages/q.md", "- see [[p]]\n")
	press(ui.Cmd | ui.Shift)
	h.wantFileOf("pages/p.md", "- one more\n")
	h.wantFileOf("pages/q.md", "- see [[p]]\n")
}

func TestRedoLetsGoOfTheRemovedPageOnly(t *testing.T) {
	h := openPage(t, "- old\n")
	h.removedOutside("pages/p.md")
	h.a.edit(h.a.cur.doc.Blocks[0], 0) // typed in the page shown empty
	h.tt.Frame()
	h.tt.Type("new")
	h.tt.Frame()
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	for _, mods := range []ui.Modifiers{ui.Cmd, ui.Cmd, ui.Cmd | ui.Shift, ui.Cmd | ui.Shift} {
		h.key(mods, ui.KeyZ)
		h.tt.Frame()
		h.a.flushNow()
	}
	h.wantFileOf("pages/p.md", "- old\n")
}
