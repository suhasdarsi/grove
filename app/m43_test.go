package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// M4.3: saving does not wait for frames. A window that draws none (the
// screen locked, the window hidden or minimised) still saves.

// mainLoop stands in for the app's main thread: the save timer posts to
// it, as mygo.RunOnMain does, and the test runs what was posted on its
// own goroutine, the one that drives the view.
type mainLoop chan func()

func (h *harness) onMain() mainLoop {
	q := make(mainLoop, 64)
	h.a.post = func(fn func()) { q <- fn }
	return q
}

// waitFile runs what is posted to the main thread, drawing no frame,
// until the file at rel holds want or the time is up.
func (h *harness) waitFile(q mainLoop, rel, want string, within time.Duration) time.Duration {
	h.t.Helper()
	start := time.Now()
	path := filepath.Join(h.a.dir, filepath.FromSlash(rel))
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	var got []byte
	for time.Since(start) < within {
		select {
		case fn := <-q:
			fn()
		case <-tick.C:
		}
		got, _ = os.ReadFile(path)
		if string(got) == want {
			return time.Since(start)
		}
	}
	h.t.Fatalf("%s after %v with no frame:\ngot:  %q\nwant: %q", rel, within, got, want)
	return 0
}

// A keystroke reaches the disk about half a second after typing stops,
// with no frame drawn after it: the save timer, not a frame, saves it.
func TestAnEditReachesTheDiskWithNoFrameAfterTheKeystroke(t *testing.T) {
	h := openPage(t, "- first\n")
	builds := 0
	h.tt = ui.NewTester(func(c *ui.Context) { builds++; h.a.view(c) }, 1000, 700)
	q := h.onMain()
	h.editAt("first", 5)
	frames := builds
	h.tt.Type(" one") // MyGo applies typed text in the frame the key asks for
	after := builds
	took := h.waitFile(q, "pages/p.md", "- first one\n", 2*time.Second)
	if builds != after {
		t.Fatalf("%d frames built while waiting for the save", builds-after)
	}
	if took < saveDelay-50*time.Millisecond || took > saveDelay+300*time.Millisecond {
		t.Fatalf("saved %v after the keystroke, want about %v", took, saveDelay)
	}
	t.Logf("frames for the keystroke: %d; saved %v after it with none", after-frames, took)
}

// Typing on keeps pushing the save back: nothing is written mid-run, and
// the last keystroke is on disk about half a second after it.
func TestTheSaveTimerWaitsForTypingToStop(t *testing.T) {
	h := openPage(t, "- a\n")
	q := h.onMain()
	h.editAt("a", 1)
	for _, r := range "bcdef" {
		h.tt.Type(string(r))
		deadline := time.Now().Add(150 * time.Millisecond)
		for time.Now().Before(deadline) {
			select {
			case fn := <-q:
				fn()
			case <-time.After(5 * time.Millisecond):
			}
		}
	}
	if got := h.read0("pages/p.md"); got != "- a\n" {
		t.Fatalf("written mid-run: %q", got)
	}
	h.waitFile(q, "pages/p.md", "- abcdef\n", 2*time.Second)
}

// Losing focus, hiding, minimising, closing and quitting all flush at
// once: flushNow writes the edited block before it returns.
func TestFlushNowWritesTheEditAtOnce(t *testing.T) {
	h := openPage(t, "- first\n")
	h.onMain()
	h.editAt("first", 5)
	h.tt.Type(" two")
	h.a.flushNow()
	if got := h.read0("pages/p.md"); got != "- first two\n" {
		t.Fatalf("after flushNow: %q", got)
	}
}

// A text the input holds but the document does not yet (no frame has
// built since) is still flushed: flushNow syncs it first.
func TestFlushNowTakesTheInputsText(t *testing.T) {
	h := openPage(t, "- first\n")
	h.onMain()
	h.editAt("first", 5)
	h.a.text = "first three" // as the input's binding holds it before a build
	h.a.flushNow()
	if got := h.read0("pages/p.md"); got != "- first three\n" {
		t.Fatalf("after flushNow: %q", got)
	}
}

// A collapse waiting for its rows to close is applied and written by a
// flush, so quitting mid-animation keeps it.
func TestFlushNowAppliesAPendingCollapse(t *testing.T) {
	h := openPage(t, "- parent\n\t- child\n")
	h.onMain()
	h.editAt("parent", 2)
	h.key(ui.Cmd, ui.KeyUp)
	if h.a.toggle == nil {
		t.Fatal("no collapse pending")
	}
	h.a.flushNow()
	if got := h.read0("pages/p.md"); got != "- parent\n  collapsed:: true\n\t- child\n" {
		t.Fatalf("after flushNow: %q", got)
	}
}

// Going to another page writes the one left at once, with no frame and
// no timer.
func TestSwitchingPagesWritesThePageLeftAtOnce(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{
		"pages/p.md":     "- first\n",
		"pages/Other.md": "- other\n",
	})
	h.onMain()
	h.editAt("first", 5)
	h.tt.Type(" four")
	for _, p := range h.a.g.files() {
		if p.rel == "pages/Other.md" {
			h.a.navigate(place{p: p})
		}
	}
	if got := h.read0("pages/p.md"); got != "- first four\n" {
		t.Fatalf("after switching: %q", got)
	}
}

// A save that falls due while the view is building waits until it
// returns, so the timer never touches the model mid-build.
func TestASaveDueMidBuildWaitsForTheBuild(t *testing.T) {
	h := openPage(t, "- first\n")
	q := h.onMain()
	h.editAt("first", 5)
	h.tt.Type("!")
	for p := range h.a.unsaved {
		p.saveBy = time.Now().Add(-time.Millisecond)
	}
	h.a.building = true
	h.a.saveTick()
	if len(h.a.unsaved) == 0 || h.read0("pages/p.md") != "- first\n" {
		t.Fatal("saved mid-build")
	}
	if !h.a.saveArmed {
		t.Fatal("no save waiting for the build")
	}
	h.a.building = false
	h.waitFile(q, "pages/p.md", "- first!\n", time.Second)
}

// read0 waits for the writers, without advancing the clock or drawing.
func (h *harness) read0(rel string) string {
	h.t.Helper()
	for _, p := range h.a.g.byName {
		if p.st != nil {
			p.st.flush()
		}
	}
	data, err := os.ReadFile(filepath.Join(h.a.dir, filepath.FromSlash(rel)))
	if err != nil {
		h.t.Fatal(err)
	}
	return string(data)
}
