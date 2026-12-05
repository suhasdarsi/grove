package cli

import (
	"strings"
	"testing"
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
	for _, args := range [][]string{{"read", dir, "Dec"}, {"append", dir, "Dec", "x"}, {"delete", dir, "Dec"}, {"rename", dir, "Dec", "Other"}} {
		_, err := groveErr(t, args...)
		if msg := err.Error(); !strings.Contains(msg, "2026-12-01") || !strings.Contains(msg, "2026-12-02") {
			t.Fatalf("%v: %v", args, err)
		}
	}
	if out := grove(t, "", "read", dir, "2026-12-01"); !strings.Contains(out, "first") {
		t.Fatalf("by date: %s", out)
	}
}
