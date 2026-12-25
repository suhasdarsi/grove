package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"grove/core"
)

// Review round 1 on the tag colours (d72099a..ce43406).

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

// Choosing a colour keeps an icon line the set no longer has.
func TestChoosingAColourKeepsTheIconLine(t *testing.T) {
	src := "- Supertag fields\n  supertag-template:: true\n  supertag-icon:: bolt\n  supertag-color:: none\n\t- Owner:\n"
	h := open(t, "journals/2026_12_01.md", map[string]string{
		"journals/2026_12_01.md": "- Ship it #project\n",
		"pages/project.md":       src,
	})
	h.tt.SetSize(1200, 800)
	h.tt.Frame()
	h.a.setTagColor("project", "teal")
	h.tt.Frame()
	h.flushAll()
	want := strings.Replace(src, "supertag-color:: none", "supertag-color:: teal", 1)
	if got := h.fileOf("pages/project.md"); got != want {
		t.Fatalf("file %q", got)
	}
}
