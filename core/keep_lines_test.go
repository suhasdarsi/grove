package core

import (
	"math/rand"
	"strings"
	"testing"
)

// Editing a block changes only the lines whose content changed: every
// other line of the block is written as read, in its place.

func edit(t *testing.T, src string, ops ...Op) string {
	t.Helper()
	doc := ParseBytes([]byte(src))
	if err := ApplyOps(doc, ops); err != nil {
		t.Fatal(err)
	}
	return string(Serialize(doc))
}

// A property line between text lines stays between them.
func TestAPropertyAmidTheTextStaysInPlace(t *testing.T) {
	got := edit(t, "- A\n  id:: 1\n  more\n- next\n", Op{Op: "set_content", At: []int{0}, Content: "B\nmore"})
	if want := "- B\n  id:: 1\n  more\n- next\n"; got != want {
		t.Fatalf("%q\nwant %q", got, want)
	}
}

// Two edits in one block of mixed endings: the untouched line keeps its.
func TestTwoEditsKeepAnUntouchedLinesEnding(t *testing.T) {
	got := edit(t, "- A\r\n  keep\n  pin:: yes\r\n- C\n",
		Op{Op: "set_content", At: []int{0}, Content: "B\nkeep"},
		Op{Op: "set_property", At: []int{0}, Offset: 0, Content: "pin:: no"})
	if want := "- B\r\n  keep\n  pin:: no\r\n- C\n"; got != want {
		t.Fatalf("%q\nwant %q", got, want)
	}
}

// Lines of an edited block that did not change are not re-spaced.
func TestUntouchedLinesAreNotRespaced(t *testing.T) {
	src := "- A\n\tkey::value\n   odd indent\n\tpin::  two spaces\n- C\n"
	got := edit(t, src, Op{Op: "set_content", At: []int{0}, Content: "B\nkey::value\n odd indent"})
	if want := "- B\n\tkey::value\n   odd indent\n\tpin::  two spaces\n- C\n"; got != want {
		t.Fatalf("%q\nwant %q", got, want)
	}
}

// The report's bulk-rename shape: the field line changes, its
// continuations (one with an odd indent) do not.
func TestAChildFieldEditLeavesItsContinuations(t *testing.T) {
	src := "- Post\n  - Status: Draft\r\n    keep\n   last\r\n- next\n"
	got := edit(t, src, Op{Op: "set_content", At: []int{0, 0}, Content: "Status: Open\nkeep\nlast"})
	if want := "- Post\n  - Status: Open\r\n    keep\n   last\r\n- next\n"; got != want {
		t.Fatalf("%q\nwant %q", got, want)
	}
}

// A renamed property stays in its place; an added one goes after the
// property it follows; a new text line goes after the line it follows.
func TestPropertiesAndNewLinesFindTheirPlace(t *testing.T) {
	src := "- A\n  a:: 1\n  b:: 2\n  more\n"
	got := edit(t, src,
		Op{Op: "set_property", At: []int{0}, Offset: 0, Content: "z:: 1"},
		Op{Op: "set_property", At: []int{0}, Offset: 2, Content: "c:: 3"},
		Op{Op: "set_content", At: []int{0}, Content: "A\nmore\nextra"})
	if want := "- A\n  z:: 1\n  b:: 2\n  c:: 3\n  more\n  extra\n"; got != want {
		t.Fatalf("%q\nwant %q", got, want)
	}
}

// The pre-block: one property changes, the others, the empty line after
// them and the text stay as read.
func TestAPagePropertyEditLeavesTheRest(t *testing.T) {
	src := "alias:: y\r\ntitle:: x\n\n\tSome text\r\n\n- a\n"
	got := edit(t, src, Op{Op: "set_property", At: []int{0}, Offset: 1, Content: "title:: z"})
	if want := "alias:: y\r\ntitle:: z\n\n\tSome text\r\n\n- a\n"; got != want {
		t.Fatalf("%q\nwant %q", got, want)
	}
}

// Moved and edited: kept lines take the new indentation, nothing else.
func TestAMovedEditedBlockKeepsItsLines(t *testing.T) {
	src := "- p\n- A\n  id:: 1\n\tmore\n"
	got := edit(t, src, Op{Op: "set_content", At: []int{1}, Content: "B\nmore"}, Op{Op: "indent", At: []int{1}})
	if want := "- p\n\t- B\n\t  id:: 1\n\t\tmore\n"; got != want {
		t.Fatalf("%q\nwant %q", got, want)
	}
}

// A code fence opened by an edit around a kept property line: the block
// is written anew, so it still reads as what it holds.
func TestAFenceAroundAKeptPropertyReadsBack(t *testing.T) {
	src := "- A\n  x\n  id:: 1\n  y\n"
	doc := ParseBytes([]byte(src))
	ApplyOps(doc, []Op{{Op: "set_content", At: []int{0}, Content: "A\n```\ny\n```"}})
	re := ParseBytes(Serialize(doc))
	if re.Blocks[0].Content != doc.Blocks[0].Content || !sameProps(re.Blocks[0].Properties, doc.Blocks[0].Properties) {
		t.Fatalf("read back %q %v from %q", re.Blocks[0].Content, re.Blocks[0].Properties, Serialize(doc))
	}
}

// Random odd files: change one line of one block (a text line or a
// property's value). The output is the input with only that line
// replaced, and the block reads back as edited.
func TestChangingOneLineChangesOnlyIt(t *testing.T) {
	rng := rand.New(rand.NewSource(11))
	runs := 0
	for i := 0; i < 20000; i++ {
		x := randomOddFile(rng)
		doc := ParseBytes(x)
		var blocks []*Block
		var paths [][]int
		walkBlocks(doc.Blocks, nil, func(p []int, b *Block) {
			if !b.Pre {
				blocks, paths = append(blocks, b), append(paths, append([]int{}, p...))
			}
		})
		if len(blocks) == 0 {
			continue
		}
		k := rng.Intn(len(blocks))
		b, at := blocks[k], paths[k]
		items := blockLines(b)
		j := rng.Intn(len(items))
		it := items[j]
		if IsFenceLine(it.text) || it.kind == 'c' && j > 0 && it.text == "" {
			continue // the fence state or a blank line: not one line's change
		}
		var op Op
		var line string
		if it.kind == 'p' {
			pi := 0
			for _, o := range items[:j] {
				if o.kind == 'p' {
					pi++
				}
			}
			op = Op{Op: "set_property", At: at, Offset: pi, Content: it.key + ":: changed value"}
			line = b.indent + "  " + it.key + ":: changed value"
		} else {
			var lines []string
			ci := 0
			for n, o := range items {
				if o.kind != 'c' {
					continue
				}
				if n == j {
					ci = len(lines)
					lines = append(lines, "changed line")
				} else {
					lines = append(lines, o.text)
				}
			}
			op = Op{Op: "set_content", At: at, Content: strings.Join(lines, "\n")}
			line = b.indent + "  changed line"
			if ci == 0 {
				line = b.indent + "- changed line"
			}
		}
		var w strings.Builder
		if doc.BOM {
			w.Write(bom)
		}
		for _, n := range nodesInOrder(doc) {
			if n != b {
				w.WriteString(rawOf(n.head) + rawOf(n.tail))
				continue
			}
			for h, ln := range n.head {
				if h == j {
					ln = rawLine{line, ln.end} // only the last line of the file has none
				}
				w.WriteString(ln.text + ln.end)
			}
			w.WriteString(rawOf(n.tail))
		}
		want := w.String()
		if err := ApplyOps(doc, []Op{op}); err != nil {
			t.Fatal(err)
		}
		m := misreads
		got := string(Serialize(doc))
		if misreads > m { // the change reads as more than it is: written as before
			continue
		}
		if got != want {
			t.Fatalf("file %d, block %v line %d:\ninput: %q\nwant:  %q\ngot:   %q", i, at, j, x, want, got)
		}
		runs++
	}
	if runs < 5000 {
		t.Fatalf("only %d runs", runs)
	}
}

// sameProps reports whether a and b hold the same properties, in any
// order.
func sameProps(a, b [][2]string) bool {
	if len(a) != len(b) {
		return false
	}
	n := map[[2]string]int{}
	for _, kv := range a {
		n[kv]++
	}
	for _, kv := range b {
		if n[kv] == 0 {
			return false
		}
		n[kv]--
	}
	return true
}
