package core

import (
	"strings"
	"time"
)

// PageFile is where a page named name is written, relative to the graph:
// journals/YYYY_MM_DD.md for a journal's name ("Nov 29th, 2026"), else
// pages/<name>.md with the namespace separator "/" written "___", as
// Logseq's :triple-lowbar file name format does.
func PageFile(name string) string {
	if date, ok := JournalDate(name); ok {
		f, _ := JournalFile(date)
		return f
	}
	return "pages/" + pageFilenameFromName(name)
}

// JournalDate reads a journal page's name, as JournalName writes it ("Nov
// 29th, 2026"), back into its ISO date. Case does not matter, as page
// names compare without it.
func JournalDate(name string) (string, bool) {
	f := strings.Fields(name)
	if len(f) != 3 || !strings.HasSuffix(f[1], ",") {
		return "", false
	}
	day := strings.TrimSuffix(f[1], ",")
	for _, suf := range []string{"st", "nd", "rd", "th"} {
		if strings.HasSuffix(strings.ToLower(day), suf) {
			day = day[:len(day)-2]
			break
		}
	}
	mon := f[0]
	if len(mon) != 3 {
		return "", false
	}
	mon = strings.ToUpper(mon[:1]) + strings.ToLower(mon[1:])
	t, err := time.Parse("Jan 2 2006", mon+" "+day+" "+f[2])
	if err != nil {
		return "", false
	}
	date := t.Format("2006-01-02")
	if n, _ := JournalName(date); !strings.EqualFold(n, name) {
		return "", false // "Nov 29st" is not a name Logseq writes
	}
	return date, true
}
