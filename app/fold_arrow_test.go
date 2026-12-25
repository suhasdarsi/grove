package main

import "testing"

// Journals keep their fold arrows out of sight until hovered, but not on a
// phone, which has no hover to bring them out.
func TestJournalFoldArrowsStayOnAPhone(t *testing.T) {
	h := dailyHarness(t, map[string]string{
		"journals/2026_12_01.md": "- parent\n  - child\n",
		"journals/2026_11_30.md": "- TODO carried\n  due:: 2026-11-30\n",
	})
	h.a.show(place{journal: true})
	drawn := func(label string) bool {
		r, ok := h.tt.Find(label)
		if !ok {
			t.Fatalf("no %q; texts %q", label, h.tt.Texts())
		}
		return h.inkBelow(r, 220) > 0
	}
	for _, c := range []struct {
		w, ht int
		want  bool
	}{{1000, 700, false}, {390, 844, true}} {
		h.tt.SetSize(c.w, c.ht)
		h.tt.Frame()
		h.tt.Frame()
		for _, label := range []string{"Collapse", "Collapse carried tasks"} {
			if got := drawn(label); got != c.want {
				t.Errorf("%d wide: %q drawn %v, want %v", c.w, label, got, c.want)
			}
		}
	}
}
