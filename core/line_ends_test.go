package core

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// R2-4: endings are kept by place: an edited line matching a later line's
// text takes nothing from it.
func TestLineEndsAreKeptByPlace(t *testing.T) {
	src := "- A\r\n  old\n  mid\n  new\r\n- B\n"
	doc := ParseBytes([]byte(src))
	if err := ApplyOps(doc, []Op{{Op: "set_content", At: []int{0}, Content: "A\nnew\nmid\nnew"}}); err != nil {
		t.Fatal(err)
	}
	if got, want := string(Serialize(doc)), "- A\r\n  new\r\n  mid\n  new\r\n- B\n"; got != want {
		t.Fatalf("%q\nwant %q", got, want)
	}
}

// R2-5: replacing a long block's text serializes in linear time.
func TestReplacingALongBlockIsLinear(t *testing.T) {
	const n = 8000
	var old, repl strings.Builder
	old.WriteString("- start\n")
	repl.WriteString("start")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&old, "  line %05d\n", i)
		fmt.Fprintf(&repl, "\nnew! %05d", i)
	}
	doc := ParseBytes([]byte(old.String()))
	if err := ApplyOps(doc, []Op{{Op: "set_content", At: []int{0}, Content: repl.String()}}); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	Serialize(doc)
	if d := time.Since(start); d > 50*time.Millisecond { // a scan per line took ~770 ms
		t.Fatalf("serializing took %v", d)
	}
}

func BenchmarkReplaceLongBlock(b *testing.B) {
	var old, repl strings.Builder
	old.WriteString("- start\n")
	repl.WriteString("start")
	for i := 0; i < 8000; i++ {
		fmt.Fprintf(&old, "  line %05d\n", i)
		fmt.Fprintf(&repl, "\nnew! %05d", i)
	}
	doc := ParseBytes([]byte(old.String()))
	ApplyOps(doc, []Op{{Op: "set_content", At: []int{0}, Content: repl.String()}})
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Serialize(doc)
	}
}
