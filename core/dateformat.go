package core

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultJournalTitleFormat is Logseq's :journal/page-title-format when the
// config sets none: JournalName's "Nov 29th, 2026".
const DefaultJournalTitleFormat = "MMM do, yyyy"

// A journal title format is written as Logseq writes it, in date-fns
// tokens: yyyy, yy; MMMM, MMM, MM, M; do, dd, d; EEEE, EEE (E, EE); text
// between single quotes, and any other character, as it is.
type dateTok struct {
	tok string // "" for literal text
	lit string
}

func dateTokens(format string) []dateTok {
	var out []dateTok
	lit := func(s string) {
		if n := len(out); n > 0 && out[n-1].tok == "" {
			out[n-1].lit += s
			return
		}
		out = append(out, dateTok{lit: s})
	}
	for i := 0; i < len(format); {
		c := format[i]
		if c == '\'' {
			j := strings.IndexByte(format[i+1:], '\'')
			if j < 0 {
				lit(format[i+1:])
				break
			}
			if j == 0 {
				lit("'")
			} else {
				lit(format[i+1 : i+1+j])
			}
			i += j + 2
			continue
		}
		n := 1
		for i+n < len(format) && format[i+n] == c {
			n++
		}
		switch c {
		case 'y':
			out = append(out, dateTok{tok: pick(n >= 3, "yyyy", "yy")})
		case 'M':
			out = append(out, dateTok{tok: [...]string{"", "M", "MM", "MMM", "MMMM"}[min(n, 4)]})
		case 'd':
			if n == 1 && i+1 < len(format) && format[i+1] == 'o' {
				out = append(out, dateTok{tok: "do"})
				n = 2
			} else {
				out = append(out, dateTok{tok: pick(n >= 2, "dd", "d")})
			}
		case 'E':
			out = append(out, dateTok{tok: pick(n >= 4, "EEEE", "EEE")})
		default:
			lit(format[i : i+n])
		}
		i += n
	}
	return out
}

// FullDateFormat is whether format names a day, a month and a year:
// without all three, two journal days can share a name.
func FullDateFormat(format string) bool {
	var d, m, y bool
	for _, t := range dateTokens(format) {
		switch {
		case t.tok == "":
		case t.tok[0] == 'd':
			d = true
		case t.tok[0] == 'M':
			m = true
		case t.tok[0] == 'y':
			y = true
		}
	}
	return d && m && y
}

func pick(c bool, a, b string) string {
	if c {
		return a
	}
	return b
}

// FormatJournalName names the journal of a "YYYY-MM-DD" date in format; ""
// is the default format, in which it is JournalName's name.
func FormatJournalName(date, format string) (string, error) {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return "", fmt.Errorf("bad date %q: %w", date, err)
	}
	if format == "" {
		format = DefaultJournalTitleFormat
	}
	var sb strings.Builder
	for _, k := range dateTokens(format) {
		switch k.tok {
		case "":
			sb.WriteString(k.lit)
		case "yyyy":
			fmt.Fprintf(&sb, "%04d", t.Year())
		case "yy":
			fmt.Fprintf(&sb, "%02d", t.Year()%100)
		case "MMMM":
			sb.WriteString(t.Format("January"))
		case "MMM":
			sb.WriteString(t.Format("Jan"))
		case "MM":
			fmt.Fprintf(&sb, "%02d", int(t.Month()))
		case "M":
			sb.WriteString(strconv.Itoa(int(t.Month())))
		case "do":
			sb.WriteString(ordinal(t.Day()))
		case "dd":
			fmt.Fprintf(&sb, "%02d", t.Day())
		case "d":
			sb.WriteString(strconv.Itoa(t.Day()))
		case "EEEE":
			sb.WriteString(t.Format("Monday"))
		case "EEE":
			sb.WriteString(t.Format("Mon"))
		}
	}
	return sb.String(), nil
}

// ParseJournalName reads a journal's name, as FormatJournalName writes it
// in format, back into its "YYYY-MM-DD" date. Case does not matter, as
// page names compare without it; a name the format would not write ("Nov
// 29st, 2026") is not a journal's.
func ParseJournalName(name, format string) (string, bool) {
	if format == "" {
		format = DefaultJournalTitleFormat
	}
	toks := dateTokens(format)
	m := journalNameRe(format, toks).FindStringSubmatch(strings.TrimSpace(name))
	if m == nil {
		return "", false
	}
	return journalDate(toks, m, name, format)
}

// journalNames keeps each format's pattern: dates are read in every
// frame of a table sorted by one.
var journalNames sync.Map // format -> *regexp.Regexp

func journalNameRe(format string, toks []dateTok) *regexp.Regexp {
	if re, ok := journalNames.Load(format); ok {
		return re.(*regexp.Regexp)
	}
	var re strings.Builder
	re.WriteString(`(?i)^`)
	for _, k := range toks {
		switch k.tok {
		case "":
			re.WriteString(regexp.QuoteMeta(k.lit))
		case "yyyy":
			re.WriteString(`(\d{4})`)
		case "yy", "MM", "dd":
			re.WriteString(`(\d{2})`)
		case "M", "d":
			re.WriteString(`(\d{1,2})`)
		case "do":
			re.WriteString(`(\d{1,2})(?:st|nd|rd|th)`)
		default: // month and weekday names
			re.WriteString(`([a-z]+)`)
		}
	}
	re.WriteString(`$`)
	compiled := regexp.MustCompile(re.String())
	journalNames.Store(format, compiled)
	return compiled
}

// journalDate reads a journal name's match back into its date.
func journalDate(toks []dateTok, m []string, name, format string) (string, bool) {
	year, month, day := -1, -1, -1
	g := 1
	for _, k := range toks {
		if k.tok == "" {
			continue
		}
		v := m[g]
		g++
		n, _ := strconv.Atoi(v)
		switch k.tok {
		case "yyyy":
			year = n
		case "yy":
			year = 2000 + n
		case "MM", "M":
			month = n
		case "dd", "d", "do":
			day = n
		case "MMMM", "MMM":
			for mo := time.January; mo <= time.December; mo++ {
				full := mo.String()
				if strings.EqualFold(v, full) || strings.EqualFold(v, full[:3]) {
					month = int(mo)
				}
			}
		}
	}
	if year < 0 || month < 1 || day < 1 {
		return "", false
	}
	t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if t.Month() != time.Month(month) || t.Day() != day {
		return "", false // Feb 30th
	}
	date := t.Format("2006-01-02")
	if n, _ := FormatJournalName(date, format); !strings.EqualFold(n, strings.TrimSpace(name)) {
		return "", false
	}
	return date, true
}

// PageFileFor is PageFile for a graph whose journals are named in format.
func PageFileFor(name, format string) string {
	if date, ok := ParseJournalName(name, format); ok {
		f, _ := JournalFile(date)
		return f
	}
	return "pages/" + pageFilenameFromName(name)
}

// JournalTitleFormat reads :journal/page-title-format from a config.edn,
// or gives the default.
func JournalTitleFormat(config string) string {
	if start, end, ok := topString(config, ":journal/page-title-format"); ok {
		if f := ednUnquote(config[start : end+1]); f != "" {
			return f
		}
	}
	return DefaultJournalTitleFormat
}

// SetJournalTitleFormat returns config with :journal/page-title-format set
// to format, and every other byte as it was; a config without the key
// gets it as the map's last entry.
func SetJournalTitleFormat(config, format string) string {
	const key = ":journal/page-title-format"
	val := ednString(format)
	if start, end, ok := topString(config, key); ok {
		return config[:start] + val + config[end+1:]
	}
	close := topClose(config)
	if close < 0 {
		return "{" + key + " " + val + "}\n"
	}
	before := strings.TrimRight(config[:close], " \t\r\n")
	sep := "\n " + key + " "
	if strings.HasSuffix(before, "{") {
		sep = key + " "
	}
	return before + sep + val + config[len(before):close] + config[close:]
}

// topString finds the string value of key in the top map: the offsets of
// its quotes.
func topString(s, key string) (start, end int, ok bool) {
	depth := 0
	afterKey := false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == ';':
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case c == '"':
			e := skipString(s, i)
			if afterKey && depth == 1 && e < len(s) {
				return i, e, true
			}
			i = e
			afterKey = false
		case c == '{' || c == '[' || c == '(':
			depth++
			afterKey = false
		case c == '}' || c == ']' || c == ')':
			depth--
			afterKey = false
		case c == ':' && depth == 1:
			j := i + 1
			for j < len(s) && !strings.ContainsRune(" \t\r\n,{}[]()\";", rune(s[j])) {
				j++
			}
			afterKey = s[i:j] == key
			i = j - 1
		case c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == ',':
		default:
			afterKey = false
		}
	}
	return 0, 0, false
}

// ednUnquote reads an EDN string literal, quotes included.
func ednUnquote(q string) string {
	var sb strings.Builder
	for i := 1; i < len(q)-1; i++ {
		if q[i] == '\\' && i+1 < len(q)-1 {
			i++
			switch q[i] {
			case 'n':
				sb.WriteByte('\n')
			case 't':
				sb.WriteByte('\t')
			default:
				sb.WriteByte(q[i])
			}
			continue
		}
		sb.WriteByte(q[i])
	}
	return sb.String()
}
