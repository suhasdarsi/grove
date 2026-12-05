package main

import (
	"testing"

	"grove/core"
)

// C16: Settings offers only formats with a day, a month and a year; a
// graph's own format without them is shown, with a warning.
func TestSettingsWarnsOfAFormatWithoutAFullDate(t *testing.T) {
	for _, f := range dateFormats {
		if !core.FullDateFormat(f) {
			t.Fatalf("offered %q", f)
		}
	}
	h := open(t, "pages/A.md", map[string]string{"pages/A.md": "- a\n"})
	h.a.openSettingsAt("Library")
	h.tt.Frame()
	h.scrollTo("Journal title")
	if _, ok := h.tt.Find(partialDateWarning); ok {
		t.Fatal("a warning for the default format")
	}
	h.a.setDateFormat("MMM")
	h.tt.Frame()
	h.scrollTo(partialDateWarning)
}
