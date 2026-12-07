package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// portfolioCards is a graph of Blog Post pages built from a folder of the
// portfolio's posts (front matter and body), shaped as the owner's graph:
// a first block naming the project and the file, drafts carrying a
// publishing note, and a block result. The posts are only read.
func portfolioCards(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{"pages/Blog Post.md": ownerBlogDef}
	names, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	if len(names) == 0 {
		t.Fatalf("no posts in %s", dir)
	}
	for i, path := range names {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		title := strings.TrimSuffix(filepath.Base(path), ".md")
		front, body, _ := strings.Cut(strings.TrimPrefix(string(raw), "---\n"), "\n---\n")
		meta := map[string]string{}
		for _, l := range strings.Split(front, "\n") {
			if k, v, ok := strings.Cut(l, ": "); ok {
				meta[k] = strings.Trim(v, `"`)
			}
		}
		var paras []string
		for _, p := range strings.Split(body, "\n\n") {
			if p = strings.TrimSpace(p); p != "" && !strings.HasPrefix(p, "#") && !strings.HasPrefix(p, "!") && !strings.HasPrefix(p, "-") && !strings.HasPrefix(p, "|") && !strings.HasPrefix(p, "```") {
				paras = append(paras, strings.ReplaceAll(p, "\n", " "))
			}
			if len(paras) == 2 {
				break
			}
		}
		head := ""
		if d := meta["description"]; d != "" {
			head += "description:: " + d + "\n"
		}
		if i == 0 { // a page with an icon of its own
			head += "icon:: 🧭\n"
		}
		head += "#[[Blog Post]]\nStatus: Published\n"
		if d := meta["pubDate"]; d != "" {
			head += "Published: " + d + "\n"
		}
		head += "Topic: " + strings.Join(strings.FieldsFunc(meta["topics"], func(r rune) bool { return strings.ContainsRune(`[]"`, r) }), ", ") + "\n"
		head += "Stage: " + meta["stage"] + "\nSeries: Agents in the wild\n\n"
		out := head + "- Part of [[Personal Portfolio]]. File: `content/" + title + ".md`\n"
		for _, p := range paras {
			out += "- " + p + "\n"
		}
		files["pages/"+title+".md"] = out
		if i < 4 { // a draft of its own, the publishing note on the first line
			draft := []string{"The Attacker Doesn't Sleep Anymore", "The EU Can Now Ask Your AI Vendor Questions", "The Hubs Went Down in the Same Week", "The Next Foundation Model Lab Should Come From Cybersecurity"}[i]
			files["pages/"+draft+".md"] = "#[[Blog Post]]\nStatus: Draft\nTopic: AI Security\nStage: seedling\nSeries: Agents in the wild\n\n" +
				"- Part of [[Personal Portfolio]]. File: `content/" + draft + ".md`. Draft: publish with `bun run notes publish` after setting `draft: false` in the front matter.\n" +
				"- " + paras[0] + "\n"
		}
	}
	files["pages/Personal Portfolio.md"] = "#[[Blog Post]]\nStatus: Draft\n" // a page with nothing to preview
	files["journals/2026_12_04.md"] = "- Personal Portfolio: removed the meaningless artifacts from the home page and the post footers #[[Blog Post]]\n\t- Status: Published\n\t- Published: 2026-12-04\n"
	return files
}

// TestCardShots renders the Blog Post cards of the posts in
// $GROVE_CARD_POSTS to $GROVE_CARD_OUT: cards-<name>-dark.png and -light.png
// (nothing without both). GROVE_CARD_NAME names the set, "after" by default.
func TestCardShots(t *testing.T) {
	posts, out := os.Getenv("GROVE_CARD_POSTS"), os.Getenv("GROVE_CARD_OUT")
	if posts == "" || out == "" {
		t.Skip("GROVE_CARD_POSTS and GROVE_CARD_OUT not set")
	}
	name := os.Getenv("GROVE_CARD_NAME")
	if name == "" {
		name = "after"
	}
	for _, dark := range []bool{true, false} {
		h := open(t, "journals/2026_12_04.md", portfolioCards(t, posts))
		h.a.clock = func() time.Time { return time.Date(2026, 12, 7, 10, 0, 0, 0, time.Local) }
		h.a.settingsFile = t.TempDir() + "/settings.json"
		h.a.prefs.Look = "moon"
		h.tt.SetSize(1280, pick(os.Getenv("GROVE_CARD_TALL") != "", 1500, 900))
		h.tt.SetScale(1.5)
		h.tt.SetTitleBar(lightsBar)
		h.tt.SetDark(dark)
		h.tt.Frame()
		h.openTagTable("Blog Post")
		h.tt.Frame()
		h.tt.Advance(400 * time.Millisecond)
		h.tt.Frame()
		writePNG(t, h, filepath.Join(out, fmt.Sprintf("cards-%s-%s.png", name, pick(dark, "dark", "light"))))
	}
}
