package main

import (
	"testing"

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
