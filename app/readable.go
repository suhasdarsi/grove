package main

import (
	"html"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

// readable is a note's text as a reader reads it, for a card's title and
// preview: what the outline shows at rest, without any of its markup.
// It is read structurally, construct by construct, never by patterns over
// flattened text:
//
//   - a Markdown link [label](url "title") is its label (brackets nested
//     in the label, parentheses in the URL and a title all read);
//   - an image ![alt](url) is its alt text, or nothing;
//   - [[a [[b]]]] is the names, plain; #tag and #[[tag]] are #tag;
//   - ((id)) is the referenced block's text, read the same way, or
//     nothing when there is none;
//   - {{embed …}}, {{query …}} and every other macro are nothing;
//   - a URL (scheme://, www., <autolink>, <mailto:…>) is its host, never
//     the user or password in it;
//   - HTML tags go, entities are decoded;
//   - `code` is its text; a ``` fence's lines are their text, the fence
//     lines themselves go;
//   - **, ~~, ^^, ==, *, _ and a [#A] priority go, their text stays.
//
// Lines are joined with a space and runs of space made one. max bounds
// the result: reading stops once it is reached, at the end of a
// construct, and a longer text is cut at a word (else a rune), so a cut
// never leaves half of anything. drop is a tag left out (a card's own).
func (a *app) readable(s string, max int, drop string) string {
	r := &reader{max: max, drop: drop, resolve: a.g.resolve, name: a.g.supertagName}
	fence := false
	for i, line := range strings.Split(s, "\n") {
		if r.full() {
			break
		}
		if strings.HasPrefix(strings.TrimLeft(line, " \t"), "```") {
			fence = !fence
			continue
		}
		if i > 0 {
			r.space()
		}
		if fence {
			r.write(line)
			continue
		}
		r.inline(line)
	}
	return r.text()
}

type reader struct {
	out     strings.Builder
	max     int
	drop    string
	resolve func(id string) string
	name    func(tag string) string
	depth   int  // block references followed
	gap     bool // a space is due before the next text
}

func (r *reader) full() bool { return r.max > 0 && r.out.Len() >= r.max }

func (r *reader) space() { r.gap = r.out.Len() > 0 }

// write adds plain text, its runs of space made one.
func (r *reader) write(s string) {
	for _, ch := range s {
		if unicode.IsSpace(ch) {
			r.space()
			continue
		}
		if r.gap {
			r.out.WriteByte(' ')
			r.gap = false
		}
		r.out.WriteRune(ch)
	}
}

// text is what was read, cut to max at a word (else a rune).
func (r *reader) text() string {
	s := r.out.String()
	if r.max <= 0 || len(s) <= r.max {
		return s
	}
	n := r.max
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	if k := strings.LastIndexByte(s[:n], ' '); k > n*3/4 {
		n = k
	}
	return strings.TrimRight(s[:n], " ")
}

// inline reads one line's constructs.
func (r *reader) inline(s string) {
	plain := 0 // s[plain:i] is text not yet written
	flush := func(i int) {
		if i > plain {
			r.write(s[plain:i])
		}
	}
	i := 0
	for i < len(s) {
		if r.full() {
			return
		}
		if strings.IndexByte(starts, s[i]) < 0 && !(isLetterByte(s[i]) && (i == 0 || !isWordByte(s[i-1])) && urlLen(s[i:]) > 0) {
			i++
			continue
		}
		flush(i) // the text before it first: a construct writes as it reads
		plain = i
		next, ok := r.construct(s, i)
		if !ok {
			i++
			continue
		}
		i, plain = next, next
	}
	flush(len(s))
}

// starts are the bytes a construct can start with (and a URL's letter).
const starts = "`{![#(<*_~^=&"

// construct reads the construct at s[i], if one starts there: where it
// ends, and whether it was one.
func (r *reader) construct(s string, i int) (int, bool) {
	at := func(p string) bool { return strings.HasPrefix(s[i:], p) }
	wordBefore := i > 0 && isWordByte(s[i-1])
	switch c := s[i]; {
	case c == '`':
		if j := strings.IndexByte(s[i+1:], '`'); j > 0 {
			r.write(s[i+1 : i+1+j])
			return i + 2 + j, true
		}
	case at("{{"):
		if j := closing(s, i, "{{", "}}"); j > 0 {
			return j + 2, true // a macro: an embed, a query, … shows nothing
		}
	case at("!["):
		if j := closeBracket(s, i+1); j > 0 && j+1 < len(s) && s[j+1] == '(' {
			if k := closeParen(s, j+1); k > 0 {
				r.inline(s[i+2 : j]) // the alt text
				return k + 1, true
			}
		}
	case at("#[["):
		if j := closing(s, i+1, "[[", "]]"); j > 0 {
			r.tag(s[i+3 : j])
			return j + 2, true
		}
	case at("[["):
		if j := closing(s, i, "[[", "]]"); j > 0 {
			r.inline(s[i+2 : j]) // nested names read the same way
			return j + 2, true
		}
	case at("[#") && i+3 < len(s) && strings.IndexByte("ABC", s[i+2]) >= 0 && s[i+3] == ']':
		return i + 4, true
	case c == '[':
		if j := closeBracket(s, i); j > 0 && j+1 < len(s) && s[j+1] == '(' {
			if k := closeParen(s, j+1); k > 0 {
				r.inline(s[i+1 : j]) // the label
				return k + 1, true
			}
		}
	case at("(("):
		if j := strings.Index(s[i+2:], "))"); j > 0 {
			if r.depth < 3 && r.resolve != nil {
				if t := r.resolve(strings.TrimSpace(s[i+2 : i+2+j])); t != "" {
					r.depth++
					r.inline(firstLine(t))
					r.depth--
				}
			}
			return i + 4 + j, true
		}
	case c == '<':
		if j := strings.IndexByte(s[i+1:], '>'); j > 0 {
			in := s[i+1 : i+1+j]
			switch {
			case !strings.ContainsAny(in, " \t") && (strings.Contains(in, "://") || strings.HasPrefix(strings.ToLower(in), "mailto:")):
				r.write(hostOf(in))
				return i + 2 + j, true
			case isHTMLTag(in):
				return i + 2 + j, true
			}
		}
	case c == '&':
		j := i + 1
		for j < len(s) && j-i <= 10 && (isLetterByte(s[j]) || s[j] >= '0' && s[j] <= '9' || s[j] == '#') {
			j++
		}
		if j < len(s) && s[j] == ';' && j > i+1 {
			if d := html.UnescapeString(s[i : j+1]); d != s[i:j+1] {
				r.write(d)
				return j + 1, true
			}
		}
	case c == '#' && (i == 0 || strings.IndexByte(" \t(*_", s[i-1]) >= 0):
		j := i + 1
		for j < len(s) {
			ch, n := utf8.DecodeRuneInString(s[j:])
			if !isTagChar(ch) {
				break
			}
			j += n
		}
		if j > i+1 {
			r.tag(s[i+1 : j])
			return j, true
		}
	case !wordBefore && isLetterByte(c):
		if n := urlLen(s[i:]); n > 0 {
			r.write(hostOf(s[i : i+n]))
			return i + n, true
		}
	case at("**") || at("~~") || at("^^") || at("=="):
		if j := strings.Index(s[i+2:], s[i:i+2]); j > 0 {
			r.inline(s[i+2 : i+2+j])
			return i + 4 + j, true
		}
	case (c == '*' || c == '_') && !wordBefore && i+1 < len(s) && s[i+1] != ' ':
		if j := strings.IndexByte(s[i+1:], c); j > 0 {
			end := i + 1 + j
			if s[end-1] != ' ' && (end+1 >= len(s) || !isWordByte(s[end+1])) {
				r.inline(s[i+1 : end])
				return end + 1, true
			}
		}
	}
	return i, false
}

// tag writes #name, unless it is the tag left out.
func (r *reader) tag(name string) {
	name = strings.TrimSpace(name)
	if name == "" || r.drop != "" && strings.EqualFold(r.name(name), r.name(r.drop)) {
		r.space()
		return
	}
	r.write("#" + r.name(name))
}

// closing is the index of the close that ends the open at s[i], counting
// nested pairs; -1 when there is none.
func closing(s string, i int, open, close string) int {
	depth := 0
	for j := i; j < len(s); {
		switch {
		case strings.HasPrefix(s[j:], open):
			depth++
			j += len(open)
		case strings.HasPrefix(s[j:], close):
			depth--
			if depth == 0 {
				return j
			}
			j += len(close)
		default:
			j++
		}
	}
	return -1
}

// closeBracket is the ] that closes the [ at s[i], brackets nested.
func closeBracket(s string, i int) int {
	depth := 0
	for j := i; j < len(s); j++ {
		switch s[j] {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return j
			}
		}
	}
	return -1
}

// closeParen is the ) that closes the ( at s[i]: parentheses in the URL
// nested, a "title" read past.
func closeParen(s string, i int) int {
	depth := 0
	for j := i; j < len(s); j++ {
		switch s[j] {
		case '"':
			if k := strings.IndexByte(s[j+1:], '"'); k >= 0 {
				j += k + 1
			}
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return j
			}
		}
	}
	return -1
}

// urlLen is the length of the URL s starts with (scheme:// or www.), its
// trailing punctuation and an unmatched ) left off; 0 when none.
func urlLen(s string) int {
	n := 0
	switch {
	case len(s) > 4 && strings.EqualFold(s[:4], "www."):
		n = 4
	default:
		k := 0
		for k < len(s) && (isLetterByte(s[k]) || k > 0 && (s[k] >= '0' && s[k] <= '9' || s[k] == '+' || s[k] == '.' || s[k] == '-')) {
			k++
		}
		if k == 0 || !strings.HasPrefix(s[k:], "://") {
			return 0
		}
		n = k + 3
	}
	end := n
	for end < len(s) && !unicode.IsSpace(rune(s[end])) && s[end] != '<' {
		end++
	}
	if end == n {
		return 0
	}
	for end > n {
		switch ch := s[end-1]; {
		case strings.IndexByte(".,;:!?'\"", ch) >= 0:
			end--
			continue
		case ch == ')' && strings.Count(s[:end], "(") < strings.Count(s[:end], ")"):
			end--
			continue
		}
		break
	}
	return end
}

// hostOf is a URL as a card shows it: its host, without "www." and never
// with a user or password; a mailto: is its address's domain.
func hostOf(u string) string {
	if len(u) >= 7 && strings.EqualFold(u[:7], "mailto:") {
		_, domain, _ := strings.Cut(u[7:], "@")
		domain, _, _ = strings.Cut(domain, "?")
		return domain
	}
	if strings.HasPrefix(strings.ToLower(u), "www.") {
		u = "http://" + u
	}
	p, err := url.Parse(u)
	if err != nil || p.Hostname() == "" {
		return ""
	}
	return strings.TrimPrefix(p.Hostname(), "www.")
}

// isHTMLTag is whether in (between < and >) is an HTML tag: <b>, </b>,
// <br/>, <span class="x">.
func isHTMLTag(in string) bool {
	in = strings.TrimPrefix(in, "/")
	return in != "" && isLetterByte(in[0])
}

func isLetterByte(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func isWordByte(c byte) bool { return isLetterByte(c) || c >= '0' && c <= '9' || c >= 0x80 }
