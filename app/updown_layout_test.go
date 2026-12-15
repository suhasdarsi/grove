package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

// Up and Down across blocks keep the caret's place on screen in
// right-to-left and mixed text, titles and wrapped rows (crossTo).

func TestUpKeepsTheXInRightToLeftText(t *testing.T) {
	h := openPage(t, "- שלום עולם וכל יושביו\n- אבג\n")
	h.editAt("אבג", 2) // not 0: MyGo draws a right-to-left caret at offset 0 at the left edge
	before, ok := h.tt.TextCaret()
	if !ok {
		t.Fatal("no caret")
	}
	h.key(0, ui.KeyUp)
	h.tt.Frame()
	after, _ := h.tt.TextCaret()
	if got := h.input(); got != "שלום עולם וכל יושביו" {
		t.Fatalf("Up edits %q", got)
	}
	if abs(after.X-before.X) > 6 { // within half a letter
		t.Fatalf("caret moved %.1f DIPs sideways", abs(after.X-before.X))
	}
}

func TestUpKeepsTheXInMixedDirectionText(t *testing.T) {
	h := openPage(t, "- abc אבגד def\n- abc אבגד deg\n")
	h.editAt("abc אבגד deg", 6) // between Hebrew letters
	before, _ := h.tt.TextCaret()
	h.key(0, ui.KeyUp)
	h.tt.Frame()
	after, _ := h.tt.TextCaret()
	if got := h.input(); got != "abc אבגד def" {
		t.Fatalf("Up edits %q", got)
	}
	if abs(after.X-before.X) > 6 || h.a.caret != 6 {
		t.Fatalf("caret %.1f -> %.1f, at %d", before.X, after.X, h.a.caret)
	}
}

func TestDownFromAZoomedTitleKeepsTheX(t *testing.T) {
	h := openPage(t, "- parent title\n  - child text here\n")
	h.a.navigate(place{p: h.a.shown, zoom: []int{0}})
	h.tt.Frame()
	h.editAt("parent title", 6)
	before, _ := h.tt.TextCaret()
	h.key(0, ui.KeyDown)
	h.tt.Frame()
	after, _ := h.tt.TextCaret()
	if got := h.input(); got != "child text here" {
		t.Fatalf("Down edits %q", got)
	}
	if abs(after.X-before.X) > 8 { // title letters are wider: within half of one
		t.Fatalf("caret %.1f -> %.1f", before.X, after.X)
	}
}

func TestDownOntoAWrappedBlockStaysOnItsFirstRow(t *testing.T) {
	long := strings.Repeat("word ", 60)
	h := openPage(t, "- x\n- "+long+"\n")
	h.tt.Frame() // the outline's width is known once drawn
	n := int(h.a.textWidth(0)/advances([]rune("a"), []int{wt(400)}, 15)[1]) - 1
	src := strings.Repeat("a", n)
	h.a.cur = h.a.shown
	h.a.do(core.Op{Op: "set_content", At: []int{0}, Content: src})
	h.tt.Frame()
	h.editAt(src, n)
	h.key(0, ui.KeyDown)
	h.tt.Frame()
	if strings.TrimSpace(h.input()) != strings.TrimSpace(long) {
		t.Fatalf("Down edits %q", h.input())
	}
	rows := h.a.rowStarts(0)
	if len(rows) < 2 || h.a.caret >= rows[1] {
		t.Fatalf("caret %d, rows %v", h.a.caret, rows)
	}
}

func TestDownOntoAWrappedRowNeverSplitsALetter(t *testing.T) {
	long := strings.Repeat("é", 400) // no spaces: the row breaks between letters
	h := openPage(t, "- x\n- "+long+"\n")
	h.tt.Frame() // the outline's width is known once drawn
	n := int(h.a.textWidth(0)/advances([]rune("a"), []int{wt(400)}, 15)[1]) - 1
	src := strings.Repeat("a", n)
	h.a.cur = h.a.shown
	h.a.do(core.Op{Op: "set_content", At: []int{0}, Content: src})
	h.tt.Frame()
	h.editAt(src, n)
	h.key(0, ui.KeyDown)
	h.tt.Frame()
	rs := []rune(h.input())
	if c := h.a.caret; c < len(rs) && rs[c] == '́' {
		t.Fatalf("caret %d is inside a letter", c)
	}
}

// In a wide journal a top-level block's time stamp takes room on its
// right: the text is laid out as narrower, as the input wraps it, so Up
// and Down find the rows the input draws.
func TestTheJournalsTimeStampNarrowsTheLaidOutText(t *testing.T) {
	long := strings.Repeat("word ", 40) + "end"
	h := openJournal(t, map[string]string{"journals/2026_11_30.md": "- " + long + "\n- next\n"})
	h.a.knowledge.Automatic = true // wide: the stamps show
	h.tt.Frame()
	h.editAt(long, 0)
	h.tt.Frame()
	if h.a.knowledge.stamps[h.a.editing] == "" {
		t.Fatal("no time stamp")
	}
	r := h.a.rows[h.a.rowOf[h.a.editing]]
	size, weight := h.a.editStyle(r)
	w, _ := h.a.rowText(r)
	var starts []int
	for _, l := range shapeBlock(long, size, weight, w).Lines() {
		starts = append(starts, l.Start)
	}
	if got := h.a.rowStarts(0); !slices.Equal(got, starts) {
		t.Fatalf("input rows %v, laid out %v", got, starts)
	}
}

// Down from where a Hebrew word begins in the row below lands where the
// input draws the caret near that x, not across the Hebrew run: the input
// always takes an offset's downstream side.
func TestDownToWhereTextChangesDirectionKeepsTheX(t *testing.T) {
	h := openPage(t, "- abc xyzw def\n- abc אבגד def\n")
	h.editAt("abc xyzw def", 4) // after "abc "
	before, _ := h.tt.TextCaret()
	h.key(0, ui.KeyDown)
	h.tt.Frame()
	after, _ := h.tt.TextCaret()
	if got := h.input(); got != "abc אבגד def" {
		t.Fatalf("Down edits %q", got)
	}
	// Offset 4's downstream side is drawn past the Hebrew word: the
	// nearest the input can draw is a letter away, before the space.
	if letter := advances([]rune("a"), []int{wt(400)}, 15)[1]; abs(after.X-before.X) > letter+0.5 {
		t.Fatalf("caret %.1f -> %.1f, at %d", before.X, after.X, h.a.caret)
	}
}

// Up into a journal block not yet edited lays it out with the time stamp
// the input gives it once edited, so the caret lands on the row drawn.
func TestUpIntoAnUnstampedJournalBlockFindsItsLastRow(t *testing.T) {
	h := openJournal(t, map[string]string{"journals/2026_11_30.md": "- first\n- next\n"})
	h.a.knowledge.Automatic = true
	h.tt.Frame()
	h.editAt("next", 0)
	r := h.a.rows[h.a.rowOf[h.a.editing]]
	size, weight := h.a.editStyle(r)
	full := h.a.textWidth(0)
	// Words that just fit the full width, but not beside a stamp.
	text := "w"
	for len(shapeBlock(text+" w", size, weight, full).Lines()) == 1 {
		text += " w"
	}
	h.a.cur = h.a.shown
	h.a.do(core.Op{Op: "set_content", At: []int{0}, Content: text})
	delete(h.a.knowledge.stamps, h.a.shown.doc.Blocks[0])
	h.tt.Frame()
	h.editAt("next", 0)
	h.key(0, ui.KeyUp)
	h.tt.Frame()
	if h.input() != text {
		t.Fatalf("Up edits %q", h.input())
	}
	rows := h.a.rowStarts(0)
	if len(rows) < 2 {
		t.Fatalf("the stamp did not wrap it: rows %v", rows)
	}
	if h.a.caret < rows[len(rows)-1] {
		t.Fatalf("caret %d on an earlier row than the last, %v", h.a.caret, rows)
	}
}
