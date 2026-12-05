package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
	"grove/reicon"
)

// Review round 1 on the tag colours and cards (d72099a..ce43406).

// A first save that fails while the disk scan is deciding whether the
// page's file was removed: the page keeps its document and its store (so
// poll tries the write again). The writer is held, then let fail between
// the scan's two reads, the order the review forced.
func TestAFailedFirstWriteIsNeverTakenForARemovedFile(t *testing.T) {
	h := tagsHarness(t)
	p := h.a.g.page("Fresh")
	if err := core.ApplyOps(p.doc, []core.Op{{Op: "paste", Content: "- kept text"}}); err != nil {
		t.Fatal(err)
	}
	h.a.markDirty(p)
	if err := h.a.open(p); err != nil {
		t.Fatal(err)
	}
	st := p.st
	hold := make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(hold) }); st.flush() }
	writerHook = func(s *store) {
		if s == st {
			<-hold // the writer waits
		}
	}
	defer func() { writerHook = nil }()
	h.a.save(p)
	if !p.exists || p.dirty || !st.writing() {
		t.Fatal("not saved as a first save")
	}
	pages := filepath.Join(h.a.dir, "pages")
	os.Chmod(pages, 0o555) // the write will fail
	defer os.Chmod(pages, 0o755)
	settledHook = func(q *pageState) {
		if q == p {
			release()
		}
	}
	defer func() { settledHook = nil }()
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	if p.st == nil || !strings.Contains(string(core.Serialize(p.doc)), "kept text") {
		t.Fatalf("the page was let go of: %q", core.Serialize(p.doc))
	}
	// Once it fails it is unsaved; scans keep it, poll tries again.
	settledHook = nil
	release()
	if !st.writeFailed() {
		t.Fatal("the write did not fail")
	}
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	if !p.unsaved() || !strings.Contains(string(core.Serialize(p.doc)), "kept text") {
		t.Fatal("a failed write let the page go")
	}
	os.Chmod(pages, 0o755)
	h.a.poll(time.Now())
	h.a.save(p)
	p.st.flush()
	if !strings.Contains(h.fileOf("pages/Fresh.md"), "kept text") {
		t.Fatal("the retry did not write")
	}
}

// The picker writes only what was touched: a colour-only save keeps an
// icon the set no longer has; an icon-only save keeps a colour changed on
// disk while the picker was open.
func TestThePickerWritesOnlyWhatWasTouched(t *testing.T) {
	src := "- Supertag fields\n  supertag-template:: true\n  supertag-icon:: bolt\n  supertag-color:: none\n\t- Owner:\n"
	h := open(t, "journals/2026_12_01.md", map[string]string{
		"journals/2026_12_01.md": "- Ship it #project\n",
		"pages/project.md":       src,
	})
	h.tt.SetSize(1200, 800)
	h.tt.Frame()
	// Colour only: Up to the swatches, Right, Enter.
	h.a.openIconPicker("project")
	h.tt.Frame()
	h.key(0, ui.KeyUp)
	h.key(0, ui.KeyLeft)
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.flushAll()
	got := h.fileOf("pages/project.md")
	if !strings.Contains(got, "supertag-icon:: bolt\n") || strings.Contains(got, "supertag-color:: none") {
		t.Fatalf("colour only: %q", got)
	}
	colour := h.a.tagColorName("project")
	// Icon only, with the colour changed on disk meanwhile.
	h.a.openIconPicker("project")
	h.tt.Frame()
	h.flushAll()
	disk := strings.Replace(h.fileOf("pages/project.md"), "supertag-color:: "+colour, "supertag-color:: orange", 1)
	if colour == "orange" || !strings.Contains(disk, "orange") {
		t.Fatalf("fixture: %q", disk)
	}
	os.WriteFile(filepath.Join(h.a.dir, "pages", "project.md"), []byte(disk), 0o644)
	h.tt.Advance(2 * pollEvery)
	h.tt.Frame()
	if h.a.tagColorName("project") != "orange" || h.a.picker == nil {
		t.Fatal("the outside change was not read, or the picker closed")
	}
	h.key(0, ui.KeyDown) // the first icon
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.flushAll()
	got = h.fileOf("pages/project.md")
	if !strings.Contains(got, "supertag-color:: orange\n") || !strings.Contains(got, "supertag-icon:: "+reicon.All()[0].Name+"\n") {
		t.Fatalf("icon only: %q", got)
	}
}
