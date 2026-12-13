package main

import (
	"testing"

	"grove/core"

	"github.com/egoist/mygo/ui"
)

// Issues found using Grove in a real window (December 2026).

// Typing a new block, moving it up while still editing it, then Cmd+Z:
// the move is undone, and the typed text stays. On macOS the Edit menu
// takes Cmd+Z before the window and sends the focused input an "undo"
// command, which the block's input must not take as its own text undo.
func TestUndoAfterMovingTheEditedBlockUndoesTheMove(t *testing.T) {
	h := openPage(t, "- a\n- b\n")
	h.editAt("b", 1)
	h.key(0, ui.KeyEnter)
	h.tt.Type("new text")
	h.wantFile("- a\n- b\n- new text\n")
	h.key(ui.Alt|ui.Shift, ui.KeyUp)
	h.wantFile("- a\n- new text\n- b\n")
	h.menuUndo("undo")
	h.wantFile("- a\n- b\n- new text\n")
	h.menuUndo("redo")
	h.wantFile("- a\n- new text\n- b\n")
}

// menuUndo chooses the Edit menu's Undo or Redo as macOS does on Cmd+Z:
// Grove's item while a block is edited, else the system's, which sends
// the focused input the command.
func (h *harness) menuUndo(name string) {
	h.t.Helper()
	if h.a.ownsUndo() {
		id := map[string]string{"undo": undoBlockID, "redo": redoBlockID}[name]
		if on, _ := h.a.menuState(id); !on {
			h.t.Fatalf("%s is disabled", id)
		}
		h.a.menuRan = append(h.a.menuRan, id)
		h.tt.Frame()
		h.tt.Frame()
		return
	}
	h.tt.Command(name)
}

// With the keyboard in another field while a block is still edited,
// Edit › Undo is the system's and undoes that field's typing; the note
// keeps its text.
func TestUndoInSearchUndoesTheQueryNotTheNote(t *testing.T) {
	h := openPage(t, "- a\n")
	h.editAt("a", 1)
	h.tt.Type("x")
	h.wantFile("- ax\n")
	h.key(ui.Cmd, ui.KeyK)
	h.tt.Frame()
	h.tt.Type("q")
	h.tt.Frame()
	h.menuUndo("undo")
	if h.a.pal == nil || h.a.pal.query != "" {
		t.Fatalf("the query was not undone: %+v", h.a.pal)
	}
	h.wantFile("- ax\n")
}

func TestUndoInFindUndoesTheQueryNotTheNote(t *testing.T) {
	h := openPage(t, "- a\n")
	h.editAt("a", 1)
	h.tt.Type("x")
	h.wantFile("- ax\n")
	h.key(ui.Cmd, ui.KeyF)
	h.tt.Frame()
	h.tt.Type("q")
	h.tt.Frame()
	if h.a.find == nil || h.a.find.query != "q" {
		t.Fatalf("find: %+v", h.a.find)
	}
	h.menuUndo("undo")
	if h.a.find == nil || h.a.find.query != "" {
		t.Fatalf("the find query was not undone: %+v", h.a.find)
	}
	h.wantFile("- ax\n")
}

func TestUndoInSettingsRestoreAsUndoesTheNameNotTheNote(t *testing.T) {
	h := trashHarness(t)
	keep := h.a.g.find("Keep")
	h.a.navigate(place{p: keep})
	h.tt.Frame()
	h.editAt("keep", 4)
	h.tt.Type("x")
	h.tt.Frame()
	h.a.openSettingsAt(settingsTrash)
	h.tt.Frame()
	list, err := core.ListRecycled(h.a.dir)
	if err != nil || len(list) != 2 {
		t.Fatalf("trash %v %v", list, err)
	}
	for _, r := range list { // as its Restore buttons do: the second x's name is taken
		h.a.restoreTrash(r, "")
		h.tt.Frame()
	}
	if ask := h.a.trashAsk; ask == nil || ask.kind != askRestoreAs || !h.tt.Focused("Restore as") {
		t.Fatalf("no Restore as field with the keyboard: %+v", ask)
	}
	before := h.a.trashAsk.name
	h.tt.Type("q")
	h.tt.Frame()
	h.menuUndo("undo")
	if got := h.a.trashAsk.name; got != before {
		t.Fatalf("Restore as %q, want %q", got, before)
	}
	if got := h.fileOf("pages/Keep.md"); got != "- keepx\n" {
		t.Fatalf("the note changed: %q", got)
	}
}

// Grove's Undo and Redo are off when they would do nothing.
func TestBlockUndoAndRedoAreOffWithNothingToTakeBack(t *testing.T) {
	h := openPage(t, "- a\n")
	h.editAt("a", 1)
	h.tt.Frame()
	state := func() (own, undo, redo bool) {
		u, _ := h.a.menuState(undoBlockID)
		r, _ := h.a.menuState(redoBlockID)
		return h.a.ownsUndo(), u, r
	}
	if own, u, r := state(); !own || u || r {
		t.Fatalf("fresh: own %v undo %v redo %v", own, u, r)
	}
	h.tt.Type("x")
	h.tt.Frame()
	if own, u, r := state(); !own || !u || r {
		t.Fatalf("typed: own %v undo %v redo %v", own, u, r)
	}
	h.menuUndo("undo")
	h.tt.Frame()
	if own, u, r := state(); !own || u || !r {
		t.Fatalf("undone: own %v undo %v redo %v", own, u, r)
	}
}

// Settings' frames bring the menu bar up to date too: with a block still
// edited behind them, Undo and Redo go back to the system's.
func TestSettingsFramesSyncTheMenuBar(t *testing.T) {
	h := openPage(t, "- a\n")
	h.editAt("a", 1)
	h.tt.Type("x")
	synced := 0
	h.a.menuSync = func(*app) { synced++ }
	h.tt.Frame()
	if !h.a.ownsUndo() {
		t.Fatal("Grove's Undo while the block has the keyboard")
	}
	h.a.openSettings()
	synced = 0
	h.tt.Frame()
	if synced == 0 || h.a.ownsUndo() {
		t.Fatalf("Settings: %d syncs, Grove's Undo %v", synced, h.a.ownsUndo())
	}
}

// Opening Settings saves the block edited and stops editing it: Settings ›
// Trash's keys work, and back in the note Undo still takes the typing back.
func TestSettingsTrashKeysWorkAfterEditingABlock(t *testing.T) {
	h := trashHarness(t)
	keep := h.a.g.find("Keep")
	h.a.navigate(place{p: keep})
	h.tt.Frame()
	h.editAt("keep", 4)
	h.tt.Type("x")
	h.tt.Frame()
	h.a.openSettingsAt(settingsTrash)
	h.tt.Frame()
	if got := h.fileOf("pages/Keep.md"); got != "- keepx\n" {
		t.Fatalf("not saved on opening Settings: %q", got)
	}
	h.key(0, ui.KeyEnter) // restores the newest x
	h.tt.Frame()
	if got := h.fileOf("pages/x.md"); got != "- second\n" {
		t.Fatalf("Enter in Settings › Trash restored nothing: %q", got)
	}
	h.a.closeSettings()
	h.tt.Frame()
	h.key(ui.Cmd, ui.KeyZ)
	h.flushAll()
	if got := h.fileOf("pages/Keep.md"); got != "- keep\n" {
		t.Fatalf("undo after Settings: %q", got)
	}
}

// Two Undos chosen before a frame both run: the first gives the block
// edited a new input, whose focus is bound only when it is drawn, and the
// second must not be dropped for it.
func TestTwoQueuedMenuUndosBothRun(t *testing.T) {
	h := openPage(t, "- a\n- b\n")
	h.editAt("b", 1)
	h.tt.Type("x")
	h.tt.Frame()
	h.key(0, ui.KeyTab)
	h.wantFile("- a\n\t- bx\n")
	if !h.a.ownsUndo() {
		t.Fatal("the block edited should own Undo")
	}
	h.a.menuRan = append(h.a.menuRan, undoBlockID, undoBlockID)
	h.tt.Frame()
	h.tt.Frame()
	h.wantFile("- a\n- b\n")
}

// Grove's Undo chosen late, with the keyboard in Search by then, does
// nothing, however many are queued: the carry-over is only after one ran.
func TestStaleQueuedMenuUndosLeaveTheNote(t *testing.T) {
	h := openPage(t, "- a\n")
	h.editAt("a", 1)
	h.tt.Type("x")
	h.wantFile("- ax\n")
	h.key(ui.Cmd, ui.KeyK)
	h.tt.Frame()
	h.tt.Type("q")
	h.tt.Frame()
	h.a.menuRan = append(h.a.menuRan, undoBlockID, undoBlockID)
	h.tt.Frame()
	h.tt.Frame()
	if h.a.pal == nil || h.a.pal.query != "q" {
		t.Fatalf("query: %+v", h.a.pal)
	}
	h.wantFile("- ax\n")
}

// indentedBx is "- a\n- b\n" with b edited to bx, then indented: two steps
// of undo, the block edited owning Edit › Undo.
func indentedBx(t *testing.T) *harness {
	h := openPage(t, "- a\n- b\n")
	h.editAt("b", 1)
	h.tt.Type("x")
	h.tt.Frame()
	h.key(0, ui.KeyTab)
	h.wantFile("- a\n\t- bx\n")
	if !h.a.ownsUndo() {
		t.Fatal("the block edited should own Undo")
	}
	return h
}

// Another command between queued Undos ends the carry-over: the next is
// decided by where the keyboard is, and the field it opened keeps its text.
func TestUndoSearchUndoQueuedStopsAfterTheFirst(t *testing.T) {
	h := indentedBx(t)
	h.a.menuRan = append(h.a.menuRan, undoBlockID, "search", undoBlockID)
	h.tt.Frame()
	h.tt.Frame()
	h.wantFile("- a\n- bx\n")
	if h.a.pal == nil || h.a.pal.query != "" {
		t.Fatalf("search: %+v", h.a.pal)
	}
}

func TestUndoRenameUndoQueuedStopsAfterTheFirst(t *testing.T) {
	h := indentedBx(t)
	h.a.menuRan = append(h.a.menuRan, undoBlockID, "renamePage", undoBlockID)
	h.tt.Frame()
	h.tt.Frame()
	h.wantFile("- a\n- bx\n")
	if !h.a.titleEdit || h.a.titleText != "p" || h.a.editing != nil {
		t.Fatalf("rename: editing title %v %q, block edited %v", h.a.titleEdit, h.a.titleText, h.a.editing != nil)
	}
}

func TestRedoFindUndoQueuedStopsAfterTheFirst(t *testing.T) {
	h := indentedBx(t)
	h.menuUndo("undo")
	h.tt.Frame()
	h.wantFile("- a\n- bx\n")
	h.a.menuRan = append(h.a.menuRan, redoBlockID, "replace", undoBlockID)
	h.tt.Frame()
	h.tt.Frame()
	h.wantFile("- a\n\t- bx\n")
	if h.a.find == nil || h.a.find.query != "" {
		t.Fatalf("find: %+v", h.a.find)
	}
}
