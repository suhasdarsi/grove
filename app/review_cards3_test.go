package main

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"unicode/utf8"
)

// Review round 3 on the cards (1a1c8dd..c93ec39), each case as the
// reviewer made it: the first bullet of a page tagged #topic, read as
// its card's preview.

// previews is each page's first preview line, by page name.
func previews(t *testing.T, bullets map[string]string, more map[string]string) map[string]string {
	t.Helper()
	files := map[string]string{"pages/Notes.md": "- x\n"}
	for name, b := range bullets {
		files["pages/"+name+".md"] = "#topic\n\n- " + b + "\n"
	}
	for rel, s := range more {
		files[rel] = s
	}
	h := topicHarness(t, files, 1300)
	got := map[string]string{}
	for _, e := range h.a.g.taggedBlocks("topic") {
		if bs := h.a.cardPreviewBlocks("topic", e); len(bs) > 0 {
			got[e.p.name] = bs[0].text
		} else {
			got[e.p.name] = ""
		}
	}
	return got
}

func checkPreviews(t *testing.T, cases [][2]string, more map[string]string) {
	t.Helper()
	bullets := map[string]string{}
	for i, c := range cases {
		bullets[fmt.Sprintf("Case %d", i)] = c[0]
	}
	got := previews(t, bullets, more)
	for i, c := range cases {
		if g := got[fmt.Sprintf("Case %d", i)]; g != c[1] {
			t.Errorf("%.80q: %.120q, want %.120q", c[0], g, c[1])
		}
	}
}

// Text that is not a construct is shown as written.
func TestLiteralTextIsShownAsWritten(t *testing.T) {
	checkPreviews(t, [][2]string{
		{"a ]] b", "a ]] b"},
		{"see ://", "see ://"},
		{"10://", "10://"},
		{"a ]( b", "a ]( b"},
		{"a {{ b", "a {{ b"},
		{"`v[map[x]]`", "v[map[x]]"},
	}, nil)
}

// A URL ends at a ) it did not open; < … > that is not an HTML tag is
// text.
func TestAURLEndsAtAParenItDidNotOpenAndProseIsNoTag(t *testing.T) {
	checkPreviews(t, [][2]string{
		{"https://example.org/a)then", "example.org)then"},
		{"Compare <value and ordinary prose > after", "Compare <value and ordinary prose > after"},
		{"https://example.org/wiki/A_(b) and (see https://example.org/c)", "example.org and (see example.org)"},
		{`<span class="x" data-v=1 hidden>kept</span> <br/> <my-el a='>'>too</my-el>`, "kept too"},
	}, nil)
}

// The budgets never show half of a construct, keep the text after a long
// destination or macro, and a preview stopped by any bound ends in the
// ellipsis, never empty.
func TestTheBudgetCutsNoConstructInHalf(t *testing.T) {
	id := func(n int) string { return fmt.Sprintf("6500000a-0000-4000-8000-%012d", n) }
	refs := ""
	for n := 1; n <= 4; n++ {
		refs += "- {{embed " + strings.Repeat("m", 4080) + "}}\n  id:: " + id(n) + "\n"
	}
	refs += "- Important prose\n  id:: " + id(5) + "\n"
	checkPreviews(t, [][2]string{
		{"[label](https://example.org/" + strings.Repeat("a", 4250) + ") important tail", "label important tail"},
		{"{{embed " + strings.Repeat("x", 5000) + "}} prose after", "prose after"},
		{fmt.Sprintf("((%s)) ((%s)) ((%s)) ((%s)) ((%s))", id(1), id(2), id(3), id(4), id(5)), "Important prose"},
		{"intro [label](https://example.org/" + strings.Repeat("a", 40000) + ") tail", "intro…"}, // past the window: left out whole
	}, map[string]string{"pages/Refs.md": refs})
	// The walk spent across references: what was read, then the ellipsis.
	words := strings.TrimSpace(strings.Repeat("word ", 800))
	resolve := func(string) string { return words }
	got := readText("((a)) ((b)) ((c)) ((d)) ((e)) ((f))", 0, "", resolve, nil)
	if !strings.HasPrefix(got, "word word") || !strings.HasSuffix(got, "word…") || len(got) > readTotal+len("…") {
		t.Fatalf("%d bytes, ends %q", len(got), got[max(0, len(got)-12):])
	}
}

// The cap does not part a flag's two regional indicators.
func TestTheCapKeepsAFlagWhole(t *testing.T) {
	got := readText(strings.Repeat("x", 593)+"🇮🇳 tail", cardTextMax, "", nil, nil)
	body, ok := strings.CutSuffix(got, "…")
	last, _ := utf8.DecodeLastRuneInString(body)
	if !ok || isRegional(last) && oddRegionals(body) {
		t.Fatalf("ends %q", got[max(0, len(got)-12):])
	}
}

// Well-formed constructs, however nested and mixed with words of any
// script, leave none of their markup.
func TestWellFormedMarkupNeverShows(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	words := []string{"plain", "é", "见到", "x1"}
	var gen func(depth int) string
	gen = func(depth int) string {
		w := words[rng.Intn(len(words))]
		inner := w
		if depth < 2 && rng.Intn(2) == 0 {
			inner = w + " " + gen(depth+1)
		}
		switch rng.Intn(14) {
		case 0:
			return "[" + inner + "](https://example.org/" + w + ")"
		case 1:
			return "[" + inner + `](<https://example.org/a b> "t")`
		case 2:
			return "![" + w + "](https://example.org/i.png)"
		case 3:
			return "[[" + inner + "]]"
		case 4:
			return "#[[" + w + " " + w + "]]"
		case 5:
			return "{{embed [[" + w + "]]}}"
		case 6:
			return "((" + w + "))"
		case 7:
			return "**" + w + "**" // bold in bold is not well formed
		case 8:
			return "`https://example.org/" + w + "`"
		case 9:
			return "<b>" + inner + "</b>"
		case 10:
			return "https://example.org/" + w
		case 11:
			return "<https://example.org/" + w + ">"
		case 12:
			return "[" + w + "](https://example.org/a_(b) 'title')"
		}
		return w
	}
	resolve := func(id string) string { return "[" + id + "](https://example.org/r) [[" + id + "]]" }
	for k := 0; k < 5000; k++ {
		var parts []string
		for n := rng.Intn(8); n >= 0; n-- {
			parts = append(parts, gen(0))
		}
		in := strings.Join(parts, " ")
		got := readText(in, 0, "", resolve, nil)
		for _, b := range []string{"](", "[[", "]]", "{{", "}}", "://", "<b>", "**"} {
			if strings.Contains(got, b) {
				t.Fatalf("%q: %q holds %q", in, got, b)
			}
		}
	}
}
