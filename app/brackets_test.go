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
// only while off; on, the file is as it was.
func TestTheLinkBracketsSettingRoundTrips(t *testing.T) {
	h := openPage(t, "- x\n")
	h.a.settingsFile = filepath.Join(t.TempDir(), "settings.json")
	h.a.openSettingsAt("Appearance")
	h.tt.Frame()
	h.scrollTo("Show link brackets")
	h.click("Show link brackets")
	h.tt.Frame()
	if s := readSettings(h.a.settingsFile); !s.HideBrackets {
		t.Fatalf("not kept: %+v", s)
	}
	data, _ := os.ReadFile(h.a.settingsFile)
	if !strings.Contains(string(data), `"hideLinkBrackets": true`) {
		t.Fatalf("file: %s", data)
	}
	h.click("Show link brackets")
	h.tt.Frame()
	data, _ = os.ReadFile(h.a.settingsFile)
	if readSettings(h.a.settingsFile).HideBrackets || strings.Contains(string(data), "hideLinkBrackets") {
		t.Fatalf("back on, the file still says: %s", data)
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
	h.shown("see [[Soil notes]] then more and #two\u00a0words")
	h.a.prefs.HideBrackets = true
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
	h.a.prefs.HideBrackets = true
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
