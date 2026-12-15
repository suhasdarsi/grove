package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// trashHarness has pages x (deleted twice: two deletions of one name),
// Gone and Old deleted, and Keep, with Trash open.
func trashHarness(t *testing.T) *harness {
	h := open(t, "pages/Keep.md", map[string]string{
		"pages/Keep.md": "- keep\n",
		"pages/x.md":    "- first\n",
		"pages/Gone.md": "- gone\n",
		"pages/Old.md":  "- old\n",
	})
	h.tt.SetSize(1200, 800)
	h.tt.Frame()
	del := func(name string) {
		h.a.deletePage(h.a.g.find(name))
		h.tt.Frame()
	}
	del("x")
	time.Sleep(10 * time.Millisecond) // a later deletion is newer
	os.WriteFile(filepath.Join(h.a.dir, "pages", "x.md"), []byte("- second\n"), 0o644)
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	del("x")
	h.a.navigate(place{pages: pagesTrash})
	h.tt.Frame()
	return h
}

// trashCount is the Trash count as assistive technology reads it.
func trashCount(h *harness) int {
	h.tt.Frame()
	for n := 1; n < 20; n++ {
		if _, ok := h.tt.Access(plural(n, "page")); ok {
			return n
		}
	}
	return 0
}

func TestSidebarSettingsOpensTrashAndRestoresAPage(t *testing.T) {
	h := trashHarness(t)
	h.a.navigate(place{p: h.a.g.find("Keep")})
	h.tt.Advance(time.Second)
	h.notShown("Trash")
	footer, ok := h.tt.AccessByRole(ui.RoleButton, "Settings")
	if !ok || footer.Bounds.Y+footer.Bounds.H < 780 {
		t.Fatalf("Settings is not at the bottom of the 800pt sidebar: %+v", footer)
	}
	h.click("Settings")
	h.tt.Frame()
	tab, ok := h.tt.AccessByRole(ui.RoleTab, "Trash")
	if !ok {
		t.Fatal("Trash is missing from Settings")
	}
	h.tt.ClickAt(tab.Bounds.X+tab.Bounds.W/2, tab.Bounds.Y+tab.Bounds.H/2)
	h.tt.Frame()
	if !h.a.settingsOpen || h.a.settingsTab != settingsTrash || trashCount(h) != 2 {
		t.Fatal("the Trash tab did not show the deleted notes")
	}
	renderSupertag(t, h, "GROVE_TRASH_SETTINGS_PREVIEW")
	h.click("Empty Trash")
	h.tt.Frame()
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	if !h.a.settingsOpen || h.a.trashAsk != nil || trashCount(h) != 2 {
		t.Fatal("Escape should cancel the confirmation and stay in Trash")
	}
	h.click("Restore x")
	h.tt.Frame()
	if got := h.fileOf("pages/x.md"); got != "- second\n" || trashCount(h) != 1 {
		t.Fatalf("restored %q, remaining %d", got, trashCount(h))
	}
	h.click("Back to notes")
	h.tt.Frame()
	if h.a.settingsOpen || h.a.shown.name != "Keep" {
		t.Fatal("Settings did not return to the original note")
	}
}

func TestTrashListsDeletedPagesAndTellsRepeatsApart(t *testing.T) {
	h := trashHarness(t)
	if trashCount(h) != 2 {
		t.Fatalf("count %d", trashCount(h))
	}
	h.shown("Trash", "2 pages", "From Pages") // the folder, not the .recycle path
	h.notShown(".recycle/pages_x.md", ".recycle/2/pages_x.md")
	if len(h.a.trash) != 2 || h.a.trash[0].File != core.RecycleDir+"/2/pages_x.md" {
		t.Fatalf("newest first: %+v", h.a.trash)
	}
	// Reachable from the palette as a command.
	h.a.navigate(place{journal: true})
	h.a.openPalette()
	h.tt.Frame()
	h.tt.Type("trash")
	h.tt.Frame()
	found := -1
	for i, it := range h.a.pal.items {
		if it.kind == palCommand && it.cmd == "trash" {
			found = i
		}
	}
	if found < 0 {
		t.Fatalf("no Trash in the palette: %+v", h.a.pal.items)
	}
	h.a.openItem(h.a.pal.items[found])
	h.tt.Frame()
	if h.a.pageList != pagesTrash {
		t.Fatal("the palette did not open Trash")
	}
}

func TestTrashRestoresAndAsksForAnotherNameWhenTaken(t *testing.T) {
	h := trashHarness(t)
	h.key(0, ui.KeyEnter) // the newest: the second x
	h.tt.Frame()
	if got := h.fileOf("pages/x.md"); got != "- second\n" || h.a.g.find("x") == nil || !h.a.g.find("x").exists {
		t.Fatalf("restored %q", got)
	}
	if !strings.Contains(h.a.notice, `Restored "x" to pages/x.md`) || trashCount(h) != 1 {
		t.Fatalf("notice %q, count %d", h.a.notice, trashCount(h))
	}
	// The first x: its name is taken now. Never over it: Restore as….
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	ask := h.a.trashAsk
	if ask == nil || ask.kind != askRestoreAs || h.fileOf("pages/x.md") != "- second\n" {
		t.Fatalf("ask %+v", ask)
	}
	h.shown(`"x" is taken. Restore as`)
	h.key(ui.Cmd, ui.KeyA) // the field has the keys: its name typed over
	h.tt.Type("x old")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.tt.Frame()
	if got := h.fileOf("pages/x old.md"); got != "- first\n" || !strings.Contains(h.a.notice, `as "x old"`) {
		t.Fatalf("restored as: %q, notice %q", got, h.a.notice)
	}
	if h.a.g.find("x old") == nil || trashCount(h) != 0 {
		t.Fatalf("not taken in: count %d", trashCount(h))
	}
	h.shown("Trash is empty.")
}

func TestTrashDeletesOneForGoodThenEmpties(t *testing.T) {
	h := trashHarness(t)
	h.key(0, ui.KeyDown) // the older x
	h.key(0, ui.KeyBackspace)
	h.tt.Frame()
	h.shown(`Delete "x" for good? 1 page: its file is removed from grove/.recycle and cannot be restored.`)
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if _, err := os.Stat(filepath.Join(h.a.dir, core.RecycleDir, "pages_x.md")); err == nil {
		t.Fatal("not deleted")
	}
	if _, err := os.Stat(filepath.Join(h.a.dir, core.RecycleDir, "2", "pages_x.md")); err != nil || trashCount(h) != 1 {
		t.Fatalf("the other went too, or the count is %d", trashCount(h))
	}
	h.a.deletePage(h.a.g.find("Gone"))
	h.a.deletePage(h.a.g.find("Old"))
	h.a.navigate(place{pages: pagesTrash})
	if trashCount(h) != 3 {
		t.Fatalf("count %d", trashCount(h))
	}
	h.click("Empty Trash")
	h.tt.Frame()
	h.shown("Empty Trash? 3 pages: their files are removed from grove/.recycle and cannot be restored.")
	h.key(0, ui.KeyEscape) // no
	h.tt.Frame()
	if h.a.trashAsk != nil || trashCount(h) != 3 {
		t.Fatal("Escape did not cancel")
	}
	h.click("Empty Trash")
	h.tt.Frame()
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if trashCount(h) != 0 || !strings.Contains(h.a.notice, "Emptied Trash: 3 pages deleted for good.") {
		t.Fatalf("count %d, notice %q", trashCount(h), h.a.notice)
	}
	if h.fileOf("pages/Keep.md") != "- keep\n" {
		t.Fatal("a page outside Trash changed")
	}
}

// A deletion made by the grove command shows in Trash by the next scan.
func TestTrashFollowsTheDisk(t *testing.T) {
	h := trashHarness(t)
	g, _ := core.LoadGraph(h.a.dir)
	if _, err := g.Trash("Gone"); err != nil {
		t.Fatal(err)
	}
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	if trashCount(h) != 3 {
		t.Fatalf("count %d", trashCount(h))
	}
}

// TestRenderTrash writes Trash with pages, its question, and empty, light
// and dark, to $GROVE_RENDER_DIR.
func TestRenderTrash(t *testing.T) {
	if os.Getenv("GROVE_RENDER_DIR") == "" {
		t.Skip("GROVE_RENDER_DIR not set")
	}
	for _, dark := range []bool{false, true} {
		sfx := pick(dark, "-dark", "-light") + ".png"
		h := trashHarness(t)
		h.tt.SetDark(dark)
		h.tt.SetTitleBar(lightsBar)
		h.a.deletePage(h.a.g.find("Gone"))
		h.a.navigate(place{pages: pagesTrash})
		h.tt.Frame()
		renderTo(t, h, "trash"+sfx)
		h.key(0, ui.KeyBackspace)
		h.tt.Frame()
		renderTo(t, h, "trash-confirm"+sfx)
		h.key(0, ui.KeyEscape)
		h.click("Empty Trash")
		h.tt.Frame()
		renderTo(t, h, "trash-empty-confirm"+sfx)
		h.key(0, ui.KeyEnter)
		h.tt.Frame()
		h.tt.Frame()
		renderTo(t, h, "trash-empty"+sfx)
	}
}

// A confirmation acts on what it showed (the reviewer's case): Empty
// Trash asked about two pages, a third deleted before Enter stays and
// the notice says so; a single delete whose entry was replaced at the
// same name since refuses.
func TestTrashConfirmationsActOnWhatTheyShowed(t *testing.T) {
	h := trashHarness(t)
	h.click("Empty Trash")
	h.tt.Frame()
	h.shown("Empty Trash? 2 pages: their files are removed from grove/.recycle and cannot be restored.")
	g, _ := core.LoadGraph(h.a.dir)
	if _, err := g.Trash("Gone"); err != nil {
		t.Fatal(err)
	}
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	h.tt.Frame()
	if trashCount(h) != 3 {
		t.Fatalf("count %d", trashCount(h))
	}
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if len(h.a.trash) != 1 || h.a.trash[0].Page != "Gone" {
		t.Fatalf("left %+v", h.a.trash)
	}
	if !strings.Contains(h.a.notice, "Emptied Trash: 2 pages deleted for good. 1 page was left: deleted or changed after you confirmed.") {
		t.Fatalf("notice %q", h.a.notice)
	}

	h.key(0, ui.KeyBackspace) // asks about Gone
	h.tt.Frame()
	os.WriteFile(filepath.Join(h.a.dir, core.RecycleDir, "pages_Gone.md"), []byte("- another page, put here since\n"), 0o644)
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if !strings.Contains(h.a.notice, `Not deleted: "Gone" in Trash is no longer the one shown`) {
		t.Fatalf("notice %q", h.a.notice)
	}
	if _, err := os.Stat(filepath.Join(h.a.dir, core.RecycleDir, "pages_Gone.md")); err != nil {
		t.Fatal("deleted the replaced entry")
	}
}

func TestTrashRestoreUsesTheListedFile(t *testing.T) {
	for _, as := range []string{"", "Restored"} {
		name := "Restore"
		if as != "" {
			name = "Restore as"
		}
		t.Run(name, func(t *testing.T) {
			h := trashHarness(t)
			item := h.a.trash[0]
			if as != "" {
				h.key(0, ui.KeyEnter) // restore the newest x
				h.tt.Frame()
				h.key(0, ui.KeyEnter) // the older x now needs a new name
				h.tt.Frame()
				if h.a.trashAsk == nil || h.a.trashAsk.kind != askRestoreAs {
					t.Fatal("no Restore as prompt")
				}
				item = h.a.trashAsk.item
			}

			file := filepath.Join(h.a.dir, filepath.FromSlash(item.File))
			replacement := "- swapped in after listing\n"
			if err := os.WriteFile(file+".new", []byte(replacement), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(file+".new", file); err != nil {
				t.Fatal(err)
			}
			if as != "" {
				h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
				h.tt.Frame()
				h.key(ui.Cmd, ui.KeyA)
				h.tt.Type(as)
			}
			h.key(0, ui.KeyEnter)
			h.tt.Frame()
			if !strings.Contains(h.a.notice, "no longer the one shown in Trash") || h.a.trashAsk != nil {
				t.Fatalf("notice %q, prompt %+v", h.a.notice, h.a.trashAsk)
			}
			if got, err := os.ReadFile(file); err != nil || string(got) != replacement {
				t.Fatalf("replacement = %q, %v", got, err)
			}
			target := "pages/x.md"
			if as != "" {
				target = "pages/Restored.md"
			}
			if _, err := os.Stat(filepath.Join(h.a.dir, target)); !os.IsNotExist(err) {
				t.Fatalf("a replacement was restored: %v", err)
			}
		})
	}
}

// A journal file whose name is no day Grove reads is not restored under
// it: the name field asks for a page name, never a command-line flag.
func TestTrashAsksANameForAFileGroveWouldNotRead(t *testing.T) {
	h := open(t, "pages/Keep.md", map[string]string{"pages/Keep.md": "- keep\n"})
	h.tt.SetSize(1200, 800)
	rec := filepath.Join(h.a.dir, filepath.FromSlash(core.RecycleDir))
	os.MkdirAll(rec, 0o755)
	os.WriteFile(filepath.Join(rec, "journals_notes.md"), []byte("- kept\n"), 0o644)
	h.a.loadTrash()
	h.a.navigate(place{pages: pagesTrash})
	h.tt.Frame()
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if ask := h.a.trashAsk; ask == nil || ask.kind != askRestoreAs || strings.Contains(h.a.notice, "--as") {
		t.Fatalf("ask %+v, notice %q", ask, h.a.notice)
	}
}
