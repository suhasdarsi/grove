package main

import (
	"strings"
	"testing"
)

// Review round 1 on the cards (b94988e): what a card reads, and what it
// measures.

// A card shows what a reader would read: every construct the review
// found leaking, read for what it is.
func TestCardTextIsWhatAReaderReads(t *testing.T) {
	h := topicHarness(t, map[string]string{
		"pages/Notes.md": "- Ref target\n  id:: 6500000a-0000-4000-8000-000000000001\n",
	}, 1300)
	long := "[read](https://example.org/" + strings.Repeat("p", 610) + ") after"
	for _, c := range []struct{ in, want string }{
		{"[wiki [inner] label](https://example.org/a)", "wiki [inner] label"},
		{"[read](https://example.org/a_(b)) next", "read next"},
		{`[read](https://example.org/a "title")`, "read"},
		{"[![alt](https://example.org/i)](https://example.org/a)", "alt"},
		{"![](https://example.org/i) only", "only"},
		{"[[parent [[child]]]]", "parent child"},
		{"{{embed ((missing))}} <b>hi</b> &amp; &#39;x&#39;", "hi & 'x'"},
		{"{{query (todo now)}} done", "done"},
		{"<mailto:user@example.org> www.example.org/path https://user:pw@example.org/a https://example.org#section", "example.org example.org example.org example.org"},
		{"see https://example.org/a.", "see example.org."},
		{"(see https://example.org/a)", "(see example.org)"},
		{"((missing)) gone", "gone"},
		{"((6500000a-0000-4000-8000-000000000001)) here", "Ref target here"},
		{"```go\nfmt.Println(1)\n```", "fmt.Println(1)"},
		{"**bold** ~~gone~~ ==hi== *it* _em_ `code` [#A] snake_case", "bold gone hi it em code snake_case"},
		{"a #tag and #[[two words]]", "a #tag and #two words"},
		{long, "read after"},
	} {
		if got := h.a.readable(c.in, cardTextMax, ""); got != c.want {
			t.Errorf("%q: %q, want %q", c.in, got, c.want)
		}
	}
	// The cap comes after cleaning: no half of a link, nothing over it,
	// and one ellipsis says there is more.
	many := strings.Repeat("[label](https://example.org/x) ", 200)
	got := h.a.readable(many, cardTextMax, "")
	if len(got) > cardTextMax || strings.ContainsAny(got, "[]()") || !strings.HasSuffix(got, "label…") {
		t.Fatalf("cut: %d bytes, ends %q", len(got), got[max(0, len(got)-20):])
	}
}

// A block card's title reads the same way, without the tag of its view.
func TestCardTitleIsCleaned(t *testing.T) {
	h := topicHarness(t, map[string]string{
		"pages/Notes.md": "- [Title](https://example.org/a) #topic **now** #other\n",
	}, 1300)
	if _, ok := h.tt.Find("Title now #other"); !ok {
		t.Fatalf("no clean title: %q", h.tt.Texts())
	}
	for _, s := range h.tt.Texts() {
		if strings.Contains(s, "](") || strings.Contains(s, "https://") {
			t.Fatalf("markup in %q", s)
		}
	}
}

// A tagged page's card begins with its prose before the first bullet,
// after its header; with no bullets the prose is the preview.
func TestPageCardReadsProseBeforeTheFirstBullet(t *testing.T) {
	h := topicHarness(t, map[string]string{
		"pages/Notes.md": "- x\n",
		"pages/Essay.md": "#topic\nOwner: Sam\n\nThis is prose before the first bullet.\n\n- Actual bullet\n",
		"pages/Short.md": "#topic\n\nOnly prose here.\n",
		"pages/Bare.md":  "#topic\nOwner: Ann\n",
	}, 1300)
	for _, c := range []struct {
		page string
		want []string
	}{
		{"Essay", []string{"This is prose before the first bullet.", "Actual bullet"}},
		{"Short", []string{"Only prose here."}},
		{"Bare", nil},
	} {
		var e taggedBlock
		for _, r := range h.a.g.taggedBlocks("topic") {
			if r.p.name == c.page {
				e = r
			}
		}
		var got []string
		for _, b := range h.a.cardPreviewBlocks("topic", e) {
			got = append(got, b.text)
		}
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Fatalf("%s: %q", c.page, got)
		}
	}
}

// What a card measures follows the fonts: after the fonts change, the
// same tag at the same width shows what a fresh window with those fonts
// shows (the foot's fit and the preview's line budget).
func TestCardMeasuresFollowTheFonts(t *testing.T) {
	files := func() map[string]string {
		return map[string]string{"pages/Notes.md": "- Card #topic\n\t- Owner: " + strings.Repeat("i", 32) + "\n\t- " +
			strings.TrimSpace(strings.Repeat("ill ", 43)) + "\n\t- There is another block\n"}
	}
	shown := func(h *harness) string {
		_, texts := h.cardOf("Card")
		return strings.Join(texts, "|")
	}
	h := topicHarness(t, files(), 550)
	h.a.prefs.UIFont, h.a.prefs.TextFont = "system-ui", "system-ui"
	h.a.captionWs, h.a.lineNs = nil, nil // as if it had opened in these fonts
	h.tt.Frame()
	h.tt.Frame()
	sans := shown(h)
	h.a.prefs.UIFont, h.a.prefs.TextFont = "", ""
	h.tt.Frame()
	h.tt.Frame()
	stale := shown(h)
	fresh := shown(topicHarness(t, files(), 550))
	if stale != fresh {
		t.Fatalf("after the font change:\n%s\nfresh:\n%s\n(sans: %s)", stale, fresh, sans)
	}
	if sans == fresh {
		t.Log("the fonts measured alike here; the test shows nothing on this machine")
	}
}
