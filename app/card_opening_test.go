package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// A card's preview does not open with a line most cards in its view
// share (sharedOpening): boilerplate says nothing about a note.

// openingPages are n tagged pages: the first shared of them open on
// lead(i), then say "Own words i".
func openingPages(n, shared int, lead func(i int) string) map[string]string {
	files := map[string]string{"pages/Notes.md": "- x\n"}
	for i := 0; i < n; i++ {
		body := fmt.Sprintf("- Own words %d\n", i)
		if i < shared {
			body = "- " + lead(i) + "\n" + body
		}
		files[fmt.Sprintf("pages/Post %d.md", i)] = "#topic\n\n" + body
	}
	return files
}

func shownTexts(h *harness) []string { return h.tt.Texts() }

func showsSubstr(h *harness, s string) bool {
	return slices.ContainsFunc(shownTexts(h), func(t string) bool { return strings.Contains(t, s) })
}

const importOpening = "Imported from the old site. File: archive.md"

func TestASharedOpeningLineIsSkipped(t *testing.T) {
	h := topicHarness(t, openingPages(4, 4, func(int) string { return importOpening }), 1300)
	if showsSubstr(h, importOpening) {
		t.Fatalf("the shared line shows: %q", shownTexts(h))
	}
	for i := 0; i < 4; i++ {
		if !showsSubstr(h, fmt.Sprintf("Own words %d", i)) {
			t.Fatalf("card %d lost its own words: %q", i, shownTexts(h))
		}
	}
	// Nothing written, and the list view and the note are as they were.
	h.flushAll()
	if got := h.fileOf("pages/Post 0.md"); !strings.Contains(got, importOpening) {
		t.Fatalf("written: %q", got)
	}
}

func TestASharedPrefixWithOtherTailsIsSkipped(t *testing.T) {
	h := topicHarness(t, openingPages(5, 4, func(i int) string {
		return fmt.Sprintf("Part of Personal Portfolio. File: content/blog/post-%d.md", i)
	}), 1300)
	if showsSubstr(h, "Part of Personal Portfolio") || showsSubstr(h, "content/blog") {
		t.Fatalf("the shared line shows: %q", shownTexts(h))
	}
	if !showsSubstr(h, "Own words 4") || !showsSubstr(h, "Own words 0") {
		t.Fatalf("%q", shownTexts(h))
	}
}

func TestAFewSharingIsNotSkipped(t *testing.T) {
	h := topicHarness(t, openingPages(10, 2, func(int) string { return importOpening }), 1300)
	if !showsSubstr(h, importOpening) {
		t.Fatalf("2 of 10 were skipped: %q", shownTexts(h))
	}
}

func TestACardWithOnlyTheSharedLineKeepsIt(t *testing.T) {
	files := openingPages(4, 4, func(int) string { return importOpening })
	files["pages/Bare.md"] = "#topic\n\n- " + importOpening + "\n"
	h := topicHarness(t, files, 1300)
	var e taggedBlock
	for _, r := range h.a.g.taggedBlocks("topic") {
		if r.p.name == "Bare" {
			e = r
		}
	}
	arr := h.a.arrangement("topic", h.a.g.taggedBlocks("topic"), tableView{})
	op := h.a.sharedOpening("topic", arr)
	if op.prefix == "" {
		t.Fatal("no shared opening")
	}
	if got := h.a.shownPreview("topic", e, op); len(got) != 1 || got[0].text != importOpening {
		t.Fatalf("the only line went: %+v", got)
	}
}

// Another result set (a filter, an edit) is read again.
func TestTheSharedOpeningFollowsTheResults(t *testing.T) {
	files := openingPages(6, 4, func(int) string { return importOpening })
	files["pages/Post 0.md"] = "#topic\n\n- " + importOpening + "\n- Own words 0 zeta\n"
	files["pages/Post 4.md"] = "#topic\n\n- Own words 4 zeta\n"
	files["pages/Post 5.md"] = "#topic\n\n- Own words 5 zeta\n"
	h := topicHarness(t, files, 1300)
	if showsSubstr(h, importOpening) {
		t.Fatal("skipped at first: 4 of 6")
	}
	h.a.tagFilterFor, h.a.tagFilter, h.a.tagFilterOn = "topic", "zeta", true // Post 0, 4, 5: 1 of 3
	h.tt.Frame()
	h.tt.Frame()
	if !showsSubstr(h, importOpening) {
		t.Fatalf("filtered: still skipped: %q", shownTexts(h))
	}
	h.a.tagFilter, h.a.tagFilterOn = "", false
	h.tt.Frame()
	if showsSubstr(h, importOpening) {
		t.Fatal("unfiltered: shows again")
	}
	// An edit on disk: two of the four lose the line, 2 of 6 share it.
	for _, n := range []string{"Post 1", "Post 2"} {
		os.WriteFile(filepath.Join(h.a.dir, "pages", n+".md"), []byte("#topic\n\n- Something else\n"), 0o644)
	}
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	h.tt.Frame()
	h.tt.Frame()
	if !showsSubstr(h, importOpening) {
		t.Fatalf("after the edit: still skipped: %q", shownTexts(h))
	}
}

func TestLineOpening(t *testing.T) {
	for in, want := range map[string]string{
		"Part of Personal Portfolio. File: content/blog/x.md": "Part of Personal Portfolio.",
		"Imported from the old site on 2024-01-02":            "Imported from the old",
		"Source: log.md":                      "Source:",
		"Short line":                          "Short line",
		"See example.org for more words here": "See example.org for more",
		"见到了。后来":                              "见到了。",
	} {
		if got := lineOpening(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// Only the start the cards share goes: each card's own words stay (the
// reviewer's Japanese case, and a report's own news); a heading is never
// shortened or skipped; a remainder that is only a file's path goes with
// the line.
func TestOnlyTheSharedStartGoes(t *testing.T) {
	h := topicHarness(t, openingPages(3, 3, func(i int) string { return fmt.Sprintf("調査結果。停止した機器は%d号機", i) }), 1300)
	for i := 0; i < 3; i++ {
		if !showsSubstr(h, fmt.Sprintf("停止した機器は%d号機", i)) {
			t.Fatalf("card %d lost its machine: %q", i, shownTexts(h))
		}
	}
	if showsSubstr(h, "調査結果") {
		t.Fatalf("the shared start shows: %q", shownTexts(h))
	}

	news := []string{"Shipped the importer", "Fixed the login bug", "Wrote the docs"}
	h = topicHarness(t, openingPages(3, 3, func(i int) string { return "Status report. " + news[i] }), 1300)
	for _, n := range news {
		if !showsSubstr(h, n) {
			t.Fatalf("lost %q: %q", n, shownTexts(h))
		}
	}
	if showsSubstr(h, "Status report") {
		t.Fatalf("the shared start shows: %q", shownTexts(h))
	}

	h = topicHarness(t, openingPages(3, 3, func(i int) string { return fmt.Sprintf("## Steps to restore database %d", i) }), 1300)
	for i := 0; i < 3; i++ {
		if !showsSubstr(h, fmt.Sprintf("Steps to restore database %d", i)) {
			t.Fatalf("heading %d hidden: %q", i, shownTexts(h))
		}
	}

	h = topicHarness(t, openingPages(3, 3, func(i int) string {
		return fmt.Sprintf("Part of Personal Portfolio. File: content/%s/post-%d.md", []string{"blog", "notes", "talks"}[i], i)
	}), 1300)
	if showsSubstr(h, "Personal Portfolio") || showsSubstr(h, "content/") {
		t.Fatalf("the boilerplate shows: %q", shownTexts(h))
	}
}

// While the view is filtered, first lines show in full: what the filter
// matched is never what was hidden (the reviewer's case).
func TestAFilteredViewShowsFirstLinesInFull(t *testing.T) {
	news := []string{"Shipped the importer", "Fixed the login bug", "Wrote the docs"}
	h := topicHarness(t, openingPages(3, 3, func(i int) string { return "Status report. " + news[i] }), 1300)
	h.a.tagFilterFor, h.a.tagFilter, h.a.tagFilterOn = "topic", "status", true
	h.tt.Frame()
	h.tt.Frame()
	for _, n := range news {
		if !showsSubstr(h, "Status report. "+n) {
			t.Fatalf("filtered: %q", shownTexts(h))
		}
	}
}

func TestCommonStartEndsAtASentenceOrLabel(t *testing.T) {
	for _, c := range []struct {
		in   []string
		want string
	}{
		{[]string{"Status report. Shipped", "Status report. Stopped"}, "Status report. "},
		{[]string{"Same line", "Same line"}, ""},
		{[]string{"Imported from the old site", "Imported from the older one"}, ""},
		{[]string{"Source: alpha.md", "Source: beta.md"}, "Source: "},
		{[]string{"来源：a.md", "来源：b.md"}, "来源："},
		{[]string{"Release 1.0-beta", "Release 1.1-beta"}, ""},
		{[]string{"Shared boilerplate. The patient must stop", "Shared boilerplate. The patient must continue"}, "Shared boilerplate. "},
		{[]string{"Go! Left", "Go! Right"}, "Go! "},
		{[]string{"Ready? Yes", "Ready? No"}, "Ready? "},
		{[]string{"Release 1.0", "Release 1."}, ""},
		{[]string{"調査結果。停止した機器は1号機", "調査結果。停止した機器は2号機"}, "調査結果。"},
		{[]string{"abc", "abd"}, ""},
	} {
		if got := commonStart(c.in); got != c.want {
			t.Errorf("%q: %q, want %q", c.in, got, c.want)
		}
	}
}

func TestPathLikeRequiresAFileLabelOrPathStructure(t *testing.T) {
	for _, tc := range []struct {
		token, prefix string
		want          bool
	}{
		{"content/blog/x.md", "Boilerplate. ", true},
		{"notes.txt", "Boilerplate. ", true},
		{"a.記事", "Boilerplate. ", true},
		{"./opt/bin", "Boilerplate. ", true},
		{`C:\opt\bin`, "Boilerplate. ", true},
		{`dir\bin`, "Boilerplate. File: ", true},
		{"content/blog/x", "File: ", true},
		{"TCP/UDP", "Boilerplate. ", false},
		{"TCP/UDP", "Protocols: ", false},
		{"12/11", "File: ", false},
		{"1.0", "Boilerplate. ", false},
		{"item.a1", "Boilerplate. ", false},
		{"a.abcdef", "Boilerplate. ", false},
		{"a/ b", "File: ", false},
		{"Shipped it", "Boilerplate. ", false},
		{"v2", "Boilerplate. ", false},
		{"Done.", "Boilerplate. ", false},
	} {
		if got := pathLike(tc.token, tc.prefix); got != tc.want {
			t.Errorf("pathLike(%q after %q) = %v, want %v", tc.token, tc.prefix, got, tc.want)
		}
	}
}

func TestCardsKeepDatesVersionsAndDistinctText(t *testing.T) {
	for _, tc := range []struct {
		name, prefix, shownPrefix string
		values                    []string
	}{
		{"date", "The incident happened on ", "The incident happened on ", []string{"12/10", "12/11", "12/12"}},
		{"date after a label", "Incident date: ", "", []string{"12/10", "12/11", "12/12"}},
		{"version", "The current release number is ", "The current release number is ", []string{"1.0-beta today", "1.1-beta today", "1.2-beta today"}},
		{"sentence", "Shared boilerplate. The patient must ", "The patient must ", []string{"stop treatment.", "continue treatment.", "change treatment."}},
		{"slash-separated terms", "Supported protocols. ", "", []string{"TCP/UDP", "HTTP/HTTPS", "IPv4/IPv6"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := topicHarness(t, openingPages(3, 3, func(i int) string {
				return tc.prefix + tc.values[i]
			}), 1300)
			for _, value := range tc.values {
				if !showsSubstr(h, tc.shownPrefix+value) {
					t.Fatalf("lost %q in %q", tc.shownPrefix+value, shownTexts(h))
				}
			}
			if tc.shownPrefix != tc.prefix && showsSubstr(h, strings.TrimSpace(tc.prefix)) {
				t.Fatalf("the shared opening shows: %q", shownTexts(h))
			}
		})
	}
}

func TestCardsKeepContinuationHeadings(t *testing.T) {
	files := map[string]string{"pages/Notes.md": "- x\n"}
	for i := 0; i < 3; i++ {
		files[fmt.Sprintf("pages/Post %d.md", i)] = fmt.Sprintf("- Title %d #topic\n  ## Status report. Shared heading %d\n  - Own body\n", i, i)
	}
	h := topicHarness(t, files, 1300)
	for i := 0; i < 3; i++ {
		if !showsSubstr(h, fmt.Sprintf("Status report. Shared heading %d", i)) {
			t.Fatalf("heading %d lost its start: %q", i, shownTexts(h))
		}
	}
}
