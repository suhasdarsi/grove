package main

import (
	"slices"
	"strings"
	"testing"
)

// A new date format renames the journals in Recent and Favorites too, and
// says which links keep the old names.
func TestRecentAndFavoritesFollowADateFormatChange(t *testing.T) {
	h := open(t, "pages/a.md", map[string]string{
		"pages/a.md":             "- see [[Dec 1st, 2026]]\n",
		"journals/2026_12_01.md": "- a day\n",
	})
	day := h.a.g.find("Dec 1st, 2026")
	h.a.navigate(place{p: day})
	h.tt.Frame()
	h.a.toggleFavorite(day.name)
	h.a.setDateFormat("yyyy-MM-dd")
	h.tt.Frame()
	if !slices.Contains(h.a.recent, "2026-12-01") || slices.Contains(h.a.recent, "Dec 1st, 2026") {
		t.Fatalf("recent %q", h.a.recent)
	}
	if !slices.Equal(h.a.favorites, []string{"2026-12-01"}) {
		t.Fatalf("favorites %q", h.a.favorites)
	}
	if !strings.Contains(h.a.notice, "1 page has one") {
		t.Fatalf("notice %q", h.a.notice)
	}
}

// A day that takes the name of a page visited and never written replaces it
// in the sidebar, so typing there writes the journal, not a second file.
func TestAJournalReplacesAVisitedPageInTheSidebar(t *testing.T) {
	h := open(t, "", map[string]string{"journals/2026_12_01.md": "- a day\n"})
	visited := h.a.g.page("2026-12-01")
	h.a.pushPane(paneEntry{p: visited})
	h.tt.Frame()
	h.a.setDateFormat("yyyy-MM-dd")
	h.tt.Frame()
	if e := h.a.pane[0]; e.p.date() != "2026-12-01" || e.s.shown != e.p {
		t.Fatalf("the sidebar still shows %s", e.p.rel)
	}
}
