package reicon

import (
	"strings"
	"sync"
	"testing"
)

func TestEveryIconDecodes(t *testing.T) {
	if n := len(All()); n < 2600 {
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
}

func TestSearchPutsNameMatchesFirst(t *testing.T) {
	got := Search("book")
	if len(got) == 0 || !strings.HasPrefix(got[0].Name, "book") {
		t.Fatalf("%v", got[:min(3, len(got))])
	}
	if len(Search("")) != len(All()) || len(Search("zzzz-none")) != 0 {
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
