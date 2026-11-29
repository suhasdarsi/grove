package core

import (
	"os"
	"path/filepath"
	"testing"
)

const fixtureRoot = "../verify/fixtures"

func readFixture(t *testing.T, rel string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(fixtureRoot, rel))
	if err != nil {
		t.Fatalf("reading fixture %s: %v", rel, err)
	}
	return raw
}

func TestRoundtripDocs(t *testing.T) {
	for _, name := range []string{"blocks.md", "unicode.md", "tree.md", "twospace.md"} {
		name := name
		t.Run(name, func(t *testing.T) {
			raw := readFixture(t, filepath.Join("docs", name))
			doc := ParseBytes(raw)
			got := Serialize(doc)
			if string(got) != string(raw) {
				t.Fatalf("round trip changed bytes:\nwant: %q\ngot:  %q", raw, got)
			}
		})
	}
}

func TestRoundtripGraph(t *testing.T) {
	for _, sub := range []string{"journals", "pages"} {
		entries, err := os.ReadDir(filepath.Join(fixtureRoot, "graph", sub))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			name := e.Name()
			t.Run(sub+"/"+name, func(t *testing.T) {
				raw := readFixture(t, filepath.Join("graph", sub, name))
				doc := ParseBytes(raw)
				got := Serialize(doc)
				if string(got) != string(raw) {
					t.Fatalf("round trip changed bytes:\nwant: %q\ngot:  %q", raw, got)
				}
			})
		}
	}
}

func TestParseBlocksFixture(t *testing.T) {
	doc := ParseBytes(readFixture(t, "docs/blocks.md"))
	b := doc.Blocks
	if len(b) != 4 {
		t.Fatalf("want 4 top-level blocks, got %d", len(b))
	}
	if b[0].Content != "TODO [#A] write the spec for [[Grove]] #planning" {
		t.Fatalf("b0 content: %q", b[0].Content)
	}
	if b[0].Marker == nil || *b[0].Marker != "TODO" || b[0].Priority != "A" {
		t.Fatalf("b0 marker/priority: %+v / %q", b[0].Marker, b[0].Priority)
	}
	if got := lowerAll(b[0].PageRefs); !equalStrings(got, []string{"grove", "planning"}) {
		t.Fatalf("b0 page refs: %v", got)
	}
	if len(b[1].Children) != 2 {
		t.Fatalf("want 2 children of b1, got %d", len(b[1].Children))
	}
	c1, c2 := b[1].Children[0], b[1].Children[1]
	if c1.ID != "6565a0e1-1c2b-4d3e-8f90-a1b2c3d4e5f6" {
		t.Fatalf("c1 id: %q", c1.ID)
	}
	grandchild := c1.Children[0]
	if len(grandchild.BlockRefs) != 1 {
		t.Fatalf("grandchild block refs: %v", grandchild.BlockRefs)
	}
	if c2.Collapsed != true {
		t.Fatalf("c2 should be collapsed")
	}
	if c2.Children[0].Content != "hidden" {
		t.Fatalf("c2 child: %q", c2.Children[0].Content)
	}
	if len(b[2].PageRefs) != 0 {
		t.Fatalf("fenced code must not create page refs, got %v", b[2].PageRefs)
	}
	if b[3].Marker == nil || *b[3].Marker != "DONE" {
		t.Fatalf("b3 marker: %+v", b[3].Marker)
	}
}

func lowerAll(xs []string) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = toLower(x)
	}
	return out
}

func toLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
