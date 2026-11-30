//go:build e2e

package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// M4.3: edits reach the disk when the window draws no frames: minimised,
// hidden, or the app quit straight after typing.

// appMenu runs the item of the app's own menu (its title is the app's
// name) named item, with {app} its name, trying the names the bundle may
// carry.
func (w *win) appMenu(item string) error {
	var err error
	for _, name := range []string{"Grove", "grove"} {
		if _, err = w.call("menu", map[string]any{"path": []string{name, strings.ReplaceAll(item, "{app}", name)}}); err == nil {
			return nil
		}
	}
	return err
}

// onDisk waits up to d for the file at rel to read want, without asking
// the window anything (it may draw nothing, or be gone).
func onDisk(t *testing.T, graph, rel, want string, d time.Duration) time.Duration {
	t.Helper()
	start := time.Now()
	var got []byte
	for time.Since(start) < d {
		got, _ = os.ReadFile(filepath.Join(graph, filepath.FromSlash(rel)))
		if string(got) == want {
			return time.Since(start)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%s %v on:\ngot  %q\nwant %q", rel, d, got, want)
	return 0
}

func editFirst(t *testing.T) (*running, string) {
	g := graph(t, map[string]string{"pages/Alpha.md": "- first\n"})
	w := open(t, g, "Search")
	w.key("CmdOrCtrl+K")
	w.typ("Alpha")
	w.key("Enter")
	w.clickEnd(w.find("first", true))
	w.wantEditing("first")
	// The click's caret is placed in a frame after it, and with the
	// screen locked that frame can come after the typing: End moves the
	// caret through the input's own queue, in order with the keys.
	w.key("End")
	return w, g
}

// Typed, then minimised at once: the bytes are on disk within 2 s.
func TestTypingThenMinimisingSaves(t *testing.T) {
	w, g := editFirst(t)
	w.typ(" one")
	w.must("menu", map[string]any{"path": []string{"Window", "Minimize"}})
	took := onDisk(t, g, "pages/Alpha.md", "- first one\n", 2*time.Second)
	t.Logf("on disk %v after minimising", took)
}

// Typed, then hidden at once (Hide Grove): on disk within 2 s.
func TestTypingThenHidingSaves(t *testing.T) {
	w, g := editFirst(t)
	w.typ(" two")
	if err := w.appMenu("Hide {app}"); err != nil {
		t.Fatal(err)
	}
	took := onDisk(t, g, "pages/Alpha.md", "- first two\n", 2*time.Second)
	t.Logf("on disk %v after hiding", took)
}

// Typed, then quit at once from the menu (Quit Grove, as Cmd+Q): the
// bytes are on disk once the process has exited.
func TestTypingThenQuittingAtOnceSaves(t *testing.T) {
	w, g := editFirst(t)
	w.typ(" three")
	// The reply may not come: the app is quitting.
	start := time.Now()
	err := w.appMenu("Quit {app}")
	exited := make(chan error, 1)
	go func() { exited <- w.cmd.Wait() }()
	select {
	case <-exited:
	case <-time.After(10 * time.Second):
		t.Fatalf("still running 10 s after Quit (menu: %v)", err)
	}
	t.Logf("exited %v after Quit (menu reply: %v)", time.Since(start), err)
	// Read once: the process is gone, nothing more will be written.
	got, rerr := os.ReadFile(filepath.Join(g, "pages", "Alpha.md"))
	if rerr != nil || string(got) != "- first three\n" {
		t.Fatalf("after quitting: %q (%v)", got, rerr)
	}
}

// Typed, then the window closed at once (Close Window, as Cmd+W): the
// bytes are on disk at once, before the save delay could pass.
func TestTypingThenClosingTheWindowSaves(t *testing.T) {
	w, g := editFirst(t)
	w.typ(" four")
	var err error
	for _, path := range [][]string{{"File", "Close Window"}, {"Window", "Close Window"}, {"File", "Close"}} {
		if _, err = w.call("menu", map[string]any{"path": path}); err == nil {
			t.Logf("closed by %q", path)
			break
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	took := onDisk(t, g, "pages/Alpha.md", "- first four\n", 2*time.Second)
	t.Logf("on disk %v after closing", took)
	if took > 200*time.Millisecond {
		t.Fatalf("on disk %v after closing: the save timer wrote it, not the close", took)
	}
}
