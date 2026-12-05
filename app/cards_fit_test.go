package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Known limit 6: a card shows as many fields as two lines of its width
// hold, then counts the rest.

func fieldsGraph(t *testing.T, n int, name func(int) string) *harness {
	var def, vals strings.Builder
	def.WriteString("- Supertag fields\n  supertag-template:: true\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&def, "\t- %s:\n", name(i))
		fmt.Fprintf(&vals, "\t- %s: v%d\n", name(i), i)
	}
	h := open(t, "pages/Notes.md", map[string]string{
		"pages/many.md":  def.String(),
		"pages/Notes.md": "- Packed #many\n" + vals.String(),
	})
	return h
}

// fieldsShown are the card's fields drawn, by their bounds, and the count
// of the rest (0 for none).
func (h *harness) fieldsShown(n int, name func(int) string) ([]ui.Rect, int) {
	var shown []ui.Rect
	for i := 0; i < n; i++ {
		if r, ok := h.tt.Find(fmt.Sprintf("%s: v%d", name(i), i)); ok {
			shown = append(shown, r)
		}
	}
	more := 0
	for k := 1; k <= n; k++ {
		if _, ok := h.tt.Find(plural(k, "more field")); ok {
			more = k
		}
	}
	return shown, more
}

func TestCardFieldsFillTwoLines(t *testing.T) {
	short := func(i int) string { return fmt.Sprintf("F%d", i) }
	for _, w := range []int{1300, 760} {
		h := fieldsGraph(t, 40, short)
		h.tt.SetSize(w, 900)
		h.tt.Frame()
		h.openTagTable("many")
		h.tt.Frame()
		h.tt.Frame()
		card, _ := h.cardOf("Packed")
		shown, more := h.fieldsShown(40, short)
		if len(shown) <= 6 {
			t.Fatalf("width %d: %d short fields shown: two lines hold more", w, len(shown))
		}
		if len(shown)+more != 40 {
			t.Fatalf("width %d: %d shown and +%d of 40", w, len(shown), more)
		}
		lines := map[float32]bool{}
		for _, r := range shown {
			lines[r.Y] = true
			if r.X+r.W > card.X+card.W+0.5 || r.Y+r.H > card.Y+card.H+0.5 {
				t.Fatalf("width %d: field %v outside the card %v", w, r, card)
			}
		}
		if len(lines) > 2 {
			t.Fatalf("width %d: fields on %d lines", w, len(lines))
		}
		r, _ := h.tt.Find(plural(more, "more field"))
		if r.X+r.W > card.X+card.W+0.5 {
			t.Fatalf("width %d: the count %v outside the card %v", w, r, card)
		}
	}
	// A few fit: all shown, nothing counted.
	h := fieldsGraph(t, 4, short)
	h.tt.SetSize(1300, 900)
	h.tt.Frame()
	h.openTagTable("many")
	h.tt.Frame()
	if shown, more := h.fieldsShown(4, short); len(shown) != 4 || more != 0 {
		t.Fatalf("%d shown, +%d", len(shown), more)
	}
}
