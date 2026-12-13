package main

import (
	"testing"
	"time"
)

func TestObjectMentionIcons(t *testing.T) {
	const source = "- [[Acme]] and #Organization\n"
	h := open(t, "pages/Notes.md", map[string]string{
		"pages/Notes.md":        source,
		"pages/Acme.md":         "#Organization #Project\n\n- #Topic\n",
		"pages/Organization.md": "- Supertag fields\n  supertag-template:: true\n  supertag-icon:: shop\n",
	})
	h.tt.Advance(time.Second)
	h.tt.Frame()
	a := h.a
	if tile := a.pageTile(a.g.find("Acme")); tile.svg != reiconSVG("shop") || tile.svg == nil {
		t.Fatal("expected the first page tag's icon")
	}
	if a.pageTile(a.g.find("Notes")).svg != nil {
		t.Fatal("body tag treated as a page type")
	}
	runs := restRuns("😀 [[Acme]] and #Organization", a.th, a.g.resolve)
	_, tiles := a.mentionRuns(runs, 15)
	if len(tiles) != 2 {
		t.Fatalf("expected a page icon and a tag icon, got %d", len(tiles))
	}
	for _, tile := range tiles {
		if tile.ink != a.tagInk("Organization", a.th.text2) {
			t.Fatal("object strokes should use the tag color directly")
		}
		if tile.svg != reiconSVG("shop") {
			t.Fatal("inconsistent icon")
		}
	}
	r, ok := h.tt.Find("Acme and #Organization")
	if !ok {
		t.Fatalf("missing accessible text %v", h.tt.Texts())
	}
	h.tt.ClickAt(r.X+8, r.Y+r.H/2)
	h.tt.Frame()
	h.showing("Acme")
	if h.fileOf("pages/Notes.md") != source {
		t.Fatal("icon altered Markdown")
	}
}
