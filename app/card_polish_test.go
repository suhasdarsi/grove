package main

import (
	"grove/core"
	"testing"
)

func TestWithoutMeta(t *testing.T) {
	for in, want := range map[string]string{
		"Part of Personal Portfolio. File: content/AI as the Ultimate Hub.md":                       "",
		"Part of Personal Portfolio. File: content/x.md. Draft: publish with bun run notes publish": "",
		"File: content/x.md. The real first sentence.":                                              "The real first sentence.",
		"Draft: publish after setting draft: false":                                                 "",
		"A paragraph that mentions a Draft: of the plan.":                                           "A paragraph that mentions a Draft: of the plan.",
		"Plain words.": "Plain words.",
	} {
		if got := withoutMeta(in); got != want {
			t.Errorf("withoutMeta(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPreviewMarkup(t *testing.T) {
	if got := previewMarkup("We've seen how [[Small World|network hubs]] help.[^1][^2]"); got != "We've seen how network hubs help." {
		t.Fatalf("got %q", got)
	}
}

// A page's description is its card's preview; without one, its first
// real paragraph, after the project and file line and a draft note.
func TestCardPreviewPrefersDescriptionThenBody(t *testing.T) {
	files := map[string]string{
		"pages/Blog Post.md": ownerBlogDef,
		"pages/With.md":      "description:: What it is, in a line.\n#[[Blog Post]]\nStatus: Draft\n\n- Part of [[P]]. File: `content/With.md`\n- Body text.\n",
		"pages/Without.md": "#[[Blog Post]]\nStatus: Draft\n\n- Part of [[P]]. File: `content/Without.md`. Draft: publish with `bun run notes publish` after setting `draft: false`.\n" +
			"- The first [real](https://example.com/a) paragraph, with [[A|an alias]].[^1]\n",
	}
	h := open(t, "pages/With.md", files)
	got := map[string]string{}
	for _, e := range h.a.tagged("Blog Post") {
		got[e.p.name] = h.a.cardPreview("Blog Post", e)
	}
	if got["With"] != "What it is, in a line." {
		t.Fatalf("with a description: %q", got["With"])
	}
	if got["Without"] != "The first real paragraph, with an alias." {
		t.Fatalf("without: %q", got["Without"])
	}
}

func TestCurlyQuotes(t *testing.T) {
	for in, want := range map[string]string{
		"Doesn't":            "Doesn’t",
		"CrowdStrike's":      "CrowdStrike’s",
		`He said "no" twice`: "He said “no” twice",
		"'quoted' words":     "‘quoted’ words",
		"plain":              "plain",
	} {
		if got := curly(in); got != want {
			t.Errorf("curly(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSoftMetaKeepsTheProjectOnly(t *testing.T) {
	if got := softMeta("Part of Personal Portfolio. File: content/x.md. Draft: publish it"); got != "Part of Personal Portfolio." {
		t.Fatalf("got %q", got)
	}
	if got := softMeta("File: content/x.md"); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestFootPartsSameRuleForEveryCard(t *testing.T) {
	parts := []cardFieldParts{
		{name: "Status", kind: core.TypeChoice}, {name: "Published", kind: core.TypeDate},
		{name: "Topic", kind: core.TypeChoice}, {name: "Stage", kind: core.TypeChoice}, {name: "Series"},
	}
	top, more := footParts(parts, func(cardFieldParts) bool { return true })
	if len(top) != 2 || top[0].name != "Status" || top[1].name != "Published" || len(more) != 2 || more[1].name != "Stage" {
		t.Fatalf("got %+v / %+v", top, more)
	}
	top, more = footParts(parts[:1], func(cardFieldParts) bool { return true }) // a draft with no date, no tags
	if len(top) != 1 || len(more) != 0 {
		t.Fatalf("got %+v / %+v", top, more)
	}
}
