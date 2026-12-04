package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Settings: the graph folder (chosen and switched), the theme (system,
// light or dark), the journal title format and the font's weight and
// options. The folder, the theme and the font are Grove's own, kept in
// settings.json in the user's config folder (never in tests); the format
// is the graph's, in logseq/config.edn as Logseq keeps
// :journal/page-title-format.

type settings struct {
	Graph    string   `json:"graph,omitempty"`
	Theme    string   `json:"theme,omitempty"`    // "", "light" or "dark"; "" follows the system
	Weight   int      `json:"weight,omitempty"`   // the text weight, 100 to 800; 0 is 400
	Features []string `json:"features,omitempty"` // fontOptions' tags turned on

	NoAutoUpdate  bool      `json:"noAutoUpdate,omitempty"` // "Check for updates automatically" off
	UpdateChecked time.Time `json:"updateChecked,omitzero"` // the last check that reached GitHub

	Look      string            `json:"look,omitempty"`      // the theme's id (themes.go); "" Classic
	UISize    string            `json:"uiSize,omitempty"`    // "small", "" or "large"
	TextSize  int               `json:"textSize,omitempty"`  // the notes' body size in points; 0 the theme's
	TitleSize string            `json:"titleSize,omitempty"` // "small", "" or "large"
	UIFont    string            `json:"uiFont,omitempty"`    // a family; "" Paper Mono
	TextFont  string            `json:"textFont,omitempty"`  // a family; "" the theme's
	CodeFont  string            `json:"codeFont,omitempty"`  // a family; "" Paper Mono
	NoMotion  bool              `json:"noMotion,omitempty"`  // "Animate" off
	Start     string            `json:"start,omitempty"`     // "" today's journal, "last" the page shown last
	Keys      map[string]string `json:"keys,omitempty"`      // a command's key as the user set it, "" none (keymap.go)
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
	var s settings
	if path == "" {
		return s, nil
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &s)
	}
	if err != nil {
		return settings{}, err
	}
	return s, nil
}

// settingsUnreadable says what loadSettings' error means to the user.
func settingsUnreadable(path string, err error) string {
	return "Grove could not read its settings (" + err.Error() + "), so it uses the defaults. " +
		"The file stays as it is until a setting changes; then it is kept as " + filepath.Base(path) + ".unreadable."
}

func (a *app) saveSettings() {
	if a.settingsFile == "" {
		return
	}
	if a.prefsBad { // keep what could not be read before writing over it
		a.prefsBad = false
		if err := os.Rename(a.settingsFile, a.settingsFile+".unreadable"); err != nil && !os.IsNotExist(err) {
			a.notice = "Could not keep the unreadable settings aside: " + err.Error()
			return
		}
	}
	data, _ := json.MarshalIndent(a.prefs, "", "  ")
	err := os.MkdirAll(filepath.Dir(a.settingsFile), 0o755)
	if err == nil {
		err = core.WriteFileAtomic(a.settingsFile, append(data, '\n'))
	}
	if err != nil {
		a.notice = "Could not save the settings: " + err.Error()
	}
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
	data, err := os.ReadFile(a.configPath())
	if err != nil && !os.IsNotExist(err) {
		a.notice = "Could not read the config: " + err.Error()
		return
	}
	if err := os.MkdirAll(filepath.Dir(a.configPath()), 0o755); err != nil {
		a.notice = "Could not save the date format: " + err.Error()
		return
	}
	if err := core.WriteFileAtomic(a.configPath(), []byte(core.SetJournalTitleFormat(string(data), format))); err != nil {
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

func (a *app) openSettings() {
	a.settingsOpen = true
	a.settingsRef.Focus()
}

// settingsView draws the settings over the window, when open.
func (a *app) settingsView(c *ui.Context) {
	a.pickedFolder(c) // the dialog may outlast the panel
	if !a.settingsOpen {
		return
	}
	th := a.th
	w, h := c.Size()
	ui.Overlay(c, func() {
		scrim := ui.Box(c.Key("settings scrim")).Absolute().Left(0).Top(0).Size(w, h).
			Background(ui.Hex("#000000").Alpha(0.30))
		if scrim.Clicked() {
			a.settingsOpen = false
			c.Invalidate()
		}
		pw := min(570, w-32)
		top := max(h*0.16, 24)
		motion := popMotion
		motion.Height = true
		panel := typed(ui.Column(c.Key("settings"))).Absolute().Left((w-pw)/2).Top(top).Width(pw).MaxHeight(h-top-24).
			Padding(20).Gap(6).Background(th.raised).Radius(12).Border(0.5, th.border).Shadow(0, 6, 20, 0, th.shadow).
			Label("Settings").Bind(&a.settingsRef).Focusable().FocusRing(false).Transition(motion)
		if panel.Shortcut(0, ui.KeyEscape) {
			a.settingsOpen = false
			c.Invalidate()
		}
		panel.Children(func() {
			ui.Row(c.Key("settings title")).AlignItems(ui.Center).Padding(0, 0, 8, 0).Shrink(0).Children(func() {
				tsH3.on(ui.Text(c, "Settings")).TextColor(th.text).Grow(1)
				if a.iconButton(c, "close settings", "x", "Close Settings", true).Clicked() {
					a.settingsOpen = false
					c.Invalidate()
				}
			})
			a.settingsTabs(c)
			ui.Scroll(c.Key("settings body " + a.settingsTab)).Shrink(1).Children(func() {
				ui.Column(c).Role(ui.RoleTabPanel).Label(a.settingsTab+" settings").Gap(6).Padding(18, 12, 0, 0).
					Children(func() { a.settingsBody(c) }) // clear of the scrollbar
			})
		})
	})
}

func (a *app) settingsTabs(c *ui.Context) {
	tabs := []string{"General", "Appearance", "Updates"}
	if a.settingsTab == "" {
		a.settingsTab = tabs[0]
	}
	settingsTrack(c.Key("settings tabs"), a.th).Role(ui.RoleTabList).Shrink(0).Children(func() {
		for i, tab := range tabs {
			item := a.settingsSegment(c, tab, a.settingsTab == tab, 0).Role(ui.RoleTab).
				AccessSelected(a.settingsTab == tab).Bind(&a.settingsTabRefs[i])
			next := -1
			switch {
			case item.Shortcut(0, ui.KeyLeft):
				next = (i + len(tabs) - 1) % len(tabs)
			case item.Shortcut(0, ui.KeyRight):
				next = (i + 1) % len(tabs)
			case item.Clicked() && tab != a.settingsTab:
				next = i
			}
			if next >= 0 {
				a.settingsTab, a.settingsExpanded = tabs[next], ""
				a.settingsTabRefs[next].Focus()
				c.Invalidate()
			}
		}
	})
}

func settingsTrack(c *ui.Context, th *theme) ui.Element {
	return ui.Row(c).Gap(2).Padding(3).Radius(8).Background(th.hover).AlignSelf(ui.Start)
}

func (a *app) settingsSegment(c *ui.Context, label string, selected bool, weight int) ui.Element {
	th := a.th
	item := ui.ButtonBase(c.Key(label)).Label(label).Height(28).PaddingX(8).Radius(6).Center().Cursor(ui.CursorPointer)
	if selected {
		item.Background(th.raised).Border(1, th.taskRim).Shadow(0, 1, 3, 0, th.shadow)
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

// settingsBody is the settings' sections, scrolled when the window is
// short.
func (a *app) settingsBody(c *ui.Context) {
	th := a.th
	section := func(name string) {
		ui.Row(c).Height(30).AlignItems(ui.Center).Children(func() {
			tsUI.w(500).on(ui.Text(c, name)).TextColor(th.text)
		})
	}
	switch a.settingsTab {
	case "Appearance":
		a.appearanceSettings(c, section)
	case "Updates":
		a.updateSettings(c)
	default:
		a.generalSettings(c, section)
	}
}

func (a *app) generalSettings(c *ui.Context, section func(string)) {
	th := a.th
	section("Graph folder")
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		tsUI.on(ui.Text(c, settingsPathSummary(a.dir))).TextColor(th.text2).SingleLine().Grow(1).Tooltip(a.dir)
		if a.button(c, "choose", pick(a.picking != nil, "Choosing…", "Choose…"), false).Clicked() {
			a.chooseFolder()
			c.Invalidate()
		}
	})
	today := a.clock().Format(dayLayout)
	title, _ := core.FormatJournalName(today, a.g.dateFmt)
	a.settingsGroup(c, "Journal title", title, func(c *ui.Context) { a.journalTitleSettings(c, today) })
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

func (a *app) appearanceSettings(c *ui.Context, section func(string)) {
	section("Theme")
	settingsTrack(c.Key("theme"), a.th).Children(func() {
		for _, o := range [][2]string{{"", "System"}, {"light", "Light"}, {"dark", "Dark"}} {
			if a.settingsSegment(c, o[1], a.prefs.Theme == o[0], 0).Clicked() && a.prefs.Theme != o[0] {
				a.prefs.Theme = o[0]
				a.saveSettings()
				c.Invalidate()
			}
		}
	})

	a.settingsGroup(c, "Font settings", "", func(c *ui.Context) { a.fontSettings(c, section) })
}

func (a *app) settingsGroup(c *ui.Context, name, detail string, body func(*ui.Context)) {
	th := a.th
	open := a.settingsExpanded == name
	header := ui.Row(c.Key("heading " + name)).Height(34).PaddingX(8).Gap(8).AlignItems(ui.Center).
		Radius(6).Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(name).Expanded(open)
	if header.Hovered() || open {
		header.Background(th.hover)
	}
	header.Children(func() {
		iconEl(c.Key("chevron"), pick(open, "chevron-down", "chevron-right"), th.text2)
		tsUI.on(ui.Text(c, name)).Grow(1).TextColor(th.text)
		if detail != "" {
			tsCaption.on(ui.Text(c, detail)).TextColor(th.text2).SingleLine()
		}
	})
	if header.Clicked() {
		a.settingsExpanded = pick(open, "", name)
		c.Invalidate()
	}
	if open {
		ui.Column(c.Key("options "+name)).Gap(6).Padding(0, 4, 8, 32).Children(func() { body(c) })
	}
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
		r := ui.Row(c.Key("format " + f)).Height(28).PaddingX(8).Gap(8).AlignItems(ui.Center).Radius(6).
			Cursor(ui.CursorPointer).Label(name).Transition(hoverMotion)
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
			tsUI.w(pick(chosen, 500, tsUI.weight)).on(ui.Text(c, name)).TextColor(th.text).Grow(1)
			tsCaption.on(ui.Text(c, f)).Font(fontMono).TextColor(pick(chosen, th.text, th.text2))
		})
		if r.Clicked() && !chosen {
			a.setDateFormat(f)
			c.Invalidate()
		}
	}
}

// fontSettings is the Font section: Paper Mono's eight
// weights for all of Grove's text, and its optional features, each shown
// in a sample drawn with it on.
func (a *app) fontSettings(c *ui.Context, section func(string)) {
	th := a.th
	cur := a.prefs.Weight
	if cur == 0 {
		cur = 400
	}
	section("Font weight")
	settingsTrack(c.Key("font weights"), th).Children(func() {
		for _, fw := range fontWeights {
			n := strconv.Itoa(fw.weight)
			b := a.settingsSegment(c, n, fw.weight == cur, fw.weight).Tooltip(fw.name)
			if b.Clicked() && fw.weight != cur {
				a.prefs.Weight = fw.weight
				if fw.weight == 400 {
					a.prefs.Weight = 0
				}
				a.version++ // rows measured at the old weight lay out again
				a.saveSettings()
				c.Invalidate()
			}
		}
	})

	section("Font options")
	for _, o := range fontOptions {
		on := slices.Contains(a.prefs.Features, o.tag)
		r := ui.Row(c.Key("option " + o.tag)).Height(28).Gap(8).AlignItems(ui.Center).Radius(6).
			Cursor(ui.CursorPointer).Label(o.name).Transition(hoverMotion)
		if r.Hovered() {
			r.Background(th.hover)
		}
		r.Children(func() {
			iconEl(c, pick(on, "square-check-big", "square"), pick(on, th.accent, th.text3))
			tsUI.on(ui.Text(c, o.name)).TextColor(th.text).SingleLine().Grow(1)
			tsUI.on(ui.Text(c, o.sample)).FontFeatures(o.tag).TextColor(th.text2).SingleLine()
		})
		if r.Clicked() {
			a.toggleFontOption(o.tag)
			c.Invalidate()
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
	b := tsUI.on(ui.Text(c.Key(key), label)).Padding(4, 10).Radius(6).
		Cursor(ui.CursorPointer).Transition(hoverMotion)
	switch {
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
	a *app
}

func (s *shell) view(c *ui.Context) {
	s.a.view(c)
	dir := s.a.switchTo
	if dir == "" {
		return
	}
	old := s.a
	old.switchTo = ""
	made, err := ensureGraph(dir)
	if err != nil {
		old.notice = "Could not open " + dir + ": " + err.Error()
		return
	}
	a, err := newApp(dir)
	if err != nil {
		old.notice = "Could not open " + dir + ": " + err.Error()
		return
	}
	if made {
		a.showGettingStarted()
	}
	old.closeAll()
	a.scanAsync, a.settingsFile, a.pickFolder, a.prefs, a.post, a.upd = old.scanAsync, old.settingsFile, old.pickFolder, old.prefs, old.post, old.upd
	a.startDailyFeature()
	a.prefs.Graph = dir
	a.saveSettings()
	a.setRecentFile()
	if !made {
		a.openStart()
	}
	s.a = a
	c.Invalidate()
}
