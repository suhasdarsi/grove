package reicon

import (
	"strings"
	"sync"
	"testing"
)

func TestEveryIconDecodes(t *testing.T) {
	if n := len(All()); n < 120 || n > 160 {
		t.Fatalf("%d icons", n)
	}
	for _, ic := range All() {
		svg := SVG(ic.Name)
		if !strings.HasPrefix(string(svg), "<svg") || !strings.HasSuffix(string(svg), "</svg>") {
			t.Fatalf("%s: %.60q", ic.Name, svg)
		}
	}
	if SVG("no-such-icon") != nil || Has("no-such-icon") || !Has("book") {
		t.Fatal("names")
	}
	// In groups, each together, each labelled.
	seen := map[string]bool{}
	for i, ic := range All() {
		if ic.Group == "" || strings.Contains(ic.Group, "_") {
			t.Fatalf("%s: group %q", ic.Name, ic.Group)
		}
		if i > 0 && All()[i-1].Group != ic.Group {
			if seen[ic.Group] {
				t.Fatalf("%s: group %q split", ic.Name, ic.Group)
			}
		}
		seen[ic.Group] = true
	}
	if len(seen) < 8 {
		t.Fatalf("%d groups", len(seen))
	}
}

func TestSearchPutsNameMatchesFirst(t *testing.T) {
	got := Search("book")
	if len(got) == 0 || !strings.HasPrefix(got[0].Name, "book") {
		t.Fatalf("%v", got[:min(3, len(got))])
	}
	if len(Search("")) != len(All()) || len(Search("zzzz-none")) != 0 || len(Search("people")) < 3 {
		t.Fatal("empty or no match")
	}
}

// BenchmarkIndex is reading the names, once, on first use.
func BenchmarkIndex(b *testing.B) {
	for i := 0; i < b.N; i++ {
		once, all, byName, chunks = sync.Once{}, nil, nil, nil
		load()
	}
}

// BenchmarkFirstIcon is an icon whose chunk is not decoded yet.
func BenchmarkFirstIcon(b *testing.B) {
	load()
	for i := 0; i < b.N; i++ {
		mu.Lock()
		decoded, order = map[int][]byte{}, nil
		mu.Unlock()
		SVG("book")
	}
}
