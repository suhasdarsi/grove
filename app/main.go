package main

import (
	"log"
	"strconv"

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

type app struct {
	roots  []*block
	nextID int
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

func (a *app) view(c *ui.Context) {
	t := c.Theme()
	rows := a.flatten()
	ui.Column(c).Fill().Padding(24).Gap(2).Children(func() {
		for i, r := range rows {
			i, r := i, r
			ui.Row(c.Key(r.b.id)).Gap(6).Children(func() {
				ui.Box(c).Width(float32(20 * r.depth)).Shrink(0)
				ui.Text(c, "•").TextColor(t.TextMuted)
				ui.TextArea(c, &r.b.content).Bind(&r.b.ref).Label(r.b.id).Grow(1).
					OnTextKey(func(k ui.TextKey) bool {
						switch {
						case k.Key == ui.KeyEnter && k.Mods == 0:
							// Split: the smallest useful proof of "Enter makes a new
							// block". A real split-at-caret-offset, and Logseq's rule
							// for a block with open children, belongs to core (M1)
							// and the real editor (M2); here it always inserts an
							// empty sibling right after this row and moves there.
							nb := a.splitAfter(r)
							nb.ref.Focus()
							return true
						case k.Key == ui.KeyUp && k.Mods == 0:
							if i > 0 {
								rows[i-1].b.ref.Focus()
							}
							return true
						case k.Key == ui.KeyDown && k.Mods == 0:
							if i < len(rows)-1 {
								rows[i+1].b.ref.Focus()
							}
							return true
						}
						return false
					})
			})
		}
	})
}

func main() {
	a := &app{
		roots: []*block{
			{id: "a", content: "block one"},
			{id: "b", content: "block two", children: []*block{
				{id: "b1", content: "child of two"},
			}},
			{id: "c", content: "block three"},
		},
		nextID: 100,
	}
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
