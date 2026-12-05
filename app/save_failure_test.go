package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"grove/core"
)

// failSave makes p's next save fail, by making its folder read-only, and
// returns the function that lets it work again.
func failSave(t *testing.T, h *harness, p *pageState, content string) func() {
	t.Helper()
	dir := filepath.Join(h.a.dir, "pages")
	os.Chmod(dir, 0o555)
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	h.a.cur = p
	h.a.do(core.Op{Op: "set_content", At: []int{0}, Content: content})
	h.a.save(p)
	p.st.flush()
	if !p.st.writeFailed() {
		t.Fatal("the save did not fail")
	}
	return func() { os.Chmod(dir, 0o755) }
}

// Closing Grove (or switching graphs) saves a page whose save failed.
func TestShutdownSavesAPageWhoseSaveFailed(t *testing.T) {
	h := links(t, "- one\n", nil)
	p := h.a.shown
	failSave(t, h, p, "edited")()
	h.a.shutdown()
	if got := h.file(); got != "- edited\n" {
		t.Fatalf("the edit was left behind: %q", got)
	}
}

// Undoing back to the bytes on disk after a failed save leaves nothing
// unsaved.
func TestUndoToTheDiskAfterAFailedSave(t *testing.T) {
	h := links(t, "- one\n", nil)
	p := h.a.shown
	failSave(t, h, p, "edited")()
	h.a.undoStep()
	if err := h.a.flushEditing(); err != nil || p.unsaved() {
		t.Fatalf("still unsaved: %v %v", err, p.unsaved())
	}
}

// A query's match under a collapsed branch of the query block is not on
// screen there, so it shows as a result.
func TestQueryShowsAMatchUnderACollapsedBranch(t *testing.T) {
	h := open(t, "pages/Q.md", map[string]string{
		"pages/Blog Post.md": blogFixture()["pages/Blog Post.md"],
		"pages/Q.md":         "- #[[Blog Post]] | Status = Draft\n\t- Group\n\t  collapsed:: true\n\t\t- Hidden match #[[Blog Post]]\n\t\t\t- Status: Draft\n",
	})
	h.tt.SetSize(1100, 900)
	h.tt.Advance(400 * time.Millisecond)
	n := 0
	for _, x := range h.tt.Texts() {
		if strings.HasPrefix(x, "Hidden match") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("the match shows %d times: %q", n, h.tt.Texts())
	}
}

// Committing a property's value unchanged writes nothing, even an empty one.
func TestUnchangedPropertyCommitWritesNothing(t *testing.T) {
	const src = "- task\n  note:: \n  type:: work\n"
	h := links(t, src, nil)
	p := h.a.shown
	b := p.doc.Blocks[0]
	for i, kv := range b.Properties {
		h.a.editProp(p, b, i, kv)
		h.a.propDone = 1
		h.a.propCommit()
	}
	h.tt.Advance(time.Second)
	h.wantFile(src)
}

// A save already queued that fails while shutdown waits for it is tried
// again; failing again, the page stays unsaved and the error names it,
// and closing (or switching graphs) refuses.
func TestShutdownRetriesASaveThatFailsWhileItWaits(t *testing.T) {
	h := links(t, "- one\n", nil)
	p := h.a.shown
	dir := filepath.Join(h.a.dir, "pages")
	os.Chmod(dir, 0o555)
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	h.a.cur = p
	h.a.do(core.Op{Op: "set_content", At: []int{0}, Content: "edited"})
	h.a.save(p) // queued; it fails while shutdown waits
	err := h.a.shutdown()
	if err == nil || !strings.Contains(err.Error(), `"p"`) || !p.dirty || !p.unsaved() {
		t.Fatalf("shutdown: %v, dirty %v", err, p.dirty)
	}
	if h.a.closeAll() == nil || p.st == nil {
		t.Fatal("closed the page's writer with its edit unsaved")
	}
	if !h.a.unsavedOnClose() || !strings.HasPrefix(h.a.notice, "Not closed:") {
		t.Fatalf("closing was not stopped: %q", h.a.notice)
	}
	os.Chmod(dir, 0o755)
	if err := h.a.shutdown(); err != nil || h.file() != "- edited\n" {
		t.Fatalf("after: %v %q", err, h.file())
	}
}
