package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// removedOutside is a sync tool removing a file.
func (h *harness) removedOutside(rel string) {
	h.t.Helper()
	if err := os.Remove(filepath.Join(h.a.dir, filepath.FromSlash(rel))); err != nil {
		h.t.Fatal(err)
	}
	h.scanDisk()
}

// Undo after the page on screen was removed outside brings back what the
// file held, not what it held before the last thing typed.
func TestUndoAfterAnOutsideRemovalPutsBackWhatTheFileHeld(t *testing.T) {
	h := openPage(t, "- old\n")
	h.editAt("old", 3)
	h.tt.Type(" edited")
	h.key(0, ui.KeyEscape)
	h.a.flushNow()
	h.removedOutside("pages/p.md")
	h.key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	h.a.flushNow()
	h.wantFileOf("pages/p.md", "- old edited\n")
}

// A file removed while off screen is not written back by undo.
func TestUndoNeverBringsBackAPageRemovedUnseen(t *testing.T) {
	h := open(t, "pages/a.md", map[string]string{"pages/a.md": "- old\n", "pages/b.md": "- b\n"})
	h.editAt("old", 3)
	h.tt.Type(" edited")
	h.key(0, ui.KeyEscape)
	h.a.flushNow()
	h.a.navigate(place{p: h.a.g.find("b")})
	h.tt.Frame()
	h.removedOutside("pages/a.md")
	h.key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	h.a.flushNow()
	if _, err := os.Stat(filepath.Join(h.a.dir, "pages", "a.md")); !os.IsNotExist(err) {
		t.Fatalf("written back: %v", err)
	}
}

// A file removed and then made again, with other text, is not written over
// by undo steps made before it went.
func TestUndoNeverWritesOverAFileMadeAgain(t *testing.T) {
	h := openPage(t, "- old\n")
	h.editAt("old", 3)
	h.tt.Type(" edited")
	h.key(0, ui.KeyEscape)
	h.a.flushNow()
	h.removedOutside("pages/p.md")
	h.syncedIn("pages/p.md", "- recreated\n")
	h.scanDisk()
	h.key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	h.a.flushNow()
	h.wantFileOf("pages/p.md", "- recreated\n")
}

// A sidebar page changed on disk says so, as one removed does.
func TestASidebarPageChangedOutsideSaysSo(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- main\n", "pages/q.md": "- side\n"})
	h.sideEntry("q")
	h.syncedIn("pages/q.md", "- theirs\n")
	h.scanDisk()
	if !strings.Contains(h.a.notice, "q changed on disk") {
		t.Fatalf("notice %q", h.a.notice)
	}
}
