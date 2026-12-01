package main

import (
	"slices"
	"strings"
	"testing"

	"grove/core"
)

// A completed objective's outcome reads as a sentence with a link to its
// work note; the saved [[link]] is unchanged. Work notes leave the All
// pages list but stay reachable from the objective and from search; a page
// only named like a work note stays listed.
func TestCompletedObjectiveLinksItsWorkNoteQuietly(t *testing.T) {
	h := dailyHarness(t, map[string]string{
		"pages/Grove.md": "- Add Teal to Supertags\n  id:: " + agentTestAnchor + "\n  grove-objective:: doing\n  - Spec\n- See [[Grove]] here\n",
		// Named like a work note, but with no work-origin block: an ordinary page.
		"pages/Launch — Work.md": "- Plan the launch\n",
	})
	a := h.a
	p := a.g.find("Grove")
	a.show(place{p: p})
	h.tt.Frame()
	_, b := a.g.block(agentTestAnchor)
	if err := a.completeObjective(p, b); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	_, b = a.g.block(agentTestAnchor)
	work, _ := a.g.block(workRecordID(agentTestAnchor))
	summary := b.Children[0]
	if work == nil || summary.Content != "Completed. [["+work.name+"]]" {
		t.Fatalf("saved outcome changed: %s", core.Serialize(p.doc))
	}
	texts := func(runs []run) (out []string) {
		for _, r := range runs {
			out = append(out, r.span.Text)
		}
		return out
	}
	got := texts(a.noteRuns(summary))
	if slices.Contains(got, "[[") || slices.Contains(got, "]]") || !slices.Contains(got, work.name) {
		t.Fatalf("outcome runs = %q, want the work note as a link without brackets", got)
	}
	var plain *core.Block
	for _, blk := range p.doc.Blocks {
		if strings.HasPrefix(blk.Content, "See ") {
			plain = blk
		}
	}
	if got := texts(a.noteRuns(plain)); !slices.Contains(got, "[[") {
		t.Fatalf("ordinary links lost their brackets: %q", got)
	}

	for _, item := range a.sideItems() {
		if item.kind == sidePage && item.p == work {
			t.Fatal("the work note is listed under All pages")
		}
	}
	if !slices.ContainsFunc(a.sideItems(), func(item sideItem) bool { return item.kind == sidePage && item.p == p }) {
		t.Fatal("ordinary pages left All pages")
	}
	lookalike := a.g.find("Launch — Work")
	if lookalike == nil || !slices.ContainsFunc(a.sideItems(), func(item sideItem) bool { return item.kind == sidePage && item.p == lookalike }) {
		t.Fatal("a page only named like a work note left All pages")
	}
	if !slices.ContainsFunc(a.findPages("Supertags — Work"), func(it acItem) bool { return !it.create && it.name == work.name }) {
		t.Fatal("the work note is not found by search")
	}
	h.click("Open completed work")
	h.tt.Frame()
	if a.shown != work {
		t.Fatal("the objective does not open its work note")
	}
}
