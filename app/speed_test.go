package main

import (
	"fmt"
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
