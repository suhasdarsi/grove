package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

func TestPropertyMenuKeyboardAndCurrentType(t *testing.T) {
	h := blogColumns(t)
	h.click("Property Status")
	h.shown("Property type", "Text", "Fields and options…")
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyRight)
	h.tt.Frame()
	if item, ok := h.tt.AccessByRole(ui.RoleMenuItemCheckBox, "Text"); !ok || !item.Checked {
		t.Fatalf("current type missing from submenu: %+v", item)
	}
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if def := h.a.fieldDefOf("Blogs", "Status"); def.TypeOf() != core.TypeChoice || len(def.Options) != 2 {
		t.Fatalf("keyboard selection: %+v", def)
	}
}

func TestChoiceListInShortWindow(t *testing.T) {
	listByDefault(t)
	h := open(t, "journals/2026_12_01.md", map[string]string{
		"pages/Team.md":          "- Supertag fields\n  supertag-template:: true\n\t- Status:\n\t\t- type: choice\n\t\t- options: Open, Draft, Approved, Pending, Complete, Review, Edit, Fact check, On hold, Final, Published\n",
		"journals/2026_12_01.md": "- First #Team\n- Second #Team\n- Third #Team\n",
	})
	h.tt.SetSize(980, 380)
	h.tt.SetInsets(0, 0, 60, 0)
	h.tt.Frame()
	h.openTagTable("Team")
	h.clickNth("Edit Status", 2)
	h.tt.Frame()
	edit := h.a.supertagEdit
	if edit == nil || edit.text != "" {
		t.Fatal("expected empty field")
	}
	list, ok := h.tt.AccessByRole(ui.RoleListBox, "Options for Status")
	if !ok || list.Bounds.Y < 8 || list.Bounds.Y+list.Bounds.H > edit.at.Y {
		t.Fatalf("options %+v should open above input %+v", list.Bounds, edit.at)
	}
	h.key(0, ui.KeyUp)
	h.tt.Frame()
	last, ok := h.tt.AccessByRole(ui.RoleOption, "Published")
	if !ok || last.Bounds.H < 33 || !last.Focused || last.Checked {
		t.Fatalf("last option must scroll into view without a check: %+v", last)
	}
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.flushAll()
	if s := h.fileOf("journals/2026_12_01.md"); !strings.Contains(s, "Third #Team\n\t- Status: Published") {
		t.Fatalf("Enter in empty cell: %q", s)
	}
}

func TestSettingsFontMenuKeyboard(t *testing.T) {
	h := openPage(t, "- Note\n")
	h.a.settingsFile = filepath.Join(t.TempDir(), "prefs.json")
	h.tt.SetSize(940, 725)
	h.a.openSettingsAt("Appearance")
	h.tt.Frame()
	h.clickNth("Interface font", 1)
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	if !h.a.settingsOpen || len(h.tt.Menu()) != 0 {
		t.Fatal("Escape should dismiss only the font menu")
	}
	h.key(0, ui.KeyEnter)
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if s := readSettings(h.a.settingsFile); s.UIFont != fontText {
		t.Fatalf("font setting %q", s.UIFont)
	}
}
