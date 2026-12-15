// Command Grove is the native MyGo outliner for desktop and iOS.
package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"grove/cli"
	"grove/core/update"
)

// launched is when the process started, for GROVE_TIMING.
var launched = time.Now()

func main() {
	// "Grove cli …" is the grove command (cli/), which Settings › Agent
	// installs as a script calling this binary: no window, no app.
	if !onIOS && len(os.Args) > 1 && os.Args[1] == "cli" {
		os.Exit(cli.Main(os.Args[2:]))
	}
	sf := settingsPath()
	prefs, prefsRaw, prefsErr := readSettingsFile(sf)
	restore := prefs.Shared && os.Getenv("GROVE_GRAPH") == ""
	a := &app{g: &graph{}, note: newSheet(colLeft), propEdit: -1}
	a.sheet = &a.note
	if !restore {
		dir, made, notice, err := launchGraph(prefs.Graph)
		if err != nil {
			dir, made, notice, err = rescueGraph(dir, err)
			if err != nil {
				log.Fatalf("graph folder %s: %v", dir, err)
			}
		}
		a, err = newApp(dir)
		if err != nil {
			log.Fatal(err)
		}
		if made {
			a.showGettingStarted()
		}
		a.notice = notice
	}
	a.drive.pick = drivePicker
	a.scanAsync = true
	a.post = func(fn func()) { mygo.RunOnMain(fn) } // saves without frames
	a.settingsFile, a.prefs = sf, prefs
	a.folderSeen = a.folder()
	if prefsErr == nil {
		a.prefsSeen = prefsRaw
	} else {
		// What this process starts from: another Grove's repair of the
		// file, before this one saves, is merged with as a change.
		a.prefsSeen, _ = json.Marshal(prefs)
		a.prefsBad = true
		a.notice = strings.TrimSpace(a.notice + " " + settingsUnreadable(sf, prefsErr))
	}
	if n := recoveredNotice(); n != "" {
		a.notice = strings.TrimSpace(a.notice + " " + n)
	}
	a.forceTheme = themeOverride(os.Getenv("GROVE_THEME"))
	if !onIOS {
		a.pickFolder = func(from string) string {
			dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "Choose a graph folder", DefaultPath: from, Directory: true, CreateDirectories: true})
			if err != nil || len(dirs) == 0 {
				return ""
			}
			return dirs[0]
		}
		a.reveal = func(path string) { mygo.Shell.ShowItemInFolder(path) }
	}
	if !restore {
		a.startDailyFeature()
		a.setRecentFile()
		if a.journal {
			a.openStart()
		}
	}
	if !onIOS {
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
		update.CleanupDownloads(os.TempDir()) // a download Grove quit during
	}
	s := &shell{a: a}
	mygo.App.WhenReady(func() {
		if restore {
			a.requestDrive(false, true)
		}
		width, height := windowSize()
		w := mygo.NewWindow(mygo.WindowOptions{
			Title: "Grove", // the Dock's and the Window menu's: the hidden title bar never draws it
			// No title strip (DESIGN.md 0.10): the view fills the window and
			// the traffic lights sit in the sidebar's top strip.
			TitleBarStyle:        mygo.TitleBarHidden,
			TrafficLightPosition: &mygo.Point{X: lightsX, Y: lightsY},
			Width:                width,
			Height:               height,
			MinWidth:             pick(onIOS, 0, 640),
			MinHeight:            pick(onIOS, 0, 400),
			StateKey:             "main",
			Content:              ui.View(timed(s.view)),
		})
		// Edits reach the disk at once when the window or the app leaves
		// the user's sight; the save timer covers what MyGo does not report.
		flush := func() { s.a.flushNow() }
		w.OnClose(func(e *mygo.CloseEvent) {
			if s.a.unsavedOnClose() { // the window stays, with the notice
				e.PreventDefault()
				w.Invalidate()
			}
		})
		w.OnBlur(flush)
		w.OnHide(flush)
		w.OnMinimize(flush)
		w.OnClosed(func() {
			if err := s.a.shutdown(); err != nil {
				log.Print("grove: ", err)
			}
		})
		if !onIOS {
			if restore {
				s.ready = func() { installMenu(s, w) }
			} else {
				installMenu(s, w)
			}
		}
		mygo.App.OnDidBecomeActive(func() { s.a.nextPoll = time.Time{}; w.Invalidate() })
		// A Mac that slept through a background update check makes it on
		// waking (updates.go): a frame sees the wall clock.
		mygo.Power.OnResume(w.Invalidate)
	})
	mygo.App.OnDidResignActive(func() { s.a.flushNow() })
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if e.SessionEnding {
			s.a.keepUnsavedAtSessionEnd() // logout or restart: Grove cannot stay
			return
		}
		if s.a.unsavedOnClose() {
			e.PreventDefault()
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	if err := s.a.shutdown(); err != nil {
		log.Print("grove: ", err) // too late for the window: the log has it
	}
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
