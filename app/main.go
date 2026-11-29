package main

import (
	"log"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// block is the M0 proof's stand-in for core's real block type: just enough
// state to prove the editing approach (a tree of multi-line, editable rows).
type block struct {
	id       string
	content  string
	children []*block
	ref      ui.Ref
	lines    ui.TextLines // where its input wraps, while it is being edited
}

// row is one flattened, visible line of the outline: a block, the depth it
// is drawn at, its parent (nil for a root block) and its index among its
// siblings, so Enter can insert a new sibling right after it.
type row struct {
	b      *block
	depth  int
	parent *block
	index  int
}

// app is the outline. The editing approach (M0 decision): the rows are a
// virtualized ui.List, which builds only the rows in view; exactly one
// row, the block being edited, is a TextArea showing its Markdown, and every
// other row is a RichText of styled runs. One TextArea per row was measured
// and rejected (see bench_test.go and the M0 report).
type app struct {
	roots  []*block
	nextID int
	list   ui.ListState
	rows   []*row

	editing   *block // the block whose row is the input, nil for none
	caret     int    // its caret, in runes, as the last frame left it
	wantCaret int    // where to put the caret as its input appears; -1 none
}

func (a *app) newBlock(content string) *block {
	a.nextID++
	return &block{id: "b" + strconv.Itoa(a.nextID), content: content}
}

// insertAfter inserts nb right after index i of a root or a block's children.
func insertAfter(siblings []*block, i int, nb *block) []*block {
	out := make([]*block, 0, len(siblings)+1)
	out = append(out, siblings[:i+1]...)
	out = append(out, nb)
	out = append(out, siblings[i+1:]...)
	return out
}

// flatten walks the open tree (M0 has no collapsing yet) into the rows the
// view draws, in order, with each row's position recorded so Enter and the
// arrow keys can find its neighbors.
func (a *app) flatten() []*row {
	var rows []*row
	var walk func(siblings []*block, parent *block, depth int)
	walk = func(siblings []*block, parent *block, depth int) {
		for i, b := range siblings {
			rows = append(rows, &row{b: b, depth: depth, parent: parent, index: i})
			walk(b.children, b, depth+1)
		}
	}
	walk(a.roots, nil, 0)
	return rows
}

func (a *app) splitAfter(r *row) *block {
	nb := a.newBlock("")
	if r.parent == nil {
		a.roots = insertAfter(a.roots, r.index, nb)
	} else {
		r.parent.children = insertAfter(r.parent.children, r.index, nb)
	}
	return nb
}

// edit makes b the block being edited, with its caret at caret runes.
func (a *app) edit(b *block, caret int) {
	a.editing = b
	a.wantCaret = caret
	b.ref.Focus()
}

// lineOf returns the logical line (between newlines) holding the caret, the
// rune offset that line starts at, and the caret's column within it.
func lineOf(text []rune, caret int) (line, start, col int) {
	caret = min(max(caret, 0), len(text))
	for i := 0; i < caret; i++ {
		if text[i] == '\n' {
			line++
			start = i + 1
		}
	}
	return line, start, caret - start
}

// visualRow returns which visual row of its line a column falls on, given
// where the line's rows start (TextLines.Rows), and the column within it.
func visualRow(rowStarts []int, col int) (row, colInRow int) {
	for k := len(rowStarts) - 1; k >= 0; k-- {
		if col >= rowStarts[k] {
			return k, col - rowStarts[k]
		}
	}
	return 0, col
}

// crossesUp reports whether Up from caret leaves the block: only from its
// first visual row (the first row of its first line). It also returns the
// caret's column within its visual row, the horizontal position to keep.
func crossesUp(text string, caret int, rowsOf func(line int) []int) (bool, int) {
	line, _, col := lineOf([]rune(text), caret)
	vr, x := visualRow(rowsOf(line), col)
	return line == 0 && vr == 0, x
}

// crossesDown reports whether Down from caret leaves the block: only from
// the last visual row of its last line.
func crossesDown(text string, caret int, rowsOf func(line int) []int) (bool, int) {
	r := []rune(text)
	line, _, col := lineOf(r, caret)
	rows := rowsOf(line)
	vr, x := visualRow(rows, col)
	last := strings.Count(text, "\n")
	return line == last && vr == len(rows)-1, x
}

// enterFromBelow is where the caret lands coming up into text at column x:
// on its last line. The block it enters is not laid out as an input yet,
// so a wrapped last line is entered at x along the line, not along its
// last visual row.
func enterFromBelow(text string, x int) int {
	r := []rune(text)
	start := 0
	for i, ch := range r {
		if ch == '\n' {
			start = i + 1
		}
	}
	return start + min(x, len(r)-start)
}

// enterFromAbove is where the caret lands coming down into text at column
// x: on its first line.
func enterFromAbove(text string, x int) int {
	r := []rune(text)
	end := len(r)
	for i, ch := range r {
		if ch == '\n' {
			end = i
			break
		}
	}
	return min(x, end)
}

func (a *app) onKey(i int, r *row, k ui.TextKey) bool {
	rowsOf := func(line int) []int { return r.b.lines.Rows(line) }
	switch {
	case k.Key == ui.KeyEnter && k.Mods == 0:
		// Split: the smallest useful proof of "Enter makes a new block". A
		// real split-at-caret-offset, and Logseq's rule for a block with
		// open children, belong to core (M1) and the real editor (M2); here
		// it always inserts an empty sibling right after this row.
		a.edit(a.splitAfter(r), 0)
		return true
	case k.Key == ui.KeyEscape && k.Mods == 0:
		a.editing = nil
		return true
	case k.Key == ui.KeyUp && k.Mods == 0:
		cross, x := crossesUp(k.Text(), a.caret, rowsOf)
		if !cross || i == 0 {
			return false // the input moves within the block, or to its start
		}
		prev := a.rows[i-1].b
		a.edit(prev, enterFromBelow(prev.content, x))
		return true
	case k.Key == ui.KeyDown && k.Mods == 0:
		cross, x := crossesDown(k.Text(), a.caret, rowsOf)
		if !cross || i == len(a.rows)-1 {
			return false
		}
		next := a.rows[i+1].b
		a.edit(next, enterFromAbove(next.content, x))
		return true
	}
	return false
}

// bullet draws DESIGN.md's 6px bullet, accent while its block is edited,
// centered on the first line (15pt at 1.5 line height: 22.5 high).
func bullet(c *ui.Context, editing bool) {
	col := colTertiary
	if editing {
		col = colAccent
	}
	ui.Box(c).Size(6, 22).Shrink(0).Draw(func(p *ui.Painter, rc ui.Rect) {
		p.Fill(ui.Rect{X: rc.X, Y: rc.Y + 8, W: 6, H: 6}, col, 3)
	})
}

// checkbox draws DESIGN.md's 14px task box for a marker, radius 4.
func checkbox(c *ui.Context, m string) {
	ui.Box(c).Size(14, 22).Shrink(0).Draw(func(p *ui.Painter, rc ui.Rect) {
		box := ui.Rect{X: rc.X, Y: rc.Y + 4, W: 14, H: 14}
		switch m {
		case "DONE":
			p.Fill(box, colDone, 4)
			p.StrokePolyline([][2]float32{{box.X + 3.5, box.Y + 7}, {box.X + 6, box.Y + 10}, {box.X + 10.5, box.Y + 4}}, 1.75, ui.RGB(255, 255, 255))
		case "CANCELED":
			p.Fill(box, colCanceled, 4)
			p.Line(box.X+4, box.Y+4, box.X+10, box.Y+10, 1.75, ui.RGB(255, 255, 255))
			p.Line(box.X+10, box.Y+4, box.X+4, box.Y+10, 1.75, ui.RGB(255, 255, 255))
		case "DOING", "NOW":
			p.Stroke(box, colDoing, 4, 1.5)
		default:
			p.Stroke(box, colTertiary, 4, 1.5)
		}
	})
}

func (a *app) rowView(c *ui.Context, i int) {
	r := a.rows[i]
	editing := a.editing == r.b
	line := ui.Row(c).Gap(8).AlignItems(ui.Start).Padding(0, 8).Radius(8)
	if editing {
		line.Background(colHover) // DESIGN.md: a wash, no box, no border
	}
	line.Children(func() {
		ui.Box(c).Width(float32(24 * r.depth)).Shrink(0)
		bullet(c, editing)
		if editing {
			in := ui.TextAreaBase(c.Key("edit"), &r.b.content).Bind(&r.b.ref).
				Label(r.b.id).Lines(1, 50).Grow(1).FontSize(15).LineHeight(1.5).
				TextColor(colPrimary).CaretColor(colAccent).TrackLines(&r.b.lines).
				TextRanges(editRanges(r.b.content)...).
				OnTextKey(func(k ui.TextKey) bool { return a.onKey(i, r, k) })
			if a.wantCaret >= 0 {
				in.SetTextSelection(a.wantCaret, a.wantCaret)
				a.wantCaret = -1
			}
			_, a.caret = in.TextAnchorCaret()
			return
		}
		if m := marker(r.b.content); m != "" {
			checkbox(c, m)
		}
		text := ui.RichText(c, restSpans(r.b.content)...).FontSize(15).LineHeight(1.5).Grow(1)
		if text.Clicked() {
			a.edit(r.b, len([]rune(r.b.content)))
		}
	})
}

func (a *app) view(c *ui.Context) {
	a.rows = a.flatten()
	a.list.Key = func(i int) any { return a.rows[i].b.id }
	ui.List(c, &a.list, len(a.rows), func(i int) { a.rowView(c, i) }).
		Grow(1).Gap(6).Padding(24, 40).Background(ui.Hex("#FFFFFF"))
}

func newApp(roots []*block) *app {
	return &app{roots: roots, nextID: 100, wantCaret: -1}
}

func main() {
	a := newApp([]*block{
		{id: "a", content: "block one with **bold**, a [[link]] and #tag"},
		{id: "b", content: "TODO block two\nhas a second line", children: []*block{
			{id: "b1", content: "DONE child of two"},
		}},
		{id: "c", content: "block three"},
	})
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:     "Grove (M0 proof)",
			Width:     640,
			Height:    420,
			MinWidth:  420,
			MinHeight: 280,
			StateKey:  "main",
			Content:   ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
