package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/egoist/mygo/ui"
)

// Settings › Appearance › Show link brackets is kept in the settings file
// only while on; off (the default), the file is as it was.
func TestTheLinkBracketsSettingRoundTrips(t *testing.T) {
	h := openPage(t, "- x\n")
	h.a.settingsFile = filepath.Join(t.TempDir(), "settings.json")
	h.a.openSettingsAt("Appearance")
	h.tt.Frame()
	h.scrollTo("Show link brackets")
	h.click("Show link brackets")
	h.tt.Frame()
	if s := readSettings(h.a.settingsFile); !s.ShowBrackets {
		t.Fatalf("not kept: %+v", s)
	}
	data, _ := os.ReadFile(h.a.settingsFile)
	if !strings.Contains(string(data), `"showLinkBrackets": true`) {
		t.Fatalf("file: %s", data)
	}
	h.click("Show link brackets")
	h.tt.Frame()
	data, _ = os.ReadFile(h.a.settingsFile)
	if readSettings(h.a.settingsFile).ShowBrackets || strings.Contains(string(data), "showLinkBrackets") {
		t.Fatalf("back off, the file still says: %s", data)
	}
}

// With the brackets hidden, a link at rest is its name alone in the link
// colour, still a link; a click on the words after it puts the caret on
// the character clicked in the text with brackets, which editing shows;
// the file never changes.
func TestHiddenLinkBrackets(t *testing.T) {
	const raw = "see [[Soil notes]] then more and #[[two words]]"
	h := openPage(t, "- "+raw+"\n")
	h.tt.Frame()
	h.shown("see Soil notes then more and #two\u00a0words") // hidden by default
	h.a.prefs.ShowBrackets = true
	h.tt.Frame()
	h.shown("see [[Soil notes]] then more and #two\u00a0words")
	h.a.prefs.ShowBrackets = false
	h.tt.Frame()
	const drawn = "see Soil notes then more and #two\u00a0words"
	h.shown(drawn)
	h.notShown("see [[Soil notes]] then more and #two\u00a0words")

	runs := restRuns(raw, h.a.th, nil)
	var link *run
	for i := range runs {
		if strings.Contains(runs[i].span.Text, "[[") || strings.Contains(runs[i].span.Text, "]]") {
			t.Fatalf("a bracket is drawn: %q", runs[i].span.Text)
		}
		if runs[i].span.Text == "Soil notes" {
			link = &runs[i]
		}
	}
	if link == nil || link.span.Color != h.a.th.link || link.target != "Soil notes" || link.kind != tokLink {
		t.Fatalf("the name is not a link in the link colour: %+v", link)
	}

	r := findIn(h, drawn, sidebarW+1)
	at := func(k int) float32 { // x of drawn rune k, as the row lays it out
		f := fontIn(textFace, tsBody.size, wt(400))
		f.LineHeight = tsBody.lh()
		l := ui.ShapeRichText(spansOf(runs), f, 2000)
		return l.Caret(len(utf16.Encode([]rune(drawn[:k])))).X
	}
	k := strings.Index(drawn, "more") // in the drawn text; 4 more in the file's
	h.tt.ClickAt(r.X+at(k)+1, r.Y+tsBody.lh()*tsBody.size/2)
	h.tt.Frame()
	h.tt.Frame()
	if h.a.editing == nil || h.a.caret != k+4 {
		t.Fatalf("caret %d, want %d (%q)", h.a.caret, k+4, raw[:k+4])
	}
	if got := h.input(); got != raw {
		t.Fatalf("editing shows %q, want the brackets: %q", got, raw)
	}
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	h.wantFile("- " + raw + "\n")

	// A click on the name follows the link.
	l, ok := h.tt.Find(drawn)
	if !ok {
		t.Fatal("row gone")
	}
	h.tt.ClickAt(l.X+at(strings.Index(drawn, "Soil"))+3, l.Y+tsBody.lh()*tsBody.size/2)
	h.tt.Frame()
	h.showing("Soil notes")
}

// ⌘-click and ⇧-click on a link whose brackets are hidden open it, and
// beside the note.
func TestHiddenBracketLinksOpenWithModifiers(t *testing.T) {
	h := paneGraph(t)
	h.tt.Frame()
	src := "see [[Other]] and ((6566b2a0-0000-4000-8000-000000000001))"
	h.clickPart(ui.Shift, src, "Other")
	h.tt.Advance(300 * time.Millisecond)
	h.showing("p")
	if !h.inPane("other body") {
		t.Fatalf("Other not in the sidebar; texts %q", h.tt.Texts())
	}
	h.clickPart(ui.Cmd, src, "Other")
	h.showing("Other")
}

// At rest a block shows a link as its name. Editing shows the [[ ]] only
// of the link the caret or selection touches; the others keep their
// width but are drawn faint, and the text is the file's throughout.
func TestEditRangesHideBracketsOfLinksTheCaretIsNotIn(t *testing.T) {
	useType(settings{})
	tagLook = nil
	th := lightTheme
	const s = "a [[One]] b [[Two]] c"
	gone := func(sel ...int) (hidden []string) {
		r := []rune(s)
		for _, rg := range editRanges(s, th, sel...) {
			if rg.Color == bracketFaint(th) {
				hidden = append(hidden, string(r[rg.Start:rg.End]))
			}
		}
		return
	}
	if got := gone(0, 0); len(got) != 4 { // the caret outside both
		t.Fatalf("caret outside: hidden %q", got)
	}
	// Caret inside One, at either bracket: only Two's brackets stay hidden.
	for _, at := range []int{2, 4, 7, 9} {
		if got := gone(at, at); len(got) != 2 {
			t.Fatalf("caret at %d: hidden %q", at, got)
		}
	}
	// A selection from One over Two: nothing hidden.
	if got := gone(5, 15); len(got) != 0 {
		t.Fatalf("selection across both links: hidden %q", got)
	}
	// The same with the setting on: never hidden.
	useType(settings{ShowBrackets: true})
	t.Cleanup(func() { useType(settings{}) })
	if got := gone(0, 0); len(got) != 0 {
		t.Fatalf("brackets shown: hidden %q", got)
	}
}

// The journal, a page, search results and a link's references all draw
// links without brackets at rest; the file keeps them.
func TestLinksShowWithoutBracketsEverywhere(t *testing.T) {
	h := open(t, "journals/2026_12_01.md", map[string]string{
		"pages/Garden.md":        "- plant [[Beans]] today\n",
		"pages/Beans.md":         "- beans page\n",
		"journals/2026_12_01.md": "- sow [[Beans]] early\n",
	})
	h.tt.Frame()
	h.shown("sow Beans early")
	h.notShown("sow [[Beans]] early")
	h.a.navigate(place{p: h.a.g.find("Garden")})
	h.tt.Frame()
	h.shown("plant Beans today")
	h.notShown("plant [[Beans]] today")
	h.a.navigate(place{p: h.a.g.find("Beans")})
	h.tt.Frame()
	h.notShown("[[Beans]]")
	h.shown("plant Beans today") // the reference's excerpt
	h.key(ui.Cmd, ui.KeyK)
	h.tt.Frame()
	h.tt.Type("plant")
	h.tt.Frame()
	h.shown("plant Beans today")
	h.notShown("plant [[Beans]] today")
	h.key(0, ui.KeyEscape)
	h.wantFile("- beans page\n")
	if got := h.fileOf("pages/Garden.md"); got != "- plant [[Beans]] today\n" {
		t.Fatalf("file changed: %q", got)
	}
}
