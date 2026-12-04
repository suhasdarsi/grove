package main

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

// A combo is one key with its modifiers, written as the menu bar's
// accelerators are ("Cmd+Shift+K", "Cmd+[", "Alt+Shift+Up"); the settings
// keep it so, and Settings › Shortcuts shows it as keycaps (⇧ ⌘ K).
type combo struct {
	mods ui.Modifiers
	key  ui.Key
}

func (k combo) zero() bool { return k.key == ui.KeyUnknown }

// keyNames are the keys a combo can name: a letter or digit by itself,
// the rest by these names; the first name of a key is the one written.
var keyNames = []struct {
	name, cap string
	key       ui.Key
}{
	{"Enter", "↩", ui.KeyEnter}, {"Escape", "esc", ui.KeyEscape}, {"Tab", "⇥", ui.KeyTab}, {"Space", "Space", ui.KeySpace},
	{"Backspace", "⌫", ui.KeyBackspace}, {"Delete", "⌦", ui.KeyDelete},
	{"Up", "↑", ui.KeyUp}, {"Down", "↓", ui.KeyDown}, {"Left", "←", ui.KeyLeft}, {"Right", "→", ui.KeyRight},
	{"Home", "↖", ui.KeyHome}, {"End", "↘", ui.KeyEnd}, {"PageUp", "⇞", ui.KeyPageUp}, {"PageDown", "⇟", ui.KeyPageDown},
	{",", ",", ui.KeyComma}, {".", ".", ui.KeyPeriod}, {"/", "/", ui.KeySlash}, {"-", "-", ui.KeyMinus}, {"=", "=", ui.KeyEqual},
	{"[", "[", ui.KeyBracketLeft}, {"]", "]", ui.KeyBracketRight}, {"\\", "\\", ui.KeyBackslash},
	{";", ";", ui.KeySemicolon}, {"'", "'", ui.KeyQuote}, {"`", "`", ui.KeyBackquote},
	{"F1", "F1", ui.KeyF1}, {"F2", "F2", ui.KeyF2}, {"F3", "F3", ui.KeyF3}, {"F4", "F4", ui.KeyF4},
	{"F5", "F5", ui.KeyF5}, {"F6", "F6", ui.KeyF6}, {"F7", "F7", ui.KeyF7}, {"F8", "F8", ui.KeyF8},
	{"F9", "F9", ui.KeyF9}, {"F10", "F10", ui.KeyF10}, {"F11", "F11", ui.KeyF11}, {"F12", "F12", ui.KeyF12},
}

// The modifiers in the order macOS writes them: ⌃ ⌥ ⇧ ⌘.
var modNames = []struct {
	name, cap string
	mod       ui.Modifiers
}{{"Ctrl", "⌃", ui.Ctrl}, {"Alt", "⌥", ui.Alt}, {"Shift", "⇧", ui.Shift}, {"Cmd", "⌘", ui.Cmd}}

func letterKey(r rune) (ui.Key, bool) {
	switch {
	case r >= 'A' && r <= 'Z':
		return ui.KeyA + ui.Key(r-'A'), true
	case r >= '0' && r <= '9':
		return ui.Key0 + ui.Key(r-'0'), true
	}
	return ui.KeyUnknown, false
}

// parseCombo reads "Cmd+Shift+K"; "" and anything it cannot read are no key.
func parseCombo(s string) combo {
	parts := strings.Split(s, "+")
	if strings.HasSuffix(s, "++") { // "Cmd++": the plus key
		return combo{}
	}
	var k combo
	for i, p := range parts {
		if i < len(parts)-1 {
			found := false
			for _, m := range modNames {
				if strings.EqualFold(p, m.name) {
					k.mods |= m.mod
					found = true
				}
			}
			if !found {
				return combo{}
			}
			continue
		}
		if r := []rune(strings.ToUpper(p)); len(r) == 1 {
			if key, ok := letterKey(r[0]); ok {
				k.key = key
				return k
			}
		}
		for _, n := range keyNames {
			if strings.EqualFold(p, n.name) {
				k.key = n.key
				return k
			}
		}
		return combo{}
	}
	return combo{}
}

func keyName(key ui.Key) (name, cap string) {
	switch {
	case key >= ui.KeyA && key <= ui.KeyZ:
		s := string(rune('A' + key - ui.KeyA))
		return s, s
	case key >= ui.Key0 && key <= ui.Key9:
		s := string(rune('0' + key - ui.Key0))
		return s, s
	}
	for _, n := range keyNames {
		if n.key == key {
			return n.name, n.cap
		}
	}
	return "", ""
}

// String is the combo as an accelerator; "" for no key.
func (k combo) String() string {
	name, _ := keyName(k.key)
	if name == "" {
		return ""
	}
	var b strings.Builder
	for _, m := range modNames {
		if k.mods&m.mod != 0 {
			b.WriteString(m.name + "+")
		}
	}
	return b.String() + name
}

// caps is the combo as keycaps, modifiers first: ["⇧", "⌘", "K"].
func (k combo) caps() []string {
	_, cap := keyName(k.key)
	if cap == "" {
		return nil
	}
	var out []string
	for _, m := range modNames {
		if k.mods&m.mod != 0 {
			out = append(out, m.cap)
		}
	}
	return append(out, cap)
}

// label is the combo as the menus write it: "⇧⌘K".
func (k combo) label() string { return strings.Join(k.caps(), "") }

// bindable reports whether a combo may be given to a command: it needs ⌘,
// ⌃ or ⌥ (or is a function key), or it would take a key that types; and
// Escape, Enter and Tab alone stay the outline's.
func (k combo) bindable() bool {
	if k.zero() {
		return false
	}
	if k.key >= ui.KeyF1 && k.key <= ui.KeyF12 {
		return true
	}
	return k.mods&(ui.Cmd|ui.Ctrl|ui.Alt) != 0
}

// binding is command id's combo: the user's if they set one ("" clears
// it), else its default.
func (a *app) binding(id string) combo {
	if s, ok := a.prefs.Keys[id]; ok {
		return parseCombo(s)
	}
	if c := commandByID(id); c != nil {
		return parseCombo(c.key)
	}
	return combo{}
}

// bind gives command id combo k (zero clears it). A rebindable command
// that had k loses it, so that one key does one thing; its name comes
// back, "" when none did. A default given back is not kept in the file.
func (a *app) bind(id string, k combo) (took string) {
	for _, c := range commands {
		if c.id == id || c.fixed || k.zero() || a.binding(c.id) != k {
			continue
		}
		a.setKey(c.id, combo{})
		took = c.name
	}
	a.setKey(id, k)
	a.keysChanged()
	return took
}

func (a *app) setKey(id string, k combo) {
	c := commandByID(id)
	if c == nil {
		return
	}
	if parseCombo(c.key) == k {
		delete(a.prefs.Keys, id)
		if len(a.prefs.Keys) == 0 {
			a.prefs.Keys = nil
		}
		return
	}
	if a.prefs.Keys == nil {
		a.prefs.Keys = map[string]string{}
	}
	a.prefs.Keys[id] = k.String()
}

// resetKeys gives every command its default key back.
func (a *app) resetKeys() {
	a.prefs.Keys = nil
	a.keysChanged()
}

func (a *app) keysChanged() {
	a.saveSettings()
	if a.menuChanged != nil {
		a.menuChanged()
	}
}

// fixedBy is the fixed command a combo is, if any: those keys are not
// given away.
func fixedBy(k combo) *command {
	for i := range commands {
		c := &commands[i]
		if c.fixed && slices.Contains(c.alsoKeys(), k) {
			return c
		}
	}
	return nil
}

// conflicts lists the commands that share a combo with another: a file
// edited by hand can hold two; Settings shows them.
func (a *app) conflicts() map[string]string {
	seen := map[combo]string{}
	out := map[string]string{}
	for _, c := range commands {
		if c.fixed {
			continue
		}
		k := a.binding(c.id)
		if k.zero() {
			continue
		}
		if f := fixedBy(k); f != nil {
			out[c.id] = f.name
		}
		if other, ok := seen[k]; ok {
			out[c.id] = commandByID(other).name
			out[other] = c.name
		}
		seen[k] = c.id
	}
	return out
}
