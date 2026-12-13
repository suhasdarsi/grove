package core

import (
	"runtime"
	"strings"
	"testing"
	"unsafe"
	"weak"
)

// collected reports whether the memory p points into is gone after GC.
func collected(p weak.Pointer[byte]) bool {
	for range 3 {
		runtime.GC()
	}
	return p.Value() == nil
}

// probe points into the memory s is stored in.
func probe(s string) weak.Pointer[byte] { return weak.Make(unsafe.StringData(s)) }

// Text that moves from a block to another (its tail when it is deleted or
// merged, its content and properties when it is merged) must not keep the
// rest of that block alive in the document that goes on.
func TestMovedTextLetsTheBlockGo(t *testing.T) {
	big := strings.Repeat("x", 4<<20)
	cases := []struct {
		name, src string
		op        string
		at        int // the index of the block the op runs on
		probe     func(b *Block) string
		want      string
	}{
		{ // nothing moves, but the block was its siblings' last
			name: "delete last", src: "- a\n- " + big + "\n", op: "delete", at: 1,
			probe: func(b *Block) string { return b.Content },
			want:  "- a\n",
		},
		{ // the reviewer's case: its tail goes to a new preamble
			name: "delete first", src: "- " + big + "\nkeep\n", op: "delete",
			probe: func(b *Block) string { return b.Content },
			want:  "keep\n",
		},
		{ // its tail goes to the block before it
			name: "delete later", src: "- a\n- " + big + "\nkeep\n", op: "delete", at: 1,
			probe: func(b *Block) string { return b.Content },
			want:  "- a\nkeep\n",
		},
		{ // its tail goes to the block before it
			name: "merge tail", src: "- a\n- " + big + "\nkeep\n", op: "merge_prev", at: 1,
			probe: func(b *Block) string { return b.Content },
		},
		{ // its properties go to the block before it
			name: "merge properties", src: "- a\n- b\n  k:: v\n  " + big + "\n", op: "merge_prev", at: 1,
			probe: func(b *Block) string { return b.Properties[0][1] },
		},
		{ // its content goes to an empty block before it
			name: "merge into empty", src: "-\n- " + big + "\nkeep\n", op: "merge_prev", at: 1,
			probe: func(b *Block) string { return b.Content },
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			doc := ParseBytes([]byte(c.src))
			b := doc.Blocks[c.at]
			p := probe(c.probe(b))
			if err := ApplyOps(doc, []Op{{Op: c.op, At: doc.PathOf(b)}}); err != nil {
				t.Fatal(err)
			}
			b = nil
			if !collected(p) {
				t.Errorf("the %s block's text is still held after %s", c.name, c.op)
			}
			if c.want != "" {
				if got := string(Serialize(doc)); got != c.want {
					t.Errorf("serialized %q, want %q", got, c.want)
				}
			}
			runtime.KeepAlive(doc)
		})
	}
}
