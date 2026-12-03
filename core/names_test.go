package core

import "testing"

func TestPageFile(t *testing.T) {
	for name, want := range map[string]string{
		"Dune":           "pages/Dune.md",
		"books/Dune":     "pages/books___Dune.md",
		"Nov 29th, 2026": "journals/2026_11_29.md",
		"nov 1st, 2026":  "journals/2026_11_01.md",
		"Nov 29, 2026":   "pages/Nov 29, 2026.md",
	} {
		if got := PageFileFor(name, ""); got != want {
			t.Errorf("PageFileFor(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestJournalDate(t *testing.T) {
	for name, want := range map[string]string{
		"Nov 29th, 2026": "2026-11-29",
		"Dec 2nd, 2026":  "2026-12-02",
		"Jan 11th, 2027": "2027-01-11",
		"Nov 29st, 2026": "",
		"Nov 31st, 2026": "",
		"Dune":           "",
	} {
		got, ok := ParseJournalName(name, "")
		if got != want || ok != (want != "") {
			t.Errorf("ParseJournalName(%q) = %q %v, want %q", name, got, ok, want)
		}
	}
}
