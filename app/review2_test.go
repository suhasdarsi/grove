package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Review round 2 on the tag colours and cards (ce43406..1a1c8dd).

// saveRace is a page P with an edit saved; hold keeps the writer after it
// takes the write and before it writes, until release.
type saveRace struct {
	h       *harness
	p       *pageState
	release func()
}

func newSaveRace(t *testing.T, hold bool) *saveRace {
	h := open(t, "pages/Other.md", map[string]string{
		"pages/P.md":     "- original\n",
		"pages/Other.md": "- x\n",
	})
	p := h.a.g.find("P")
	if err := h.a.open(p); err != nil {
		t.Fatal(err)
	}
	if err := core.ApplyOps(p.doc, []core.Op{{Op: "paste", Content: "- Grove edit"}}); err != nil {
		t.Fatal(err)
	}
	h.a.markDirty(p)
	r := &saveRace{h: h, p: p, release: func() {}}
	if hold {
		st, gate := p.st, make(chan struct{})
		var once sync.Once
		writerHook = func(s *store) {
			if s == st {
				<-gate
			}
		}
		r.release = func() { once.Do(func() { close(gate) }); st.flush() }
		t.Cleanup(func() { r.release(); writerHook = nil })
	}
	h.a.save(p)
	if !hold {
		p.st.flush()
	}
	return r
}

func (r *saveRace) scan() { r.h.a.applyScan(scanGraph(r.h.a.dir, r.h.a.g.dateFmt), time.Now()) }

func (r *saveRace) doc() string { return string(core.Serialize(r.p.doc)) }

// backedUp is whether grove/bak holds a copy with text.
func backedUp(t *testing.T, dir, text string) bool {
	found := false
	filepath.WalkDir(filepath.Join(dir, "grove", "bak"), func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if data, _ := os.ReadFile(path); strings.Contains(string(data), text) {
				found = true
			}
		}
		return nil
	})
	return found
}

// Bytes Grove did not write are never replaced without a copy in
// grove/bak, whichever comes first, the scan or the writer; and a page is
// let go of only when its file is gone with nothing of Grove's pending.
func TestOutsideBytesAreKeptWhateverTheOrder(t *testing.T) {
	outside := "- outside edit\n"
	t.Run("present, scan first", func(t *testing.T) {
		r := newSaveRace(t, true)
		os.WriteFile(filepath.Join(r.h.a.dir, "pages", "P.md"), []byte(outside), 0o644)
		r.scan() // the write is queued: the outside version is someone else's
		r.release()
		r.scan()
		r.h.flushAll()
		if !backedUp(t, r.h.a.dir, "outside edit") {
			t.Fatal("the outside version was written over with no copy")
		}
		if got := r.h.fileOf("pages/P.md"); !strings.Contains(got, "Grove edit") || !strings.Contains(r.doc(), "Grove edit") {
			t.Fatalf("file %q, page %q", got, r.doc())
		}
	})
	t.Run("present, writer first", func(t *testing.T) {
		r := newSaveRace(t, false)
		os.WriteFile(filepath.Join(r.h.a.dir, "pages", "P.md"), []byte(outside), 0o644)
		r.scan() // Grove's bytes were on disk: the outside version is the newer, and shown
		if r.doc() != outside || r.h.fileOf("pages/P.md") != outside {
			t.Fatalf("page %q", r.doc())
		}
	})
	t.Run("missing, scan first", func(t *testing.T) {
		r := newSaveRace(t, true)
		os.Remove(filepath.Join(r.h.a.dir, "pages", "P.md"))
		r.scan()
		if !strings.Contains(r.doc(), "Grove edit") || r.p.st == nil {
			t.Fatalf("let go of with a write pending: %q", r.doc())
		}
		r.release()
		r.scan()
		if got := r.h.fileOf("pages/P.md"); !strings.Contains(got, "Grove edit") {
			t.Fatalf("file %q", got)
		}
	})
	t.Run("missing, writer first", func(t *testing.T) {
		r := newSaveRace(t, false)
		os.Remove(filepath.Join(r.h.a.dir, "pages", "P.md"))
		r.scan() // removed on disk after Grove's write: gone here too
		if r.p.exists {
			t.Fatal("a page removed on disk stayed")
		}
	})
}

// A search is not a choice: typing a space, or typing and clearing, then
// Enter, writes nothing. Enter on a search's match, and an arrow down to
// an icon and back up to No icon, are choices.
func TestASearchIsNotAnIconChoice(t *testing.T) {
	src := "- Supertag fields\n  supertag-template:: true\n  supertag-icon:: book\n\t- Owner:\n"
	start := func(t *testing.T) *harness {
		h := open(t, "journals/2026_12_01.md", map[string]string{
			"journals/2026_12_01.md": "- Ship it #project\n",
			"pages/project.md":       src,
		})
		h.tt.SetSize(1200, 800)
		h.tt.Frame()
		h.a.openIconPicker("project")
		h.tt.Frame()
		return h
	}
	enter := func(h *harness) string {
		h.key(0, ui.KeyEnter)
		h.tt.Frame()
		h.flushAll()
		return h.fileOf("pages/project.md")
	}
	h := start(t)
	steps := len(h.a.undo)
	h.tt.Type(" ")
	h.tt.Frame()
	if got := enter(h); got != src || len(h.a.undo) != steps {
		t.Fatalf("a space then Enter: %q", got)
	}
	h = start(t)
	h.tt.Type("star")
	h.tt.Frame()
	for range 4 {
		h.key(0, ui.KeyBackspace)
	}
	h.tt.Frame()
	if got := enter(h); got != src {
		t.Fatalf("typed and cleared: %q", got)
	}
	h = start(t)
	h.tt.Type("heart")
	h.tt.Frame()
	match := h.a.picker.items[h.a.picker.chosen].Name
	if got := enter(h); !strings.Contains(got, "supertag-icon:: "+match+"\n") {
		t.Fatalf("Enter on the match: %q", got)
	}
	h = start(t)
	h.key(0, ui.KeyUp) // from book to its row above, or No icon
	for h.a.picker.chosen != -1 {
		h.key(0, ui.KeyUp)
	}
	h.tt.Frame()
	if got := enter(h); strings.Contains(got, "supertag-icon") {
		t.Fatalf("an explicit No icon: %q", got)
	}
}
