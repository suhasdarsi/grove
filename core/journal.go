package core

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// JournalName formats a "YYYY-MM-DD" date the way Logseq shows a daily
// note's title, e.g. "Nov 29th, 2026".
func JournalName(date string) (string, error) {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return "", fmt.Errorf("bad date %q: %w", date, err)
	}
	return fmt.Sprintf("%s %s, %d", t.Format("Jan"), ordinal(t.Day()), t.Year()), nil
}

// JournalFile is the path, relative to the graph, of a daily note's file.
func JournalFile(date string) (string, error) {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return "", fmt.Errorf("bad date %q: %w", date, err)
	}
	return fmt.Sprintf("journals/%04d_%02d_%02d.md", t.Year(), t.Month(), t.Day()), nil
}

func ordinal(day int) string {
	suffix := "th"
	if day%100 < 11 || day%100 > 13 {
		switch day % 10 {
		case 1:
			suffix = "st"
		case 2:
			suffix = "nd"
		case 3:
			suffix = "rd"
		}
	}
	return strconv.Itoa(day) + suffix
}

// journalFromFilename parses a journal file's base name ("2026_11_29.md")
// into its ISO date and its name in format.
func journalFromFilename(base, format string) (date, name string, err error) {
	stem := strings.TrimSuffix(base, ".md")
	parts := strings.Split(stem, "_")
	if len(parts) != 3 {
		return "", "", fmt.Errorf("not a journal file name: %q", base)
	}
	y, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	d, err3 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || err3 != nil {
		return "", "", fmt.Errorf("not a journal file name: %q", base)
	}
	date = fmt.Sprintf("%04d-%02d-%02d", y, m, d)
	name, err = FormatJournalName(date, format)
	return date, name, err
}

// pageNameFromFilename is the page a file in pages/ holds: PageName.
func pageNameFromFilename(base string) string { return PageName(base) }

// PageName is a page's name from its file name in pages/, as Logseq's
// default :file/name-format :triple-lowbar writes it: "___" stands for
// "/", and %XX escapes are decoded ("Project%20Work.md" is Project Work).
// The app and the grove command both read names with it.
func PageName(file string) string {
	base := strings.ReplaceAll(strings.TrimSuffix(file, ".md"), "___", "/")
	if !strings.Contains(base, "%") {
		return base
	}
	var sb strings.Builder
	for i := 0; i < len(base); i++ {
		if base[i] == '%' && i+2 < len(base) {
			if b, err := strconv.ParseUint(base[i+1:i+3], 16, 8); err == nil {
				sb.WriteByte(byte(b))
				i += 2
				continue
			}
		}
		sb.WriteByte(base[i])
	}
	return sb.String()
}

// pageFilenameFromName applies the "/" -> "___" namespace encoding.
func pageFilenameFromName(name string) string {
	return strings.ReplaceAll(name, "/", "___") + ".md"
}
