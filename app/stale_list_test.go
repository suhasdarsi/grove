package main

import (
	"os"
	"path/filepath"
	"testing"

	"grove/core"

	"github.com/egoist/mygo/ui"
)

// Two favorites that differ only in case are one, not a crash at launch.
func TestFavoritesDifferingInCaseAreOne(t *testing.T) {
	h := open(t, "pages/Home.md", map[string]string{"pages/Home.md": "- home\n"})
	path := filepath.Join(h.a.dir, filepath.FromSlash(core.ConfigFile))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"favorites":["Home","home"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	h.a.loadFavorites()
	h.tt.Frame()
	if len(h.a.favorites) != 1 {
		t.Fatalf("favorites %q", h.a.favorites)
	}
}

// Enter on a / list whose / has already gone changes nothing.
func TestASlashListGoneBeforeAFrameInsertsNothing(t *testing.T) {
	h := openPage(t, "- x\n")
	h.editAt("x", 0)
	h.a.ac = &completion{kind: tokSlash, start: 1}
	if s, at, _ := h.a.completed("", 0, acItem{name: "TODO"}); s != "" || at != 0 {
		t.Fatalf("inserted %q at %d", s, at)
	}
	h.tt.Key(0, ui.KeyEscape)
}

// A block deleted since the (( list was made is not referenced.
func TestAChoiceOfADeletedBlockInsertsNothing(t *testing.T) {
	h := openPage(t, "- one\n  id:: 44444444-4444-4444-8444-444444444444\n- two\n")
	p := h.a.shown
	b := p.doc.Blocks[0]
	h.a.cur = p
	h.a.do(core.Op{Op: "delete", At: []int{0}})
	if id := h.a.blockID(acItem{p: p, b: b}); id != "" {
		t.Fatalf("inserted %q", id)
	}
}
