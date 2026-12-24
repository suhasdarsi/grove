package main

import (
	"encoding/json"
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
// other saved since (a setting, a tag view, a key) unless this one changed it
// too, and this one's changes win where both did.
func TestASaveKeepsAnotherGrovesSettings(t *testing.T) {
	h := openPage(t, "- x\n")
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte(`{"theme":"dark","noAutoUpdate":true,"tagViews":{"a":{"sort":"w1"}},"keys":{"x":"⌘1"}}`), 0o644)
	prefs, raw, err := readSettingsFile(path)
	if err != nil {
		t.Fatal(err)
	}
	h.a.settingsFile, h.a.prefs, h.a.prefsSeen = path, prefs, raw
	h.a.folderSeen = h.a.folder()
	// The other process: a new tag view, a key changed, the theme changed.
	os.WriteFile(path, []byte(`{"theme":"light","noAutoUpdate":true,"tagViews":{"a":{"sort":"w1"},"b":{"sort":"w2"}},"keys":{"x":"⌘2"}}`), 0o644)
	// This one: the size and the theme changed, tag view a changed.
	h.a.prefs.TextSize, h.a.prefs.Theme = 17, ""
	h.a.prefs.TagViews["a"] = tableView{Sort: "w3"}
	h.a.saveSettings()
	got, err := loadSettings(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.TextSize != 17 || got.Theme != "" || got.TagViews["a"].Sort != "w3" || got.TagViews["b"].Sort != "w2" || got.Keys["x"] != "⌘2" {
		t.Fatalf("saved %+v", got)
	}
	if h.a.prefs.TagViews["b"].Sort != "w2" {
		t.Error("this process does not see the other's tag view")
	}
}

// The launch folder's path, shared flag and grant merge as one: a switch
// to a local folder never takes another process's grant. The folder a
// process has open stays its own while it saves another's choice.
func TestTheLaunchFolderMergesAsOne(t *testing.T) {
	h := openPage(t, "- x\n")
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte(`{"graph":"/A"}`), 0o644)
	prefs, raw, _ := readSettingsFile(path)
	h.a.settingsFile, h.a.prefs, h.a.prefsSeen = path, prefs, raw
	h.a.folderSeen = h.a.folder()
	os.WriteFile(path, []byte(`{"graph":"/B","sharedFolder":true,"folderBookmark":"grant"}`), 0o644)
	h.a.prefs.Graph = "/C" // this one switched to a local folder
	h.a.saveSettings()
	got, _ := loadSettings(path)
	if got.Graph != "/C" || got.Shared || got.Bookmark != "" {
		t.Fatalf("saved %+v", got)
	}
	// The other switches again; this one, not switching, saves a theme:
	// the file names the other's folder, and this one keeps its own open.
	os.WriteFile(path, []byte(`{"graph":"/B","sharedFolder":true,"folderBookmark":"grant"}`), 0o644)
	h.a.prefs.Theme = "dark"
	h.a.saveSettings()
	got, _ = loadSettings(path)
	if got.Graph != "/B" || !got.Shared || got.Bookmark != "grant" || got.Theme != "dark" {
		t.Fatalf("saved %+v", got)
	}
	if h.a.prefs.Graph != "/C" || h.a.prefs.Shared {
		t.Fatalf("the open folder changed: %+v", h.a.folder())
	}
}

// Action Item is Grove's own tag: it is never deleted.
func TestActionItemIsNotDeleted(t *testing.T) {
	h := openPage(t, "- x\n")
	h.a.askDeleteTag("action item")
	if h.a.tagDeleting != nil || !strings.Contains(h.a.notice, "can't be deleted") {
		t.Fatalf("asked %v, notice %q", h.a.tagDeleting != nil, h.a.notice)
	}
}

// A settings save that fails says so in Settings until one works.
func TestAFailedSettingsSaveStaysShown(t *testing.T) {
	h := openPage(t, "- x\n")
	dir := t.TempDir()
	h.a.settingsFile = filepath.Join(dir, "settings.json")
	os.Mkdir(h.a.settingsFile, 0o755) // a folder where the file goes: the write fails
	h.a.saveSettings()
	h.a.notice = ""
	h.a.openSettings()
	h.tt.Frame()
	h.shown("Settings are not saved")
	os.Remove(h.a.settingsFile)
	h.click("Try again")
	h.tt.Frame()
	h.notShown("Settings are not saved")
}

// The grove command is never pointed at an app that goes away.
func TestTheCommandNeverRunsATemporaryCopy(t *testing.T) {
	for _, b := range []string{"/Volumes/No Such Disk Image/Grove.app", "/private/var/folders/x/AppTranslocation/ABC/d/Grove.app"} {
		if lastingBundle(b) == nil {
			t.Errorf("%s taken", b)
		}
	}
	if err := lastingBundle("/Applications/Grove.app"); err != nil {
		t.Error(err)
	}
}

// A second save, with nothing new on disk, keeps the other Grove's folder
// switch it merged in the first time.
func TestASecondSaveKeepsAnotherGrovesFolder(t *testing.T) {
	h := openPage(t, "- x\n")
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte(`{"graph":"/A"}`), 0o644)
	prefs, raw, _ := readSettingsFile(path)
	h.a.settingsFile, h.a.prefs, h.a.prefsSeen = path, prefs, raw
	h.a.folderSeen = h.a.folder()
	os.WriteFile(path, []byte(`{"graph":"/B","sharedFolder":true,"folderBookmark":"grant"}`), 0o644)
	h.a.prefs.Theme = "dark"
	h.a.saveSettings()
	h.a.prefs.TextSize = 17
	h.a.saveSettings()
	got, _ := loadSettings(path)
	if got.Graph != "/B" || !got.Shared || got.Bookmark != "grant" || got.TextSize != 17 {
		t.Fatalf("saved %+v", got)
	}
}

// Two Groves start on unreadable settings; the first repairs them. The
// second's save merges with the repair, never keeps it aside as unreadable.
func TestARepairByAnotherGroveIsKept(t *testing.T) {
	h := openPage(t, "- x\n")
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte("{bad"), 0o644)
	prefs, _, err := readSettingsFile(path)
	if err == nil {
		t.Fatal("read bad settings")
	}
	seen, _ := json.Marshal(prefs)
	h.a.settingsFile, h.a.prefs, h.a.prefsSeen, h.a.prefsBad = path, prefs, seen, true
	h.a.folderSeen = h.a.folder()
	os.WriteFile(path, []byte(`{"graph":"/Repaired"}`), 0o644) // the other Grove's save
	h.a.prefs.Theme = "dark"
	h.a.saveSettings()
	got, _ := loadSettings(path)
	if got.Graph != "/Repaired" || got.Theme != "dark" {
		t.Fatalf("saved %+v", got)
	}
	if _, err := os.Stat(path + ".unreadable"); !os.IsNotExist(err) {
		t.Fatal("kept a readable file aside")
	}
}

// A repair that fails (here: the unreadable file can't be kept aside)
// keeps what it started from: another Grove's repair before the retry is
// merged with, not written over.
func TestAFailedRepairMergesALaterRepair(t *testing.T) {
	h := openPage(t, "- x\n")
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	os.WriteFile(path, []byte("{bad"), 0o644)
	prefs, _, _ := readSettingsFile(path)
	seen, _ := json.Marshal(prefs)
	h.a.settingsFile, h.a.prefs, h.a.prefsSeen, h.a.prefsBad = path, prefs, seen, true
	h.a.folderSeen = h.a.folder()
	h.a.prefs.Theme = "dark"
	os.WriteFile(path+".lock", nil, 0o600) // the lock can be had; the save fails at keeping the bad file aside
	os.Chmod(dir, 0o500)
	h.a.saveSettings()
	os.Chmod(dir, 0o755)
	if h.a.prefsSaveErr == "" {
		t.Skip("the folder took the write")
	}
	os.WriteFile(path, []byte(`{"graph":"/Repaired","keys":{"x":"⌘1"}}`), 0o644) // another Grove's repair
	h.a.saveSettings()
	got, _ := loadSettings(path)
	if got.Graph != "/Repaired" || got.Keys["x"] != "⌘1" || got.Theme != "dark" {
		t.Fatalf("saved %+v", got)
	}
}
