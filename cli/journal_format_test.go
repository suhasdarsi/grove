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
