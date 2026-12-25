package core

import (
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// A field's type, declared on the tag's page under the field's line in
// the definition block, in lines a person can type:
//
//   - Supertag fields
//     supertag-template:: true
//   - Status: Draft
//   - type: choice
//   - options: Draft, In review, Published
//   - Published:
//   - type: date
//
// A field with no type line, or a type Grove doesn't know, is text, as
// every field was before types. Values in notes are written as before;
// declaring a type rewrites nothing. A value that does not fit its type
// is still the value: shown as written, never changed on its own.
const (
	TypeText     = "text"
	TypeChoice   = "choice"       // single select: one of the options
	TypeMulti    = "multi-select" // any of the options, comma separated
	TypeDate     = "date"
	TypeNumber   = "number"
	TypeCheckbox = "checkbox"
	TypeURL      = "url"
	TypeEmail    = "email"
	TypeRef      = "reference" // what has one type (reference.go)
)

// FieldTypes are the types a field can have, in the order menus list them.
var FieldTypes = []string{TypeText, TypeNumber, TypeChoice, TypeMulti, TypeDate, TypeCheckbox, TypeURL, TypeEmail, TypeRef}

// typeAliases are the other words a type line may use for a type: what
// people call them elsewhere. Grove writes the type's own word.
var typeAliases = map[string]string{
	"string": TypeText, "select": TypeChoice, "single select": TypeChoice, "single-select": TypeChoice,
	"multiselect": TypeMulti, "multi select": TypeMulti, "multi": TypeMulti, "e-mail": TypeEmail, "ref": TypeRef,
}

// TypeNamed is the type a type line's word names, and whether it names
// one: a type's own word or an alias, ignoring case.
func TypeNamed(word string) (string, bool) {
	w := strings.ToLower(strings.TrimSpace(word))
	for _, t := range FieldTypes {
		if w == t {
			return t, true
		}
	}
	t, ok := typeAliases[w]
	return t, ok
}

// HasOptions is whether a type picks from the field's options.
func HasOptions(typ string) bool { return typ == TypeChoice || typ == TypeMulti }

// Checkbox values: what Grove writes for a ticked and an unticked box.
const (
	CheckboxYes = "Yes"
	CheckboxNo  = "No"
)

// readFieldType reads a definition row's "type:", "options:" and "from:"
// lines. A relation as older versions wrote one ("type: relation" with a
// "relation-tag:") is a reference to that type; a relation to any page and
// a rollup are text, as is a reference that names no type.
func readFieldType(row *Block) (typ string, options []string, from string) {
	typ = TypeText
	relation, relationTag := false, ""
	for _, child := range row.Children {
		key, value, ok := strings.Cut(firstLineOf(child.Content), ":")
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "type":
			if t, ok := TypeNamed(value); ok {
				typ, relation = t, false
			} else if strings.EqualFold(strings.TrimSpace(value), "relation") {
				relation = true
			}
		case "options":
			options = SplitOptions(value)
		case "from":
			from = typeWord(value)
		case "relation-tag":
			relationTag = typeWord(value)
		}
	}
	if relation && relationTag != "" {
		typ, from = TypeRef, relationTag
	}
	switch {
	case typ != TypeRef:
		from = ""
	case from == "":
		typ = TypeText
	}
	return typ, options, from
}

// SplitOptions reads an options line's list: comma-separated, spaces at
// the ends dropped, empty and repeated (ignoring case) options left out.
func SplitOptions(s string) []string {
	var out []string
	for _, o := range strings.Split(s, ",") {
		o = strings.TrimSpace(o)
		if o == "" || optionIndex(out, o) >= 0 {
			continue
		}
		out = append(out, o)
	}
	return out
}

func optionIndex(options []string, v string) int {
	v = strings.TrimSpace(v)
	for i, o := range options {
		if strings.EqualFold(o, v) {
			return i
		}
	}
	return -1
}

// TypeOf is the field's type: text when none is declared.
func (f Field) TypeOf() string {
	if f.Type == "" {
		return TypeText
	}
	return f.Type
}

// Fit reads value as the field's type: the value as Grove writes it
// (the option's own spelling, Yes or No) and whether it fits. An empty
// value fits every type. format is the graph's journal title format,
// for dates written as journal links.
func (f Field) Fit(value, format string) (string, bool) {
	v := strings.TrimSpace(value)
	if v == "" {
		return "", true
	}
	switch f.TypeOf() {
	case TypeChoice:
		if i := optionIndex(f.Options, v); i >= 0 {
			return f.Options[i], true
		}
		return v, false
	case TypeMulti: // in the field's order, each once, spelled as its option
		on := make([]bool, len(f.Options))
		for _, part := range MultiValues(v) {
			i := optionIndex(f.Options, part)
			if i < 0 {
				return v, false
			}
			on[i] = true
		}
		var out []string
		for i, o := range f.Options {
			if on[i] {
				out = append(out, o)
			}
		}
		return strings.Join(out, ", "), true
	case TypeNumber:
		_, ok := NumberValue(v)
		return v, ok
	case TypeURL:
		return v, isURL(v)
	case TypeEmail:
		return v, isEmail(v)
	case TypeCheckbox:
		switch strings.ToLower(v) {
		case "yes", "true":
			return CheckboxYes, true
		case "no", "false":
			return CheckboxNo, true
		}
		return v, false
	case TypeDate:
		_, ok := DateOf(v, format)
		return v, ok
	}
	return v, true
}

// MultiValues is a multi-select value's options as written: comma
// separated, spaces at the ends dropped, empty parts left out.
func MultiValues(value string) []string {
	var out []string
	for _, part := range strings.Split(value, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// isURL is whether v reads as a web address: a scheme with a host
// (https://example.com), a mailto: address, or a bare domain
// (example.com/path, example.com:8080); never spaces.
func isURL(v string) bool {
	if v == "" || strings.ContainsAny(v, " \t\n<>\"") {
		return false
	}
	if hasScheme(v) {
		u, err := url.Parse(v)
		if err != nil {
			return false
		}
		if strings.EqualFold(u.Scheme, "mailto") {
			return isEmail(u.Opaque)
		}
		return u.Host != ""
	}
	u, err := url.Parse("https://" + v)
	return err == nil && u.User == nil && isDomain(u.Hostname())
}

// hasScheme is whether v starts with a scheme a URL value is written
// with: name:// or mailto:. A word and a colon (TODO:fix, localhost:3000)
// is none.
func hasScheme(v string) bool {
	if strings.HasPrefix(strings.ToLower(v), "mailto:") {
		return true
	}
	scheme, _, ok := strings.Cut(v, "://")
	return ok && scheme != "" && !strings.ContainsAny(scheme, "/.:?#")
}

// isDomain is whether host is a domain name with a dot: labels of
// letters, digits and hyphens, the last of two letters or more.
func isDomain(host string) bool {
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return false
	}
	for _, l := range labels {
		if l == "" || strings.HasPrefix(l, "-") || strings.HasSuffix(l, "-") {
			return false
		}
		for _, r := range l {
			if !(r == '-' || r >= '0' && r <= '9' || unicode.IsLetter(r)) {
				return false
			}
		}
	}
	tld := labels[len(labels)-1]
	if len([]rune(tld)) < 2 {
		return false
	}
	for _, r := range tld {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

// isEmail is whether v reads as an email address: one @, something
// before it, a host with a dot after it, no spaces.
func isEmail(v string) bool {
	local, host, ok := strings.Cut(v, "@")
	return ok && local != "" && !strings.ContainsAny(v, " \t\n<>,;") && !strings.Contains(host, "@") &&
		strings.Contains(host, ".") && !strings.HasPrefix(host, ".") && !strings.HasSuffix(host, ".")
}

// URLOf is the address to open for a URL or email value that fits: a
// bare host gains https://, an email mailto:.
func URLOf(typ, value string) string {
	v := strings.TrimSpace(value)
	switch {
	case typ == TypeEmail && !strings.HasPrefix(strings.ToLower(v), "mailto:"):
		return "mailto:" + v
	case typ == TypeURL:
		if hasScheme(v) {
			return v
		}
		return "https://" + v
	}
	return v
}

// Checked is whether a checkbox value is ticked.
func Checked(value string) bool {
	v := strings.ToLower(strings.TrimSpace(value))
	return v == "yes" || v == "true"
}

func NumberValue(v string) (float64, bool) {
	n, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	return n, err == nil && !math.IsNaN(n) && !math.IsInf(n, 0)
}

// DateOf reads a date value: 2026-12-05, a journal's name in format, or
// either as a link ([[2026-12-05]], [[Dec 5th, 2026]]). It gives the day
// as "2006-01-02".
func DateOf(value, format string) (string, bool) {
	v := strings.TrimSpace(value)
	if strings.HasPrefix(v, "[[") && strings.HasSuffix(v, "]]") {
		v = strings.TrimSpace(v[2 : len(v)-2])
	}
	if _, err := time.Parse("2006-01-02", v); err == nil {
		return v, true
	}
	return ParseJournalName(v, format)
}

// Allowed says what values the field takes, for a refusal.
func (f Field) Allowed(format string) string {
	switch f.TypeOf() {
	case TypeChoice:
		if len(f.Options) == 0 {
			return "one of its options, and it has none yet"
		}
		return "one of: " + strings.Join(f.Options, ", ")
	case TypeMulti:
		if len(f.Options) == 0 {
			return "any of its options, and it has none yet"
		}
		return "any of: " + strings.Join(f.Options, ", ") + " (separated by commas)"
	case TypeNumber:
		return "a number, such as 3 or 4.5"
	case TypeURL:
		return "a web address, such as https://example.com or example.com/page"
	case TypeEmail:
		return "an email address, such as sam@example.com"
	case TypeCheckbox:
		return CheckboxYes + " or " + CheckboxNo
	case TypeDate:
		day, _ := FormatJournalName("2026-12-05", format)
		return "a date, such as 2026-12-05 or [[" + day + "]]"
	}
	return "any text"
}

// Refusal is the error for a value the field does not take.
func (f Field) Refusal(value, format string) error {
	return fmt.Errorf("%q is not a value %s takes: it takes %s", strings.TrimSpace(value), f.Name, f.Allowed(format))
}

// MatchValue is whether a field's value is the one a filter asks for.
// A choice's is the editor's and the sort's rule: the same text ignoring
// case and spaces at the ends, so [[Draft]] is not Draft. Other fields
// match the same text ignoring case, spaces at the ends and [[ ]] around
// it (SameFieldValue), or, typed, the same number, box or day however
// each is written.
func (f Field) MatchValue(actual, want, format string) bool {
	if f.TypeOf() == TypeChoice {
		return strings.TrimSpace(actual) != "" && strings.EqualFold(strings.TrimSpace(actual), strings.TrimSpace(want))
	}
	if f.TypeOf() == TypeMulti { // has the option asked for (or, given several, has them all)
		have := MultiValues(actual)
		wanted := MultiValues(want)
		if len(have) == 0 || len(wanted) == 0 {
			return false
		}
		for _, w := range wanted {
			if optionIndex(have, w) < 0 {
				return false
			}
		}
		return true
	}
	if SameFieldValue(actual, want) {
		return true
	}
	if strings.TrimSpace(actual) == "" {
		return false
	}
	switch f.TypeOf() {
	case TypeNumber:
		a, okA := NumberValue(actual)
		b, okB := NumberValue(want)
		return okA && okB && a == b
	case TypeCheckbox:
		a, okA := f.Fit(actual, format)
		b, okB := f.Fit(want, format)
		return okA && okB && a == b
	case TypeDate:
		a, okA := DateOf(actual, format)
		b, okB := DateOf(want, format)
		return okA && okB && a == b
	}
	return false
}

// SortKey is a value read for sorting by its field's type.
type SortKey struct {
	rank int     // 0 fits its type, 1 does not, 2 empty
	n    float64 // a number, an option's place, a box (0 or 1)
	s    string  // a day, or text in lower case
}

// Key reads value for sorting: numbers by number, days by day, options
// in the order the field lists them, boxes unticked first, text by text
// ignoring case. Values that don't fit their type sort after those that
// do, by text; empty values last.
func (f Field) Key(value, format string) SortKey {
	v := strings.TrimSpace(value)
	if v == "" {
		return SortKey{rank: 2}
	}
	k := SortKey{s: strings.ToLower(v)}
	switch f.TypeOf() {
	case TypeChoice:
		if i := optionIndex(f.Options, v); i >= 0 {
			return SortKey{n: float64(i)}
		}
	case TypeMulti: // by its first option's place, then the rest as written
		if fit, ok := f.Fit(v, format); ok {
			first, _, _ := strings.Cut(fit, ",")
			return SortKey{n: float64(optionIndex(f.Options, first)), s: strings.ToLower(fit)}
		}
	case TypeURL, TypeEmail:
		if _, ok := f.Fit(v, format); ok {
			return k
		}
	case TypeNumber:
		if n, ok := NumberValue(v); ok {
			return SortKey{n: n}
		}
	case TypeCheckbox:
		if c, ok := f.Fit(v, format); ok {
			return SortKey{n: map[bool]float64{true: 1}[c == CheckboxYes]}
		}
	case TypeDate:
		if d, ok := DateOf(v, format); ok {
			return SortKey{s: d}
		}
	default:
		return k
	}
	k.rank = 1
	return k
}

// Empty is whether the key is an empty value's.
func (k SortKey) Empty() bool { return k.rank == 2 }

// ID names the value the key reads: two values have one ID exactly when
// they tie (-2.5 and -2.50, Draft and draft, a day however written), and
// an empty value's is none other's.
func (k SortKey) ID() string {
	if k.n == 0 {
		k.n = 0 // -0 is 0
	}
	return strconv.Itoa(k.rank) + " " + strconv.FormatFloat(k.n, 'g', -1, 64) + " " + k.s
}

// CompareKeysDir is CompareKeys, descending when desc: values that fit
// their type still come first, and empty values last.
func CompareKeysDir(a, b SortKey, desc bool) int {
	c := CompareKeys(a, b)
	if desc && a.rank == b.rank {
		c = -c
	}
	return c
}

// CompareKeys orders two keys of one field, ascending; values that don't
// fit their type after those that do, empty values last. Values that are
// the same for their type (an option however it is spelled, text in any
// case) tie: a stable sort keeps them in the order they came.
func CompareKeys(a, b SortKey) int {
	switch {
	case a.rank != b.rank:
		return a.rank - b.rank
	case a.n < b.n:
		return -1
	case a.n > b.n:
		return 1
	}
	return strings.Compare(a.s, b.s)
}
