package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// value reads the text of the block input labelled id as assistive
// technology sees it. Only the block being edited is an input.
func value(t *testing.T, tt *ui.Tester, id string) string {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleTextField, id)
	if !ok {
		t.Fatalf("no input labelled %q; texts %q", id, tt.Texts())
	}
	return info.Value
}

func sample() *app {
	return newApp([]*block{
		{id: "a", content: "block one"},
		{id: "b", content: "first line\nsecond line", children: []*block{
			{id: "b1", content: "child of two"},
		}},
		{id: "c", content: "block three"},
	})
}

func TestRowsAtRestAreStyledTextNotInputs(t *testing.T) {
	a := newApp([]*block{
		{id: "a", content: "see **bold** and [[My Page]] #tag"},
		{id: "b", content: "DONE finished"},
	})
	tt := ui.NewTester(a.view, 640, 400)
	if _, ok := tt.AccessByRole(ui.RoleTextField, ""); ok {
		t.Fatal("a row is an input though no block is being edited")
	}
	// At rest ** is hidden, [[ ]] show around the name, and the marker
	// is drawn as a checkbox rather than shown as a word.
	if !tt.HasText("see bold and [[My Page]] #tag") || !tt.HasText("finished") {
		t.Fatalf("texts %q", tt.Texts())
	}
}

func TestRestSpansStyleBoldLinksTagsAndTasks(t *testing.T) {
	sp := restSpans("see **bold** and [[My Page]] #tag")
	got := map[string]ui.Span{}
	var texts []string
	for _, s := range sp {
		got[s.Text] = s
		texts = append(texts, s.Text)
	}
	if strings.Join(texts, "") != "see bold and [[My Page]] #tag" {
		t.Fatalf("runs %q", texts)
	}
	if got["bold"].Weight != 700 {
		t.Errorf("bold run %+v", got["bold"])
	}
	if got["My Page"].Color != colLink || got["My Page"].Weight != 500 {
		t.Errorf("link run %+v", got["My Page"])
	}
	if got["[["].Color != colTertiary || got["]]"].Color != colTertiary {
		t.Errorf("brackets %+v %+v", got["[["], got["]]"])
	}
	if got["#tag"].Color != colTag || got["#tag"].Weight != 500 {
		t.Errorf("tag run %+v", got["#tag"])
	}
	done := restSpans("DONE ship it")
	if len(done) != 1 || done[0].Text != "ship it" || !done[0].Strikethrough || done[0].Color != colTertiary {
		t.Errorf("DONE runs %+v", done)
	}
}

func TestEditRangesDimPunctuationInRunes(t *testing.T) {
	// "é" is one rune but two bytes: ranges must count runes, as
	// TextRange does.
	s := "é **b** [[P]] #t"
	want := []ui.TextRange{
		{Start: 2, End: 4, Color: colTertiary},
		{Start: 4, End: 5, Weight: 700},
		{Start: 5, End: 7, Color: colTertiary},
		{Start: 8, End: 10, Color: colTertiary},
		{Start: 10, End: 11, Color: colLink, Weight: 500},
		{Start: 11, End: 13, Color: colTertiary},
		{Start: 14, End: 16, Color: colTag, Weight: 500},
	}
	got := editRanges(s)
	if len(got) != len(want) {
		t.Fatalf("ranges %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("range %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestClickingARowEditsItAsMarkdown(t *testing.T) {
	a := newApp([]*block{{id: "a", content: "a **bold** word"}, {id: "c", content: "block three"}})
	tt := ui.NewTester(a.view, 640, 400)
	if err := tt.Click("a bold word"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("a") {
		t.Fatalf("clicked row is not the focused input")
	}
	if got := value(t, tt, "a"); got != "a **bold** word" {
		t.Errorf("input shows %q, want the Markdown", got)
	}
	if a.caret != len([]rune("a **bold** word")) {
		t.Errorf("caret %d, want at the end", a.caret)
	}
	if _, ok := tt.AccessByRole(ui.RoleTextField, "c"); ok {
		t.Error("a row not being edited is an input")
	}
}

func TestTypingAndEnterMakesANewBlock(t *testing.T) {
	a := sample()
	tt := ui.NewTester(a.view, 640, 400)
	if err := tt.Click("block one"); err != nil {
		t.Fatal(err)
	}
	tt.Type(" edited")
	if got := value(t, tt, "a"); got != "block one edited" || a.roots[0].content != got {
		t.Fatalf("input %q, bound %q", got, a.roots[0].content)
	}
	tt.Key(0, ui.KeyEnter)
	if len(a.roots) != 4 || a.roots[1].content != "" {
		t.Fatalf("Enter did not insert an empty sibling: %d roots", len(a.roots))
	}
	nb := a.roots[1].id
	if !tt.Focused(nb) {
		t.Fatalf("new block %s is not focused", nb)
	}
	tt.Type("new")
	if a.roots[1].content != "new" || value(t, tt, nb) != "new" {
		t.Errorf("typing after Enter: block %q", a.roots[1].content)
	}
	if a.roots[0].content != "block one edited" {
		t.Errorf("first block changed to %q", a.roots[0].content)
	}
}

func TestUpDownMoveWithinAMultiLineBlockFirst(t *testing.T) {
	a := sample()
	tt := ui.NewTester(a.view, 640, 400)
	b := a.roots[1]
	// Edit b with the caret on its second line, at column 3.
	a.edit(b, len("first line\n")+3)
	tt.Frame()
	if !tt.Focused("b") || a.caret != 14 {
		t.Fatalf("setup: focused b %v, caret %d", tt.Focused("b"), a.caret)
	}

	// Within a block the input moves the caret itself, keeping its
	// horizontal position in pixels (so "sec|" goes over "firs|", not to
	// rune 3): only the first-line check matters here.
	tt.Key(0, ui.KeyUp) // second line -> first line, same block
	x := a.caret
	if !tt.Focused("b") || x < 1 || x > len("first line") {
		t.Fatalf("Up from line 2: focused b %v, caret %d (want on b's first line)", tt.Focused("b"), x)
	}
	tt.Key(0, ui.KeyUp) // first line -> previous block, column kept
	if !tt.Focused("a") || a.caret != x {
		t.Fatalf("Up from line 1: focused a %v, caret %d (want %d in a)", tt.Focused("a"), a.caret, x)
	}

	tt.Key(0, ui.KeyDown) // a -> b's first line, column kept
	if !tt.Focused("b") || a.caret != x {
		t.Fatalf("Down into b: focused b %v, caret %d (want %d)", tt.Focused("b"), a.caret, x)
	}
	tt.Key(0, ui.KeyDown) // b's first line -> b's second line, same block
	y := a.caret
	if !tt.Focused("b") || y <= len("first line") {
		t.Fatalf("Down within b: focused b %v, caret %d (want on line 2)", tt.Focused("b"), y)
	}
	tt.Key(0, ui.KeyDown) // b's last line -> b1, column kept
	if want := y - len("first line\n"); !tt.Focused("b1") || a.caret != want {
		t.Fatalf("Down out of b: focused b1 %v, caret %d (want %d)", tt.Focused("b1"), a.caret, want)
	}
	if a.roots[1].content != "first line\nsecond line" {
		t.Errorf("moving changed the text: %q", a.roots[1].content)
	}
}

func TestDownStaysInAWrappedLineUntilItsLastVisualRow(t *testing.T) {
	long := strings.Repeat("word ", 40) // one logical line, many visual rows
	a := newApp([]*block{{id: "a", content: long}, {id: "z", content: "next"}})
	tt := ui.NewTester(a.view, 360, 600)
	a.edit(a.roots[0], 2)
	tt.Frame()
	rows := a.roots[0].lines.Rows(0)
	if len(rows) < 3 {
		t.Fatalf("test needs a wrapped line; rows %v", rows)
	}
	tt.Key(0, ui.KeyDown)
	if !tt.Focused("a") {
		t.Fatal("Down from the first visual row left the block")
	}
	if a.caret < rows[1] || a.caret >= rows[2] {
		t.Errorf("caret %d not on the second visual row %v", a.caret, rows)
	}
	for i := 0; i < len(rows)-2; i++ {
		tt.Key(0, ui.KeyDown)
	}
	if !tt.Focused("a") {
		t.Fatal("left the block before its last visual row")
	}
	tt.Key(0, ui.KeyDown)
	if !tt.Focused("z") {
		t.Fatalf("Down from the last visual row did not cross; caret %d rows %v", a.caret, rows)
	}
}

func TestCrossingHelpers(t *testing.T) {
	oneRow := func(int) []int { return []int{0} }
	if c, x := crossesUp("ab\ncd", 4, oneRow); c || x != 1 {
		t.Errorf("Up from line 2 crosses=%v x=%d", c, x)
	}
	if c, x := crossesUp("ab\ncd", 1, oneRow); !c || x != 1 {
		t.Errorf("Up from line 1 crosses=%v x=%d", c, x)
	}
	wrapped := func(int) []int { return []int{0, 10, 20} }
	if c, x := crossesUp(strings.Repeat("x", 25), 12, wrapped); c || x != 2 {
		t.Errorf("Up from visual row 2 crosses=%v x=%d", c, x)
	}
	if c, x := crossesDown(strings.Repeat("x", 25), 12, wrapped); c || x != 2 {
		t.Errorf("Down from visual row 2 of 3 crosses=%v x=%d", c, x)
	}
	if c, x := crossesDown(strings.Repeat("x", 25), 22, wrapped); !c || x != 2 {
		t.Errorf("Down from last visual row crosses=%v x=%d", c, x)
	}
	if got := enterFromBelow("abc\nde", 9); got != 6 {
		t.Errorf("enterFromBelow clamps to the line end: %d", got)
	}
	if got := enterFromAbove("abc\nde", 2); got != 2 {
		t.Errorf("enterFromAbove %d", got)
	}
}
