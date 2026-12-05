package core

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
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
	TypeChoice   = "choice"
	TypeDate     = "date"
	TypeNumber   = "number"
	TypeCheckbox = "checkbox"
)

// FieldTypes are the types a field can have, in the order menus list them.
var FieldTypes = []string{TypeText, TypeChoice, TypeDate, TypeNumber, TypeCheckbox}

// Checkbox values: what Grove writes for a ticked and an unticked box.
const (
	CheckboxYes = "Yes"
	CheckboxNo  = "No"
)

// readFieldType reads a definition row's "type:" and "options:" lines.
func readFieldType(row *Block) (typ string, options []string) {
	typ = TypeText
	for _, child := range row.Children {
		key, value, ok := strings.Cut(firstLineOf(child.Content), ":")
		if !ok {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "type":
			v := strings.ToLower(strings.TrimSpace(value))
			for _, t := range FieldTypes {
				if v == t {
					typ = t
				}
			}
		case "options":
			options = SplitOptions(value)
		}
	}
	return typ, options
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
	case TypeNumber:
		_, ok := parseNumber(v)
		return v, ok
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

// Checked is whether a checkbox value is ticked.
func Checked(value string) bool {
	v := strings.ToLower(strings.TrimSpace(value))
	return v == "yes" || v == "true"
}

func parseNumber(v string) (float64, bool) {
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
	case TypeNumber:
		return "a number, such as 3 or 4.5"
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
	if SameFieldValue(actual, want) {
		return true
	}
	if strings.TrimSpace(actual) == "" {
		return false
	}
	switch f.TypeOf() {
	case TypeNumber:
		a, okA := parseNumber(actual)
		b, okB := parseNumber(want)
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
	case TypeNumber:
		if n, ok := parseNumber(v); ok {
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
