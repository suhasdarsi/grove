package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"grove/core/update"
)

// M5.1: in-app updates, against a release served locally (never GitHub),
// installed into an app made in a temp folder (never one in /Applications).

type fakeRelease struct {
	srv     *httptest.Server
	version string
	hits    atomic.Int32
}

func serveRelease(t *testing.T, version string) *fakeRelease {
	f := &fakeRelease{version: version}
	dmg := []byte("the disk image of Grove " + version)
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.hits.Add(1)
		name := update.DMGName(f.version)
		switch r.URL.Path {
		case "/releases/latest":
			json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v" + f.version, "html_url": f.srv.URL + "/page",
				"assets": []map[string]any{
					{"name": name, "browser_download_url": f.srv.URL + "/dl/" + name, "size": len(dmg)},
					{"name": "checksums.txt", "browser_download_url": f.srv.URL + "/dl/sums", "size": 100},
				},
			})
		case "/dl/" + name:
			w.Write(dmg)
		case "/dl/sums":
			fmt.Fprintf(w, "%x  %s\n", sha256.Sum256(dmg), name)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.srv.Close)
	t.Setenv("GROVE_UPDATE_URL", f.srv.URL)
	return f
}

// fakeGrove makes dir/Grove.app saying version.
func fakeGrove(t *testing.T, dir, version string) string {
	t.Helper()
	app := filepath.Join(dir, "Grove.app")
	for rel, body := range map[string]string{
		"Contents/Info.plist":  version,
		"Contents/MacOS/grove": version,
	} {
		p := filepath.Join(app, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return app
}

// updater is what the window does, recorded: the work runs at once, on
// the test's goroutine, so that a frame later it is done.
type updater struct {
	*updates
	opened, relaunched []string
	installs           int
	bundle             string
}

func withUpdates(t *testing.T, h *harness, version string) *updater {
	r := &updater{updates: newUpdates(version)}
	r.bundle = fakeGrove(t, t.TempDir(), version)
	r.run = func(fn func()) { fn() }
	r.findApp = func() (string, error) { return r.bundle, nil }
	r.openURL = func(u string) { r.opened = append(r.opened, u) }
	r.relaunch = func(b string) error { r.relaunched = append(r.relaunched, b); return nil }
	r.installT = func(dmg, bundle string) (string, error) {
		r.installs++
		if _, err := os.Stat(dmg); err != nil {
			t.Errorf("installing a download that isn't there: %v", err)
		}
		src := fakeGrove(t, t.TempDir(), "new")
		return update.Swap(src, bundle)
	}
	h.a.upd = r.updates
	h.a.settingsFile = filepath.Join(t.TempDir(), "settings.json")
	return r
}

func TestAnUpdateIsOfferedAFewSecondsAfterLaunch(t *testing.T) {
	f := serveRelease(t, "0.3.0")
	h := openPage(t, "- x\n")
	withUpdates(t, h, "0.2.0")
	h.tt.Frame()
	h.tt.Advance(2 * time.Second)
	if f.hits.Load() != 0 || h.tt.HasText("Update to 0.3.0") {
		t.Fatal("checked at launch, not a few seconds after")
	}
	h.tt.Advance(4 * time.Second)
	h.tt.Frame()
	h.shown("Update to 0.3.0")
	if h.a.prefs.UpdateChecked.IsZero() || !readSettings(h.a.settingsFile).UpdateChecked.Equal(h.a.prefs.UpdateChecked) {
		t.Fatal("the check's time is not kept")
	}
	// at most twice a day, an update on offer or not
	n := f.hits.Load()
	h.tt.Advance(11 * time.Hour)
	if f.hits.Load() != n {
		t.Fatal("checked again within 12 hours")
	}
}

func TestNoUpdateIsOfferedButANewerOne(t *testing.T) {
	for _, c := range []struct{ latest, running string }{{"0.2.0", "0.2.0"}, {"0.1.9", "0.2.0"}, {"9.9.9", ""}} {
		f := serveRelease(t, c.latest)
		h := openPage(t, "- x\n")
		withUpdates(t, h, c.running)
		h.tt.Frame()
		h.tt.Advance(10 * time.Second)
		h.notShown("Update to " + c.latest)
		if c.running == "" && f.hits.Load() != 0 {
			t.Fatal("a development build asked")
		}
	}
}

func TestTheLastCheckAndTheSwitchHoldTheBackgroundCheck(t *testing.T) {
	f := serveRelease(t, "0.3.0")
	h := openPage(t, "- x\n")
	withUpdates(t, h, "0.2.0")
	h.tt.Frame()
	h.a.prefs.UpdateChecked = h.a.now.Add(-time.Hour) // checked an hour ago, in an earlier run
	h.tt.Advance(10 * time.Second)
	if f.hits.Load() != 0 {
		t.Fatal("checked twice in a day")
	}

	h = openPage(t, "- x\n")
	withUpdates(t, h, "0.2.0")
	h.toUpdates()
	h.click("General")
	h.tt.Frame()
	h.click("Check for updates automatically")
	h.tt.Frame()
	if !h.a.prefs.NoAutoUpdate || !readSettings(h.a.settingsFile).NoAutoUpdate {
		t.Fatal("the switch is not kept")
	}
	h.tt.Advance(10 * time.Second)
	if f.hits.Load() != 0 {
		t.Fatal("checked with the switch off")
	}
	// the button always works
	h.click("About")
	h.tt.Frame()
	h.click("Check for updates")
	h.tt.Frame()
	h.shown("Update to 0.3.0", "Release notes")
	h.click("Release notes")
	h.tt.Frame()
}

func TestOfflineIsSilentUnlessAsked(t *testing.T) {
	f := serveRelease(t, "0.3.0")
	f.srv.Close()
	h := openPage(t, "- x\n")
	withUpdates(t, h, "0.2.0")
	h.tt.Frame()
	h.tt.Advance(10 * time.Second)
	if h.a.notice != "" || h.tt.HasText("Couldn't check for updates") {
		t.Fatalf("a background check said %q", h.a.notice)
	}
	h.toUpdates()
	h.notShown("Couldn't check for updates")
	h.click("Check for updates")
	h.tt.Frame()
	h.shown("Couldn't check for updates")
	if h.a.notice != "" {
		t.Fatalf("more than one line: %q", h.a.notice)
	}
}

// A click saves everything, downloads with progress, installs, and then
// offers the restart, which relaunches the bundle.
func TestAnUpdateSavesInstallsAndRestarts(t *testing.T) {
	serveRelease(t, "0.3.0")
	h := openPage(t, "- x\n")
	u := withUpdates(t, h, "0.2.0")
	var atInstall string
	install := u.installT
	u.installT = func(dmg, bundle string) (string, error) {
		b, _ := os.ReadFile(h.a.shown.st.path)
		atInstall = string(b)
		return install(dmg, bundle)
	}
	h.tt.Frame()
	h.click("x")
	h.typeEach("yz")
	h.tt.Advance(6 * time.Second)
	h.tt.Frame()
	h.click("Update to 0.3.0")
	h.tt.Frame()
	if atInstall != "- xyz\n" {
		t.Fatalf("the page was %q when the install began", atInstall)
	}
	h.tt.Frame()
	h.shown("Restart to update")
	if b, _ := os.ReadFile(filepath.Join(u.bundle, "Contents/Info.plist")); string(b) != "new" {
		t.Fatalf("installed %q", b)
	}
	if len(u.relaunched) != 0 {
		t.Fatal("relaunched without a click")
	}
	h.click("Restart to update")
	h.tt.Frame()
	if len(u.relaunched) != 1 || u.relaunched[0] != u.bundle {
		t.Fatalf("relaunched %v", u.relaunched)
	}
}

func TestTheRowShowsTheDownloadsProgress(t *testing.T) {
	v := updView{phase: updDownloading, pct: 0.42}
	if got := updateLabel(v); got != "Downloading… 42%" {
		t.Fatal(got)
	}
}

// Where Grove can't replace itself, the click opens the release page and
// says to drag Grove to Applications; the app is not touched.
func TestAReadOnlyGroveOpensTheReleasePage(t *testing.T) {
	f := serveRelease(t, "0.3.0")
	h := openPage(t, "- x\n")
	u := withUpdates(t, h, "0.2.0")
	if os.Getuid() == 0 {
		t.Skip("root writes anywhere")
	}
	dir := filepath.Dir(u.bundle)
	os.Chmod(dir, 0o555)
	defer os.Chmod(dir, 0o755)
	h.tt.Frame()
	h.tt.Advance(6 * time.Second)
	h.tt.Frame()
	h.click("Update to 0.3.0")
	h.tt.Frame()
	if len(u.opened) != 1 || u.opened[0] != f.srv.URL+"/page" || u.installs != 0 {
		t.Fatalf("opened %v, installs %d", u.opened, u.installs)
	}
	if !strings.Contains(h.a.notice, "drag Grove to Applications") {
		t.Fatalf("notice %q", h.a.notice)
	}
	h.shown("Update to 0.3.0")
}

// toUpdates opens Settings scrolled down to its Updates section.
func (h *harness) toUpdates() {
	h.t.Helper()
	h.openSettings()
	h.click("About")
	h.tt.Frame()
	at, _ := h.tt.Find("About settings")
	for range 40 {
		if r, ok := h.tt.Find("Check for updates"); ok && r.Y+r.H < 690 {
			return
		}
		h.tt.Scroll(at.X, at.Y, 0, 100)
		h.tt.Frame()
	}
	h.t.Fatal("the Updates section is not in sight")
}

// The screenshots: the sidebar row, and Settings' Updates section, with
// an update offered.
func TestShotsUpdates(t *testing.T) {
	serveRelease(t, "0.3.0")
	files := map[string]string{"pages/Notes.md": "- Grove checks for a newer release a few seconds after launch.\n"}
	offer := func(h *harness) {
		withUpdates(t, h, "0.2.0")
		h.tt.Frame()
		h.tt.Advance(6 * time.Second)
		h.tt.Frame()
	}
	shotM51(t, "update-row", "pages/Notes.md", files, []string{"Update to 0.3.0"}, offer)
	shotM51(t, "update-settings", "pages/Notes.md", files, []string{"Check for updates automatically", "Release notes"}, func(h *harness) {
		offer(h)
		h.toUpdates()
	})
}
