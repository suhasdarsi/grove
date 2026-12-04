package main

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// ⌘= and ⌘− step the notes' text through the sizes and ⌘0 puts the
// theme's back; ⌘ with the wheel does the same; the size is kept.
func TestTextZoomStepsAndResets(t *testing.T) {
	h := openPage(t, "- words\n")
	h.a.settingsFile = filepath.Join(t.TempDir(), "settings.json")
	h.tt.Frame()
	base := tsBody.size
	h.key(ui.Cmd, ui.KeyEqual)
	h.tt.Frame()
	if tsBody.size <= base || h.a.prefs.TextSize != int(tsBody.size) {
		t.Fatalf("⌘=: %v from %v, setting %d", tsBody.size, base, h.a.prefs.TextSize)
	}
	if got := readSettings(h.a.settingsFile).TextSize; got != h.a.prefs.TextSize {
		t.Fatalf("kept %d, want %d", got, h.a.prefs.TextSize)
	}
	h.key(ui.Cmd, ui.KeyMinus)
	h.key(ui.Cmd, ui.KeyMinus)
	h.tt.Frame()
	if tsBody.size >= base {
		t.Fatalf("⌘− twice: %v, base %v", tsBody.size, base)
	}
	h.key(ui.Cmd, ui.Key0)
	h.tt.Frame()
	if tsBody.size != base || h.a.prefs.TextSize != 0 {
		t.Fatalf("⌘0: %v, setting %d", tsBody.size, h.a.prefs.TextSize)
	}
	// The headless window's wheel carries no modifiers: the handler is
	// given the event the system's ⌘-wheel makes.
	if !h.a.zoomWheel(ui.InputEvent{Kind: ui.InputScroll, Mods: ui.Cmd, DY: -40}) || h.a.zoomWheel(ui.InputEvent{Kind: ui.InputScroll, DY: -40}) {
		t.Fatal("the wheel is taken without ⌘, or not with it")
	}
	h.tt.Frame()
	if tsBody.size <= base {
		t.Fatalf("⌘-wheel up: %v, base %v", tsBody.size, base)
	}
	for range 30 {
		h.a.zoomText(1)
	}
	if h.a.prefs.TextSize != int(textSizes[len(textSizes)-1]) {
		t.Fatalf("past the largest: %d", h.a.prefs.TextSize)
	}
}

// Focus mode hides the sidebar and the header and brings them back as
// they were; Escape with nothing chosen leaves it, as does ⌘\.
func TestFocusModeHidesAllButTheNote(t *testing.T) {
	h := openPage(t, "- words\n")
	h.tt.Frame()
	if h.a.sideHidden {
		t.Fatal("the sidebar starts hidden")
	}
	h.key(ui.Cmd|ui.Shift, ui.KeyBackslash)
	h.tt.Frame()
	if !h.a.focusMode || !h.a.sideHidden {
		t.Fatalf("focus %v, sidebar hidden %v", h.a.focusMode, h.a.sideHidden)
	}
	if _, ok := h.tt.AccessByRole(ui.RoleButton, "Show sidebar"); ok {
		t.Fatal("the header's buttons still show")
	}
	h.shown("words")
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	if h.a.focusMode || h.a.sideHidden {
		t.Fatalf("Escape: focus %v, sidebar hidden %v", h.a.focusMode, h.a.sideHidden)
	}
	h.key(ui.Cmd|ui.Shift, ui.KeyBackslash)
	h.key(ui.Cmd, ui.KeyBackslash)
	h.tt.Frame()
	if h.a.focusMode || h.a.sideHidden {
		t.Fatalf("⌘\\: focus %v, sidebar hidden %v", h.a.focusMode, h.a.sideHidden)
	}
}

// Block focus fades every block but the one edited; typewriter mode keeps
// the block edited in the middle of the note.
func TestBlockFocusAndTypewriter(t *testing.T) {
	content := ""
	for i := range 60 {
		content += "- line " + string(rune('a'+i%26)) + string(rune('a'+i/26)) + "\n"
	}
	h := openPage(t, content)
	h.a.settingsFile = filepath.Join(t.TempDir(), "settings.json")
	h.key(ui.Cmd|ui.Shift, ui.KeyP)
	h.key(ui.Cmd|ui.Shift, ui.KeyT)
	h.tt.Frame()
	if s := readSettings(h.a.settingsFile); !s.BlockFocus || !s.Typewriter {
		t.Fatalf("not kept: %+v", s)
	}
	h.editAt("line ab", 3)
	h.tt.Frame()
	h.tt.Frame()
	r, ok := h.tt.Find("line ab")
	if !ok {
		// the edited block's text is the field's
		info, _ := h.tt.AccessByRole(ui.RoleTextField, "block")
		r = info.Bounds
	}
	note := h.a.listH
	if mid := r.Y + r.H/2; mid < 700/2-120 || mid > 700/2+120 {
		t.Fatalf("typewriter: the block edited at %v, list %v high", mid, note)
	}
	// The others are drawn faded: less ink than the one edited.
	other, _ := h.tt.Find("line ac")
	if lit, faded := h.ink(r), h.ink(other); faded*2 > lit {
		t.Fatalf("block focus: other block's ink %d, edited %d", faded, lit)
	}
}

// Find counts the matches in the page, steps through them, says when a
// pattern is wrong and, on Escape, opens the match chosen.
func TestFindInPage(t *testing.T) {
	h := openPage(t, "- Apple pie\n- banana\n  - apple tart and APPLE jam\n")
	h.key(ui.Cmd, ui.KeyF)
	h.tt.Frame()
	if !h.tt.Focused("Find in page") {
		t.Fatal("⌘F did not focus the field")
	}
	h.tt.Type("apple")
	h.tt.Frame()
	h.shown("1 of 3")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.shown("2 of 3")
	h.key(ui.Shift, ui.KeyEnter)
	h.key(ui.Shift, ui.KeyEnter)
	h.tt.Frame()
	h.shown("3 of 3")
	h.tt.Click("Regular expression")
	h.tt.Click("Find in page")
	h.tt.Type("[")
	h.tt.Frame()
	if !h.tt.HasText("Not a pattern") {
		t.Fatalf("a wrong pattern is not said: %q", h.tt.Texts())
	}
	h.key(0, ui.KeyBackspace)
	h.tt.Frame()
	h.shown("3 of 3")
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	if h.a.find != nil || h.a.editing == nil || h.a.editing.Content != "apple tart and APPLE jam" {
		t.Fatalf("Escape: find %v, editing %v", h.a.find != nil, h.a.editing)
	}
	if h.a.anchor != 15 || h.a.caret != 20 {
		t.Fatalf("the match is not chosen: %d–%d", h.a.anchor, h.a.caret)
	}
}

// Replace changes the current match; Replace all the rest, with ${1} from
// the pattern; one undo puts them back; blocks without a match keep
// their lines.
func TestReplaceInPage(t *testing.T) {
	h := openPage(t, "- cat one\n- dog\n- cat two cat\n")
	h.key(ui.Cmd|ui.Alt, ui.KeyF)
	h.tt.Frame()
	h.tt.Type("cat")
	h.tt.Click("Replace with")
	h.tt.Type("cow")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.wantFile("- cow one\n- dog\n- cat two cat\n")
	h.shown("1 of 2")
	h.tt.Click("Regular expression")
	h.tt.Click("Find in page")
	for range 3 {
		h.key(0, ui.KeyBackspace)
	}
	h.tt.Type("c(a)t")
	h.tt.Click("Replace with")
	for range 3 {
		h.key(0, ui.KeyBackspace)
	}
	h.tt.Type("b${1}t")
	h.tt.Click("Replace all")
	h.tt.Frame()
	h.wantFile("- cow one\n- dog\n- bat two bat\n")
	h.shown("No matches")
	h.a.closeFind(false)
	h.tt.Frame()
	h.key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	h.wantFile("- cow one\n- dog\n- cat two cat\n")
}
