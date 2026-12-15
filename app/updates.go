package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"grove/core/update"
)

// In-app updates (SPEC.md, Updates): a check a few seconds after launch
// and then twice a day (updateEvery), a quiet row at the foot of the sidebar, and the
// Updates section of Settings. The network and the install run off the
// UI thread; the view reads what they leave under mu.

const (
	updateFirstCheck = 5 * time.Second
	updateEvery      = 12 * time.Hour         // twice a day, after a check that reached GitHub
	updateRetry      = time.Hour              // after one that did not (offline): soon, not in 12 hours
	updatePoll       = 200 * time.Millisecond // frames while a check or a download runs
)

type updPhase int

const (
	updIdle updPhase = iota
	updChecking
	updAvailable
	updDownloading
	updInstalling
	updReady // installed: "Restart to update"
)

// updates is the updater's state, kept across a graph switch.
type updates struct {
	version string // the running version; "" for a development build
	u       *update.Updater

	mu      sync.Mutex
	phase   updPhase
	rel     *update.Release
	pct     float64
	line    string // Settings' one line: up to date, or couldn't check
	notice  string // a failure, for the notice bar
	reached bool   // a check reached GitHub: its time is kept in the settings
	bundle  string // the app being replaced, once installed
	page    string // a release page to open, from off the UI thread
	manual  bool   // Check for updates clicked while a background check runs
	stopDL  func() // cancels the download under way
	// checking: a check runs while an update is on offer, which stays
	// offered (and installable) until the check answers.
	checking bool

	due            time.Time // the next background check
	install, start bool      // asked for by a click, done before the next frame

	// What the window does; tests set their own.
	run      func(func())           // off the UI thread
	findApp  func() (string, error) // the running Grove.app
	installT func(dmg, bundle string) (string, error)
	openURL  func(string)
	relaunch func(bundle string) error // starts the new Grove and quits this one
}

func newUpdates(version string) *updates {
	return &updates{
		version:  version,
		u:        update.New(version),
		run:      func(fn func()) { go fn() },
		findApp:  update.Bundle,
		installT: update.Install,
		openURL:  func(u string) { mygo.Shell.OpenExternal(u) },
		relaunch: func(bundle string) error {
			if err := exec.Command("open", "-n", bundle).Start(); err != nil {
				return err
			}
			mygo.App.Quit()
			return nil
		},
	}
}

// updView is what the view shows of the updater.
type updView struct {
	phase updPhase
	rel   *update.Release
	pct   float64
	line  string
	// checking is a check under way while an update is on offer.
	checking bool
}

func (u *updates) view() updView {
	u.mu.Lock()
	defer u.mu.Unlock()
	return updView{u.phase, u.rel, u.pct, u.line, u.checking}
}

// updateClicks does, before a frame is built (so that a save is a save,
// not a save asked for), what a click on the update row asked for: save
// everything, then install, or relaunch.
func (a *app) updateClicks() {
	u := a.upd
	if u == nil || !u.install && !u.start {
		return
	}
	if err := a.flushNow(); err != nil {
		a.notice = "Update paused: " + err.Error()
		u.install, u.start = false, false
		return
	}
	if u.install {
		u.install = false
		a.beginInstall()
	}
	if u.start {
		u.start = false
		if err := u.relaunch(u.bundle); err != nil {
			a.notice = "Couldn't restart Grove: " + err.Error() + ". Quit and open it again to finish the update."
		}
	}
}

// updateTick, as each frame is built, starts the background check when
// it is due and hands on what a check or an install left.
func (a *app) updateTick(c *ui.Context, now time.Time) {
	u := a.upd
	if u == nil {
		return
	}
	// The wall clock, not the monotonic one, which stops while the Mac
	// sleeps: a check due during sleep is due at once on waking.
	now = now.Round(0)
	if u.due.IsZero() {
		u.due = now.Add(updateFirstCheck)
	}

	u.mu.Lock()
	phase, checking := u.phase, u.checking
	if a.notice == installingNotice && u.phase != updInstalling {
		a.notice = "" // the install it waited on is over
	}
	if u.notice != "" {
		a.notice, u.notice = u.notice, ""
	}
	if u.page != "" {
		u.openURL(u.page)
		u.page = ""
	}
	if u.reached {
		a.prefs.UpdateChecked, u.reached = now, false
		a.saveSettings()
	}
	u.mu.Unlock()

	if checking {
		c.After(updatePoll)
		return
	}
	switch phase {
	case updChecking, updDownloading, updInstalling:
		c.After(updatePoll)
	case updIdle, updAvailable: // a newer release than the one offered is found too
		if a.prefs.NoAutoUpdate || u.version == "" {
			return
		}
		checked := a.prefs.UpdateChecked
		if checked.After(now) { // the clock was set back, or a hand edit: never a check put off for good
			checked = time.Time{}
		}
		next := checked.Add(updateEvery)
		if next.Before(u.due) {
			next = u.due
		}
		if now.Before(next) {
			// A timer counts no sleep: wake within the retry interval
			// at most, to see the wall clock (main.go also wakes the
			// window when the Mac does).
			c.After(min(next.Sub(now), updateRetry))
			return
		}
		// One check at a time: the phase is Checking until it ends. One
		// that reaches GitHub moves UpdateChecked, and the next is 12
		// hours on; one that does not is tried again in an hour.
		u.due = now.Add(updateRetry)
		a.checkUpdate(false)
		c.After(updatePoll)
	}
}

// checkUpdate asks for the latest release off the UI thread. A background
// check that fails says nothing; a manual one says it couldn't check.
func (a *app) checkUpdate(manual bool) {
	u := a.upd
	u.mu.Lock()
	if (u.phase == updChecking || u.checking) && manual {
		u.manual = true // the check under way answers it
	}
	if u.checking || u.phase != updIdle && u.phase != updAvailable {
		u.mu.Unlock()
		return
	}
	before := u.phase
	if before == updAvailable {
		u.checking, u.line = true, "" // the offer stays while it checks
	} else {
		u.phase, u.line = updChecking, ""
	}
	u.mu.Unlock()
	u.run(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		r, err := u.u.Check(ctx)
		u.mu.Lock()
		defer u.mu.Unlock()
		manual := manual || u.manual
		u.manual = false
		if before == updAvailable {
			u.checking = false
			if u.phase != updAvailable { // a download began meanwhile: it goes on
				return
			}
		}
		u.phase = updIdle
		switch {
		case err != nil:
			u.phase = before // an update found earlier is still there to install
			if manual {
				u.line = "Couldn't check for updates"
				if errors.Is(err, update.ErrUnfinished) {
					u.line = "A new version is still being published. Try again in a few minutes."
				}
			}
		case r != nil:
			u.phase, u.rel = updAvailable, r
			u.reached = true
		default:
			u.reached = true
			if manual {
				u.line = "Grove is up to date"
			}
		}
	})
}

// askInstall is a click on "Update to …": the install starts before the
// next frame, once everything is saved.
func (a *app) askInstall(c *ui.Context) {
	a.upd.install = true
	c.Invalidate()
}

// askRestart is a click on "Restart to update".
func (a *app) askRestart(c *ui.Context) {
	a.upd.start = true
	c.Invalidate()
}

// readOnlyNotice is the one line shown when Grove cannot replace itself.
const readOnlyNotice = "Grove can't update itself where it is: drag Grove to Applications from the release page, then open it from there."

// installingNotice is a quit refused while an update installs.
const installingNotice = "Grove is installing an update. Quit when it finishes, or quit again to stop it."

// beginInstall downloads and installs the release, or, where Grove cannot
// replace itself, opens the release page and says to drag Grove to
// Applications. It never asks for a password.
func (a *app) beginInstall() {
	u := a.upd
	u.mu.Lock()
	r := u.rel
	if u.phase != updAvailable || r == nil {
		u.mu.Unlock()
		return
	}
	u.mu.Unlock()
	bundle, err := u.findApp()
	if err == nil {
		err = update.Writable(bundle)
	}
	if err != nil {
		u.openURL(r.Page)
		a.notice = readOnlyNotice
		return
	}
	ctx, stop := context.WithCancel(context.Background())
	u.mu.Lock()
	u.phase, u.pct, u.stopDL = updDownloading, 0, stop
	u.mu.Unlock()
	u.run(func() {
		defer stop()
		fail := func(what string, err error) {
			u.mu.Lock()
			u.phase, u.notice = updAvailable, what+": "+err.Error()
			u.mu.Unlock()
		}
		dir, err := os.MkdirTemp("", update.DownloadPrefix)
		if err != nil {
			fail("Couldn't download the update", err)
			return
		}
		defer os.RemoveAll(dir) // the download goes once installed or refused
		release, err := update.HoldDownload(dir)
		if err != nil {
			fail("Couldn't download the update", err)
			return
		}
		defer release() // released first: another Grove's cleanup leaves it till then
		dmg, err := u.u.Download(ctx, r, dir, func(p float64) {
			u.mu.Lock()
			u.pct = p
			u.mu.Unlock()
		})
		u.mu.Lock()
		canceled := ctx.Err() != nil // asked for under the lock: a late cancel installs nothing
		if canceled {
			u.phase, u.notice, u.stopDL = updAvailable, "Download canceled.", nil
		}
		u.mu.Unlock()
		if canceled {
			return
		}
		if err != nil {
			fail("Couldn't download the update", err)
			return
		}
		u.mu.Lock()
		u.phase, u.stopDL = updInstalling, nil
		u.mu.Unlock()
		if _, err := u.installT(dmg, bundle); err != nil {
			if errors.Is(err, update.ErrReadOnly) {
				u.mu.Lock()
				u.phase, u.page, u.notice = updAvailable, r.Page, readOnlyNotice
				u.mu.Unlock()
				return
			}
			fail("Couldn't install the update", err)
			return
		}
		u.mu.Lock()
		u.phase, u.bundle = updReady, bundle
		u.mu.Unlock()
	})
}

// updateLabel is the sidebar row's text for a phase, "" for no row.
func updateLabel(v updView) string {
	switch v.phase {
	case updAvailable:
		return "Update to " + v.rel.Version
	case updDownloading:
		return "Downloading… " + strconv.Itoa(int(v.pct*100)) + "%"
	case updInstalling:
		return "Installing…"
	case updReady:
		return "Restart to update"
	}
	return ""
}

// updateRow is the quiet row at the foot of the sidebar while an update
// is offered, downloading, or installed.
func (a *app) updateRow(c *ui.Context) {
	if a.upd == nil {
		return
	}
	v := a.upd.view()
	label := updateLabel(v)
	if label == "" {
		return
	}
	th := a.th
	acts := v.phase == updAvailable || v.phase == updReady
	ui.Column(c.Key("update")).Shrink(0).Padding(4, 12, 12, 12).Children(func() {
		r := ui.Row(c).Height(28).PaddingX(10).AlignItems(ui.Center).Radius(6).Gap(8).Label(label).Transition(hoverMotion)
		if acts {
			r.Cursor(ui.CursorPointer)
			if r.Hovered() {
				r.Background(th.hover)
			}
		}
		r.Children(func() {
			iconEl(c, pick(v.phase == updReady, "rotate-cw", "circle-arrow-down"), th.accent)
			tsUI.on(ui.Text(c, label)).TextColor(th.sideText).SingleLine().Grow(1)
		})
		if r.Clicked() {
			switch v.phase {
			case updAvailable:
				a.askInstall(c)
			case updReady:
				a.askRestart(c)
			}
		}
	})
}

// updateSettings is Settings' Updates section.
func (a *app) updateSettings(c *ui.Context) {
	u := a.upd
	if u == nil {
		return
	}
	th := a.th
	v := u.view()
	ui.Row(c).Height(30).Gap(8).AlignItems(ui.Center).Children(func() {
		name := "Grove " + u.version
		if u.version == "" {
			name = "Grove (a development build, never updated)"
		}
		tsUI.on(ui.Text(c, name)).TextColor(th.text2).SingleLine().Grow(1)
		switch v.phase {
		case updDownloading:
			// A stalled download can be stopped rather than waited out.
			if a.button(c, "cancel update download", "Cancel download", false).Clicked() {
				u.mu.Lock()
				if u.stopDL != nil {
					u.stopDL()
				}
				u.mu.Unlock()
				c.Invalidate()
			}
		case updInstalling, updReady:
			// An update is under way or ready: nothing to check.
		default:
			if a.button(c, "check updates", pick(v.phase == updChecking || v.checking, "Checking…", "Check for updates"), false).Clicked() {
				a.checkUpdate(true)
				c.Invalidate()
			}
		}
	})
	if v.rel != nil && v.phase >= updAvailable {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			label := updateLabel(v)
			if v.phase == updAvailable || v.phase == updReady {
				if a.button(c, "update now", label, true).Clicked() {
					if v.phase == updAvailable {
						a.askInstall(c)
					} else {
						a.askRestart(c)
					}
				}
			} else {
				tsUI.on(ui.Text(c, label)).TextColor(th.text2).Padding(4, 10)
			}
			notes := tsUI.on(ui.Text(c.Key("release notes"), "Release notes")).TextColor(th.link).Cursor(ui.CursorPointer).Padding(4, 0)
			if notes.Clicked() {
				u.openURL(v.rel.Page)
			}
		})
	} else if v.line != "" {
		tsUI.on(ui.Text(c, v.line)).TextColor(th.text2).Padding(2, 0)
	}
	often := pick(a.prefs.NoAutoUpdate, "Automatic checks are off (General).", "Grove checks twice a day on its own.")
	if !a.prefs.UpdateChecked.IsZero() {
		often = "Last checked " + a.prefs.UpdateChecked.Local().Format("Jan 2, 15:04") + ". " + often
	}
	if u.version != "" {
		tsCaption.on(ui.Text(c.Key("how often"), often)).TextColor(th.text2)
	}
}
