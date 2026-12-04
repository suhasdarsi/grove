package main

import (
	"image/color"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// M4.1, the owner's review: one type scale, Quiet's colors and icons,
// and the journal's ways to other days.

// --- One type scale ----------------------------------------------------------

func TestTheTypeScaleIsSectionZeros(t *testing.T) {
	want := map[string]textStyle{
		"title": {24, 32, 700, -0.01, faceText}, "h1": {18, 26, 700, -0.01, faceText}, "h2": {15, 24, 700, 0, faceText}, "h3": {15, 24, 600, 0, faceText},
		"body": {15, 24, 400, 0, faceText}, "ui": {13, 18, 400, 0, faceUI}, "caption": {13, 18, 500, 0, faceUI}, "mono": {15, 24, 400, 0, faceCode},
	}
	applyType(classicType, settings{}) // Classic, as Settings leaves it
	got := map[string]textStyle{
		"title": tsTitle, "h1": tsH1, "h2": tsH2, "h3": tsH3,
		"body": tsBody, "ui": tsUI, "caption": tsCaption, "mono": tsMono,
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s is %+v, want %+v", k, got[k], w)
		}
	}
	if len(typeScale) != len(want) {
		t.Errorf("typeScale has %d styles", len(typeScale))
	}
}

// No file of app/ but theme.go names a font size: every size drawn is
// one of the scale's.
func TestOneTypeScale(t *testing.T) {
	sizeCall := regexp.MustCompile(`(?:FontSize|LineHeight)\(\s*[0-9][0-9.]*\s*\)`)
	sizeField := regexp.MustCompile(`\bSize:\s*[0-9]`)
	sizeSet := regexp.MustCompile(`\.Size\b[^=\n]*=([^=\n]*)`)
	number := regexp.MustCompile(`(?:^|[\s,(])[0-9][0-9.]*(?:$|[\s,)])`)
	files, _ := filepath.Glob("*.go")
	checked := 0
	for _, f := range files {
		if f == "theme.go" || strings.HasSuffix(f, "_test.go") {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		checked++
		for _, b := range offScale(string(data)) { // a size named from a number: 14, 21, 12…
			t.Errorf("%s:%s sets a size off the scale", f, b)
		}
		for n, line := range strings.Split(string(data), "\n") {
			if i := strings.Index(line, "//"); i >= 0 {
				line = line[:i]
			}
			bad := sizeCall.MatchString(line) || sizeField.MatchString(line)
			if m := sizeSet.FindStringSubmatch(line); m != nil && number.MatchString(m[1]) {
				bad = true
			}
			if bad {
				t.Errorf("%s:%d draws a size outside the scale: %s", f, n+1, strings.TrimSpace(line))
			}
		}
	}
	if checked < 10 {
		t.Fatalf("checked %d files", checked)
	}
}

// A day's heading in the journal and its title on its own page are the
// same: the same text in the same style draws the same box.
func TestADaysTitleIsTheSameInTheJournalAndOnItsPage(t *testing.T) {
	h := openJournal(t, map[string]string{"journals/2026_11_29.md": "- yesterday\n"})
	h.tt.SetSize(1440, 900)
	h.tt.Frame()
	feed, ok := h.tt.Find("Nov 29th, 2026")
	if !ok {
		t.Fatalf("no heading; texts %q", h.tt.Texts())
	}
	if feed.H != tsTitle.line {
		t.Fatalf("heading %v tall, want the title's %v", feed.H, tsTitle.line)
	}
	h.click("Nov 29th, 2026")
	h.tt.Frame()
	h.showing("Nov 29th, 2026")
	page := findIn(h, "Nov 29th, 2026", sidebarW+1) // under the breadcrumb, which names it too
	if d := page.W - feed.W; d > 0.01 || d < -0.01 || page.H != feed.H {
		t.Fatalf("title %v on the page, %v in the journal", page, feed)
	}
	// And a page's own title is in the same style.
	h.a.navigate(place{p: h.a.g.find("p")})
	h.tt.Frame()
	if r := findIn(h, "p", sidebarW+1); r.H != tsTitle.line {
		t.Fatalf("page title %v", r)
	}
}

// --- Colors and icons --------------------------------------------------------

func TestTheSidebarsChosenRowIsANeutralWash(t *testing.T) {
	h := openJournal(t, map[string]string{})
	r, ok := h.tt.Find("Journals")
	if !ok || r.X > sidebarW {
		t.Fatalf("no Journals row: %v", r)
	}
	img := h.tt.Image()
	// Right of the label, inside the row: Stone 900 at 8% on #D2CEC6.
	c := img.RGBAAt(sidebarW-30, int(r.Y+r.H/2))
	want := [3]uint8{0xC4, 0xC0, 0xB8}
	got := [3]uint8{c.R, c.G, c.B}
	for k := range got {
		if d := int(got[k]) - int(want[k]); d < -2 || d > 2 {
			t.Fatalf("chosen row %v, want %v", got, want)
		}
	}
	if lightTheme.sideChosen != ui.Hex("#27241D").Alpha(0.08) || lightTheme.accent != ui.Hex("#1D63C9") {
		t.Fatal("tokens are not Section 0's")
	}
}

func TestEveryIconParsesWhole(t *testing.T) {
	names, _ := iconFiles.ReadDir("icons")
	n := 0
	for _, e := range names {
		name, ok := strings.CutSuffix(e.Name(), ".svg")
		if !ok {
			continue
		}
		n++
		svg := icon(name)
		if miss := svg.Unsupported(); len(miss) > 0 {
			t.Errorf("%s: %v", name, miss)
		}
		// A 16px render must contain visible ink in the supplied tint.
		// Use saturated test colors so fixed or black SVG paints stand out.
		for _, tint := range []color.NRGBA{{R: 255, A: 255}, {B: 255, A: 255}} {
			img := svg.Image(16, 16, tint)
			visible := false
			for y := range 16 {
				for x := range 16 {
					got := img.RGBAAt(x, y)
					if got.A < 96 {
						continue
					}
					visible = true
					want := color.NRGBA{R: tint.R, B: tint.B, A: got.A}
					if got != color.RGBAModel.Convert(want).(color.RGBA) {
						t.Errorf("%s: pixel %v is not tinted %v", name, got, tint)
						break
					}
				}
			}
			if !visible {
				t.Errorf("%s has no visible pixels at 16px", name)
			}
		}
	}
	if n < 20 {
		t.Fatalf("%d icons", n)
	}
	license, err := iconFiles.ReadFile("icons/LICENSE")
	if err != nil || !strings.Contains(string(license), "Copyright (c) 2025 REICON") {
		t.Fatal("Reicon's MIT license is not bundled")
	}
}

func TestTheMoreMenuOpensSettings(t *testing.T) {
	h := openPage(t, "- a\n")
	h.tt.Frame()
	h.click("More")
	h.tt.Frame()
	h.shown("Add to favorites", "Rename", "Copy page as Markdown", "Open in sidebar", "Delete page", "Keyboard shortcuts", "Settings")
	h.click("Settings")
	h.tt.Frame()
	if !h.a.settingsOpen || h.a.menuOpen {
		t.Fatalf("settings %v, menu %v", h.a.settingsOpen, h.a.menuOpen)
	}
}

func TestBackAndForwardInTheHeader(t *testing.T) {
	h := open(t, "pages/a.md", map[string]string{"pages/a.md": "- to [[b]]\n", "pages/b.md": "- in b\n"})
	h.tt.Frame()
	h.a.navigate(place{p: h.a.g.find("b")})
	h.tt.Frame()
	h.click("Back")
	h.tt.Frame()
	h.showing("a")
	h.click("Forward")
	h.tt.Frame()
	h.showing("b")
}

// --- The journal's other days ------------------------------------------------

func TestTheJournalShowsTodayEvenWithNoDays(t *testing.T) {
	h := openJournal(t, map[string]string{})
	h.shown("Nov 30th, 2026")
	if len(h.a.days) != 1 || h.a.days[0].exists {
		t.Fatalf("days %v", h.a.days)
	}
	h.noFile("journals/2026_11_30.md")
}

func TestJournalsInTheSidebarOpensTheJournal(t *testing.T) {
	h := openJournal(t, map[string]string{"journals/2026_11_20.md": "- earlier\n"})
	h.a.navigate(place{p: h.a.g.find("p")})
	h.tt.Frame()
	h.click("Journals")
	h.tt.Frame()
	if !h.a.journal {
		t.Fatal("not the journal")
	}
	h.shown("Nov 30th, 2026", "Nov 20th, 2026", "earlier")
}

// openDay shows the day of date as a page, on Nov 30th, 2026.
func openDay(t *testing.T, date string, files map[string]string) *harness {
	t.Helper()
	h := openJournal(t, files)
	h.a.goDay(date)
	h.tt.Frame()
	return h
}

func TestTheArrowsBesideADaysTitleGoToTheDayBeforeAndAfter(t *testing.T) {
	h := openDay(t, "2026-11-29", map[string]string{"journals/2026_11_29.md": "- yesterday\n"})
	h.showing("Nov 29th, 2026")
	h.shown("Previous day", "Next day", "Today", "yesterday")
	h.click("Previous day")
	h.tt.Frame()
	h.showing("Nov 28th, 2026")
	h.click("Next day")
	h.tt.Frame()
	h.click("Next day")
	h.tt.Frame()
	h.showing("Nov 30th, 2026")
	h.click("Next day") // the future too, as Logseq
	h.tt.Frame()
	h.showing("Dec 1st, 2026")
	h.click("Today")
	h.tt.Frame()
	h.showing("Nov 30th, 2026")
	if h.a.journal {
		t.Fatal("Today opened the journal, not the day")
	}
	// None of those days was written.
	for _, rel := range []string{"journals/2026_11_28.md", "journals/2026_11_30.md", "journals/2026_12_01.md"} {
		h.noFile(rel)
	}
}

func TestGPAndGNStepDaysAndGJOpensTheJournal(t *testing.T) {
	h := openJournal(t, map[string]string{})
	h.key(0, ui.KeyG)
	h.key(0, ui.KeyP) // from the journal: the day before today
	h.tt.Frame()
	h.showing("Nov 29th, 2026")
	h.key(0, ui.KeyG)
	h.key(0, ui.KeyP)
	h.tt.Frame()
	h.showing("Nov 28th, 2026")
	h.key(0, ui.KeyG)
	h.key(0, ui.KeyN)
	h.tt.Frame()
	h.showing("Nov 29th, 2026")
	// A late second key is not a chord.
	h.key(0, ui.KeyG)
	h.tt.Advance(2 * chordWindow)
	h.key(0, ui.KeyN)
	h.tt.Frame()
	h.showing("Nov 29th, 2026")
	h.key(0, ui.KeyG)
	h.key(0, ui.KeyJ)
	h.tt.Frame()
	if !h.a.journal {
		t.Fatal("g j did not open the journal")
	}
}

func TestADayWithNoFileIsWrittenOnlyWhenWrittenIn(t *testing.T) {
	h := openDay(t, "2026-11-12", map[string]string{})
	h.showing("Nov 12th, 2026")
	h.tt.Advance(2 * time.Second)
	h.noFile("journals/2026_11_12.md")
	h.editAt("", 0)
	h.tt.Type("met Ana")
	if got := h.read("journals/2026_11_12.md"); got != "- met Ana\n" {
		t.Fatalf("file %q", got)
	}
}

func TestTheCalendarJumpsToAnyDayAndMarksDaysWithNotes(t *testing.T) {
	h := openDay(t, "2026-11-29", map[string]string{
		"journals/2026_11_29.md": "- yesterday\n",
		"journals/2026_11_03.md": "- early\n",
		"journals/2026_10_15.md": "- october\n",
	})
	clickTitle(h, "Nov 29th, 2026") // the title opens it
	if !h.a.calOpen {
		t.Fatal("the calendar is not open")
	}
	h.shown("November 2026")
	marked := func() []string {
		var out []string
		for _, d := range h.tt.AccessAll() {
			if date, ok := strings.CutPrefix(d.Name, "Day "); ok && d.Description == "Has notes" {
				out = append(out, date)
			}
		}
		return out
	}
	if got := strings.Join(marked(), " "); got != "2026-11-03 2026-11-29" {
		t.Fatalf("marked %q", got)
	}
	h.click("Previous month")
	h.tt.Frame()
	h.shown("October 2026")
	if got := strings.Join(marked(), " "); got != "2026-10-15" {
		t.Fatalf("marked in October %q", got)
	}
	h.click("Day 2026-10-15")
	h.tt.Frame()
	h.showing("Oct 15th, 2026")
	h.shown("october")
	if h.a.calOpen {
		t.Fatal("the calendar stayed open")
	}
	// A day with no notes opens empty, and Today in the calendar opens today.
	h.click("Calendar")
	h.tt.Frame()
	h.click("Day 2026-10-02")
	h.tt.Frame()
	h.showing("Oct 2nd, 2026")
	h.noFile("journals/2026_10_02.md")
	h.click("Calendar")
	h.tt.Frame()
	if err := h.tt.Click("Today"); err != nil { // the calendar's, over the page
		t.Fatal(err)
	}
	h.tt.Frame()
	h.showing("Nov 30th, 2026")
	// From the journal too.
	h.a.navigate(place{journal: true})
	h.tt.Frame()
	h.click("Calendar")
	h.tt.Frame()
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	if h.a.calOpen {
		t.Fatal("Escape did not close the calendar")
	}
}
