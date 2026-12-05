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

// R3.5: an equal sibling moved into the edited block's place is not it:
// matched by id:: when blocks have one, else by place, text and the
// number of blocks before it.
func TestAnOutsideChangeNeverMovesTheEditorToAnEqualSibling(t *testing.T) {
	h := openPage(t, "- same\n  id:: first\n- same\n  id:: second\n")
	h.editAt("same", len("same"))
	h.tt.Frame()
	if property(h.a.editing, "id") != "first" {
		t.Fatal("not editing the first")
	}
	os.WriteFile(h.a.shown.st.path, []byte("- same\n  id:: second\n"), 0o644)
	h.tt.Advance(2 * pollEvery)
	if h.a.editing != nil {
		t.Fatalf("editing %q", property(h.a.editing, "id"))
	}
	h.tt.Type("!")
	h.tt.Frame()
	h.flushAll()
	h.wantFile("- same\n  id:: second\n")

	// Without ids: the same path and text, but a block fewer before it.
	h = openPage(t, "- top\n\t- same\n- same\n")
	h.a.edit(h.a.shown.doc.Blocks[1], len("same"))
	h.tt.Frame()
	os.WriteFile(h.a.shown.st.path, []byte("- top\n- same\n"), 0o644)
	h.tt.Advance(2 * pollEvery)
	if h.a.editing != nil {
		t.Fatalf("editing %v", h.a.cur.doc.PathOf(h.a.editing))
	}
	// An id'd block moved elsewhere is still it.
	h = openPage(t, "- a\n- b\n  id:: bee\n")
	h.editAt("b", 1)
	h.tt.Frame()
	os.WriteFile(h.a.shown.st.path, []byte("- b\n  id:: bee\n- a\n"), 0o644)
	h.tt.Advance(2 * pollEvery)
	if h.a.editing == nil || h.a.editing.Content != "b" {
		t.Fatal("lost the block found by its id")
	}
}
