package main

import (
	"math/rand"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"
)

// Review round 2 on the cards (1a1c8dd): what a card reads, and how much
// work reading it may take.

// Escaped delimiters, every kind of link title, URLs among other scripts,
// code, and HTML attributes read as a reader reads them.
func TestCardReadsEscapesTitlesCodeAndURLs(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`[Read](https://example.org/a\)b) tail`, "Read tail"},
		{`[Read](https://example.org/a 'A ) title') tail`, "Read tail"},
		{`[Read](https://example.org/a (A title)) tail`, "Read tail"},
		{`[Read](https://example.org/a "A ) title") tail`, "Read tail"},
		{`[Read](<https://example.org/a b>) tail`, "Read tail"},
		{`[the \] label](https://example.org/a)`, "the ] label"},
		{`\*not emphasis\* and \[[not a page]]`, "*not emphasis* and [[not a page]]"}, // escaped: text as written
		{`<span title=">">visible</span>`, "visible"},
		{`<a title='x > y' href="u">link</a> after`, "link after"},
		{"https://example.org/a after words", "example.org after words"},
		{"https://example.org/a。随后", "example.org。随后"},
		{"见https://example.org/a", "见example.org"},
		{"`https://example.org/a` and `[[page]]` and `[x](https://example.org/b)`", "example.org and page and x"},
		{"```\nsee https://example.org/a [[page]]\n```", "see example.org page"},
		{"[One][ref]", "[One][ref]"}, // reference-style: stays as written
	} {
		if got := readText(c.in, cardTextMax, "", nil, nil); got != c.want {
			t.Errorf("%q: %q, want %q", c.in, got, c.want)
		}
	}
}

// A page's prose before its first bullet loses its heading and quote
// marks, as a bullet does.
func TestPageCardProseDropsHeadingAndQuoteMarks(t *testing.T) {
	h := topicHarness(t, map[string]string{
		"pages/Notes.md": "- x\n",
		"pages/Essay.md": "#topic\n\n## Heading\n> quote\n> > deeper\n\n- > quoted bullet\n",
	}, 1300)
	var e taggedBlock
	for _, r := range h.a.g.taggedBlocks("topic") {
		if r.p.name == "Essay" {
			e = r
		}
	}
	var got []string
	for _, b := range h.a.cardPreviewBlocks("topic", e) {
		got = append(got, b.text)
	}
	if strings.Join(got, "|") != "Heading quote deeper|quoted bullet" {
		t.Fatalf("%q", got)
	}
}

// Reading is linear: inputs that made the old reader rescan (a URL with
// 128,000 parentheses after it, deep [[ nesting, unclosed delimiters by
// the thousand) take little time even unbudgeted, and the budget cuts a
// card's reading to a few KB whatever the note.
func TestReadingIsLinear(t *testing.T) {
	const n = 128000
	inputs := map[string]string{
		"parens":       "https://example.org/a" + strings.Repeat(")", n),
		"nested wiki":  strings.Repeat("[[", n/2) + "x" + strings.Repeat("]]", n/2),
		"open wiki":    strings.Repeat("[[a ", n/4),
		"open links":   strings.Repeat("[a](x", n/5),
		"titles":       strings.Repeat("[a](x ", n/6) + strings.Repeat(" ", n) + `"`,
		"angles":       strings.Repeat("<", n) + ">",
		"tags":         strings.Repeat(`<a title="<b `, n/13),
		"macros":       strings.Repeat("{{", n/2) + strings.Repeat("}", n/2),
		"emphasis":     strings.Repeat("**a ", n/4),
		"code":         strings.Repeat("`a", n/2),
		"refs":         strings.Repeat("((", n/2),
		"nested links": strings.Repeat("[", n/2) + strings.Repeat("](x)", n/2),
	}
	for name, s := range inputs {
		start := time.Now()
		r := &reader{name: func(s string) string { return s }, budget: 1 << 30, total: 1 << 30, window: 1 << 30, scanMax: 1 << 30} // no bounds
		r.line(s, false)
		if d := time.Since(start); d > 300*time.Millisecond {
			t.Errorf("%s: %v for %d bytes", name, d, len(s))
		}
		if name == "nested wiki" && r.text() != "x" {
			t.Errorf("nested wiki: %q", r.text())
		}
		start = time.Now()
		readText(s, cardTextMax, "", nil, nil)
		if d := time.Since(start); d > 20*time.Millisecond {
			t.Errorf("%s: %v for a card", name, d)
		}
	}
	// The budget: what follows it is not read, and the preview says so.
	got := readText(strings.Repeat("word ", 2000), 0, "", nil, nil)
	if len(got) > readBudget+len("…") || !strings.HasSuffix(got, "word…") {
		t.Fatalf("budget: %d bytes, ends %q", len(got), got[max(0, len(got)-12):])
	}
}

// Whatever a note holds, reading it does not panic, gives valid UTF-8
// and takes little time; the markup tests are TestWellFormedMarkupNeverShows.
func TestReadingAnyTextIsSafe(t *testing.T) {
	parts := []string{"[", "]", "(", ")", "[[", "]]", "{{", "}}", "((", "))", "`", "```", "*", "**", "_", "~~",
		"<", ">", "</b>", "<b ", "=", `"`, "'", `\`, "#", "#[[", "&amp;", "&#58;", "https://", "://", ":", "/", "www.", "mailto:",
		"a", "b c", " ", "\t", "\n", "é", "\u0301", "见", "。", "\u2003", "\u200d", "🇮", "🇳", "example.org", "!", "[#A]", "\xff", "\xe8\xa7"}
	resolve := func(id string) string { return "((" + id + ")) [[x]] [y](z) https://example.org/r" }
	rng := rand.New(rand.NewSource(20261205))
	for k := 0; k < 30000; k++ {
		var sb strings.Builder
		for n := rng.Intn(40); n >= 0; n-- {
			sb.WriteString(parts[rng.Intn(len(parts))])
		}
		in := sb.String()
		for _, max := range []int{0, 24, cardTextMax} {
			start := time.Now()
			got := readText(in, max, "a", resolve, nil)
			if d := time.Since(start); d > 50*time.Millisecond {
				t.Fatalf("%q: %v", in, d)
			}
			if !utf8.ValidString(got) {
				t.Fatalf("%q (max %d): invalid UTF-8 %q", in, max, got)
			}
		}
	}
}

// The cap never splits a letter from its combining marks, and a cut
// preview ends in one ellipsis, within the cap.
func TestTheCapKeepsGraphemesWhole(t *testing.T) {
	in := "a" + strings.Repeat("é", 400)
	got := readText(in, cardTextMax, "", nil, nil)
	body, ok := strings.CutSuffix(got, "…")
	if !ok || strings.Contains(body, "…") || len(got) > cardTextMax {
		t.Fatalf("%d bytes, ends %q", len(got), got[max(0, len(got)-12):])
	}
	if last, _ := utf8.DecodeLastRuneInString(body); !unicode.Is(unicode.Mn, last) {
		t.Fatalf("split a grapheme: ends %q", body[len(body)-4:])
	}
	// A text that fits has none.
	if got := readText("short", cardTextMax, "", nil, nil); got != "short" {
		t.Fatalf("%q", got)
	}
}
