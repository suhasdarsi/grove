// Command Grove is the desktop outliner: Go and MyGo only.
package main

import (
	"crypto/sha256"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"grove/core/update"
)

// launched is when the process started, for GROVE_TIMING.
var launched = time.Now()

func main() {
	sf := settingsPath()
	prefs := loadSettings(sf)
	dir, err := graphDir(prefs.Graph)
	if err != nil {
		log.Fatal(err)
	}
	made, err := ensureGraph(dir)
	if err != nil {
		log.Fatalf("graph folder %s: %v", dir, err)
	}
	a, err := newApp(dir)
	if err != nil {
		log.Fatal(err)
	}
	if made {
		a.showGettingStarted()
	}
	a.scanAsync = true
	a.post = func(fn func()) { mygo.RunOnMain(fn) } // saves without frames
	a.settingsFile, a.prefs = sf, prefs
	a.forceTheme = themeOverride(os.Getenv("GROVE_THEME"))
	a.pickFolder = func(from string) string {
		dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "Choose a graph folder", DefaultPath: from, Directory: true, CreateDirectories: true})
		if err != nil || len(dirs) == 0 {
			return ""
		}
		return dirs[0]
	}
	a.openDailyURL = func(u string) { mygo.Shell.OpenExternal(u) }
	a.pickAttachments = func() []string {
		files, _ := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "Attach files", ButtonLabel: "Attach", Multiple: true})
		return files
	}
	a.pickAvatar = func() string {
		files, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "Choose an avatar image", ButtonLabel: "Choose",
			Filters: []mygo.FileFilter{{Name: "Images", Extensions: []string{"png", "jpg", "jpeg"}}}})
		if err != nil || len(files) == 0 {
			return ""
		}
		return files[0]
	}
	a.pickProject = func(from string) string {
		dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "Link a Git checkout to this page", DefaultPath: from, Directory: true})
		if err != nil || len(dirs) == 0 {
			return ""
		}
		return dirs[0]
	}
	a.pickGroveSource = func(from string) string {
		dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "Choose Grove’s Git checkout", DefaultPath: from, Directory: true})
		if err != nil || len(dirs) == 0 {
			return ""
		}
		return dirs[0]
	}
	a.startDailyFeature()
	a.setRecentFile()
	// The running version is mygo.json's, which mygo build writes into the
	// bundle's Info.plist; a development build has none and never updates.
	version := ""
	if !mygo.IsDev() {
		version = mygo.App.Version()
	}
	a.upd = newUpdates(version)
	if bundle, err := update.Bundle(); err == nil {
		update.Cleanup(bundle) // the old app an update left, or an interrupted copy
	}
	s := &shell{a: a}
	mygo.App.WhenReady(func() {
		width, height := windowSize()
		w := mygo.NewWindow(mygo.WindowOptions{
			Title: "Grove", // the Dock's and the Window menu's: the hidden title bar never draws it
			// No title strip (DESIGN.md 0.10): the view fills the window and
			// the traffic lights sit in the sidebar's top strip.
			TitleBarStyle:        mygo.TitleBarHidden,
			TrafficLightPosition: &mygo.Point{X: lightsX, Y: lightsY},
			Width:                width,
			Height:               height,
			MinWidth:             640,
			MinHeight:            400,
			StateKey:             "main",
			Content:              ui.View(timed(s.view)),
		})
		// Edits reach the disk at once when the window or the app leaves
		// the user's sight; the save timer covers what MyGo does not report.
		flush := func() { s.a.flushNow() }
		w.OnClose(func(*mygo.CloseEvent) { flush() })
		w.OnBlur(flush)
		w.OnHide(flush)
		w.OnMinimize(flush)
		w.OnClosed(func() { s.a.shutdown() })
	})
	mygo.App.OnDidResignActive(func() { s.a.flushNow() })
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { s.a.flushNow() })
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	s.a.shutdown()
}

// windowSize is the first window's size: 1100 by 760, or GROVE_WINDOW
// ("2560x1300"), which the e2e run uses for its wide screenshot.
func windowSize() (int, int) {
	var w, h int
	if n, _ := fmt.Sscanf(os.Getenv("GROVE_WINDOW"), "%dx%d", &w, &h); n == 2 && w >= 640 && h >= 400 {
		return w, h
	}
	return 1100, 760
}

// themeOverride is GROVE_THEME ("light" or "dark"), which draws the app
// in that theme whatever the setting and the system say, for the
// screenshots and the e2e run; anything else is no override.
func themeOverride(env string) string {
	if env == "light" || env == "dark" {
		return env
	}
	return ""
}

// setRecentFile points the recent pages at the graph's own list, kept
// in the user's config folder, and reads it.
func (a *app) setRecentFile() {
	if a.settingsFile == "" {
		return
	}
	sum := sha256.Sum256([]byte(a.dir))
	a.recentFile = filepath.Join(filepath.Dir(a.settingsFile), fmt.Sprintf("recent-%x.txt", sum[:8]))
	a.loadRecent()
}

// timed reports, with GROVE_TIMING set, how long after launch the first
// frame was built and painted.
func timed(view func(*ui.Context)) func(*ui.Context) {
	if os.Getenv("GROVE_TIMING") == "" {
		return view
	}
	built, painted := false, false
	return func(c *ui.Context) {
		view(c)
		if !built {
			built = true
			fmt.Fprintf(os.Stderr, "grove: first frame built %.0f ms after launch\n", float64(time.Since(launched).Microseconds())/1000)
		}
		ui.Box(c.Key("timing")).Absolute().Size(1, 1).Draw(func(*ui.Painter, ui.Rect) {
			if !painted {
				painted = true
				fmt.Fprintf(os.Stderr, "grove: first frame painted %.0f ms after launch\n", float64(time.Since(launched).Microseconds())/1000)
			}
		})
	}
}
