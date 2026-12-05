package cli

import (
	"strings"
	"testing"
	"time"
)

// Known limit 7: the CLI names a journal in the folder's format.
func TestTheCLINamesJournalsInTheFoldersFormat(t *testing.T) {
	dir := graph(t, map[string]string{
		"grove/config.json":      `{"journalTitleFormat": "yyyy-MM-dd"}`,
		"journals/2026_12_01.md": "- a day\n",
		"pages/A.md":             "- see [[2026-12-01]]\n",
	})
	if out := grove(t, "", "pages", dir); !strings.Contains(out, `"name":"2026-12-01"`) || strings.Contains(out, "Dec 1st") {
		t.Fatalf("pages: %s", out)
	}
	if out := grove(t, "", "journal", "2026-12-01", dir); !strings.Contains(out, `"name":"2026-12-01"`) {
		t.Fatalf("journal: %s", out)
	}
	if out := grove(t, "", "backlinks", dir, "2026-12-01"); !strings.Contains(out, "A") {
		t.Fatalf("backlinks: %s", out)
	}
	// The default folder's format, when none is given.
	t.Setenv("GROVE_GRAPH", dir)
	if out := grove(t, "", "journal", "2026-12-02"); !strings.Contains(out, `"name":"2026-12-02"`) {
		t.Fatalf("journal, the default folder: %s", out)
	}
}

// C16: under a format without the day, month and year, two days can
// share a name: naming one by it is refused with both dates, never
// sent to one of them; a date still names the day.
func TestAnAmbiguousJournalNameIsRefused(t *testing.T) {
	dir := graph(t, map[string]string{
		"grove/config.json":      `{"journalTitleFormat": "MMM"}`,
		"journals/2026_12_01.md": "- first\n",
		"journals/2026_12_02.md": "- second\n",
	})
	for _, args := range [][]string{{"read", dir, "Dec"}, {"append", dir, "Dec", "x"}, {"delete", dir, "Dec"}} {
		_, err := groveErr(t, args...)
		if msg := err.Error(); !strings.Contains(msg, "2026-12-01") || !strings.Contains(msg, "2026-12-02") {
			t.Fatalf("%v: %v", args, err)
		}
	}
	if out := grove(t, "", "read", dir, "2026-12-01"); !strings.Contains(out, "first") {
		t.Fatalf("by date: %s", out)
	}
}

// R2.7: delete and rename take today and YYYY-MM-DD as read and append
// do. A day whose name another day shares is deleted by its date; its
// rename (which rewrites the links to its name, the other day's too) is
// refused by name or date alike, saying why.
func TestDeleteAndRenameTakeADate(t *testing.T) {
	dir := graph(t, map[string]string{
		"grove/config.json":      `{"journalTitleFormat": "MMM"}`,
		"journals/2026_12_01.md": "- first\n",
		"journals/2026_12_02.md": "- second\n",
	})
	for _, name := range []string{"Dec", "2026-12-01"} {
		if _, err := groveErr(t, "rename", dir, name, "Other"); !strings.Contains(err.Error(), "more than one journal day") {
			t.Fatalf("rename %s: %v", name, err)
		}
	}
	if out := grove(t, "", "delete", dir, "2026-12-01"); !strings.Contains(out, "journals_2026_12_01.md") {
		t.Fatalf("delete by date: %s", out)
	}
	if out := grove(t, "", "read", dir, "Dec"); !strings.Contains(out, "second") {
		t.Fatalf("the other day: %s", out)
	}

	dir = graph(t, map[string]string{"journals/2026_12_01.md": "- a day\n", "pages/A.md": "- see [[Dec 1st, 2026]]\n"})
	if out := grove(t, "", "rename", dir, "2026-12-01", "Launch day"); !strings.Contains(out, `"page":"Dec 1st, 2026"`) {
		t.Fatalf("rename by date: %s", out)
	}
	if out := grove(t, "", "read", dir, "A"); !strings.Contains(out, "[[Launch day]]") {
		t.Fatalf("links: %s", out)
	}
	// today, as read and append take it.
	now = func() time.Time { return time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local) }
	defer func() { now = time.Now }()
	if out := grove(t, "", "delete", dir, "today"); !strings.Contains(out, "journals_2026_12_01.md") {
		t.Fatalf("delete today: %s", out)
	}
}
