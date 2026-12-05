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
//     in the label, balanced parentheses in the URL, a <url> with spaces,
//     a "title", 'title' or (title), and backslash-escaped delimiters all
//     read);
//   - an image ![alt](url) is its alt text, or nothing;
//   - [[a [[b]]]] is the names, plain; #tag and #[[tag]] are #tag;
//   - ((id)) is the referenced block's text, read the same way, or
//     nothing when there is none;
//   - {{embed …}}, {{query …}} and every other macro are nothing;
//   - a URL (scheme://, www., <autolink>, <mailto:…>) is its host, never
//     the user or password in it; it ends at a space or punctuation of
//     any script, and may follow text of any script;
//   - HTML tags go (a quoted attribute may hold a >), entities are
//     decoded;
//   - `code` and a ``` fence's lines are their text, URLs and links in
//     them read as above; the fence lines themselves go;
//   - **, ~~, ^^, ==, *, _ and a [#A] priority go, their text stays;
//   - a backslash before punctuation goes, the punctuation stays.
//
// A reference-style link, [One][ref], stays as written: its definition
// is elsewhere in the page, and the brackets say there is a link.
//
// Reading is linear in the text, and at most readBudget bytes of it are
// read (readTotal with the blocks referenced): each line is scanned once
// for its bracket pairs and its next delimiters, and every construct is
// found from those, so no input makes a card slow.
//
// Lines are joined with a space and runs of space made one. max bounds
// the result: reading stops once it is reached, and a longer text is cut
// at a word (else between graphemes), so a cut never leaves half of
// anything. A text cut, or not read to its end, ends in one ellipsis.
// Whatever the input, no [[, ]], ](, {{ or :// reaches the result. drop is
// a tag left out (a card's own).
func (a *app) readable(s string, max int, drop string) string {
	return readText(s, max, drop, a.g.resolve, a.g.supertagName)
}

const (
	readBudget = 4 << 10        // bytes of a text read; the rest is not looked at
	readTotal  = 4 * readBudget // bytes read in all, referenced blocks included
)

func readText(s string, max int, drop string, resolve, name func(string) string) string {
	r := &reader{max: max, drop: drop, resolve: resolve, name: name}
	if r.name == nil {
		r.name = func(s string) string { return s }
	}
	s = r.budget(s)
	fence := false
	for first := true; ; first = false {
		line, rest, more := strings.Cut(s, "\n")
		if r.full() {
			r.more = r.more || strings.TrimSpace(s) != ""
			break
		}
		if strings.HasPrefix(strings.TrimLeft(line, " \t"), "```") {
			fence = !fence
		} else {
			if !first {
				r.space()
			}
			r.line(line, fence)
		}
		if !more {
			break
		}
		s = rest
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
	read    int  // bytes taken in, references included
	gap     bool // a space is due before the next text
	more    bool // text was left unread: the result ends in an ellipsis
	p1, p2  rune // the last two runes written
}

// budget is s cut to what may still be read, on a rune boundary.
func (r *reader) budget(s string) string {
	n := min(len(s), readBudget, max(readTotal-r.read, 0))
	if n < len(s) {
		for n > 0 && !utf8.RuneStart(s[n]) {
			n--
		}
		s, r.more = s[:n], true
	}
	r.read += len(s)
	return s
}

func (r *reader) full() bool { return r.max > 0 && r.out.Len() >= r.max }

func (r *reader) space() { r.gap = r.out.Len() > 0 }

// write adds plain text, its runs of space made one. It is the last
// guard: a rune that would make [[, ]], ](, {{ or :// is left out, so
// an unmatched delimiter never reads as markup.
func (r *reader) write(s string) {
	for _, ch := range s {
		if unicode.IsSpace(ch) {
			r.space()
			continue
		}
		if r.gap {
			r.emit(' ')
			r.gap = false
		}
		if r.p1 == '[' && ch == '[' || r.p1 == ']' && (ch == ']' || ch == '(') || r.p1 == '{' && ch == '{' ||
			r.p2 == ':' && r.p1 == '/' && ch == '/' {
			continue
		}
		r.emit(ch)
	}
}

func (r *reader) emit(ch rune) {
	r.out.WriteRune(ch)
	r.p2, r.p1 = r.p1, ch
}

// text is what was read, cut to max at a word (else between graphemes),
// with one ellipsis when anything was cut or left unread.
func (r *reader) text() string {
	s := r.out.String()
	if r.max > 0 && len(s) > r.max {
		s, r.more = cutText(s, r.max-len("…")), true
	}
	if r.more && s != "" {
		s = strings.TrimRight(s, " .,;:…") + "…"
	}
	return s
}

// cutText is s cut to at most n bytes: at a space in its last quarter,
// else between graphemes (a letter keeps its combining marks), else at a
// rune.
func cutText(s string, n int) string {
	if n <= 0 {
		return ""
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	rune0 := n
	for n > 0 {
		next, _ := utf8.DecodeRuneInString(s[n:])
		prev, k := utf8.DecodeLastRuneInString(s[:n])
		if !joins(next) && prev != '‍' {
			break
		}
		n -= k
	}
	if n == 0 { // one grapheme longer than the cap
		n = rune0
	}
	if k := strings.LastIndexByte(s[:n], ' '); k > n*3/4 {
		n = k
	}
	return strings.TrimRight(s[:n], " ")
}

// joins is whether ch belongs to the grapheme before it: a combining
// mark, a joiner, a variation selector, a skin tone or an emoji tag.
func joins(ch rune) bool {
	return unicode.In(ch, unicode.Mn, unicode.Me, unicode.Mc) || ch == '‍' ||
		ch >= 0xfe00 && ch <= 0xfe0f || ch >= 0x1f3fb && ch <= 0x1f3ff || ch >= 0xe0020 && ch <= 0xe007f
}

// scan is a line's structure, found in two passes: which characters are
// backslash-escaped, the closer of each [, ( and { (nested, escapes
// skipped), and for each index the next unescaped ", ', ), > and <, the
// next space and the next non-space.
type scan struct {
	s                      string
	esc                    []bool
	match                  []int32 // an opener's closer; -1
	dq, sq, rp, gt, lt, sp []int32 // the next one at or after i; -1
	non                    []int32 // the next byte not a space or tab; -1
}

func scanLine(s string) *scan {
	n := len(s)
	buf := make([]int32, 8*(n+1))
	part := func(k int) []int32 { return buf[k*(n+1) : (k+1)*(n+1)] }
	l := &scan{s: s, esc: make([]bool, n), match: part(0),
		dq: part(1), sq: part(2), rp: part(3), gt: part(4), lt: part(5), sp: part(6), non: part(7)}
	var open [3][]int32
	for i := 0; i < n; i++ {
		l.match[i] = -1
		if i > 0 && s[i-1] == '\\' && !l.esc[i-1] {
			l.esc[i] = true
			continue
		}
		if k := strings.IndexByte("[({", s[i]); k >= 0 {
			open[k] = append(open[k], int32(i))
		} else if k := strings.IndexByte("])}", s[i]); k >= 0 && len(open[k]) > 0 {
			l.match[open[k][len(open[k])-1]] = int32(i)
			open[k] = open[k][:len(open[k])-1]
		}
	}
	l.match[n] = -1
	next := [...][]int32{l.dq, l.sq, l.rp, l.gt, l.lt, l.sp, l.non}
	for _, a := range next {
		a[n] = -1
	}
	for i := n - 1; i >= 0; i-- {
		for _, a := range next {
			a[i] = a[i+1]
		}
		c := s[i]
		blank := c == ' ' || c == '\t'
		if blank {
			l.sp[i] = int32(i)
		} else {
			l.non[i] = int32(i)
		}
		if l.esc[i] {
			continue
		}
		switch c {
		case '"':
			l.dq[i] = int32(i)
		case '\'':
			l.sq[i] = int32(i)
		case ')':
			l.rp[i] = int32(i)
		case '>':
			l.gt[i] = int32(i)
		case '<':
			l.lt[i] = int32(i)
		}
	}
	return l
}

// frame is a construct being read: its text runs to end, reading goes on
// at resume; inside code only URLs and links are read.
type frame struct {
	end, resume int
	code        bool
}

// line reads one line's constructs, left to right, once. A construct
// with text inside (a label, emphasis, code) is read in place: its
// closer is pushed, and reading jumps past the rest of it there.
func (r *reader) line(s string, code bool) {
	l := scanLine(s)
	stack := []frame{{len(s), len(s), code}}
	plain, i := 0, 0 // s[plain:i] is text not yet written
	flush := func(to int) {
		if to > plain {
			r.write(s[plain:to])
		}
	}
	for {
		top := stack[len(stack)-1]
		if i >= top.end {
			flush(top.end)
			if len(stack) == 1 {
				return
			}
			stack = stack[:len(stack)-1]
			i, plain = top.resume, top.resume
			continue
		}
		if r.full() {
			r.more = r.more || strings.TrimSpace(s[i:]) != ""
			return
		}
		c := s[i]
		if !top.code && c == '\\' && i+1 < top.end && isASCIIPunct(s[i+1]) {
			flush(i)
			plain, i = i+1, i+2 // the escaped character is text
			continue
		}
		if !r.candidate(l, i, top.code) {
			i++
			continue
		}
		flush(i) // the text before it first: a construct writes as it reads
		plain = i
		next, push, ok := r.construct(l, i, top)
		if !ok {
			i++
			continue
		}
		if push.end > 0 {
			stack = append(stack, push)
		}
		i, plain = next, next
	}
}

// starts are the bytes a construct can start with (and a URL's letter).
const starts = "`{![#(<*_~^=&"

func (r *reader) candidate(l *scan, i int, code bool) bool {
	c := l.s[i]
	if l.esc[i] && !code {
		return false
	}
	if isLetterByte(c) { // a URL may start at a word's start, after any script
		return i == 0 || !isAlnumByte(l.s[i-1])
	}
	if code {
		return c == '[' || c == '!'
	}
	return strings.IndexByte(starts, c) >= 0
}

// construct reads the construct at s[i], if one starts there, inside
// top: where reading goes on, a frame to push (end 0 for none), and
// whether it was one.
func (r *reader) construct(l *scan, i int, top frame) (int, frame, bool) {
	s, lim, code := l.s, top.end, top.code
	none := frame{}
	at := func(p string) bool { return strings.HasPrefix(s[i:lim], p) }
	within := func(j int32) bool { return j > int32(i) && int(j) < lim }
	pair := func(k int) int { // the closer of the double opener at k, k+1; -1
		if j := l.match[k]; within(j) && l.match[k+1] == j-1 {
			return int(j)
		}
		return -1
	}
	wordBefore := i > 0 && isWordByte(s[i-1])
	switch c := s[i]; {
	case isLetterByte(c):
		if n := urlLen(s[i:lim]); n > 0 {
			r.write(hostOf(s[i : i+n]))
			return i + n, none, true
		}
	case at("!["):
		if j, k := l.link(i+1, lim); k > 0 {
			return i + 2, frame{j, k + 1, code}, true // the alt text
		}
	case at("[["):
		if j := pair(i); j > 0 {
			return i + 2, frame{j - 1, j + 1, code}, true // nested names read the same way
		}
	case c == '[' && !code && at("[#") && i+3 < lim && strings.IndexByte("ABC", s[i+2]) >= 0 && s[i+3] == ']':
		return i + 4, none, true
	case c == '[':
		if j, k := l.link(i, lim); k > 0 {
			return i + 1, frame{j, k + 1, code}, true // the label
		}
	case code:
	case c == '`':
		if j := strings.IndexByte(s[i+1:lim], '`'); j > 0 {
			return i + 1, frame{i + 1 + j, i + 2 + j, true}, true
		}
	case at("{{"):
		if j := pair(i); j > 0 {
			return j + 1, none, true // a macro: an embed, a query, … shows nothing
		}
	case at("#[["):
		if j := pair(i + 1); j > 0 {
			r.tag(s[i+3 : j-1])
			return j + 1, none, true
		}
	case at("(("):
		if j := pair(i); j > 0 {
			r.ref(strings.TrimSpace(s[i+2 : j-1]))
			return j + 1, none, true
		}
	case c == '<':
		if k, host := l.angle(i, lim); k > 0 {
			r.write(host)
			return k + 1, none, true
		}
	case c == '&':
		j := i + 1
		for j < lim && j-i <= 10 && (isAlnumByte(s[j]) || s[j] == '#') {
			j++
		}
		if j < lim && s[j] == ';' && j > i+1 {
			if d := html.UnescapeString(s[i : j+1]); d != s[i:j+1] {
				r.write(d)
				return j + 1, none, true
			}
		}
	case c == '#' && (i == 0 || strings.IndexByte(" \t(*_", s[i-1]) >= 0):
		j := i + 1
		for j < lim {
			ch, n := utf8.DecodeRuneInString(s[j:lim])
			if !isTagChar(ch) {
				break
			}
			j += n
		}
		if j > i+1 {
			r.tag(s[i+1 : j])
			return j, none, true
		}
	case at("**") || at("~~") || at("^^") || at("=="):
		if j := strings.Index(s[i+2:lim], s[i:i+2]); j > 0 {
			return i + 2, frame{i + 2 + j, i + 4 + j, false}, true
		}
	case (c == '*' || c == '_') && !wordBefore && i+1 < lim && s[i+1] != ' ':
		if j := strings.IndexByte(s[i+1:lim], c); j > 0 {
			end := i + 1 + j
			if s[end-1] != ' ' && (end+1 >= len(s) || !isWordByte(s[end+1])) {
				return i + 1, frame{end, end + 1, false}, true
			}
		}
	}
	return i, none, false
}

// link is the ] closing the label at the [ at i and the ) closing its
// destination, when they make a link [label](destination "title"); k is
// -1 when they do not.
func (l *scan) link(i, lim int) (j, k int) {
	s := l.s
	m := l.match[i]
	if m <= int32(i) || int(m)+1 >= lim || s[m+1] != '(' {
		return 0, -1
	}
	return int(m), l.dest(int(m)+1, lim)
}

// dest is the ) closing the destination whose ( is at q, read past a
// <url with spaces>, a bare url with balanced parentheses, and a
// "title", 'title' or (title); -1 when there is none before lim.
func (l *scan) dest(q, lim int) int {
	s := l.s
	ok := func(j int32) bool { return j >= 0 && int(j) < lim }
	p := l.non[q+1]
	if !ok(p) {
		return -1
	}
	switch {
	case s[p] == ')':
		return int(p)
	case s[p] == '<':
		g, lt := l.gt[p+1], l.lt[p+1]
		if !ok(g) || lt >= 0 && lt < g {
			return -1
		}
		p = g + 1
	default:
		m, sp := l.match[q], l.sp[p]
		if ok(m) && (sp < 0 || sp > m) {
			return int(m) // a bare destination: the ) that balances its (
		}
		if !ok(sp) {
			return -1
		}
		p = sp
	}
	if p = l.non[p]; !ok(p) {
		return -1
	}
	if s[p] == ')' {
		return int(p)
	}
	var t int32
	switch s[p] {
	case '"':
		t = l.dq[p+1]
	case '\'':
		t = l.sq[p+1]
	case '(':
		t = l.rp[p+1]
	default:
		return -1
	}
	if !ok(t) {
		return -1
	}
	if p = l.non[t+1]; ok(p) && s[p] == ')' {
		return int(p)
	}
	return -1
}

// angle reads the < at i: an autolink <scheme://…> or <mailto:…> (its
// end, and its host), or an HTML tag (its end; a quoted attribute value
// may hold a > or a <). k is -1 when it is neither.
func (l *scan) angle(i, lim int) (k int, host string) {
	s := l.s
	ok := func(j int32) bool { return j > int32(i) && int(j) < lim }
	if g, lt := l.gt[i+1], l.lt[i+1]; ok(g) && (lt < 0 || lt > g) {
		if sp := l.sp[i+1]; !ok(sp) || sp > g {
			in := s[i+1 : g]
			if strings.Contains(in, "://") || len(in) > 7 && strings.EqualFold(in[:7], "mailto:") {
				return int(g), hostOf(in)
			}
		}
	}
	j := i + 1
	if j < lim && s[j] == '/' {
		j++
	}
	if j >= lim || !isLetterByte(s[j]) {
		return -1, ""
	}
	for ; j < lim; j++ {
		switch s[j] {
		case '>':
			return j, ""
		case '<':
			return -1, ""
		case '"', '\'':
			q := l.dq[j+1]
			if s[j] == '\'' {
				q = l.sq[j+1]
			}
			if !ok(q) {
				return -1, ""
			}
			j = int(q)
		}
	}
	return -1, ""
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

// ref writes the text of the block with id, read the same way, three
// references deep at most and within readTotal.
func (r *reader) ref(id string) {
	if r.depth >= 3 || r.resolve == nil || r.read >= readTotal {
		return
	}
	if t := r.resolve(id); t != "" {
		r.depth++
		r.line(r.budget(firstLine(t)), false)
		r.depth--
	}
}

// urlLen is the length of the URL s starts with (scheme:// or www.): it
// ends at a space, a control, a < or any non-ASCII punctuation, and its
// trailing punctuation and an unmatched ) are left off; 0 when none.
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
	end, open, shut := n, 0, 0
	for end < len(s) {
		ch, size := utf8.DecodeRuneInString(s[end:])
		if ch == '<' || unicode.IsSpace(ch) || unicode.IsControl(ch) || ch >= 0x80 && (unicode.IsPunct(ch) || ch == utf8.RuneError) {
			break
		}
		switch ch {
		case '(':
			open++
		case ')':
			shut++
		}
		end += size
	}
	for end > n {
		switch ch := s[end-1]; {
		case strings.IndexByte(".,;:!?'\"", ch) >= 0:
			end--
			continue
		case ch == ')' && shut > open:
			end--
			shut--
			continue
		}
		break
	}
	if end == n {
		return 0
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

func isLetterByte(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func isAlnumByte(c byte) bool { return isLetterByte(c) || c >= '0' && c <= '9' }

func isWordByte(c byte) bool { return isAlnumByte(c) || c >= 0x80 }

func isASCIIPunct(c byte) bool {
	return c >= '!' && c <= '/' || c >= ':' && c <= '@' || c >= '[' && c <= '`' || c >= '{' && c <= '~'
}
