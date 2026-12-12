package main

import (
	"fmt"
	"strings"
	"testing"

	"grove/core"
)

// Known limit 5: a tag's view collects its blocks once per change, and
// each page list keeps its own.

func TestTagViewCollectsItsBlocksOncePerChange(t *testing.T) {
	h := tagsHarness(t)
	h.a.navigate(place{p: h.a.g.find("project"), tagDetail: true})
	h.tt.Frame()
	if !h.a.supertagDetail {
		t.Fatal("the tag's view is not shown")
	}
	before := taggedWalks
	for i := 0; i < 10; i++ {
		h.tt.Move(600, float32(200+i%2*40))
		h.tt.Frame()
	}
	if n := taggedWalks - before; n != 0 {
		t.Fatalf("collected %d times in 10 frames with no change", n)
	}
	garden := h.a.g.find("Garden")
	h.a.cur = garden
	h.a.do(core.Op{Op: "set_content", At: []int{0}, Content: "beds now #project"})
	h.tt.Frame()
	h.tt.Frame()
	h.tt.Frame()
	if n := taggedWalks - before; n != 1 {
		t.Fatalf("collected %d times after one edit", n)
	}
	h.shown("beds now")
}

func TestThePageListsKeepTheirOwnLists(t *testing.T) {
	h := tagsHarness(t)
	h.a.navigate(place{pages: pagesAll})
	h.tt.Frame()
	h.a.navigate(place{pages: pagesUntagged})
	h.tt.Frame()
	before := listBuilds
	for i := 0; i < 3; i++ {
		h.a.navigate(place{pages: pagesAll})
		h.tt.Frame()
		h.a.navigate(place{pages: pagesUntagged})
		h.tt.Frame()
	}
	if n := listBuilds - before; n != 0 {
		t.Fatalf("made the lists %d times going between them", n)
	}
	h.shown("Plain")
}

// Only the cards drawn get a preview: the others' blocks are not walked.
func TestOnlyTheCardsShownArePreviewed(t *testing.T) {
	files := map[string]string{"pages/topic.md": "- Supertag fields\n  supertag-template:: true\n\t- Owner:\n"}
	var sb strings.Builder
	for i := 0; i < 300; i++ {
		fmt.Fprintf(&sb, "- note %d #topic\n\t- line under %d\n", i, i)
	}
	files["pages/Notes.md"] = sb.String()
	h := open(t, "pages/Notes.md", files)
	h.tt.SetSize(1300, 760)
	h.tt.Frame()
	h.a.navigate(place{p: h.a.g.find("topic"), tagDetail: true})
	h.tt.Frame()
	h.click("Cards view")
	h.tt.Frame()
	h.tt.Frame()
	if n := len(h.a.cardMemos); n == 0 || n > 120 { // those in view, and the list's overscan
		t.Fatalf("%d of 300 cards previewed", n)
	}
}

// C18: many tags visited in turn each walk once per change; at the
// limit, one entry goes, not the rest.
func TestManyTagsEachWalkOnce(t *testing.T) {
	h := tagsHarness(t)
	h.tt.Frame()
	names := make([]string, 40)
	for i := range names {
		names[i] = fmt.Sprintf("tag%d", i)
	}
	for _, n := range names {
		h.a.tagged(n)
	}
	before := taggedWalks
	for range 3 {
		for _, n := range names {
			h.a.tagged(n)
		}
	}
	if n := taggedWalks - before; n != 0 {
		t.Fatalf("%d walks for tags already collected", n)
	}
	for i := range taggedKeep {
		h.a.tagged(fmt.Sprintf("more%d", i))
	}
	if len(h.a.taggedOf) != taggedKeep {
		t.Fatalf("%d kept", len(h.a.taggedOf))
	}
}
