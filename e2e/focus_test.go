//go:build e2e

package e2e

import (
	"encoding/json"
	"testing"
)

// windowFocused reports whether the app's window has the keyboard, as
// the automation's "windows" says.
func (w *win) windowFocused() bool {
	w.t.Helper()
	var res struct{ Windows []struct{ Focused bool } }
	if err := json.Unmarshal(w.must("windows", nil), &res); err != nil {
		w.t.Fatal(err)
	}
	return len(res.Windows) > 0 && res.Windows[0].Focused
}

// M4.4: a window without the keyboard still edits the block clicked and
// takes the keys typed. macOS can leave a newly launched window without
// it (it refuses an app's activation while the user works in another),
// and MyGo then reports no focused element; the test helpers must not
// read that as "not editing". Another Grove launched after this one takes
// the keyboard from it.
func TestEditingInAWindowWithoutTheKeyboard(t *testing.T) {
	g := graph(t, map[string]string{"pages/Alpha.md": "- first\n"})
	w := open(t, g, "Search")
	other := open(t, graph(t, map[string]string{"pages/B.md": "- b\n"}), "Search")
	other.idle()

	w.key("CmdOrCtrl+K")
	w.typ("Alpha")
	w.key("Enter")
	// Read at the click, not once before: on a cold first launch macOS
	// can hand this window the keyboard late, after the other took it.
	unfocused := !w.windowFocused()
	t.Logf("window without the keyboard at the click: %v", unfocused)
	w.clickEnd(w.find("first", true))
	w.wantEditing("first")
	if _, focus := w.tree(); unfocused && focus != "" && !w.windowFocused() {
		t.Fatalf("focus %q reported while the window lacks the keyboard: this test no longer covers that case", focus)
	}
	w.typ(" one")
	w.key("Enter")
	w.typ("second")
	w.file("pages/Alpha.md", "- first one\n- second\n")
}
