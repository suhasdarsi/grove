package core

import (
	"testing"
	"time"
)

// The default format writes JournalName's names, every day of three years,
// and reads them back.
func TestTheDefaultFormatIsJournalName(t *testing.T) {
	for d := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC); d.Year() < 2027; d = d.AddDate(0, 0, 1) {
		date := d.Format("2006-01-02")
		want, _ := JournalName(date)
		for _, f := range []string{"", DefaultJournalTitleFormat} {
			got, err := FormatJournalName(date, f)
			if err != nil || got != want {
				t.Fatalf("%s in %q: %q, want %q", date, f, got, want)
			}
			if back, ok := ParseJournalName(got, f); !ok || back != date {
				t.Fatalf("%q read back as %q %v", got, back, ok)
			}
		}
	}
}

func TestJournalTitleFormats(t *testing.T) {
	for _, c := range []struct{ format, want string }{
		{"yyyy-MM-dd", "2026-03-04"},
		{"MM/dd/yyyy", "03/04/2026"},
		{"dd-MM-yyyy", "04-03-2026"},
		{"yyyy/MM/dd", "2026/03/04"},
		{"MMMM do, yyyy", "March 4th, 2026"},
		{"EEEE, MMMM do, yyyy", "Wednesday, March 4th, 2026"},
		{"EEE, MMM d, yyyy", "Wed, Mar 4, 2026"},
		{"do MMM yyyy", "4th Mar 2026"},
		{"d 'of' MMMM yy", "4 of March 26"},
		{"yyyyMMdd", "20260304"},
	} {
		got, err := FormatJournalName("2026-03-04", c.format)
		if err != nil || got != c.want {
			t.Fatalf("%q: %q, want %q", c.format, got, c.want)
		}
		if back, ok := ParseJournalName(got, c.format); !ok || back != "2026-03-04" {
			t.Fatalf("%q: %q read back as %q %v", c.format, got, back, ok)
		}
		if f := PageFileFor(got, c.format); f != "journals/2026_03_04.md" {
			t.Fatalf("%q: file %q", c.format, f)
		}
	}
}

func TestNamesAFormatWouldNotWriteAreNotJournals(t *testing.T) {
	for _, c := range []struct{ name, format string }{
		{"Nov 29st, 2026", ""},
		{"Feb 30th, 2026", ""},
		{"2026-02-30", "yyyy-MM-dd"},
		{"2026-3-04", "yyyy-MM-dd"},
		{"Tuesday, March 4th, 2026", "EEEE, MMMM do, yyyy"}, // a Wednesday
		{"Nov 29th, 2026", "yyyy-MM-dd"},
		{"notes", ""},
	} {
		if d, ok := ParseJournalName(c.name, c.format); ok {
			t.Fatalf("%q in %q read as %s", c.name, c.format, d)
		}
	}
	if f := PageFileFor("2026-03-04", ""); f != "pages/2026-03-04.md" {
		t.Fatalf("file %q", f)
	}
	if d, ok := ParseJournalName("nov 29TH, 2026", ""); !ok || d != "2026-11-29" {
		t.Fatalf("case: %q %v", d, ok)
	}
}

func TestJournalTitleFormatInTheConfig(t *testing.T) {
	cfg := "{:meta/version 1\n ;; :journal/page-title-format \"no\"\n :journal/page-title-format \"yyyy-MM-dd\"\n :favorites [\"a\"]}\n"
	if f := JournalTitleFormat(cfg); f != "yyyy-MM-dd" {
		t.Fatalf("read %q", f)
	}
	if f := JournalTitleFormat("{:favorites [\"a\"]}"); f != DefaultJournalTitleFormat {
		t.Fatalf("default %q", f)
	}
	if f := JournalTitleFormat("{:x {:journal/page-title-format \"nested\"}}"); f != DefaultJournalTitleFormat {
		t.Fatalf("nested key read: %q", f)
	}
	got := SetJournalTitleFormat(cfg, "EEEE, MMMM do, yyyy")
	want := "{:meta/version 1\n ;; :journal/page-title-format \"no\"\n :journal/page-title-format \"EEEE, MMMM do, yyyy\"\n :favorites [\"a\"]}\n"
	if got != want {
		t.Fatalf("set:\n%s\nwant\n%s", got, want)
	}
	if got := SetJournalTitleFormat("{:favorites []}\n", "yyyy-MM-dd"); got != "{:favorites []\n :journal/page-title-format \"yyyy-MM-dd\"}\n" {
		t.Fatalf("added: %q", got)
	}
	if got := SetJournalTitleFormat("", "yyyy-MM-dd"); got != "{:journal/page-title-format \"yyyy-MM-dd\"}\n" {
		t.Fatalf("empty: %q", got)
	}
}
