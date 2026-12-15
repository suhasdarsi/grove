package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"grove/core"
)

// A save that keeps failing does not keep Grove open for good: closing
// again keeps the unsaved page in a recovery folder, named at the next
// launch, and lets Grove close.
func TestClosingTwiceWithAFailedSaveKeepsTheChanges(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	h := links(t, "- one\n", nil)
	p := h.a.shown
	dir := filepath.Join(h.a.dir, "pages")
	os.Chmod(dir, 0o555)
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	h.a.cur = p
	h.a.do(core.Op{Op: "set_content", At: []int{0}, Content: "edited"})
	h.a.save(p)
	if !h.a.unsavedOnClose() {
		t.Fatal("closed at once with unsaved changes")
	}
	if h.a.unsavedOnClose() {
		t.Fatalf("the second close was refused: %q", h.a.notice)
	}
	data, err := os.ReadFile(filepath.Join(h.a.recovered, "pages", "p.md"))
	if err != nil || !strings.Contains(string(data), "edited") {
		t.Fatalf("recovered %q, %v", data, err)
	}
	if h.a.unsavedOnClose() { // OnClose after OnBeforeQuit
		t.Fatal("refused after keeping the changes")
	}
	if n := recoveredNotice(); !strings.Contains(n, h.a.recovered) || recoveredNotice() != "" {
		t.Fatalf("notice %q", n)
	}
}

// Quitting while an update installs is refused once: the disk image
// would stay mounted. A second quit goes, should the install hang.
func TestQuitWaitsForAnInstallingUpdate(t *testing.T) {
	h := openPage(t, "- x\n")
	r := withUpdates(t, h, "0.2.0")
	r.phase = updInstalling
	if !h.a.unsavedOnClose() || h.a.notice != installingNotice {
		t.Fatalf("quit during an install: %q", h.a.notice)
	}
	if h.a.unsavedOnClose() {
		t.Fatal("a second quit was refused")
	}
}

// While an update is on offer, a newer release is still found, and the
// offer stays on show while a check runs; a check that fails keeps it.
func TestAnOfferedUpdateStaysWhileANewerOneIsFound(t *testing.T) {
	f := serveRelease(t, "0.3.0")
	h := openPage(t, "- x\n")
	r := withUpdates(t, h, "0.2.0")
	h.tt.Frame()
	h.tt.Advance(10 * time.Second)
	h.tt.Frame()
	h.shown("Update to 0.3.0")
	f.version = "0.4.0"
	var pending func()
	r.run = func(fn func()) { pending = fn } // the check waits on the network
	h.a.checkUpdate(true)
	h.tt.Frame()
	h.shown("Update to 0.3.0")
	if pending == nil {
		t.Fatal("no check started")
	}
	pending()
	h.tt.Frame()
	h.shown("Update to 0.4.0")
	r.run = func(fn func()) { fn() }
	f.version = "0.5.0"
	h.tt.Advance(25 * time.Hour) // the background check runs with an update on offer
	h.tt.Frame()
	h.shown("Update to 0.5.0")
	f.srv.Close() // offline: the offer stays
	h.a.checkUpdate(true)
	h.tt.Frame()
	h.shown("Update to 0.5.0")
}

// A download can be canceled; the update stays on offer.
func TestCancelingTheUpdateDownload(t *testing.T) {
	serveRelease(t, "0.3.0")
	h := openPage(t, "- x\n")
	r := withUpdates(t, h, "0.2.0")
	h.tt.Frame()
	h.tt.Advance(10 * time.Second)
	h.tt.Frame()
	var pending func()
	r.run = func(fn func()) { pending = fn }
	h.a.beginInstall()
	if r.phase != updDownloading || r.stopDL == nil {
		t.Fatalf("phase %v", r.phase)
	}
	r.stopDL() // Cancel download
	pending()
	h.tt.Frame()
	if r.phase != updAvailable || r.installs != 0 {
		t.Fatalf("phase %v, installs %d", r.phase, r.installs)
	}
}

// Text typed in the frame a page's file appears on disk is kept.
func TestTextTypedAsThePageFileAppearsIsKept(t *testing.T) {
	h := openPage(t, "- one\n")
	h.click("one")
	p := h.a.shown
	h.a.text = h.a.editing.Content + " typed" // not yet synced
	h.a.added(pageFile{name: p.name, rel: p.rel}, stamp{})
	if !strings.Contains(string(core.Serialize(p.doc)), "one typed") {
		t.Fatalf("typed text lost: %q", core.Serialize(p.doc))
	}
}

// A double click on Delete page is one click: the page stays until a
// second, separate click.
func TestADoubleClickOnDeletePageDoesNotDelete(t *testing.T) {
	h := links(t, "- body\n", nil)
	p := h.a.shown
	h.more("Delete page")
	h.click("Click again to delete") // the same double click
	h.tt.Advance(300 * time.Millisecond)
	if !p.exists {
		t.Fatal("a double click deleted the page")
	}
}

// A restart that cannot start the new Grove says so.
func TestAFailedRestartSaysSo(t *testing.T) {
	h := openPage(t, "- x\n")
	r := withUpdates(t, h, "0.2.0")
	r.relaunch = func(string) error { return errors.New("open failed") }
	r.start = true
	h.a.updateClicks()
	if !strings.Contains(h.a.notice, "Couldn't restart Grove") {
		t.Fatalf("notice %q", h.a.notice)
	}
}
