package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// A notes folder chosen in Settings that is gone (deleted, or on a disk
// not plugged in) is never made anew at launch: the default opens, and
// says why; the setting stays.
func TestAGoneNotesFolderIsNotMadeAnewAtLaunch(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GROVE_GRAPH", "")
	gone := filepath.Join(t.TempDir(), "Notes") // its parent is there: MkdirAll would succeed
	dir, _, notice, err := launchGraph(gone)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(gone); err == nil {
		t.Fatal("the gone folder was made anew")
	}
	if dir != filepath.Join(home, "Documents", "Grove") || !strings.Contains(notice, gone) {
		t.Fatalf("opened %s, notice %q", dir, notice)
	}
}

// A folder that cannot be made at all opens one in Grove's settings
// folder, rather than quitting before any window.
func TestANotesFolderThatCannotBeMadeOpensARescue(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	ro := t.TempDir()
	os.Chmod(ro, 0o500)
	t.Cleanup(func() { os.Chmod(ro, 0o700) })
	dir, _, notice, err := rescueGraph(filepath.Join(ro, "x"), os.ErrPermission)
	if err != nil || !strings.HasSuffix(dir, filepath.Join("Grove", "Notes")) || notice == "" {
		t.Fatalf("%s %q %v", dir, notice, err)
	}
}

// A value of the wrong type loses that setting only: the folder stays.
func TestOneBadSettingKeepsTheRest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte(`{"textSize":"big","graph":"/p"}`), 0o644)
	s, err := loadSettings(path)
	if err == nil || s.Graph != "/p" {
		t.Fatalf("%+v %v", s, err)
	}
}

// A second unreadable settings file never writes over the first one kept.
func TestEveryUnreadableSettingsFileIsKept(t *testing.T) {
	h := openPage(t, "- x\n")
	path := filepath.Join(t.TempDir(), "settings.json")
	h.a.settingsFile = path
	for _, bad := range []string{"{first", "{second"} {
		os.WriteFile(path, []byte(bad), 0o644)
		h.a.prefsBad = true
		h.a.saveSettings()
	}
	a, _ := os.ReadFile(path + ".unreadable")
	b, _ := os.ReadFile(path + ".unreadable 2")
	if string(a) != "{first" || string(b) != "{second" {
		t.Fatalf("kept %q and %q", a, b)
	}
}

// Switching folders keeps an unreadable settings file aside, as before.
func TestASwitchKeepsAnUnreadableSettingsFile(t *testing.T) {
	h := openPage(t, "- first\n")
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte("{broken"), 0o644)
	h.a.settingsFile, h.a.prefsBad = path, true
	other := t.TempDir()
	os.MkdirAll(filepath.Join(other, "pages"), 0o755)
	s := &shell{a: h.a}
	tt := ui.NewTester(s.view, 1000, 700)
	t.Cleanup(func() { s.a.closeAll() })
	tt.Frame()
	h.a.switchTo = other
	for i := 0; i < 40 && s.a == h.a; i++ {
		tt.Advance(60 * time.Millisecond)
	}
	if s.a == h.a {
		t.Fatal("never switched")
	}
	if kept, _ := os.ReadFile(path + ".unreadable"); string(kept) != "{broken" {
		t.Fatalf("kept %q", kept)
	}
}

// A note command chosen while Settings is open closes Settings first,
// rather than acting on a page nobody sees.
func TestANoteCommandClosesSettings(t *testing.T) {
	h := openPage(t, "- x\n")
	h.a.openSettings()
	h.a.menuRan = append(h.a.menuRan, "search")
	h.tt.Frame()
	if h.a.settingsOpen || h.a.pal == nil {
		t.Fatalf("settings open %v, palette %v", h.a.settingsOpen, h.a.pal != nil)
	}
	h.a.openSettings()
	h.a.menuRan = append(h.a.menuRan, "textBigger") // Settings' own: it stays
	h.tt.Frame()
	if !h.a.settingsOpen {
		t.Fatal("bigger text closed Settings")
	}
}

// A hand-edited text size out of range is drawn at the nearest offered.
func TestATextSizeOutOfRangeIsClamped(t *testing.T) {
	t.Cleanup(func() { useType(settings{}) })
	for _, n := range []int{1, 5000} {
		useType(settings{TextSize: n})
		if tsBody.size < textSizes[0] || tsBody.size > textSizes[len(textSizes)-1] {
			t.Fatalf("size %v drawn at %v", n, tsBody.size)
		}
	}
}

// Two Grove processes share one settings file: a save keeps what the
// other saved since (a setting, a site, a key) unless this one changed it
// too, and this one's changes win where both did.
func TestASaveKeepsAnotherGrovesSettings(t *testing.T) {
	h := openPage(t, "- x\n")
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte(`{"theme":"dark","uiSize":"small","sites":{"a":{"Worker":"w1"}},"keys":{"x":"⌘1"}}`), 0o644)
	prefs, err := loadSettings(path)
	if err != nil {
		t.Fatal(err)
	}
	h.a.settingsFile, h.a.prefs, h.a.prefsSeen = path, prefs, seenSettings(path)
	// The other process: a new site, a key changed, the theme changed.
	os.WriteFile(path, []byte(`{"theme":"light","uiSize":"small","sites":{"a":{"Worker":"w1"},"b":{"Worker":"w2"}},"keys":{"x":"⌘2"}}`), 0o644)
	// This one: the size and the theme changed, site a's worker changed.
	h.a.prefs.UISize, h.a.prefs.Theme = "large", ""
	h.a.prefs.Sites["a"] = publishSite{Worker: "w3"}
	h.a.saveSettings()
	got, err := loadSettings(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.UISize != "large" || got.Theme != "" || got.Sites["a"].Worker != "w3" || got.Sites["b"].Worker != "w2" || got.Keys["x"] != "⌘2" {
		t.Fatalf("saved %+v", got)
	}
	if h.a.prefs.Sites["b"].Worker != "w2" {
		t.Error("this process does not see the other's site")
	}
}
