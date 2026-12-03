package core

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

var randomWords = []string{
	"alpha", "beta", "gamma", "delta", "note", "task", "idea",
	"review", "draft", "plan", "x", "y", "z", "two words",
}

func randomContent(rng *rand.Rand) string {
	n := 1 + rng.Intn(4)
	parts := make([]string, 0, n+1)
	if rng.Intn(4) == 0 {
		markers := []string{"TODO", "DOING", "DONE"}
		parts = append(parts, markers[rng.Intn(len(markers))])
	}
	for i := 0; i < n; i++ {
		w := randomWords[rng.Intn(len(randomWords))]
		switch rng.Intn(5) {
		case 0:
			w = "[[" + w + "]]"
		case 1:
			w = "#" + strings.ReplaceAll(w, " ", "")
		}
		parts = append(parts, w)
	}
	return strings.Join(parts, " ")
}

// randomDoc generates the text of a plausible Logseq file: nBlocks bullets,
// each 0..(current depth + 1) levels deep.
func randomDoc(rng *rand.Rand, nBlocks int) string {
	var lines []string
	depth := 0
	for i := 0; i < nBlocks; i++ {
		if i == 0 {
			depth = 0
		} else {
			depth = rng.Intn(depth + 2)
		}
		lines = append(lines, strings.Repeat("\t", depth)+"- "+randomContent(rng))
	}
	return strings.Join(lines, "\n") + "\n"
}

// allPaths collects the path of every block in the tree, in document order.
func allPaths(blocks []*Block) [][]int {
	var out [][]int
	walkBlocks(blocks, nil, func(path []int, _ *Block) {
		cp := append([]int{}, path...)
		out = append(out, cp)
	})
	return out
}

// validateTree checks the structural invariants every block must hold,
// however it got there: a split in two, a merge, an indent, and so on.
func validateTree(t *testing.T, blocks []*Block) {
	t.Helper()
	for _, b := range blocks {
		if b.Children == nil {
			t.Fatalf("block %q has a nil Children slice", b.Content)
		}
		if b.PageRefs == nil || b.BlockRefs == nil {
			t.Fatalf("block %q has nil ref slices", b.Content)
		}
		if b.Properties == nil {
			t.Fatalf("block %q has a nil Properties slice", b.Content)
		}
		validateTree(t, b.Children)
	}
}

func randomOp(rng *rand.Rand, doc *Document) Op {
	kinds := []string{
		"indent", "outdent", "move_up", "move_down", "split",
		"merge_prev", "delete", "toggle_collapse", "cycle_todo", "set_content",
	}
	paths := allPaths(doc.Blocks)
	at := paths[rng.Intn(len(paths))]

	block, _, _, _, ok := locate(doc, at)
	if !ok {
		panic("randomOp: path just collected did not locate")
	}
	op := Op{Op: kinds[rng.Intn(len(kinds))], At: at}
	switch op.Op {
	case "split":
		op.Offset = rng.Intn(len([]rune(block.Content)) + 1)
	case "set_content":
		op.Content = randomContent(rng)
	}
	return op
}

// TestRandomizedUndoRedo generates a random tree per seed (every other
// seed an odd file, see randomOddFile), applies a random
// sequence of structural operations (asserting the tree stays valid and that
// formatting it is a stable fixed point after every single one), then undoes
// every operation and asserts the document is restored byte for byte.
func TestRandomizedUndoRedo(t *testing.T) {
	const seeds = 500
	const opsPerSeed = 40
	for seed := 1; seed <= seeds; seed++ {
		seed := seed
		t.Run(fmt.Sprintf("seed_%d", seed), func(t *testing.T) {
			rng := rand.New(rand.NewSource(int64(seed)))
			original := []byte(randomDoc(rng, 1+rng.Intn(30)))
			if seed%2 == 0 {
				// odd files too: prose, other list markers, fences, CRLF,
				// bad UTF-8, odd indentation, no final newline
				original = randomOddFile(rng)
			}

			doc := ParseBytes(original)
			// The randomly generated text must itself be a stable fixed
			// point, or this test's own setup would be unsound.
			if got := Serialize(doc); string(got) != string(original) {
				t.Fatalf("seed %d: generated doc isn't byte-stable before any op:\nwant: %q\ngot:  %q", seed, original, got)
			}

			var hist History
			applied := 0
			for i := 0; i < opsPerSeed; i++ {
				if len(doc.Blocks) == 0 {
					break // delete can empty the tree; nothing left to operate on
				}
				op := randomOp(rng, doc)
				hist.Push(doc)
				if err := ApplyOps(doc, []Op{op}); err != nil {
					t.Fatalf("seed %d op %d (%+v): %v", seed, i, op, err)
				}
				applied++

				validateTree(t, doc.Blocks)

				s1 := Serialize(doc)
				s2 := Serialize(ParseBytes(s1))
				if string(s1) != string(s2) {
					t.Fatalf("seed %d op %d (%+v): format is not a stable fixed point:\nfirst:  %q\nsecond: %q", seed, i, op, s1, s2)
				}
			}

			for i := 0; i < applied; i++ {
				restored := hist.Undo()
				if restored == nil {
					t.Fatalf("seed %d: history ran out after %d of %d undos", seed, i, applied)
				}
				doc = restored
			}
			if got := Serialize(doc); string(got) != string(original) {
				t.Fatalf("seed %d: undo did not restore the original bytes:\nwant: %q\ngot:  %q", seed, original, got)
			}
		})
	}
	t.Logf("randomized undo/redo: %d seeds, %d ops each", seeds, opsPerSeed)
}

// History is an undo stack of whole-document snapshots. Operations are
// mutated in place by ApplyOps, so undo works by restoring a deep clone of
// the document taken just before the operation ran, rather than by inverting
// each operation.
type History struct {
	stack []*Document
}

// Push snapshots doc as it is now, before an operation is applied to it.
func (h *History) Push(doc *Document) {
	h.stack = append(h.stack, cloneDocument(doc))
}

// Undo pops the most recent snapshot, or returns nil if there is none.
func (h *History) Undo() *Document {
	if len(h.stack) == 0 {
		return nil
	}
	doc := h.stack[len(h.stack)-1]
	h.stack = h.stack[:len(h.stack)-1]
	return doc
}
