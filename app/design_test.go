package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// DESIGN.md corrections (M3.4): each rule as the drawn result.

func TestHighlightIsAYellowWashAndKeepsTheTextColor(t *testing.T) {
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
	if hl.Background != ui.Hex("#FFF100").Alpha(0.35) || hl.Radius != 3 {
		t.Fatalf("highlight %+v", *hl)
	}
	if hl.Color != (ui.Color{}) && hl.Color != th.text {
		t.Fatalf("highlight text color %v", hl.Color)
	}
	for _, sp := range restSpans("==lit==", th, nil) {
		if sp.Text == "==" {
			t.Fatal("the delimiters show at rest")
		}
	}
}

func TestALinksColorWinsOverTheStylesAroundIt(t *testing.T) {
	th := lightTheme
	tagLook = nil
	for _, src := range []string{"**[[P]]**", "*[[P]]*", "~~[[P]]~~", "==[[P]]==", "**#tag**"} {
		for _, r := range restRuns(src, th, nil) {
			if r.kind != tokLink && r.kind != tokTag {
				continue
			}
			want := pick(r.kind == tokLink, th.link, th.tag)
			background := pick(r.kind == tokLink, ui.Color{}, supertagSpan("", th).Background)
			bold := pick(strings.HasPrefix(src, "**"), 600, 0) // the weight is the text's: bold only in ** **
			if r.span.Color != want || r.span.Weight != bold || r.span.Italic || r.span.Background != background {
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
	// The cross has ink in all four corners inside the box. Check areas
	// so the assertion works across subpixel positions of the SVG.
	y0 := int(box.Y + (box.H-taskBox)/2)
	for _, corner := range [][2]int{{3, 3}, {10, 3}, {3, 10}, {10, 10}} {
		ink := false
		for y := corner[1]; y < corner[1]+4; y++ {
			for x := corner[0]; x < corner[0]+4; x++ {
				c := img.RGBAAt(int(box.X)+x, y0+y)
				ink = ink || c.R > 200 && c.G > 155 && c.B > 155
			}
		}
		if !ink {
			t.Errorf("no cross stroke near %v", corner)
		}
	}
}

// The content column is centered in the note, at most 820 wide, at a
// small, a laptop and a large window; the title, the rows and the
// Bullets hang left of the column: a row's text starts where the title does.
// A pane too narrow to hang them keeps them inside.
func TestBulletsHangLeftOfTheTitle(t *testing.T) {
	h := openPage(t, "- alpha\n")
	h.tt.SetSize(1440, 900)
	h.tt.Frame()
	title, text := findIn(h, "p", sidebarW+1), findIn(h, "alpha", sidebarW+1)
	if d := text.X - title.X; d < -1 || d > 1 {
		t.Fatalf("text at %v, title at %v", text.X, title.X)
	}
	row := h.a.boxes[h.a.shown.doc.Blocks[0]]
	if x := row.X + h.a.bulletAt(0); x >= title.X {
		t.Fatalf("bullet at %v, not left of %v", x, title.X)
	}
	for _, gut := range []float32{0, arrowW, 24, rowLeft + arrowW, 200} {
		s := &sheet{gut: gut}
		if s.hang() < 0 || s.hang() > bulletSlot || s.gut > arrowW && s.gut-s.hang() < arrowW {
			t.Fatalf("gutter %v: hang %v", gut, s.hang())
		}
	}
}

// references share its left edge.
func TestTheContentColumnIsCentered(t *testing.T) {
	long := "word "
	for len(long) < 2000 {
		long += long
	}
	h := open(t, "pages/p.md", map[string]string{
		"pages/p.md": "- " + long + "\n",
		"pages/q.md": "- see [[p]]\n",
	})
	for _, w := range []float32{900, 1440, 2560} {
		h.tt.SetSize(int(w), 900)
		h.tt.Frame()
		h.tt.Frame()
		noteX := float32(sidebarW)
		noteW := w - noteX
		b := h.a.boxes[h.a.shown.doc.Blocks[0]]
		left, right := b.X+colLeft, b.X+b.W-rowRight
		if right-left > colMax+0.5 {
			t.Errorf("%v: column %v wide", w, right-left)
		}
		if ml, mr := left-noteX, noteX+noteW-right; ml-mr > 1 || mr-ml > 1 {
			t.Errorf("%v: margins %v and %v", w, ml, mr)
		}
		// The text itself stays in the column.
		if txt, ok := h.tt.Find(long); !ok || txt.X+txt.W > right+1 || txt.W > colMax {
			t.Errorf("%v: text at %v, column ends %v", w, txt, right)
		}
		for _, s := range []string{"p", "1 linked reference"} {
			r := findIn(h, s, noteX+1)
			if d := r.X - left; d < -1 || d > 1 {
				t.Errorf("%v: %q starts at %v, column at %v", w, s, r.X, left)
			}
		}
	}
	// The editing wash stops at the column's edge too.
	h.editAt(long, 0)
	b := h.a.boxes[h.a.shown.doc.Blocks[0]]
	if b.W > itemMaxW+0.5 {
		t.Fatalf("editing row %v wide", b.W)
	}
}

// findIn is where text s is drawn right of x and below the header (the
// first match there: the sidebar and the breadcrumb hold names too).
func findIn(h *harness, s string, x float32) ui.Rect {
	h.t.Helper()
	for _, info := range h.tt.AccessAll() {
		if info.Name == s && info.Bounds.X >= x && info.Bounds.Y >= headerH {
			return info.Bounds
		}
	}
	h.t.Fatalf("no %q right of %v", s, x)
	return ui.Rect{}
}

// clickTitle clicks a text below the header row, as a day's title, which
// the header's breadcrumb also names.
func clickTitle(h *harness, s string) {
	h.t.Helper()
	r := findIn(h, s, sidebarW+1)
	h.tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	h.tt.Frame()
}

func TestThePageShownIsMarkedOnceInTheSidebar(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{
		"pages/p.md":        "- a #p\n",
		"logseq/config.edn": "{:favorites [\"p\"]}\n",
	})
	h.tt.Frame()
	marked := func() sideItem {
		items := h.a.sideItems()
		n := 0
		for _, it := range items {
			if h.a.sideCurrent(it) {
				n++
			}
		}
		mark := h.a.markIndex(items)
		if mark < 0 {
			t.Fatal("nothing marked")
		}
		return items[mark]
	}
	if it := marked(); it.kind != sideFavorite || it.label != "p" {
		t.Fatalf("marked %+v", it)
	}
	h.a.navigate(h.a.supertagPlace("p")) // the tag p, whose page is the favorite p
	h.tt.Frame()
	if it := marked(); it.kind != sideTag || it.label != "p" {
		t.Fatalf("marked %+v", it)
	}
	h.a.navigate(place{pages: pagesAll})
	h.tt.Frame()
	if it := marked(); it.kind != sideAllPages {
		t.Fatalf("marked %+v", it)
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
	if fs, lh := r.font(); fs != tsH1.size || lh != tsH1.line {
		t.Fatalf("title font %v/%v", fs, lh)
	}
	if h.a.rows[1].depth != 0 {
		t.Fatalf("child depth %d", h.a.rows[1].depth)
	}
	title := h.a.boxes[r.b]
	kid := h.a.boxes[h.a.rows[1].b]
	if gap := kid.Y - (title.Y + title.H); gap < -0.5 || title.H < tsH1.line+32-0.5 {
		t.Fatalf("title box %+v, kid %+v", title, kid)
	}
	// The title's text starts where the child's bullet does: the 64 inset.
	tb := findIn(h, "top", sidebarW+1)
	if d := tb.X - (title.X + colLeft); d < -1 || d > 1 {
		t.Fatalf("title text at %v, inset at %v", tb.X, title.X+colLeft)
	}
	// The breadcrumb's items open what they name.
	h.click("Back to p")
	if h.a.zoom != nil {
		t.Fatal("still zoomed")
	}
}
