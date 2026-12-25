package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// A rename that fails and undoes itself leaves the disk, the open pages,
// undo's steps and the favorites as they were, and can be tried again.
func TestAFailedRenameInTheAppLeavesEverythingAsItWas(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root writes anywhere")
	}
	// zz.md is a link into a folder that can't be written: the last page
	// rewritten fails.
	away := t.TempDir()
	if err := os.WriteFile(filepath.Join(away, "zz.md"), []byte("- see [[Old name]]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := renaming(t)
	if err := os.Symlink(filepath.Join(away, "zz.md"), filepath.Join(h.a.dir, "pages", "zz.md")); err != nil {
		t.Skip(err)
	}
	h.scanDisk()
	h.a.toggleFavorite("Old name")
	h.a.notice = "" // a notice moves the title down, from under clickTitle
	h.tt.Frame()
	h.editAt("the page body", 13)
	h.tt.Type(", typed")
	h.tt.Key(0, ui.KeyEscape)
	h.tt.Frame()
	os.Chmod(away, 0o555)
	t.Cleanup(func() { os.Chmod(away, 0o755) })
	h.retitle("Old name", "New name", ui.KeyEnter)
	if !strings.Contains(h.a.notice, "Could not rename") || !strings.Contains(h.a.notice, "nothing was renamed") {
		t.Fatalf("notice %q", h.a.notice)
	}
	h.showing("Old name")
	if h.exists("pages/New name.md") {
		t.Fatal("the new page was left behind")
	}
	h.wantFileOf("pages/a.md", "- see [[old name]] and #[[Old name]]\n")
	h.wantFileOf("pages/zz.md", "- see [[Old name]]\n")
	if got, _ := core.ReadConfig(h.a.dir); len(got.Favorites) != 1 || got.Favorites[0] != "Old name" {
		t.Fatalf("favorites %q", got.Favorites)
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	h.wantFileOf("pages/Old name.md", "- the page body\n")

	os.Chmod(away, 0o755)
	h.a.notice = ""
	h.tt.Frame()
	h.retitle("Old name", "New name", ui.KeyEnter)
	h.showing("New name")
	h.wantFileOf("pages/a.md", "- see [[New name]] and #[[New name]]\n")
	h.wantFileOf("pages/zz.md", "- see [[New name]]\n")
	if got, _ := core.ReadConfig(h.a.dir); len(got.Favorites) != 1 || got.Favorites[0] != "New name" || !h.a.isFavorite("New name") {
		t.Fatalf("favorites %q, app %q", got.Favorites, h.a.favorites)
	}
}

// Cmd+Z renaming back, failing and undone, is there to try again.
func TestAFailedUndoOfARenameCanBeTriedAgain(t *testing.T) {
	h := renaming(t)
	h.retitle("Old name", "New name", ui.KeyEnter)
	was := coreRename
	t.Cleanup(func() { coreRename = was })
	coreRename = func(*core.Graph, string, string) error { return errors.New("disk full; nothing was renamed") }
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	h.showing("New name")
	coreRename = was
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	h.showing("Old name")
}

// What a rename could not undo is what the app then shows, indexes and
// writes on from: no step of undo writes the old text back.
func TestAPartlyUndoneRenameIsReadBack(t *testing.T) {
	h := renaming(t)
	h.a.openPage(h.a.g.find("a"))
	h.tt.Frame()
	h.editAt("see [[old name]] and #[[Old name]]", 0)
	h.tt.Type("I ")
	h.tt.Key(0, ui.KeyEscape)
	h.tt.Frame()
	if len(h.a.undo) == 0 {
		t.Fatal("no step to undo")
	}
	was := coreRename
	t.Cleanup(func() { coreRename = was })
	coreRename = func(g *core.Graph, old, name string) error {
		if err := was(g, old, name); err != nil {
			return err
		}
		// a.md could not be put back; the old page is there again.
		h.syncedIn("pages/Old name.md", "- the page body\n")
		return errors.New("disk full; the rename could only partly be undone: pages/a.md")
	}
	if h.a.renamePage(h.a.g.find("Old name"), "New name") {
		t.Fatal("renamed")
	}
	h.tt.Frame()
	if !strings.Contains(h.a.notice, "partly") {
		t.Fatalf("notice %q", h.a.notice)
	}
	if p := h.a.g.find("New name"); p == nil || !p.exists {
		t.Fatal("the kept new page is not a page")
	}
	if got := len(h.a.g.linked["new name"]); got != 1 {
		t.Fatalf("%d pages link to the new name", got)
	}
	if len(h.a.undo) != 0 {
		t.Fatal("undo would write over what was left")
	}
	h.editAt("I see [[New name]] and #[[New name]]", 0)
	h.tt.Type("so ")
	h.wantFileOf("pages/a.md", "- so I see [[New name]] and #[[New name]]\n")
}
