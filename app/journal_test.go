package main

import (
	"fmt"
	"os"
	"path/filepath"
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

func TestTheJournalShowsTodayThenEarlierDays(t *testing.T) {
	h := openJournal(t, map[string]string{
		"journals/2026_11_29.md": "- yesterday\n",
		"journals/2026_11_27.md": "- friday\n",
		"journals/2026_12_02.md": "- not yet\n",
	})
	h.shown("Nov 30th, 2026", "Nov 29th, 2026", "yesterday", "Nov 27th, 2026", "friday")
	h.notShown("not yet")
	var names []string
	for _, d := range h.a.days {
		names = append(names, d.name)
	}
	if fmt.Sprint(names) != "[Nov 30th, 2026 Nov 29th, 2026 Nov 27th, 2026]" {
		t.Fatalf("days %q", names)
	}
	// Today's heading comes before yesterday's.
	t1, _ := h.tt.Find("Nov 30th, 2026")
	t2, _ := h.tt.Find("Nov 29th, 2026")
	if !(t1.Y < t2.Y) {
		t.Fatalf("today at %v, yesterday at %v", t1, t2)
	}
	h.noFile("journals/2026_11_30.md")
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

func TestEarlierDaysAreEditableInPlace(t *testing.T) {
	h := openJournal(t, map[string]string{"journals/2026_11_29.md": "- yesterday\n"})
	h.click("yesterday")
	h.tt.Type(" more")
	if !h.a.journal || h.a.cur.name != "Nov 29th, 2026" {
		t.Fatalf("journal %v, editing on %q", h.a.journal, h.a.cur.name)
	}
	if got := h.read("journals/2026_11_29.md"); got != "- yesterday more\n" {
		t.Fatalf("yesterday = %q", got)
	}
	h.noFile("journals/2026_11_30.md")
}

func TestBackspaceDoesNotMergeAcrossDays(t *testing.T) {
	h := openJournal(t, map[string]string{"journals/2026_11_29.md": "- yesterday\n"})
	h.a.edit(h.a.days[0].doc.Blocks[0], 0)
	h.tt.Frame()
	h.tt.Type("t")
	h.editAt("yesterday", 0)
	h.tt.Key(0, ui.KeyBackspace)
	h.tt.Frame()
	if got := h.read("journals/2026_11_29.md"); got != "- yesterday\n" {
		t.Fatalf("yesterday = %q", got)
	}
	if got := h.read("journals/2026_11_30.md"); got != "- t\n" {
		t.Fatalf("today = %q", got)
	}
}

func TestUndoInTheJournalStaysInTheJournal(t *testing.T) {
	h := openJournal(t, map[string]string{"journals/2026_11_29.md": "- yesterday\n"})
	h.click("yesterday")
	h.tt.Type("!")
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	if !h.a.journal {
		t.Fatal("undo left the journal")
	}
	h.shown("yesterday")
}

func TestTheJournalLoadsMoreDaysOnScroll(t *testing.T) {
	files := map[string]string{}
	for d := 1; d <= 25; d++ {
		files[fmt.Sprintf("journals/2026_11_%02d.md", d)] = fmt.Sprintf("- day %d\n", d)
	}
	h := openJournal(t, files)
	if len(h.a.days) != daysPerLoad {
		t.Fatalf("%d days at first", len(h.a.days))
	}
	for i := 0; i < 10 && len(h.a.days) < 26; i++ {
		h.a.list.ScrollTo(len(h.a.items)-1, ui.End)
		h.tt.Frame()
		h.tt.Frame()
	}
	if len(h.a.days) != 26 { // today and the 25 days
		t.Fatalf("%d days after scrolling", len(h.a.days))
	}
	h.shown("day 1")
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

func TestADayHeadingOpensTheDayAndJournalGoesBack(t *testing.T) {
	h := openJournal(t, map[string]string{"journals/2026_11_29.md": "- yesterday\n"})
	if err := h.tt.Click("Nov 29th, 2026"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	h.showing("Nov 29th, 2026")
	if h.a.journal {
		t.Fatal("still the journal")
	}
	h.click("Journals")
	if !h.a.journal {
		t.Fatal("Journals did not open the journal")
	}
	h.shown("Nov 30th, 2026")
}

// Each day of the journal shows its linked references under it, editable
// in place; a block from a day the journal shows stays in that day.
func TestADayShowsItsLinkedReferences(t *testing.T) {
	h := openJournal(t, map[string]string{
		"journals/2026_11_30.md": "- today\n",
		"journals/2026_11_29.md": "- plan for [[Nov 30th, 2026]]\n",
		"pages/Beta.md":          "- due [[Nov 30th, 2026]]\n",
	})
	h.shown("today", "1 linked reference", "Beta", "due [[Nov 30th, 2026]]", "plan for [[Nov 30th, 2026]]")
	day, _ := h.tt.Find("Nov 30th, 2026")
	ref, _ := h.tt.Find("due [[Nov 30th, 2026]]")
	next, _ := h.tt.Find("Nov 29th, 2026")
	if !(day.Y < ref.Y && ref.Y < next.Y) {
		t.Fatalf("reference at %v, between %v and %v", ref.Y, day.Y, next.Y)
	}
	h.click("due [[Nov 30th, 2026]]")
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
	day := findIn(h, "Nov 30th, 2026", sidebarW+1)
	if day.H != tsTitle.line {
		t.Fatalf("today's title %v, want one title line", day)
	}
	findIn(h, "Nov 29th, 2026", sidebarW+1)
	clickTitle(h, "Nov 29th, 2026")
	h.showing("Nov 29th, 2026")
	noWeekday(h)
	if r := findIn(h, "Nov 29th, 2026", sidebarW+1); r.H != tsTitle.line {
		t.Fatalf("page title %v", r)
	}

	// A format that names the weekday: the name is the title, once.
	h = openJournal(t, map[string]string{
		"logseq/config.edn":      "{:journal/page-title-format \"EEEE, MMM do, yyyy\"}\n",
		"journals/2026_11_29.md": "- yesterday\n",
	})
	h.tt.SetSize(1440, 900)
	h.tt.Frame()
	r := findIn(h, "Sunday, Nov 29th, 2026", sidebarW+1)
	if r.H != tsTitle.line {
		t.Fatalf("title %v", r)
	}
	for _, s := range h.tt.Texts() {
		if strings.Count(s, "Sunday") > 1 {
			t.Fatalf("weekday twice in %q", s)
		}
	}
}
