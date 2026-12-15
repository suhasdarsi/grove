package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Settings: the graph folder (chosen and switched), the theme (system,
// light or dark), the journal title format and the font's weight and
// options. The folder, the theme and the font are Grove's own, kept in
// settings.json in the user's config folder (never in tests); the format
// is the graph's, in grove/config.json.

type settings struct {
	Sites    map[string]publishSite `json:"sites,omitempty"`
	Shared   bool                   `json:"sharedFolder,omitempty"`
	Bookmark string                 `json:"folderBookmark,omitempty"`
	Graph    string                 `json:"graph,omitempty"`
	Theme    string                 `json:"theme,omitempty"`    // "", "light" or "dark"; "" follows the system
	Weight   int                    `json:"weight,omitempty"`   // the text weight, 100 to 800; 0 is 400
	Features []string               `json:"features,omitempty"` // fontOptions' tags turned on

	NoAutoUpdate  bool      `json:"noAutoUpdate,omitempty"` // "Check for updates automatically" off
	UpdateChecked time.Time `json:"updateChecked,omitzero"` // the last check that reached GitHub

	Look         string            `json:"look,omitempty"` // the theme's id (themes.go); "" Classic
	LightPalette string            `json:"lightPalette,omitempty"`
	DarkPalette  string            `json:"darkPalette,omitempty"`
	UISize       string            `json:"uiSize,omitempty"`           // "small", "" or "large"
	TextSize     int               `json:"textSize,omitempty"`         // the notes' body size in points; 0 the theme's
	TitleSize    string            `json:"titleSize,omitempty"`        // "small", "" or "large"
	UIFont       string            `json:"uiFont,omitempty"`           // a family; "" the system sans
	TextFont     string            `json:"textFont,omitempty"`         // a family; "" the theme's
	CodeFont     string            `json:"codeFont,omitempty"`         // a family; "" Paper Mono
	NoMotion     bool              `json:"noMotion,omitempty"`         // "Animate" off
	Start        string            `json:"start,omitempty"`            // "" today's journal, "last" the page shown last
	ShowBrackets bool              `json:"showLinkBrackets,omitempty"` // [[Page]] drawn with its brackets always; off, they show only around the link being edited
	Typewriter   bool              `json:"typewriter,omitempty"`       // the block edited stays in the middle
	BlockFocus   bool              `json:"blockFocus,omitempty"`       // blocks but the one edited fade
	Keys         map[string]string `json:"keys,omitempty"`             // a command's key as the user set it, "" none (keymap.go)
	// TagViews is each tag's results table's sort and group, by the tag's
	// name in lower case (supertag_view.go).
	TagViews map[string]tableView `json:"tagViews,omitempty"`
}

// settingsPath is where Grove keeps its settings, "" when it cannot.
func settingsPath() string {
	cfg, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(cfg, "Grove", "settings.json")
}

// loadSettings reads the settings; a missing file is the defaults. A file
// that cannot be read or parsed is the defaults too, with the error: the
// app says so, and keeps the file aside before it first writes over it.
func loadSettings(path string) (settings, error) {
	s, _, err := readSettingsFile(path)
	return s, err
}

// parseSettings reads settings from data.
func parseSettings(data []byte) (settings, error) {
	var s settings
	err := json.Unmarshal(data, &s)
	var typeErr *json.UnmarshalTypeError
	if err != nil && !errors.As(err, &typeErr) {
		return settings{}, err
	}
	// A value of the wrong type (a hand edit) loses that one setting, not
	// the folder, keys and views: json reads the rest. err still says so,
	// and the file is kept aside before it is written over.
	s.LightPalette = savedPaletteID(s.LightPalette)
	s.DarkPalette = savedPaletteID(s.DarkPalette)
	return s, err
}

// settingsUnreadable says what loadSettings' error means to the user.
func settingsUnreadable(path string, err error) string {
	return "Grove could not read its settings (" + err.Error() + "), so it uses the defaults for what it could not read. " +
		"The file stays as it is until a setting changes; then it is kept as " + filepath.Base(path) + ".unreadable."
}

func (a *app) saveSettings() {
	if a.settingsFile == "" {
		return
	}
	fail := func(err error) {
		a.notice = "Could not save the settings: " + err.Error()
		a.prefsSaveErr = err.Error()
	}
	if err := os.MkdirAll(filepath.Dir(a.settingsFile), 0o755); err != nil {
		fail(err)
		return
	}
	// One Grove at a time reads, merges and writes: another process's
	// save between this one's read and write would be lost. Without the
	// lock nothing is written.
	unlock, err := lockFile(a.settingsFile + ".lock")
	if err != nil {
		fail(fmt.Errorf("another Grove may be saving them (%w)", err))
		return
	}
	defer unlock()
	if a.prefsBad { // keep what could not be read before writing over it
		cur, rerr := os.ReadFile(a.settingsFile)
		if _, perr := parseSettings(cur); rerr == nil && perr == nil {
			// Another Grove saved readable settings since: merged with,
			// never kept aside (prefsSeen is what this one started from).
			a.prefsBad = false
		} else if !os.IsNotExist(rerr) {
			kept := ""
			for i := 1; i <= 1000; i++ { // an earlier one kept stays
				name := a.settingsFile + ".unreadable"
				if i > 1 {
					name = fmt.Sprintf("%s.unreadable %d", a.settingsFile, i)
				}
				if _, err := os.Lstat(name); os.IsNotExist(err) {
					kept = name
					break
				}
			}
			if kept == "" {
				fail(errors.New("the unreadable settings could not be kept aside: too many kept already"))
				return
			}
			if err := os.Rename(a.settingsFile, kept); err != nil && !os.IsNotExist(err) {
				fail(fmt.Errorf("the unreadable settings could not be kept aside: %w", err))
				return
			}
			// Kept aside: prefsSeen stays what this process started from,
			// so a repair another Grove writes before a retry is merged.
			a.prefsBad = false
		} else {
			a.prefsBad = false
		}
	}
	data := a.mergedSettings()
	if err := core.WriteFileAtomic(a.settingsFile, data); err != nil {
		fail(err)
		return
	}
	a.prefsSaveErr = ""
	a.prefsSeen = data
	a.folderSeen = a.folder()
}

// folderPrefs is the folder Grove opens at launch: its path, whether it
// is shared, and the shared folder's grant. The three go together.
type folderPrefs struct {
	Graph, Bookmark string
	Shared          bool
}

func (a *app) folder() folderPrefs {
	return folderPrefs{a.prefs.Graph, a.prefs.Bookmark, a.prefs.Shared}
}

// readSettingsFile is loadSettings, with the file's bytes as read: "{}" when
// there is none (nothing seen is no setting).
func readSettingsFile(path string) (settings, []byte, error) {
	if path == "" {
		return settings{}, nil, nil
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return settings{}, []byte("{}"), nil
	}
	if err != nil {
		return settings{}, nil, err
	}
	s, err := parseSettings(data)
	return s, data, err
}

// mergedSettings is what to write: this process's settings, with what
// another Grove (a second process, another copy) saved since this one
// last read or wrote the file. Each setting this process did not change
// since takes the file's value; one it changed keeps its own. Sites, keys
// and tag views merge entry by entry; the launch folder's path, shared
// flag and grant as one. This process's settings take the merge, but for
// the folder: the one it has open stays its own (a.prefs' folder is the
// open one's, for the watcher and the shared folder's rows).
//
// Without a known earlier version, or a file it cannot read, this
// process's settings are written as they are.
func (a *app) mergedSettings() []byte {
	own := func() []byte {
		data, _ := json.MarshalIndent(a.prefs, "", "  ")
		return append(data, '\n')
	}
	if a.prefsSeen == nil {
		return own()
	}
	disk, err := os.ReadFile(a.settingsFile)
	if err != nil { // none there (kept aside, or never saved): nothing of another Grove's to merge
		return own()
	} // the file as last seen merges too: the folder rule holds every time
	var base, theirs, mine map[string]any
	data, _ := json.Marshal(a.prefs)
	if json.Unmarshal(a.prefsSeen, &base) != nil || json.Unmarshal(disk, &theirs) != nil || json.Unmarshal(data, &mine) != nil {
		return own()
	}
	from := mine
	if a.folder() == a.folderSeen { // not switched since: the folder is not this process's change
		from = base
	}
	for _, k := range folderKeys {
		if v, ok := from[k]; ok {
			mine[k] = v
		} else {
			delete(mine, k)
		}
	}
	out, err := json.Marshal(merge3(base, mine, theirs, true))
	if err != nil {
		return own()
	}
	var s settings
	if json.Unmarshal(out, &s) != nil {
		return own()
	}
	s.LightPalette, s.DarkPalette = savedPaletteID(s.LightPalette), savedPaletteID(s.DarkPalette)
	written, _ := json.MarshalIndent(s, "", "  ")
	open := a.folder()
	a.prefs = s
	a.prefs.Graph, a.prefs.Bookmark, a.prefs.Shared = open.Graph, open.Bookmark, open.Shared
	return append(written, '\n')
}

// folderKeys are folderPrefs' settings keys: merged as one.
var folderKeys = []string{"graph", "folderBookmark", "sharedFolder"}

// merge3 merges mine and theirs, both changed from base: a key mine left
// as base had it takes theirs (gone if theirs has none), else mine's.
// With nested, objects under "sites", "keys" and "tagViews" merge a level
// deeper, entry by entry.
func merge3(base, mine, theirs map[string]any, nested bool) map[string]any {
	out := map[string]any{}
	keys := map[string]bool{}
	for _, m := range []map[string]any{base, mine, theirs} {
		for k := range m {
			keys[k] = true
		}
	}
	if nested { // the folder's keys as one: all mine, or all theirs
		changed := false
		for _, k := range folderKeys {
			b, bok := base[k]
			m, mok := mine[k]
			changed = changed || mok != bok || !reflect.DeepEqual(m, b)
		}
		from := theirs
		if changed {
			from = mine
		}
		for _, k := range folderKeys {
			delete(keys, k)
			if v, ok := from[k]; ok {
				out[k] = v
			}
		}
	}
	for k := range keys {
		b, bok := base[k]
		m, mok := mine[k]
		t, tok := theirs[k]
		if nested && (k == "sites" || k == "keys" || k == "tagViews") {
			bm, _ := b.(map[string]any)
			mm, _ := m.(map[string]any)
			tm, _ := t.(map[string]any)
			if v := merge3(bm, mm, tm, false); len(v) > 0 {
				out[k] = v
			}
			continue
		}
		v, ok := m, mok
		if mok == bok && reflect.DeepEqual(m, b) {
			v, ok = t, tok
		}
		if ok {
			out[k] = v
		}
	}
	return out
}

// dark reports whether to draw dark: GROVE_THEME's override, else the
// setting, else the system's.
func (a *app) dark(system bool) bool {
	theme := a.prefs.Theme
	if a.forceTheme != "" {
		theme = a.forceTheme
	}
	switch theme {
	case "light":
		return false
	case "dark":
		return true
	}
	return system
}

const partialDateWarning = "This format leaves out the day, month or year, so different days can get the same title. Pick one above."

// The formats offered; a graph's own, if another, is offered too.
var dateFormats = []string{
	core.DefaultJournalTitleFormat,
	"MMMM do, yyyy",
	"EEEE, MMMM do, yyyy",
	"EEE, MMM do, yyyy",
	"do MMM yyyy",
	"yyyy-MM-dd",
	"MM/dd/yyyy",
	"dd-MM-yyyy",
	"yyyy/MM/dd",
}

// setDateFormat writes the graph's journal title format to its config,
// changing only that entry, and renames the journals.
func (a *app) setDateFormat(format string) {
	if clash := a.g.dayClash(format); clash != "" {
		// The day would hide the page of that name (and, after a restart,
		// the page the day): rename the page first.
		a.notice = fmt.Sprintf("The page %q has a journal day's name in that format. Rename it first.", clash)
		return
	}
	if err := core.UpdateConfig(a.dir, func(c *core.Config) { c.JournalTitleFormat = format }); err != nil {
		a.notice = "Could not save the date format: " + err.Error()
		return
	}
	a.configStamp, _ = stampOf(a.configPath())
	if a.g.setDateFormat(format) {
		a.version++
		a.daysKey = ""
	}
}

// chooseFolder asks for a graph folder off the UI thread; the window's
// is the system's folder dialog, tests set their own.
func (a *app) chooseFolder() {
	if a.pickFolder == nil || a.picking != nil {
		return
	}
	ch := make(chan string, 1)
	a.picking = ch
	go func() { ch <- a.pickFolder(a.dir) }()
}

// pickedFolder takes the folder chosen, if the dialog has closed.
func (a *app) pickedFolder(c *ui.Context) {
	if a.picking == nil {
		return
	}
	select {
	case dir := <-a.picking:
		a.picking = nil
		if dir != "" && dir != a.dir {
			a.switchTo = dir
		}
	default:
		c.After(50 * time.Millisecond)
	}
}

func settingsTrack(c *ui.Context, th *theme) ui.Element {
	return ui.Row(c).Gap(2).Padding(3).Radius(8).Background(th.hover).AlignSelf(ui.Start)
}

func (a *app) settingsSegment(c *ui.Context, label string, selected bool, weight int) ui.Element {
	th := a.th
	item := ui.ButtonBase(c.Key(label)).Transition(hoverMotion).Label(label).Height(a.controlHeight(28)).PaddingX(8).Radius(6).Center().Cursor(ui.CursorPointer)
	if selected {
		item.Background(th.raised).Border(1, th.border).Shadow(0, 1, 3, 0, th.shadow)
	} else if item.Hovered() {
		item.Background(th.hover)
	}
	item.Children(func() {
		label := tsUI.on(ui.Text(c, label)).SingleLine().TextColor(th.text)
		if weight != 0 {
			label.FontWeight(faceWeight(weight))
		}
	})
	return item
}

func settingsPathSummary(path string) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if rest, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok {
			path = "~/" + filepath.ToSlash(rest) // as the Getting started page writes it
		}
	}
	runes := []rune(path)
	if len(runes) <= 47 {
		return path
	}
	return string(runes[:19]) + "…" + string(runes[len(runes)-27:])
}

func (a *app) journalTitleSettings(c *ui.Context, today string) {
	th := a.th
	formats := dateFormats
	if !slices.Contains(formats, a.g.dateFmt) {
		formats = append([]string{a.g.dateFmt}, formats...)
	}
	for _, f := range formats {
		name, _ := core.FormatJournalName(today, f)
		chosen := f == a.g.dateFmt
		r := ui.Row(c.Key("format "+f)).MinHeight(a.controlHeight(34)).Padding(5, 8).Gap(8).AlignItems(ui.Center).Radius(6).
			Cursor(ui.CursorPointer).Label(name).Focusable().Role(ui.RoleRadio).AccessSelected(chosen).Transition(hoverMotion)
		if chosen {
			r.Background(th.sideChosen)
		} else if r.Hovered() {
			r.Background(th.hover)
		}
		r.Children(func() {
			if chosen {
				iconEl(c, "check", th.text)
			} else {
				ui.Box(c).Size(16, 16).Shrink(0)
			}
			dates := ui.Column(c).Grow(1).MinWidth(0)
			if !a.phone {
				dates.Row().Gap(8).AlignItems(ui.Center)
			}
			dates.Children(func() {
				example := tsUI.w(pick(chosen, 500, tsUI.weight)).on(ui.Text(c, name)).TextColor(th.text)
				if !a.phone {
					example.Grow(1).Shrink(1).MinWidth(0)
				}
				tsCaption.on(ui.Text(c, f)).Font(fontMono).TextColor(th.text2).MaxWidthPercent(100)
			})
		})
		if (r.Clicked() || r.Shortcut(0, ui.KeyEnter) || r.Shortcut(0, ui.KeySpace)) && !chosen {
			a.setDateFormat(f)
			c.Invalidate()
		}
		if chosen && !core.FullDateFormat(f) { // only a graph's own can be one
			tsCaption.on(ui.Text(c.Key("format warning"), partialDateWarning)).
				TextColor(th.text2).PaddingX(32)
		}
	}
}

// toggleFontOption turns one of fontOptions on or off and keeps it.
func (a *app) toggleFontOption(tag string) {
	var kept []string
	for _, f := range a.prefs.Features {
		if f != tag {
			kept = append(kept, f)
		}
	}
	if !slices.Contains(a.prefs.Features, tag) {
		kept = append(kept, tag)
	}
	a.prefs.Features = kept
	a.version++ // rows measured with the old options lay out again
	a.saveSettings()
}

// button is a small text button; on, it is the chosen one of a set.
func (a *app) button(c *ui.Context, key, label string, on bool) ui.Element {
	th := a.th
	b := tsUI.on(ui.Text(c.Key(key), label)).Padding(pick[float32](onIOS || a.phone, 13, 4), 10).Radius(6).
		Cursor(ui.CursorPointer).Transition(hoverMotion)
	switch {
	case b.Pressed():
		b.Background(th.selection).TextColor(th.text)
	case on:
		b.Background(th.sideChosen).TextColor(th.text).FontWeight(wt(500))
	case b.Hovered():
		b.Background(th.hover).TextColor(th.text)
	default:
		b.Background(th.hover.Alpha(0.5)).TextColor(th.text2)
	}
	return b
}

// shell holds the app, so that choosing another graph folder replaces it.
type shell struct {
	a        *app
	ready    func()
	copyDone chan error
	// loading is a chosen folder read off the UI thread (a large or
	// iCloud folder takes a while): the window keeps drawing meanwhile.
	loading *graphLoad
}

// graphLoad is a folder being loaded for a switch, with what the switch
// needs once it is: its access grant stays held until then.
// slowLoad is how long a folder may take to open before Grove says it is
// still opening.
const slowLoad = 10 * time.Second

type graphLoad struct {
	dir   string
	made  bool
	grant *folderGrant
	done  chan loadedGraph
	since time.Time // when it began, by the window's clock
	shown string    // the notice it put up, taken down when it ends
}

type loadedGraph struct {
	a   *app
	err error
}

func (s *shell) view(c *ui.Context) {
	old := s.a
	d := &old.drive
	if s.copyDone != nil {
		old.driveScreen(c, true)
		select {
		case err := <-s.copyDone:
			s.copyDone = nil
			d.copying = false
			old.menuRan = old.menuRan[:0] // chosen during "Copying…", which takes no commands: never run later
			if err != nil {
				releaseGrant(d.opening.Token)
				d.opening = nil
				old.notice = "Copy stopped. Your original folder is still active. " + err.Error()
				c.Invalidate()
				return
			}
			old.switchTo = d.opening.Path
		default:
			c.After(100 * time.Millisecond)
			return
		}
	} else {
		old.receiveDrive(c)
		if old.dir == "" {
			old.driveScreen(c, false)
		} else {
			old.view(c)
		}
	}
	if s.loading != nil && old.switchTo == "" {
		s.loaded(c)
		return
	}
	dir := old.switchTo
	if dir == "" {
		return
	}
	old.switchTo = ""
	s.dropLoad() // a newer choice, opened or refused: an earlier one never opens later
	grant := d.opening
	d.opening = nil
	if grant != nil {
		defer func() {
			if s.a == old && s.copyDone == nil && (s.loading == nil || s.loading.grant != grant) {
				releaseGrant(grant.Token)
			}
		}()
	}
	if old.publish.pending != nil {
		old.notice = "Wait for publishing to finish before switching libraries."
		c.Invalidate()
		return
	}
	// Saved now so a failing save refuses at once, not after a long load;
	// loaded saves again for what was typed while the folder loaded.
	if err := old.flushNow(); err != nil {
		old.notice = "Did not switch folders: " + err.Error()
		c.Invalidate()
		return
	}
	var made bool
	var err error
	if grant != nil {
		if d.copying {
			d.opening = grant
			ch := make(chan error, 1)
			s.copyDone = ch
			go func() { ch <- copyGraph(old.dir, dir) }()
			c.Invalidate()
			return
		}
		err = checkShared(dir)
	} else {
		made, err = ensureGraph(dir)
	}
	if err != nil {
		c.Invalidate()
		old.notice = "Could not open " + dir + ": " + err.Error()
		return
	}
	ld := &graphLoad{dir: dir, made: made, grant: grant, done: make(chan loadedGraph, 1), since: c.Now(), shown: "Opening " + dir + "…"}
	s.loading = ld
	old.notice = ld.shown
	go func() {
		a, err := newApp(dir)
		ld.done <- loadedGraph{a, err}
	}()
	c.After(50 * time.Millisecond)
}

// dropLoad lets go of a folder still loading: its app is closed once
// loaded, and its access grant released.
func (s *shell) dropLoad() {
	ld := s.loading
	if ld == nil {
		return
	}
	s.loading = nil
	if s.a.notice == ld.shown {
		s.a.notice = ""
	}
	if ld.grant != nil {
		releaseGrant(ld.grant.Token) // at once: a load that hangs (iCloud) holds no access
	}
	go func() {
		if got := <-ld.done; got.a != nil {
			_ = got.a.closeAll()
		}
	}()
}

// loaded finishes a switch once its folder is read: the old folder's
// edits are saved first, as before the load; a save failing meanwhile
// drops the switch and says so.
func (s *shell) loaded(c *ui.Context) {
	ld := s.loading
	var got loadedGraph
	select {
	case got = <-ld.done:
	default:
		if c.Now().Sub(ld.since) > slowLoad && s.a.notice == ld.shown && !strings.HasPrefix(ld.shown, "Still") {
			// iCloud may be downloading it, or a disk not answering: say
			// so, and how to stop, rather than "Opening…" for ever.
			ld.shown = "Still opening " + ld.dir + ". Choose another folder to stop."
			s.a.notice = ld.shown
			c.Invalidate()
		}
		c.After(50 * time.Millisecond)
		return
	}
	s.loading = nil
	old, dir, made, grant := s.a, ld.dir, ld.made, ld.grant
	d := &old.drive
	if old.notice == ld.shown {
		old.notice = ""
	}
	fail := func(msg string) {
		if got.a != nil {
			_ = got.a.closeAll()
		}
		if grant != nil {
			releaseGrant(grant.Token)
		}
		old.notice = msg
		c.Invalidate()
	}
	if got.err != nil {
		fail("Could not open " + dir + ": " + got.err.Error())
		return
	}
	a := got.a
	if old.publish.pending != nil {
		fail("Wait for publishing to finish before switching libraries.")
		return
	}
	if err := old.flushNow(); err != nil {
		fail("Did not switch folders: " + err.Error())
		return
	}
	if made {
		a.showGettingStarted()
	}
	if err := old.closeAll(); err != nil { // the old graph's edits come first
		_ = a.closeAll()
		if grant != nil {
			releaseGrant(grant.Token)
		}
		old.notice = "Did not open " + dir + ": " + err.Error()
		return
	}
	a.scanAsync, a.settingsFile, a.pickFolder, a.prefs, a.post, a.upd = old.scanAsync, old.settingsFile, old.pickFolder, old.prefs, old.post, old.upd
	a.reveal, a.menuChanged, a.menuSync = old.reveal, old.menuChanged, old.menuSync
	a.prefsBad, a.prefsSeen, a.folderSeen, a.prefsSaveErr, a.forceTheme = old.prefsBad, old.prefsSeen, old.folderSeen, old.prefsSaveErr, old.forceTheme // an unreadable settings file is kept aside at the next save, as before the switch
	a.startDailyFeature()
	releaseGrant(old.drive.token)
	if d.confirm != nil {
		releaseGrant(d.confirm.Token)
	}
	a.drive.pick = old.drive.pick
	a.prefs.Graph = dir
	a.prefs.Shared = grant != nil
	a.prefs.Bookmark = ""
	if grant != nil {
		a.drive.token = grant.Token
		a.prefs.Bookmark = grant.Bookmark
	}

	a.saveSettings()
	a.setRecentFile()
	if !made {
		a.openStart()
	}
	s.a = a
	if s.ready != nil {
		s.ready()
		s.ready = nil
	}
	c.Invalidate()
}
