package core

import "strings"

// A live query is one block: a lone tag, a pipe, then a condition and
// optionally a sort and a group — "#Tag | Field = value | sort Field desc
// | group Field". ParseQuery is the one reader of it: the app runs what it
// reads, and a field's rename rewrites only what it reads as valid.

// Query is a live query as read.
type Query struct {
	Tag, Field, Value string
	Sort, Group       string // "| sort Field [asc|desc]", "| group Field" after the condition
	Desc              bool
	Valid             bool // runs as written; else it is shown as invalid
}

// ParseQuery reads content as a live query. ok is false when it is not
// one at all (no lone tag before a pipe); Valid says whether it runs.
func ParseQuery(content string) (q Query, ok bool) {
	line := strings.TrimSpace(firstLineOf(content))
	head, expression, pipe := strings.Cut(line, "|")
	if !pipe {
		return Query{}, false
	}
	head = strings.TrimSpace(head)
	var tag string
	switch {
	case strings.HasPrefix(head, "#[[") && strings.HasSuffix(head, "]]"):
		tag = strings.TrimSpace(head[3 : len(head)-2])
		if strings.ContainsAny(tag, "[]") {
			return Query{}, false
		}
	case strings.HasPrefix(head, "#") && !strings.ContainsAny(head, " \t"):
		ScanTags(head, func(name string) { tag = name })
		if "#"+tag != head {
			return Query{}, false
		}
	}
	if tag == "" {
		return Query{}, false
	}
	segments, closed := QuerySegments(expression)
	field, value, equal := strings.Cut(segments[0], "=")
	q = Query{Tag: tag, Field: strings.TrimSpace(field), Value: strings.TrimSpace(value)}
	quoted := strings.HasPrefix(q.Value, `"`)
	if quoted { // "A | B": a value that holds a pipe; nothing after its closing quote
		inner, after, _ := strings.Cut(q.Value[1:], `"`)
		q.Value, quoted = inner, strings.TrimSpace(after) == ""
	}
	q.Valid = equal && closed && (quoted || !strings.HasPrefix(strings.TrimSpace(value), `"`)) && q.Field != "" && q.Value != "" &&
		!strings.ContainsAny(q.Field, "[]") && !strings.ContainsAny(strings.TrimSpace(content), "\r\n")
	for _, seg := range segments[1:] { // "sort Field [asc|desc]", "group Field": once each
		verb, arg, _ := strings.Cut(strings.TrimSpace(seg), " ")
		arg = strings.TrimSpace(arg)
		switch strings.ToLower(verb) {
		case "sort":
			if q.Sort != "" {
				q.Valid = false
			}
			if name, dir, ok := cutLastWord(arg); ok && (strings.EqualFold(dir, "desc") || strings.EqualFold(dir, "asc")) {
				arg, q.Desc = name, strings.EqualFold(dir, "desc")
			}
			q.Sort = arg
		case "group":
			if q.Group != "" {
				q.Valid = false
			}
			q.Group = arg
		default:
			q.Valid = false
		}
		if arg == "" || strings.ContainsAny(arg, "[]") {
			q.Valid = false
		}
	}
	return q, true
}

// cutLastWord splits s at its last space: "Published at desc" is
// "Published at" and "desc".
func cutLastWord(s string) (string, string, bool) {
	i := strings.LastIndexByte(s, ' ')
	if i < 0 {
		return s, "", false
	}
	return strings.TrimSpace(s[:i]), s[i+1:], true
}
