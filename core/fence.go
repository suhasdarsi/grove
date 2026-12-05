package core

import "iter"

// Fence follows a text's code fences line by line, by one rule (as
// CommonMark has it), for both kinds:
//
//   - An opener is, past any spaces and tabs, a run of three or more of
//     one character, ` or ~, then an info string, which for a backtick
//     fence holds no backtick.
//   - Its closer is a run of the same character, at least as long, with
//     nothing after it but spaces and tabs. A shorter run, or a run with
//     text after it, inside the fence is code.
//   - A tilde opener is a fence only when its closer comes before the
//     text ends, indented no more than the opener; an unclosed ~~~ (a
//     separator, ~~~literal~~~) is text, as Grove 0.17.0 read it. An
//     unclosed backtick fence is code to the text's end, as 0.17.0 read
//     it, except where 0.17.0 never read fences for structure: on a
//     bullet's first line and in a page's text before its first bullet
//     (see first and ParseBytes). There an opener of either kind needs
//     its closer, indented no more than the opener's text, so a deeper
//     child's own fence never closes it.
//
// Every reader of fences in Grove (the parser, the serializer, tags,
// references, renames, the app's drawing and previews) goes through it,
// so a fence's lines are never read as blocks, fields, properties, tags
// or queries.
type Fence struct {
	ch byte // the open fence's character; 0 when none is open
	n  int  // its opener's run
	w  int  // the widest indentation its closer may have; -1 any
	// The shortest opener of each kind already found unclosed in what
	// follows, and its indentation: one no shorter (and no wider
	// placed) is unclosed too, so long texts are scanned once.
	failN, failW [2]int
}

// fenceRun reads a line as a fence line: its indentation width (a tab
// counting 2, as width does), its character and run, and whether only
// spaces and tabs follow the run, and whether the text after the run
// holds a backtick.
func fenceRun(line string) (w int, ch byte, n int, bare, tick bool) {
	k := 0
	for k < len(line) && (line[k] == ' ' || line[k] == '\t') {
		if line[k] == '\t' {
			w += 2
		} else {
			w++
		}
		k++
	}
	if k == len(line) || (line[k] != '`' && line[k] != '~') {
		return w, 0, 0, false, false
	}
	ch = line[k]
	j := k
	for j < len(line) && line[j] == ch {
		j++
	}
	if j-k < 3 {
		return w, 0, 0, false, false
	}
	bare = true
	for _, c := range []byte(line[j:]) {
		switch c {
		case ' ', '\t':
		case '`':
			tick, bare = true, false
		default:
			bare = false
		}
	}
	return w, ch, j - k, bare, tick
}

// opens is whether a line opens a fence, and how.
func opens(line string) (w int, ch byte, n int) {
	w, ch, n, _, tick := fenceRun(line)
	if ch == '`' && tick {
		return w, 0, 0
	}
	return w, ch, n
}

// closes is whether line closes a fence of ch with a run n opened with
// indentation no wider than maxW (-1: any).
func closes(line string, ch byte, n, maxW int) bool {
	w, c, m, bare, _ := fenceRun(line)
	return c == ch && m >= n && bare && (maxW < 0 || w <= maxW)
}

func kindOf(ch byte) int {
	if ch == '~' {
		return 1
	}
	return 0
}

// Line reads the next line of a text: after is the lines after it in the
// same text, read only when the line opens a fence that needs a closer.
// It says whether the line opens or closes a fence.
func (f *Fence) Line(line string, after iter.Seq[string]) bool {
	if f.ch != 0 {
		if closes(line, f.ch, f.n, f.w) {
			f.ch = 0
			return true
		}
		return false
	}
	w, ch, n := opens(line)
	if ch == 0 {
		return false
	}
	if ch == '`' {
		f.ch, f.n, f.w = ch, n, -1
		return true
	}
	if !f.closed(after, ch, n, w) {
		return false
	}
	f.ch, f.n, f.w = ch, n, w
	return true
}

// LineRunes is Line for a line as runes.
func (f *Fence) LineRunes(line []rune, after iter.Seq[string]) bool {
	if !mayFence(line) {
		return f.Line("", after)
	}
	return f.Line(string(line), after)
}

// mayFence is whether a line as runes could open or close a fence.
func mayFence(line []rune) bool {
	k := 0
	for k < len(line) && (line[k] == ' ' || line[k] == '\t') {
		k++
	}
	return len(line)-k >= 3 && (line[k] == '`' || line[k] == '~')
}

// first reads a line where an opener of either kind counts only when its
// closer follows in after (a bullet's first line; a page's text before its
// first bullet). maxW, when not -1, is the widest a closer may be
// indented.
func (f *Fence) first(line string, maxW int, after iter.Seq[string]) bool {
	if f.ch != 0 {
		return f.Line(line, after)
	}
	_, ch, n := opens(line)
	if ch == 0 || !f.closed(after, ch, n, maxW) {
		return false
	}
	f.ch, f.n, f.w = ch, n, maxW
	return true
}

// closed is whether after holds a closer for an opener of ch and n.
func (f *Fence) closed(after iter.Seq[string], ch byte, n, maxW int) bool {
	k := kindOf(ch)
	mw := maxW
	if mw < 0 {
		mw = 1 << 30
	}
	if fn := f.failN[k]; fn > 0 && n >= fn && mw <= f.failW[k] {
		return false
	}
	if after != nil {
		for line := range after {
			if closes(line, ch, n, maxW) {
				return true
			}
		}
	}
	if fn := f.failN[k]; fn == 0 || n < fn {
		f.failN[k], f.failW[k] = n, mw
	}
	return false
}

// openRun is the run of the backtick fence left open, 0 when none is:
// the only kind left open, as a tilde one or one on a bullet's line or
// before the first bullet opens only with its closer.
func (f *Fence) openRun() int32 {
	if f.ch != '`' {
		return 0
	}
	return int32(f.n)
}

// openBackticks is a Fence with a backtick fence of run n open (none
// when n is 0).
func openBackticks(n int32) Fence {
	if n == 0 {
		return Fence{}
	}
	return Fence{ch: '`', n: int(n), w: -1}
}

// In is whether the lines read so far leave a fence open.
func (f *Fence) In() bool { return f.ch != 0 }

// IsFenceLine is whether a line could open a fence.
func IsFenceLine(line string) bool {
	_, ch, _ := opens(line)
	return ch != 0
}

// Lines yields s's lines ("\n"-separated).
func Lines(s string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for {
			line, rest, more := cutLine(s)
			if !yield(line) || !more {
				return
			}
			s = rest
		}
	}
}

func cutLine(s string) (string, string, bool) {
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}

// RuneLines yields the lines of r ("\n"-separated) from index from on.
func RuneLines(r []rune, from int) iter.Seq[string] {
	return func(yield func(string) bool) {
		if from > len(r) {
			return
		}
		i := from
		for {
			end := i
			for end < len(r) && r[end] != '\n' {
				end++
			}
			s := ""
			if mayFence(r[i:end]) {
				s = string(r[i:end])
			}
			if !yield(s) || end >= len(r) {
				return
			}
			i = end + 1
		}
	}
}

// SliceLines yields lines[from:].
func SliceLines(lines []string, from int) iter.Seq[string] {
	return func(yield func(string) bool) {
		for i := from; i < len(lines); i++ {
			if !yield(lines[i]) {
				return
			}
		}
	}
}
