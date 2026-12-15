package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCombosReadAndWriteAsAccelerators(t *testing.T) {
	for _, s := range []string{"Cmd+K", "Shift+Cmd+P", "Alt+Cmd+,", "Ctrl+Cmd+D", "Alt+Shift+Up", "Cmd+Enter", "F5"} {
		k := parseCombo(s)
		if k.zero() || parseCombo(k.String()) != k {
			t.Errorf("%q: %+v, back as %q", s, k, k.String())
		}
	}
	if k := parseCombo("Cmd+Shift+K"); k.String() != "Shift+Cmd+K" || k.label() != "⇧⌘K" {
		t.Errorf("%q %q", k.String(), k.label())
	}
	for _, bad := range []string{"", "Cmd+", "Hyper+K", "Cmd+Nope"} {
		if !parseCombo(bad).zero() {
			t.Errorf("%q read as a key", bad)
		}
	}
	if parseCombo("K").bindable() || parseCombo("Shift+K").bindable() || !parseCombo("Alt+K").bindable() {
		t.Error("only keys with ⌘, ⌃ or ⌥ may be bound")
	}
}

// Every command has a unique id, a group Settings lists and a default
// key no other command has; the menu bar shows them all.
func TestTheCommandTableIsWhole(t *testing.T) {
	ids, keys := map[string]bool{}, map[combo]string{}
	for _, c := range commands {
		if ids[c.id] {
			t.Errorf("two commands %q", c.id)
		}
		ids[c.id] = true
		if !strings.Contains(strings.Join(commandGroups, "|"), c.group) {
			t.Errorf("%s: group %q not listed", c.id, c.group)
		}
		if c.fixed {
			continue
		}
		if c.run == nil {
			t.Errorf("%s runs nothing", c.id)
		}
		if c.key == "" {
			continue
		}
		k := parseCombo(c.key)
		if k.zero() || !k.bindable() {
			t.Errorf("%s: default %q", c.id, c.key)
		}
		if other, ok := keys[k]; ok {
			t.Errorf("%s and %s share %s", c.id, other, c.key)
		}
		if f := fixedBy(k); f != nil {
			t.Errorf("%s: %s is %s's", c.id, c.key, f.id)
		}
		keys[k] = c.id
	}
}

// Settings › Shortcuts records new keys: they work at once and are kept;
// a key another command had moves, and the other is left without; the
// system's keys and plain keys are refused; Delete clears; the defaults
// come back.
func TestShortcutsAreRecordedKeptAndRestored(t *testing.T) {
	h := openPage(t, "- x\n")
	h.a.settingsFile = filepath.Join(t.TempDir(), "settings.json")
	h.tt.Key(ui.Cmd, ui.KeySlash)
	h.tt.Frame()
	if !h.a.settingsOpen || h.a.settingsTab != "Shortcuts" {
		t.Fatalf("⌘/ opened %v %q", h.a.settingsOpen, h.a.settingsTab)
	}
	record := func(cmd string, mods ui.Modifiers, key ui.Key) {
		t.Helper()
		h.scrollTo("Keys for " + cmd)
		if err := h.tt.Click("Keys for " + cmd); err != nil {
			t.Fatal(err)
		}
		h.tt.Frame()
		h.tt.Key(mods, key)
		h.tt.Frame()
	}
	record("Search pages and blocks", ui.Cmd|ui.Shift, ui.KeyP)
	if got := h.a.binding("search"); got != (combo{ui.Cmd | ui.Shift, ui.KeyP}) {
		t.Fatalf("search is %v", got)
	}
	if h.a.pal != nil {
		t.Fatal("recording the keys ran the command")
	}
	data, _ := os.ReadFile(h.a.settingsFile)
	if !strings.Contains(string(data), `"search": "Shift+Cmd+P"`) {
		t.Fatalf("not kept: %s", data)
	}

	record("Back", ui.Cmd|ui.Shift, ui.KeyP) // Search's: it moves
	if h.a.binding("back") != (combo{ui.Cmd | ui.Shift, ui.KeyP}) || !h.a.binding("search").zero() {
		t.Fatalf("back %v, search %v", h.a.binding("back"), h.a.binding("search"))
	}
	if !strings.Contains(h.a.keyNote, "Search pages and blocks has no keys") {
		t.Fatalf("note %q", h.a.keyNote)
	}

	record("Forward", ui.Cmd, ui.KeyC) // Copy's
	if !strings.Contains(h.a.keyNote, "keeps its keys") || h.a.binding("forward") != parseCombo("Cmd+]") {
		t.Fatalf("⌘C taken: %q %v", h.a.keyNote, h.a.binding("forward"))
	}
	h.tt.Key(0, ui.KeyEscape)
	h.tt.Frame()
	record("Forward", ui.Shift, ui.KeyF) // types text
	if !strings.Contains(h.a.keyNote, "types text") {
		t.Fatalf("note %q", h.a.keyNote)
	}
	h.tt.Key(0, ui.KeyBackspace) // clears
	h.tt.Frame()
	if !h.a.binding("forward").zero() {
		t.Fatal("Delete did not clear Forward")
	}

	h.scrollTo("Restore default shortcuts")
	h.click("Restore default shortcuts")
	h.tt.Frame()
	if h.a.prefs.Keys != nil || h.a.binding("search") != parseCombo("Cmd+K") {
		t.Fatalf("not restored: %v", h.a.prefs.Keys)
	}
}

// A key set twice in the file (by hand) is shown on both commands.
func TestTwoCommandsOnOneKeyAreShown(t *testing.T) {
	h := openPage(t, "- x\n")
	h.a.prefs.Keys = map[string]string{"back": "Cmd+K"}
	if got := h.a.conflicts(); got["back"] != "Search pages and blocks" || got["search"] != "Back" {
		t.Fatalf("%v", got)
	}
	h.a.openSettingsAt("Shortcuts")
	h.tt.Frame()
	h.shown("Same keys as Back", "Same keys as Search pages and blocks")
}

// Format and Turn into: ⌘B wraps the selection, or puts ** ** at the
// caret; ⌥⌘2 turns the chosen blocks into headings.
func TestFormatAndTurnIntoKeys(t *testing.T) {
	h := openPage(t, "- make this bold\n- one\n- TODO two\n")
	h.editAt("make this bold", 5)
	h.a.anchor, h.a.caret = 5, 9 // "this"
	h.a.caretText = h.a.text
	h.a.wrapEdited("**", "**")
	h.tt.Frame()
	if got := h.a.cur.doc.Blocks[0].Content; got != "make **this** bold" {
		t.Fatalf("%q", got)
	}
	h.a.anchor, h.a.caret = 7, 11
	h.a.wrapEdited("**", "**") // again: off
	if got := h.a.cur.doc.Blocks[0].Content; got != "make this bold" {
		t.Fatalf("%q", got)
	}
	h.tt.Key(0, ui.KeyEscape)
	h.tt.Frame()
	h.a.choose(h.a.cur.doc.Blocks[1], h.a.cur.doc.Blocks[2])
	h.tt.Frame()
	h.tt.Key(ui.Alt|ui.Cmd, ui.Key2)
	h.tt.Frame()
	if a, b := h.a.cur.doc.Blocks[1].Content, h.a.cur.doc.Blocks[2].Content; a != "## one" || b != "## two" {
		t.Fatalf("%q %q", a, b)
	}
	h.a.undoStep()
	if b := h.a.cur.doc.Blocks[2].Content; b != "TODO two" {
		t.Fatalf("one undo step: %q", b)
	}
}

func TestTurnInto(t *testing.T) {
	for _, c := range [][3]string{
		{"TODO buy", "h1", "# buy"}, {"## head", "task", "TODO head"}, {"> said", "text", "said"},
		{"DONE [#A] x", "quote", "> [#A] x"}, {"line", "code", "```\nline\n```"}, {"```\ncode\n```", "text", "code"},
		{"TODO [#A] x", "h2", "[#A] ## x"}, {"[#B] ## x", "h1", "[#B] # x"}, {"[#C] # x", "text", "[#C] x"},
	} {
		if got := turnInto(c[0], c[1]); got != c[2] {
			t.Errorf("%q as %s: %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

// ⌃⌘D draws the other of light and dark and keeps it.
func TestToggleDarkMode(t *testing.T) {
	h := openPage(t, "- x\n")
	h.tt.Frame()
	h.tt.Key(ui.Ctrl|ui.Cmd, ui.KeyD)
	h.tt.Frame()
	if !h.a.th.dark || h.a.prefs.Theme != "dark" {
		t.Fatal("not dark")
	}
	h.tt.Key(ui.Ctrl|ui.Cmd, ui.KeyD)
	h.tt.Frame()
	if h.a.th.dark {
		t.Fatal("still dark")
	}
}

// The menu bar lists every command once, with the keys it has now, and
// enables each only where it applies.
func TestTheMenuBarIsTheCommandTable(t *testing.T) {
	h := openPage(t, "- x\n")
	h.a.prefs.Keys = map[string]string{"search": "Shift+Cmd+P", "back": ""}
	seen := map[string]int{}
	var walk func([]menuEntry)
	walk = func(es []menuEntry) {
		for _, e := range es {
			if e.id != "" {
				seen[e.id]++
			}
			walk(e.sub)
		}
	}
	spec := menuSpec()
	walk(spec)
	for _, c := range commands {
		if !c.fixed && seen[c.id] != 1 {
			t.Errorf("%s is in the menus %d times", c.id, seen[c.id])
		}
	}
	var names []string
	for _, m := range spec {
		names = append(names, m.label)
	}
	if got := strings.Join(names, ","); got != "Grove,File,Edit,Format,Block,View,Go,,Help" {
		t.Errorf("menus %s", got)
	}
	_, items := h.a.menuBar(func(string) {})
	if items["search"].Accelerator != "Shift+Cmd+P" || items["back"].Accelerator != "" || items["bold"].Accelerator != "Cmd+B" {
		t.Errorf("accelerators %q %q %q", items["search"].Accelerator, items["back"].Accelerator, items["bold"].Accelerator)
	}
	if on, _ := h.a.menuState("bold"); on {
		t.Error("Bold enabled with no block edited")
	}
	h.editAt("x", 1)
	if on, _ := h.a.menuState("bold"); !on {
		t.Error("Bold disabled while editing")
	}
	h.a.recording = "search"
	if on, _ := h.a.menuState("settings"); on {
		t.Error("menus enabled while keys are recorded")
	}
}

// A command chosen in the menu bar runs in the next frame, on the block
// edited, as its key would.
func TestAMenuCommandRunsOnTheBlockEdited(t *testing.T) {
	h := openPage(t, "- task\n")
	h.editAt("task", 4)
	h.a.menuRan = append(h.a.menuRan, "cycleTask")
	h.tt.Frame()
	h.tt.Frame()
	if got := h.a.cur.doc.Blocks[0].Content; got != "TODO task" {
		t.Fatalf("%q", got)
	}
}

// The palette lists the commands that match and apply, with their keys,
// and runs the one chosen.
func TestThePaletteRunsCommands(t *testing.T) {
	h := openPage(t, "- x\n")
	h.tt.Key(ui.Cmd, ui.KeyK)
	h.tt.Frame()
	h.tt.Type("dark")
	h.tt.Frame()
	h.shown("Commands", "Toggle dark mode", "⌃⌘D")
	h.click("Toggle dark mode")
	h.tt.Frame()
	h.tt.Frame()
	if !h.a.th.dark || h.a.pal != nil {
		t.Fatalf("dark %v, palette open %v", h.a.th.dark, h.a.pal != nil)
	}
}
