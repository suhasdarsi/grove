package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"grove/core"
)

// The budgets behind the speed suite (bench_suite_test.go), as counts that
// do not depend on the machine: allocations, and blocks walked.

func bigPageText(n int) string {
	var sb strings.Builder
	for i := 0; i < n; i++ {
		if i%10 != 0 {
			sb.WriteString("\t")
		}
		fmt.Fprintf(&sb, "- block number %d with **bold**, a [[link]] and #tag\n", i)
	}
	return sb.String()
}

// Reindexing a page reads each text's supertags once: a second reindex of
// a 10,000-block page, as after every save and undo, allocates next to
// nothing per block.
func TestReindexingAnUnchangedPageIsCheap(t *testing.T) {
	h := openPage(t, bigPageText(10_000))
	p := h.a.shown
	h.a.g.reindex(p)
	allocs := testing.AllocsPerRun(5, func() { h.a.g.reindex(p) })
	if allocs > 3000 { // before the memo: 90,000
		t.Fatalf("reindexing an unchanged 10,000-block page made %.0f allocations", allocs)
	}
	if len(p.tags) == 0 || len(p.tags) > 2*10_000+64 {
		t.Fatalf("the page remembers %d texts' tags", len(p.tags))
	}
	if got := p.supertags["tag"]; got != "tag" {
		t.Fatalf("supertags after reindexing: %v", p.supertags)
	}
}

// What the page remembers of its texts' tags stays bounded however often
// its text changes.
func TestRememberedTagsStayBoundedAsTextChanges(t *testing.T) {
	h := openPage(t, "- a #one\n- b #two\n")
	p := h.a.shown
	for i := 0; i < 1000; i++ {
		p.doc.Blocks[0].Content = fmt.Sprintf("a %d #t%d", i, i)
		h.a.g.reindex(p)
	}
	if len(p.tags) > 2*2+64 {
		t.Fatalf("a two-block page remembers %d texts' tags", len(p.tags))
	}
	if _, ok := p.supertags["t999"]; !ok || len(p.supertags) != 2 {
		t.Fatalf("supertags: %v", p.supertags)
	}
}

// Serializing a large page makes one buffer, not one per growth step.
func TestSerializingALargePageAllocatesLittle(t *testing.T) {
	doc := core.ParseBytes([]byte(bigPageText(10_000)))
	allocs := testing.AllocsPerRun(5, func() { core.Serialize(doc) })
	if allocs > 100 { // before: 10,048
		t.Fatalf("serializing a 10,000-block page made %.0f allocations", allocs)
	}
}

// The linked references stop walking a page once they have found every
// link the index holds for it, but a page edited since its last save is
// walked whole: a link typed there shows before the save.
func TestReferencesShowALinkNotSavedYet(t *testing.T) {
	h := open(t, "pages/x.md", map[string]string{
		"pages/hub.md": "- the hub\n",
		"pages/x.md":   "- one [[hub]]\n- two\n- three\n",
	})
	h.tt.Frame()
	h.a.do(core.Op{Op: "set_content", At: []int{2}, Content: "three [[hub]]"})
	h.a.navigate(place{p: h.a.g.find("hub")})
	h.tt.Frame()
	var shown []string
	for _, r := range h.a.rows {
		if r.b != nil {
			shown = append(shown, r.b.Content)
		}
	}
	got := strings.Join(shown, "|")
	if !strings.Contains(got, "one [[hub]]") || !strings.Contains(got, "three [[hub]]") {
		t.Fatalf("the hub's references show %q", got)
	}
}

// supertagName remembers a tag's least spelling until reindex changes
// the pages that use it.
func TestSupertagSpellingFollowsEdits(t *testing.T) {
	h := open(t, "pages/a.md", map[string]string{
		"pages/a.md": "- one #Zeta\n",
		"pages/b.md": "- two #zeta\n",
	})
	g := h.a.g
	if got := g.supertagName("ZETA"); got != "Zeta" {
		t.Fatalf("spelling %q, want the least of Zeta and zeta", got)
	}
	a := g.find("a")
	a.doc.Blocks[0].Content = "one, untagged"
	g.reindex(a)
	if got := g.supertagName("ZETA"); got != "zeta" {
		t.Fatalf("after the edit the spelling is %q, want zeta", got)
	}
	if allocs := testing.AllocsPerRun(100, func() { g.supertagName("zeta") }); allocs > 0 {
		t.Fatalf("a remembered spelling made %.0f allocations", allocs)
	}
}

// readStamped reads what os.ReadFile does, with the stamp stampOf gives.
func TestReadStampedReadsWholeFiles(t *testing.T) {
	dir := t.TempDir()
	for _, size := range []int{0, 1, 4096, 1 << 20} {
		path := filepath.Join(dir, fmt.Sprint(size))
		want := []byte(strings.Repeat("x", size))
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatal(err)
		}
		data, st, err := readStamped(path)
		wantSt, _ := stampOf(path)
		if err != nil || string(data) != string(want) || st != wantSt {
			t.Fatalf("size %d: read %d bytes, stamp %v (want %v), %v", size, len(data), st, wantSt, err)
		}
	}
	if _, _, err := readStamped(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("a missing file read without an error")
	}
}

// The supertag directory's counts come from the index: a frame of it over
// a dense 10,000-block page with 12 tags walks no blocks, and the counts
// stay equal to the tagged blocks as pages change.
func TestSupertagDirectoryCountsFromTheIndex(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 10_000; i++ {
		fmt.Fprintf(&sb, "- block %d #t%d #t%d\n", i, i%12, (i+1)%12)
	}
	h := open(t, "pages/dense.md", map[string]string{"pages/dense.md": sb.String(), "pages/other.md": "#t1\n\n- one #t1\n\t- child #t1 #t1\n"})
	h.tt.SetSize(1100, 900)
	h.a.navigate(place{supertags: true})
	h.tt.Frame()
	h.shown("#t1", "1671 have it") // 1,668 blocks of dense; the other page, its block and child
	allocs := testing.AllocsPerRun(5, func() { h.a.version++; h.tt.Frame() })
	if allocs > 10_000 { // 3,167 now; 4.8 million when each frame walked every tagged block
		t.Fatalf("a directory frame made %.0f allocations", allocs)
	}
	count := func() {
		t.Helper()
		for key := range h.a.g.supertags {
			if got, want := h.a.g.tagBlocks[key], len(h.a.g.taggedBlocks(key)); got != want {
				t.Fatalf("#%s: the index counts %d, the pages have %d", key, got, want)
			}
		}
	}
	count()
	other := h.a.g.find("other")
	other.doc.Blocks[1].Content = "one, untagged"
	h.a.g.reindex(other)
	count()
	h.a.g.reindex(other) // the same again: no double counting
	count()
}
