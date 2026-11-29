package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// DESIGN.md corrections (M3.4): each rule as the drawn result.

func TestHighlightIsAWarmWashAndKeepsTheTextColor(t *testing.T) {
	th := lightTheme
	var hl *ui.Span
	for _, sp := range restSpans("a ==lit== b", th, nil) {
		if sp.Text == "lit" {
			s := sp
			hl = &s
		}
	}
	if hl == nil {
		t.Fatal("no highlighted span")
	}
	if hl.Background != ui.Hex("#FEF3C7") || hl.Radius != 4 || hl.PaddingX != 4 || hl.PaddingY != 2 {
		t.Fatalf("highlight %+v", *hl)
	}
	if hl.Color != (ui.Color{}) && hl.Color != th.text {
		t.Fatalf("highlight text color %v", hl.Color)
	}
	if darkTheme.highlight != ui.Hex("#422006") {
		t.Fatalf("dark highlight %v", darkTheme.highlight)
	}
	for _, sp := range restSpans("==lit==", th, nil) {
		if sp.Text == "==" {
			t.Fatal("the delimiters show at rest")
		}
	}
}

func TestALinksColorWinsOverTheStylesAroundIt(t *testing.T) {
	th := lightTheme
	for _, src := range []string{"**[[P]]**", "*[[P]]*", "~~[[P]]~~", "==[[P]]==", "**#tag**"} {
		for _, r := range restRuns(src, th, nil) {
			if r.kind != tokLink && r.kind != tokTag {
				continue
			}
			want := pick(r.kind == tokLink, th.link, th.tag)
			if r.span.Color != want || r.span.Weight != 500 || r.span.Italic || r.span.Background != (ui.Color{}) {
				t.Errorf("%s: %+v", src, r.span)
			}
		}
	}
}

func TestCanceledBoxShowsACross(t *testing.T) {
	h := openPage(t, "- CANCELED gone\n")
	h.tt.Frame()
	box, ok := h.tt.Find("CANCELED")
	if !ok {
		t.Fatalf("no box; texts %q", h.tt.Texts())
	}
	img := h.tt.Image()
	// The box is 14px at the row's middle: a cross is white on both
	// diagonals near the corners; a dash would leave them box-colored.
	y0 := box.Y + (box.H-14)/2
	white := func(x, y float32) bool {
		c := img.RGBAAt(int(x), int(y))
		return c.R > 200 && c.G > 200 && c.B > 200
	}
	for _, p := range [][2]float32{{5, 5}, {9, 5}, {5, 9}, {9, 9}} {
		if !white(box.X+p[0], y0+p[1]) {
			t.Errorf("no cross stroke at %v", p)
		}
	}
}

func TestTheContentColumnIsCappedAtTheLeftInset(t *testing.T) {
	long := "word "
	for len(long) < 600 {
		long += long
	}
	h := openPage(t, "- "+long+"\n")
	h.tt.SetSize(1800, 800)
	h.tt.Frame()
	b := h.a.boxes[h.a.shown.doc.Blocks[0]]
	if b.W > itemMaxW+0.5 || b.W < itemMaxW-0.5 {
		t.Fatalf("row width %v, want %v", b.W, float32(itemMaxW))
	}
	// Not centered: it starts where the note does, right of the sidebar.
	if b.X > sidebarW+1 {
		t.Fatalf("row starts at %v", b.X)
	}
	if h.a.noteW != itemMaxW {
		t.Fatalf("noteW %v", h.a.noteW)
	}
	// The editing wash stops at the column's edge too.
	h.editAt(long, 0)
	b = h.a.boxes[h.a.shown.doc.Blocks[0]]
	if b.X+b.W > sidebarW+itemMaxW+1 {
		t.Fatalf("editing row reaches %v", b.X+b.W)
	}
}

func TestThePageShownIsMarkedOnceInTheSidebar(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{
		"pages/p.md":        "- a\n",
		"logseq/config.edn": "{:favorites [\"p\"]}\n",
	})
	h.tt.Frame()
	items := h.a.sideItems()
	n := 0
	for _, it := range items {
		if it.p == h.a.shown || it.kind != sideLabel && it.kind != sideJournal && it.p == nil && h.a.g.find(it.label) == h.a.shown {
			n++
		}
	}
	if n < 3 {
		t.Fatalf("p appears %d times; want favorites, recent and all pages", n)
	}
	mark := h.a.markIndex(items)
	if mark < 0 || items[mark].kind != sideFavorite {
		t.Fatalf("marked %d (%+v)", mark, items)
	}
}

func TestAZoomedBlockIsATitle(t *testing.T) {
	h := openPage(t, "- top\n\t- kid\n")
	h.editAt("top", 0)
	h.key(ui.Cmd, ui.KeyPeriod)
	h.key(0, ui.KeyEscape)
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	r := h.a.rows[0]
	if !r.title || r.b.Content != "top" {
		t.Fatalf("first row %+v", r)
	}
	if fs, lh := r.font(); fs != 20 || lh != 26 {
		t.Fatalf("title font %v/%v", fs, lh)
	}
	if h.a.rows[1].depth != 0 {
		t.Fatalf("child depth %d", h.a.rows[1].depth)
	}
	title := h.a.boxes[r.b]
	kid := h.a.boxes[h.a.rows[1].b]
	if gap := kid.Y - (title.Y + title.H); gap < -0.5 || title.H < 26+32-0.5 {
		t.Fatalf("title box %+v, kid %+v", title, kid)
	}
	// The title's text starts where the child's bullet does: the 64 inset.
	tb, _ := h.tt.Find("top")
	if d := tb.X - (title.X + colLeft); d < -1 || d > 1 {
		t.Fatalf("title text at %v, inset at %v", tb.X, title.X+colLeft)
	}
	// The breadcrumb's items open what they name.
	h.click("Back to p")
	if h.a.zoom != nil {
		t.Fatal("still zoomed")
	}
}
