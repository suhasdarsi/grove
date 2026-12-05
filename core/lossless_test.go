package core

import (
	"bytes"
	"cmp"
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// oddPieces are the lines real files hold besides well-formed bullets:
// other list markers, prose, headings, fences, front matter, properties,
// odd indentation, bad UTF-8, stray carriage returns.
var oddPieces = []string{
	"- a", "- b", "\t- c", "  - d", "    - e", "\t\t- f", "   - g", "-", "- ", "-\tt",
	"* star", "+ plus", "1. one", "> quote", "---", "-no space", "# Heading",
	"prose line", "  continued", "\tcontinued", "", " ", "\t",
	"```", "  ```", "\t```", "key:: value", "  id:: 6513e7c4-0000-4000-8000-000000000001",
	"collapsed:: true", "  collapsed:: true", "caf\xe9", "\xff\xfe", "trailing  ",
	"\r", "- x\r", "TODO [#A] task", "- DONE done", "[[link]] #tag",
}

func randomOddFile(rng *rand.Rand) []byte {
	var b bytes.Buffer
	if rng.Intn(10) == 0 {
		b.Write(bom)
	}
	n := rng.Intn(25)
	for i := 0; i < n; i++ {
		b.WriteString(oddPieces[rng.Intn(len(oddPieces))])
		switch rng.Intn(6) {
		case 0:
			b.WriteString("\r\n")
		default:
			b.WriteString("\n")
		}
	}
	if n > 0 && rng.Intn(3) == 0 {
		// no final newline, or a last line that is all text
		out := b.Bytes()
		out = bytes.TrimSuffix(bytes.TrimSuffix(out, []byte("\n")), []byte("\r"))
		return append([]byte(nil), out...)
	}
	return b.Bytes()
}

func randomBytes(rng *rand.Rand) []byte {
	alphabet := []byte("- \t\n\r*+#`:abc\xef\xbb\xbf\xe9\x00")
	n := rng.Intn(60)
	out := make([]byte, n)
	for i := range out {
		if rng.Intn(8) == 0 {
			out[i] = byte(rng.Intn(256))
		} else {
			out[i] = alphabet[rng.Intn(len(alphabet))]
		}
	}
	return out
}

// nodesInOrder lists every node of doc in file order: the pre-block, then
// each block before its children.
func nodesInOrder(doc *Document) []*Block {
	var out []*Block
	var walk func([]*Block)
	walk = func(bs []*Block) {
		for _, b := range bs {
			out = append(out, b)
			walk(b.Children)
		}
	}
	walk(doc.Blocks)
	return out
}

func rawOf(lines []rawLine) string {
	var sb strings.Builder
	for _, ln := range lines {
		sb.WriteString(ln.text + ln.end)
	}
	return sb.String()
}

// checkLossless asserts that every byte of x belongs to exactly one node
// (the nodes' raw lines, in order, are x) and that Serialize gives x back.
func checkLossless(t *testing.T, x []byte) {
	t.Helper()
	doc := ParseBytes(x)
	var sb strings.Builder
	if doc.BOM {
		sb.Write(bom)
	}
	for _, b := range nodesInOrder(doc) {
		sb.WriteString(rawOf(b.head) + rawOf(b.tail))
	}
	if sb.String() != string(x) {
		t.Fatalf("nodes do not partition the input:\ninput: %q\nnodes: %q", x, sb.String())
	}
	if got := Serialize(doc); !bytes.Equal(got, x) {
		t.Fatalf("Serialize(Parse(x)) != x:\nx:   %q\ngot: %q", x, got)
	}
}

func FuzzRoundTrip(f *testing.F) {
	for _, s := range []string{
		"", "\n", "- a\n", "* a\n* b\n", "# Title\n\nSome prose.\n\n- a\n",
		"\xef\xbb\xbf- a\n", "- caf\xe9\n- b\n", "- a\r\n- b\r\n", "- ```\n  - x\n  ```\n- b",
		"title:: x\n\n- a\n  id:: 1", "    - a\n  - b\n- c\n\t\t- d",
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, x []byte) {
		checkLossless(t, x)
	})
}

// TestRoundTripRandomFiles is the fuzz invariant over many seeded inputs,
// so it runs on every `go test`: odd but plausible files, and arbitrary
// bytes.
func TestRoundTripRandomFiles(t *testing.T) {
	rng := rand.New(rand.NewSource(20261130))
	for i := 0; i < 20000; i++ {
		checkLossless(t, randomOddFile(rng))
		checkLossless(t, randomBytes(rng))
	}
}

// TestEditingOneBlockLeavesEveryOtherNode edits one random block of a
// random odd file and checks the output is the input with only that
// block's head replaced: every other node's raw text, the edited block's
// tail, and the BOM are unchanged.
func TestEditingOneBlockLeavesEveryOtherNode(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	edits := 0
	for i := 0; i < 20000; i++ {
		x := randomOddFile(rng)
		doc := ParseBytes(x)
		nodes := nodesInOrder(doc)
		var paths [][]int
		walkBlocks(doc.Blocks, nil, func(p []int, b *Block) {
			if !b.Pre {
				paths = append(paths, append([]int{}, p...))
			}
		})
		if len(paths) == 0 {
			continue
		}
		at := paths[rng.Intn(len(paths))]
		target, _, _, _, _ := locate(doc, at)
		content := randomContent(rng)

		var want strings.Builder
		if doc.BOM {
			want.Write(bom)
		}
		for _, b := range nodes {
			if b != target {
				want.WriteString(rawOf(b.head) + rawOf(b.tail))
				continue
			}
			end := b.head[0].end
			if end == "" {
				end = doc.Newline
			}
			// The regenerated head: lines equal to the old head's from its
			// start keep their endings by index, those equal from its end
			// by index from the end; the rest take the first line's.
			gen := []rawLine{{b.indent + "- " + content, end}}
			for _, kv := range b.Properties {
				gen = append(gen, rawLine{b.indent + "  " + kv[0] + ":: " + kv[1], end})
			}
			n, p := min(len(gen), len(b.head)), 0
			for ; p < n && gen[p].text == b.head[p].text; p++ {
				gen[p].end = cmp.Or(b.head[p].end, end)
			}
			for k := 1; k <= n-p && gen[len(gen)-k].text == b.head[len(b.head)-k].text; k++ {
				gen[len(gen)-k].end = cmp.Or(b.head[len(b.head)-k].end, end)
			}
			want.WriteString(rawOf(gen))
			want.WriteString(rawOf(b.tail))
		}
		w := want.String()
		if !doc.finalNewline && nodes[len(nodes)-1] == target && len(target.tail) == 0 {
			// the regenerated head ends the file, which had no final
			// newline: it keeps not having one
			w = strings.TrimSuffix(strings.TrimSuffix(w, "\n"), "\r")
		}

		if err := ApplyOps(doc, []Op{{Op: "set_content", At: at, Content: content}}); err != nil {
			t.Fatal(err)
		}
		if got := string(Serialize(doc)); got != w {
			t.Fatalf("file %d: editing %v changed other nodes\ninput: %q\nwant:  %q\ngot:   %q", i, at, x, w, got)
		}
		edits++
	}
	if edits < 10000 {
		t.Fatalf("only %d edits ran", edits)
	}
}

// TestStarAndPlusAreNotBlocks pins the choice that only "-" starts a
// block, as in Logseq: "* " and "+ " lines are text of the block before
// them (or of the pre-block).
func TestStarAndPlusAreNotBlocks(t *testing.T) {
	doc := ParseBytes([]byte("* a\n+ b\n- c\n  * d\n"))
	if len(doc.Blocks) != 2 || !doc.Blocks[0].Pre || doc.Blocks[0].Content != "* a\n+ b" {
		t.Fatalf("blocks %+v", doc.Blocks)
	}
	if c := doc.Blocks[1]; c.Content != "c\n* d" || len(c.Children) != 0 {
		t.Fatalf("c = %q with %d children", c.Content, len(c.Children))
	}
}

func ExampleSerialize_edit() {
	doc := ParseBytes([]byte("# Title\r\n\r\nprose\r\n- a\r\n\r\n- b\r\n\t- c\r\nloose\r\n"))
	_ = ApplyOps(doc, []Op{{Op: "set_content", At: []int{2}, Content: "B"}})
	fmt.Printf("%q\n", Serialize(doc))
	// Output: "# Title\r\n\r\nprose\r\n- a\r\n\r\n- B\r\n\t- c\r\nloose\r\n"
}
