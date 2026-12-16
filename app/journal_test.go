package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

var nov30 = time.Date(2026, 11, 30, 10, 0, 0, 0, time.Local)

// openJournal makes a graph of files and shows the journal as it is on
// Nov 30th, 2026.
func openJournal(t *testing.T, files map[string]string) *harness {
	t.Helper()
	if files["pages/p.md"] == "" {
		files["pages/p.md"] = "- a page\n"
	}
	h := open(t, "", files)
	h.a.clock = func() time.Time { return nov30 }
	h.a.show(place{journal: true})
	h.tt.Frame()
	return h
}

func (h *harness) read(rel string) string {
	h.t.Helper()
	h.tt.Advance(time.Second)
	h.a.closeAll()
	data, err := os.ReadFile(filepath.Join(h.a.dir, filepath.FromSlash(rel)))
	if err != nil {
		h.t.Fatal(err)
	}
	return string(data)
}

// The journal is today alone: earlier days are not listed under it.
func TestTheJournalShowsOnlyToday(t *testing.T) {
	h := openJournal(t, map[string]string{
		"journals/2026_11_29.md": "- yesterday\n",
		"journals/2026_11_27.md": "- friday\n",
		"journals/2026_12_02.md": "- not yet\n",
	})
	h.shown("Nov 30, 2026")
	h.notShown("Nov 29th, 2026", "yesterday", "friday", "not yet")
	if len(h.a.days) != 1 || h.a.days[0].name != "Nov 30th, 2026" {
		t.Fatalf("days %v", h.a.days)
	}
	h.noFile("journals/2026_11_30.md")
}

// The arrows beside today's title step a day at a time, and Journals
// comes back to today.
func TestTheJournalsArrowsStepThroughDays(t *testing.T) {
	h := openJournal(t, map[string]string{"journals/2026_11_29.md": "- yesterday\n"})
	h.click("Previous day")
	h.tt.Frame()
	h.showing("Nov 29th, 2026")
	h.shown("yesterday")
	if h.a.journal {
		t.Fatal("still the journal")
	}
	h.click("Previous day")
	h.tt.Frame()
	h.showing("Nov 28th, 2026")
	h.notShown("yesterday")
	h.click("Next day")
	h.tt.Frame()
	h.click("Next day")
	h.tt.Frame()
	h.showing("Nov 30th, 2026")
	h.click("Journals")
	if !h.a.journal {
		t.Fatal("Journals did not open the journal")
	}
	h.shown("Nov 30, 2026")
	h.notShown("yesterday")
}

func TestTodaysFileIsWrittenOnFirstWrite(t *testing.T) {
	h := openJournal(t, map[string]string{"journals/2026_11_29.md": "- yesterday\n"})
	h.a.flatten()
	h.a.edit(h.a.days[0].doc.Blocks[0], 0)
	h.tt.Frame()
	h.tt.Advance(saveDelay * 2)
	h.noFile("journals/2026_11_30.md") // editing alone writes nothing
	h.tt.Type("today's note")
	if got := h.read("journals/2026_11_30.md"); got != "- today's note\n" {
		t.Fatalf("today = %q", got)
	}
}

func TestALinkToADateOpensThatDay(t *testing.T) {
	h := links(t, "- see [[nov 29th, 2026]]\n", map[string]string{"journals/2026_11_29.md": "- yesterday\n"})
	h.clickPart(0, "see [[nov 29th, 2026]]", "29th")
	h.showing("Nov 29th, 2026")
	h.shown("yesterday")
	if h.a.journal {
		t.Fatal("opened the journal, not the day")
	}
}

func TestALinkToADayWithoutAFileOpensItEmpty(t *testing.T) {
	h := links(t, "- see [[Nov 1st, 2026]]\n", nil)
	h.clickPart(0, "see [[Nov 1st, 2026]]", "1st")
	h.showing("Nov 1st, 2026")
	if h.a.shown.rel != "journals/2026_11_01.md" {
		t.Fatalf("rel %q", h.a.shown.rel)
	}
	h.a.closeAll()
	h.noFile("journals/2026_11_01.md")
}

// Today is a scratchpad. The standalone day retains editable backlinks.
func TestReferencesOnlyOnStandaloneDay(t *testing.T) {
	h := openJournal(t, map[string]string{
		"journals/2026_11_30.md": "- today\n",
		"journals/2026_11_29.md": "- plan for [[Nov 30th, 2026]]\n",
		"pages/Beta.md":          "- due [[Nov 30th, 2026]]\n",
	})
	h.shown("today")
	h.notShown("2 linked references", "due Nov 30th, 2026", "plan for Nov 30th, 2026")
	h.a.goDay("2026-11-30")
	h.tt.Frame()
	h.shown("today", "2 linked references", "Beta", "due Nov 30th, 2026", "plan for Nov 30th, 2026")
	day, _ := h.tt.Find("Nov 30th, 2026")
	ref, _ := h.tt.Find("due Nov 30th, 2026")
	if !(day.Y < ref.Y) {
		t.Fatalf("reference at %v, above the day at %v", ref.Y, day.Y)
	}
	h.click("due Nov 30th, 2026") // lands in the link
	h.key(ui.Cmd, ui.KeyRight)    // to the line's end
	h.tt.Type("!")
	if got := h.read("pages/Beta.md"); got != "- due [[Nov 30th, 2026]]!\n" {
		t.Fatalf("Beta %q", got)
	}
}

// DESIGN.md 0.12: a day's title is its name as the graph's format writes
// it, with no weekday added, in the journal and on the day's own page; a
// format that names the weekday keeps it, once.
func TestADaysTitleHasNoWeekdayAdded(t *testing.T) {
	weekdays := []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday", "Mon ", "Sun "}
	noWeekday := func(h *harness) {
		t.Helper()
		for _, s := range h.tt.Texts() {
			for _, wd := range weekdays {
				if strings.Contains(s, wd) {
					t.Fatalf("%q names a weekday; texts %q", s, h.tt.Texts())
				}
			}
		}
	}
	h := openJournal(t, map[string]string{"journals/2026_11_29.md": "- yesterday\n"})
	h.tt.SetSize(1440, 900)
	h.tt.Frame()
	noWeekday(h)
	day := findIn(h, "Nov 30, 2026", sidebarW+1)
	if day.H != tsTitle.line {
		t.Fatalf("today's title %v, want one title line", day)
	}
	h.a.goDay("2026-11-29")
	h.tt.Frame()
	h.showing("Nov 29th, 2026")
	noWeekday(h)
	if r := findIn(h, "Nov 29, 2026", sidebarW+1); r.H != tsTitle.line {
		t.Fatalf("page title %v", r)
	}

	// A format that names the weekday still shows the one format: the
	// page keeps its name, the title reads Nov 29, 2026.
	h = openJournal(t, map[string]string{
		"logseq/config.edn":      "{:journal/page-title-format \"EEEE, MMM do, yyyy\"}\n",
		"journals/2026_11_29.md": "- yesterday\n",
	})
	h.tt.SetSize(1440, 900)
	h.a.goDay("2026-11-29")
	h.tt.Frame()
	if r := findIn(h, "Nov 29, 2026", sidebarW+1); r.H != tsTitle.line {
		t.Fatalf("title %v", r)
	}
	noWeekday(h)
}

func TestTodayBulletSpacing(t *testing.T) {
	h := openJournal(t, map[string]string{"journals/2026_11_30.md": "- First thought\n- Second thought\n  - Nested thought\n  - Another detail\n- Next thought\n"})
	h.tt.SetSize(1360, 850)
	h.tt.Frame()
	h.tt.Frame()
	var next float32
	for i, label := range []string{"First thought", "Second thought", "Nested thought", "Another detail", "Next thought", "Keep writing…"} {
		r, ok := h.tt.Find(label)
		if !ok {
			t.Fatalf("missing %q", label)
		}
		if d := r.Y - next; i > 0 && (d < -0.01 || d > 0.01) {
			t.Fatalf("extra spacing before %q: %.2f", label, d)
		}
		next = r.Y + r.H + rowGap
	}
}

func TestCaptureAndFindBeforeLeavingToday(t *testing.T) {
	h := openJournal(t, map[string]string{})
	h.tt.SetSize(1400, 860)
	h.tt.Frame()
	h.tt.Frame()
	h.click("Keep writing…")
	h.tt.Type("Call the printer")
	h.key(0, ui.KeyEnter)
	h.key(0, ui.KeyTab)
	h.tt.Type("Use recycled paper")
	h.key(ui.Cmd, ui.KeyK)
	h.tt.Frame()
	h.tt.Type("recycled")
	h.tt.Frame()
	h.tt.Frame()
	pl := h.a.pal
	if pl == nil || pl.chosen < 0 || pl.items[pl.chosen].kind != palBlock {
		t.Fatal("search missed unsaved thought")
	}
	target := pl.items[pl.chosen].b
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.tt.Frame()
	if h.a.zoom != target || target.Content != "Use recycled paper" || h.a.g.find("recycled") != nil {
		t.Fatal("did not open the exact bullet")
	}
}

// Midnight with a block open in the journal: the open day stays until
// the edit ends, so what is typed after midnight is kept; then today shows.
func TestMidnightMidEditKeepsTheOpenDay(t *testing.T) {
	h := openJournal(t, map[string]string{"journals/2026_11_30.md": "- first note\n"})
	h.a.flatten()
	h.a.edit(h.a.days[0].doc.Blocks[0], 5)
	h.tt.Frame()
	h.tt.Type("A")
	h.a.clock = func() time.Time { return nov30.Add(24 * time.Hour) }
	h.a.dailyTick()
	h.tt.Frame()
	h.tt.Frame()
	h.tt.Type("BC")
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	h.tt.Frame()
	if len(h.a.days) != 1 || h.a.days[0].name == "Nov 30th, 2026" || h.a.shown != h.a.days[0] {
		t.Fatalf("still on %s (shown %s) after the edit ended", h.a.days[0].name, h.a.shown.name)
	}
	if got := h.read("journals/2026_11_30.md"); got != "- firstABC note\n" {
		t.Fatalf("Nov 30 = %q", got)
	}
}

// Past midnight the journal waits, both what it draws and what Keep
// writing writes to, while a title is edited or another screen is shown.
func TestMidnightWaitsForOtherEditorsAndScreens(t *testing.T) {
	h := openJournal(t, map[string]string{"journals/2026_11_30.md": "- note\n"})
	yesterday := h.a.shown
	h.a.titleEdit = true
	h.a.clock = func() time.Time { return nov30.Add(24 * time.Hour) }
	h.tt.Frame()
	if h.a.shown != yesterday || h.a.days[0] != yesterday {
		t.Fatalf("moved on mid-edit: shown %s, days %s", h.a.shown.name, h.a.days[0].name)
	}
	h.a.titleEdit = false
	h.a.show(place{pages: pagesAll})
	h.tt.Frame()
	if h.a.pageList != pagesAll {
		t.Fatal("midnight left All pages")
	}
}

// A property being edited when its file changes on disk follows its
// block: what was typed is kept in it. When the block went, the editor
// ends and says the value wasn't saved. Never a stuck editor that would
// hold the journal on yesterday.
func TestAPropertyEditorSurvivesAReload(t *testing.T) {
	h := openJournal(t, map[string]string{"journals/2026_11_30.md": "- task\n  status:: open\n"})
	p := h.a.shown
	file := filepath.Join(h.a.dir, "journals", "2026_11_30.md")
	edit := func() {
		h.a.editProp(p, p.doc.Blocks[0], 0, p.doc.Blocks[0].Properties[0])
		h.tt.Frame()
		h.tt.Type(" now")
	}
	edit()
	os.WriteFile(file, []byte("- task\n  status:: open\n- added\n"), 0o644)
	h.tt.Advance(time.Second)
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	if h.a.propBlock != p.doc.Blocks[0] {
		t.Fatal("the editor lost its block")
	}
	h.tt.Frame()
	h.tt.Frame()
	if got := h.read("journals/2026_11_30.md"); got != "- task\n  status:: open now\n- added\n" || h.a.propEdit >= 0 {
		t.Fatalf("file %q, editor %d", got, h.a.propEdit)
	}
	edit()
	os.WriteFile(file, []byte("- other\n"), 0o644)
	h.tt.Advance(time.Second)
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	h.tt.Frame()
	h.tt.Frame()
	if h.a.propEdit >= 0 || !strings.Contains(h.a.notice, "not saved") {
		t.Fatalf("editor %d, notice %q", h.a.propEdit, h.a.notice)
	}
}

// A property inserted above the one being edited, or the value changed
// on disk, ends the edit and says so: never written over another
// property. A journal title becoming another day's file ends it too.
func TestAPropertyEditNeverLandsOnAnotherProperty(t *testing.T) {
	h := openJournal(t, map[string]string{"journals/2026_11_30.md": "- task\n  status:: open\n"})
	p := h.a.shown
	file := filepath.Join(h.a.dir, "journals", "2026_11_30.md")
	h.a.editProp(p, p.doc.Blocks[0], 0, p.doc.Blocks[0].Properties[0])
	h.tt.Frame()
	h.tt.Type(" now")
	os.WriteFile(file, []byte("- task\n  owner:: Alice\n  status:: open\n"), 0o644)
	h.tt.Advance(time.Second)
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	h.tt.Frame()
	h.tt.Frame()
	if got := h.read("journals/2026_11_30.md"); got != "- task\n  owner:: Alice\n  status:: open\n" || h.a.propEdit >= 0 || !strings.Contains(h.a.notice, "not saved") {
		t.Fatalf("file %q, editor %d, notice %q", got, h.a.propEdit, h.a.notice)
	}
}

func TestAPropertyEditEndsWhenTheDayIsAnotherFile(t *testing.T) {
	h := openJournal(t, map[string]string{
		"grove/config.json":      `{"journalTitleFormat":"MMMM yyyy"}`,
		"journals/2026_10_01.md": "- task\n  status:: open\n",
	})
	p := h.a.g.find("October 2026")
	h.a.show(place{p: p})
	h.a.editProp(p, p.doc.Blocks[0], 0, p.doc.Blocks[0].Properties[0])
	h.tt.Frame()
	h.tt.Type(" now")
	os.WriteFile(filepath.Join(h.a.dir, "journals", "2026_10_14.md"), []byte("- task\n  status:: open\n"), 0o644)
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	h.tt.Frame()
	h.tt.Frame()
	h.a.closeAll()
	data, _ := os.ReadFile(filepath.Join(h.a.dir, "journals", "2026_10_14.md"))
	if string(data) != "- task\n  status:: open\n" || h.a.propEdit >= 0 {
		t.Fatalf("Oct 14 %q, editor %d (rel %s)", data, h.a.propEdit, p.rel)
	}
}

// A property edit never writes over a value changed on disk, even on a
// block with an id; nor lands on an identical sibling when its own
// block is deleted.
func TestAPropertyEditNeverOverwritesOrMovesToATwin(t *testing.T) {
	for _, tc := range []struct{ before, after string }{
		{"- task\n  id:: 6566b2a0-0000-4000-8000-0000000000aa\n  status:: open\n", "- task\n  id:: 6566b2a0-0000-4000-8000-0000000000aa\n  status:: closed\n"},
		{"- TODO Review\n  status:: open\n\t- a\n- TODO Review\n  status:: open\n\t- b\n", "- TODO Review\n  status:: open\n\t- b\n"},
		{"- twin\n  id:: 6566b2a0-0000-4000-8000-0000000000bb\n  status:: open\n- twin\n  id:: 6566b2a0-0000-4000-8000-0000000000bb\n  status:: open\n", "- twin\n  id:: 6566b2a0-0000-4000-8000-0000000000bb\n  status:: open\n"},
		{"- task\n  status:: open\n", "status:: open\ntask\n"},
	} {
		h := openJournal(t, map[string]string{"journals/2026_11_30.md": tc.before})
		p := h.a.shown
		b := p.doc.Blocks[0]
		i := slices.IndexFunc(b.Properties, func(kv [2]string) bool { return kv[0] == "status" })
		h.a.editProp(p, b, i, b.Properties[i])
		h.tt.Frame()
		h.tt.Type(" now")
		os.WriteFile(filepath.Join(h.a.dir, "journals", "2026_11_30.md"), []byte(tc.after), 0o644)
		h.tt.Advance(time.Second)
		h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
		h.tt.Frame()
		h.tt.Frame()
		if got := h.read("journals/2026_11_30.md"); got != tc.after || h.a.propEdit >= 0 {
			t.Fatalf("file %q, editor %d", got, h.a.propEdit)
		}
	}
}

// With a title format that doesn't name the day, today is still written
// to today's own file: the earlier day of the same title is left as it is.
func TestAMonthTitleJournalWritesToTodaysFile(t *testing.T) {
	h := openJournal(t, map[string]string{
		"grove/config.json":      `{"journalTitleFormat":"MMMM yyyy"}`,
		"journals/2026_11_01.md": "- first of the month\n",
	})
	h.a.show(place{journal: true})
	h.tt.Frame()
	if h.a.days[0].rel != "journals/2026_11_30.md" {
		t.Fatalf("today is %s", h.a.days[0].rel)
	}
	h.a.flatten()
	h.a.edit(h.a.days[0].doc.Blocks[0], 0)
	h.tt.Frame()
	h.tt.Type("today's note")
	if got := h.read("journals/2026_11_30.md"); got != "- today's note\n" {
		t.Fatalf("today = %q", got)
	}
	if got := h.read("journals/2026_11_01.md"); got != "- first of the month\n" {
		t.Fatalf("the first was written: %q", got)
	}
}
