package main

import (
	"os"
	"testing"
)

// R2.3: an outside change reloads the page under the editor; the editor
// stays only where the block at its place reads as before.
func TestAnOutsideChangeKeepsTheEditorOnlyOnTheSameBlock(t *testing.T) {
	h := openPage(t, "- first\n- target\n- neighbor\n")
	h.editAt("target", len("target"))
	h.tt.Frame()
	os.WriteFile(h.a.shown.st.path, []byte("- first, changed\n- target\n- neighbor\n"), 0o644)
	h.tt.Advance(2 * pollEvery)
	if h.a.editing == nil || h.a.editing.Content != "target" {
		t.Fatal("left the block on a change elsewhere in the page")
	}
	os.WriteFile(h.a.shown.st.path, []byte("- target\n- neighbor\n"), 0o644)
	h.tt.Advance(2 * pollEvery)
	if h.a.editing != nil {
		t.Fatalf("editing %q, now at the edited block's old place", h.a.editing.Content)
	}
	h.tt.Type("!")
	h.tt.Frame()
	h.flushAll()
	h.wantFile("- target\n- neighbor\n")
}
