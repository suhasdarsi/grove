package main

import (
	"regexp"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// tokSlash is a completion of the / menu: commands, not names.
const tokSlash tokKind = 100

// slashCmd is one command of the / menu.
type slashCmd struct {
	name  string // as listed
	words string // more words it is found by
	group string // the labelled group it is listed under
}

// slashGroups are the / menu's labelled groups, in their order.
var slashGroups = []string{"Basic", "Common"}

// slashCmds is the / menu, in its order: Basic shapes a block, Common
// inserts a reference or a date.
var slashCmds = []slashCmd{
	{"TODO", "task", "Basic"}, {"DOING", "task", "Basic"}, {"DONE", "task", "Basic"},
	{"Priority A", "high", "Basic"}, {"Priority B", "medium", "Basic"}, {"Priority C", "low", "Basic"},
	{"Heading 1", "h1 title", "Basic"}, {"Heading 2", "h2", "Basic"}, {"Heading 3", "h3", "Basic"},
	{"Code block", "fence pre", "Basic"}, {"Quote", "blockquote", "Basic"},
	{"Page reference", "link [[", "Common"}, {"Block reference", "((", "Common"},
	{"Today", "date journal", "Common"}, {"Tomorrow", "date journal", "Common"}, {"Yesterday", "date journal", "Common"},
}

// slashGroup is the group a command is listed under.
func slashGroup(name string) string {
	for _, c := range slashCmds {
		if c.name == name {
			return c.group
		}
	}
	return ""
}

// findCommands lists the commands whose name or words hold query, without
// regard to case, group by group, those whose name starts with it first
// in each group.
func findCommands(query string) []acItem {
	q := strings.ToLower(strings.TrimSpace(query))
	var out []acItem
	for _, g := range slashGroups {
		var first, rest []acItem
		for _, c := range slashCmds {
			if c.group != g {
				continue
			}
			name := strings.ToLower(c.name)
			switch {
			case strings.HasPrefix(name, q):
				first = append(first, acItem{name: c.name})
			case strings.Contains(name, q) || strings.Contains(c.words, q):
				rest = append(rest, acItem{name: c.name})
			}
		}
		out = append(append(out, first...), rest...)
	}
	return out
}

// slashAt finds a / command being typed at caret on the line from ls: a /
// at the line's start or after a space, then no space up to the caret.
// start is just after the /.
func slashAt(r []rune, ls, caret int) (start int, ok bool) {
	s := caret
	for s > ls && r[s-1] != '/' && r[s-1] != ' ' && r[s-1] != '\t' {
		s--
	}
	if s > ls && r[s-1] == '/' && (s-1 == ls || r[s-2] == ' ' || r[s-2] == '\t') {
		return s, true
	}
	return 0, false
}

var (
	priorityRe = regexp.MustCompile(`^\[#[ABC]\] ?`)
	headingRe  = regexp.MustCompile(`^#{1,6} `)
)

// lead is where a block's text starts after its marker and priority:
// where a heading's # or a quote's > goes.
func lead(s string) int {
	i := 0
	if m := marker(s); m != "" {
		i = len(m)
		if i < len(s) && s[i] == ' ' {
			i++
		}
	}
	if loc := priorityRe.FindStringIndex(s[i:]); loc != nil {
		i += loc[1]
	}
	return i
}

// headingAt is a block's heading level (1 to 6, 0 for none) and the bytes
// of its "## " after the marker and priority.
func headingAt(s string) (level, from, to int) {
	i := lead(s)
	if loc := headingRe.FindStringIndex(s[i:]); loc != nil {
		return loc[1] - 1, i, i + loc[1]
	}
	return 0, 0, 0
}

// quoteAt is the bytes of a quote's "> " after the marker and priority.
func quoteAt(s string) (from, to int, ok bool) {
	i := lead(s)
	if strings.HasPrefix(s[i:], "> ") {
		return i, i + 2, true
	}
	return 0, 0, false
}

// applySlash runs command name on text, whose "/query" is the runes from
// start-1 to caret. It returns the new text, the caret, and whether a
// completion should open there (a page or block reference to fill).
// name names a day's journal page.
func applySlash(text string, start, caret int, cmd string, now time.Time, dayName func(time.Time) string) (string, int, bool) {
	r := []rune(text)
	head, tail := string(r[:start-1]), string(r[caret:])
	s, at := head+tail, len(head) // at in bytes until the end
	insert := func(ins string, back int) {
		s = s[:at] + ins + s[at:]
		at += len(ins) - back
	}
	// replace puts prefix at the lead, for the old one matched by re.
	replace := func(from int, re *regexp.Regexp, prefix string) {
		old := 0
		if loc := re.FindStringIndex(s[from:]); loc != nil {
			old = loc[1]
		}
		s = s[:from] + prefix + s[from+old:]
		if at >= from+old {
			at += len(prefix) - old
		} else if at > from {
			at = from + len(prefix)
		}
	}
	reopen := false
	switch cmd {
	case "TODO", "DOING", "DONE":
		old := 0
		if m := marker(s); m != "" {
			old = len(m)
			if old < len(s) && s[old] == ' ' {
				old++
			}
		}
		s = cmd + " " + s[old:]
		at = max(at-old, 0) + len(cmd) + 1
	case "Priority A", "Priority B", "Priority C":
		i := 0
		if m := marker(s); m != "" {
			i = len(m)
			if i < len(s) && s[i] == ' ' {
				i++
			}
		}
		replace(i, priorityRe, "[#"+cmd[len(cmd)-1:]+"] ")
	case "Heading 1", "Heading 2", "Heading 3":
		n := int(cmd[len(cmd)-1] - '0')
		replace(lead(s), headingRe, strings.Repeat("#", n)+" ")
	case "Quote":
		replace(lead(s), regexp.MustCompile(`^> `), "> ")
	case "Page reference":
		insert("[[]]", 2)
		reopen = true
	case "Block reference":
		insert("(())", 2)
		reopen = true
	case "Today", "Tomorrow", "Yesterday":
		d := map[string]int{"Today": 0, "Tomorrow": 1, "Yesterday": -1}[cmd]
		insert("[["+dayName(now.AddDate(0, 0, d))+"]]", 0)
	case "Code block":
		pre := ""
		if at > 0 && s[at-1] != '\n' {
			pre = "\n"
		}
		post := ""
		if at < len(s) && s[at] != '\n' { // text after: below the closing fence, never on its line
			post = "\n"
			s = s[:at] + strings.TrimLeft(s[at:], " ")
		}
		insert(pre+"```\n\n```"+post, 4+len(post))
	}
	return s, runeLen(s[:at]), reopen
}

// slashIcons is each command's 16px icon.
var slashIcons = map[string]string{
	"TODO": "square", "DOING": "hourglass", "DONE": "square-check-big",
	"Priority A": "flag", "Priority B": "flag", "Priority C": "flag",
	"Page reference": "file-text", "Block reference": "link",
	"Today": "calendar", "Tomorrow": "calendar-plus", "Yesterday": "calendar-minus",
	"Heading 1": "heading", "Heading 2": "heading", "Heading 3": "heading", "Code block": "code", "Quote": "quote",
}

// slashGlyph is a command's icon.
func slashGlyph(c *ui.Context, th *theme, name string) {
	iconEl(c.Key("glyph"), slashIcons[name], th.text2)
}

// dayName is the name of t's journal page.
func (a *app) dayName(t time.Time) string {
	return a.g.dayName(t.Format("2006-01-02"))
}
