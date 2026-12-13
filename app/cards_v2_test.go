package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Cards, second version: the owner's Blog Post notes, as his screenshot
// of 2026-12-05 shows them.

const ownerBlogDef = "- Supertag fields\n  supertag-template:: true\n" +
	"\t- Status: Draft\n\t\t- type: choice\n\t\t- options: Draft, Published\n" +
	"\t- Published:\n\t\t- type: date\n" +
	"\t- Topic:\n\t\t- type: choice\n\t\t- options: AI Security, Building with AI, Personal\n" +
	"\t- Stage:\n\t\t- type: choice\n\t\t- options: seedling, budding, evergreen\n" +
	"\t- Series:\n"

var ownerTitles = []string{
	"The Sandbox Held. The Badge Still Left",
	"Why AI Security Is Fundamentally Different",
	"You Can Only Ask for What You Can Name",
	"You Rated the Answer. You Sent the Conversation",
	"Your Agent Takes Orders From Strangers",
	"Your AI Agent Has a Badge. Who Takes It Back?",
	"The Isolation Assumption Was Always a Bet",
	"What the Release Notes Did Not Say",
	"A Short One",
}

// ownerCards is a graph of nine Blog Post pages shaped as the owner's:
// long two-line titles, a first block naming the project and the file,
// a paragraph with a date and a version, a Markdown link with a long URL,
// a heading; and a block result on a journal day.
func ownerCards() map[string]string {
	files := map[string]string{"pages/Blog Post.md": ownerBlogDef}
	for i, title := range ownerTitles {
		status := []string{"Draft", "Published"}[i%2]
		head := "#[[Blog Post]]\nStatus: " + status + "\n"
		if status == "Published" {
			head += fmt.Sprintf("Published: 2026-%02d-%02d\n", 4+i, 10+i)
		}
		head += "Topic: " + []string{"AI Security", "Building with AI", "AI Security"}[i%3] + "\n"
		head += "Stage: " + []string{"seedling", "budding", "evergreen"}[i%3] + "\n"
		head += "Series: Agents in the wild\n"
		body := "- Part of [[Personal Portfolio]]. File: `content/" + title + ".md`\n"
		switch {
		case title == "A Short One":
			body = "- Just a line.\n"
		case i%3 == 0:
			body += "- On 30 November 2026, Docker shipped Docker Sandboxes 0.55.0 with a fix for the escape path, and the release notes said little else about it.\n" +
				"- This follows [[Your AI Agent Has a Badge. Who Takes It Back?]] and the **earlier** piece.\n"
		case i%3 == 1:
			body += "- As we explored in [[The Cascade Risk of Hub-to-Hub AI Networks]], AI hubs pass trust along without asking.\n" +
				"- ## The Isolation Assumption\n- Every sandbox assumes the thing inside it is the threat.\n"
		default:
			body += "- [Lauren (@poteto) posted](https://x.com/poteto/status/2128224903817123456?s=46&t=abcdefghijklmnop)\n" +
				"- I think that line is right, and it is worth saying why: see https://www.example.com/a/long/path for the thread.\n"
		}
		files["pages/"+title+".md"] = head + "\n" + body
	}
	files["journals/2026_12_01.md"] = "- TODO A note on agents for later #[[Blog Post]]\n\t- Status: Draft\n\t- Topic: Personal\n" +
		"\t- Check the numbers in `v0.55.0` first\n\t\t- then ask Sam\n"
	return files
}

func ownerHarness(t *testing.T, w int, look string, dark, proportional bool) *harness {
	h := open(t, "journals/2026_12_01.md", ownerCards())
	h.a.clock = func() time.Time { return time.Date(2026, 12, 5, 10, 0, 0, 0, time.Local) }
	h.a.settingsFile = t.TempDir() + "/settings.json"
	h.a.prefs.Look = look
	if proportional {
		h.a.prefs.UIFont, h.a.prefs.TextFont = "system-ui", "system-ui"
	}
	t.Cleanup(func() { useType(settings{}) })
	h.tt.SetSize(w, 900)
	h.tt.SetScale(1)
	h.tt.SetDark(dark)
	h.tt.Frame()
	h.openTagTable("Blog Post")
	h.click("Cards view")
	h.tt.Frame()
	h.tt.Frame()
	h.tt.Frame()
	return h
}

// The preview reads as text: no Markdown, at most five lines and one
// ellipsis; the title two lines at most.
func TestCardsReadAtAGlance(t *testing.T) {
	for _, w := range []int{1300, 900} {
		for _, prop := range []bool{false, true} {
			h := ownerHarness(t, w, "", false, prop)
			arr := h.a.cardsOf
			if arr == nil || len(arr.out) != len(ownerTitles)+1 {
				t.Fatalf("results %v", arr)
			}
			for _, e := range arr.out {
				for _, b := range h.a.cardPreviewBlocks("Blog Post", e) {
					for _, bad := range []string{"[[", "](", "`", "://", "**"} {
						if strings.Contains(b.text, bad) {
							t.Fatalf("%q shows %q", b.text, bad)
						}
					}
				}
			}
			st := cardTextSt()
			for _, title := range ownerTitles {
				// MyGo clips accessibility bounds to the viewport. Bring each
				// card into view before measuring its title and preview.
				for i, e := range arr.out {
					if h.a.cardTitle("Blog Post", e) == title {
						h.a.cardList.ScrollTo(cardLineOf(h.a.cardsLines, arr, i), ui.Start)
						h.tt.Frame()
						h.tt.Frame()
						break
					}
				}
				card, _ := h.cardOf(title)
				if r, ok := h.tt.Find(title); !ok || r.H > cardTitleN*cardTitleSt().line+0.5 {
					t.Fatalf("w %d: title %q at %v", w, title, r)
				}
				lines, dots := float32(0), 0
				seen := map[string]bool{}
				for _, s := range h.tt.Texts() {
					if seen[s] {
						continue
					}
					seen[s] = true
					r, _ := h.tt.Find(s)
					if strings.HasPrefix(s, "Status: ") || strings.HasPrefix(s, "Topic: ") || strings.HasPrefix(s, "Stage: ") || strings.HasPrefix(s, "Published: ") {
						continue // the foot: pills, wrapped under
					}
					if r.H == 0 || s == title || r.X < card.X || r.X > card.X+card.W || r.Y < card.Y || r.Y+r.H > card.Y+card.H-cardPad-cardFootH() {
						continue
					}
					lines += r.H / st.line
					dots += strings.Count(s, "…")
				}
				if lines > cardPreviewN+0.1 || dots > 1 {
					t.Fatalf("w %d %q: %.1f preview lines, %d ellipses", w, title, lines, dots)
				}
			}
		}
	}
}

// footCard is a graph with one note of the tag, with long values, so
// not all fit; ticked or not its box.
func footCard(t *testing.T, w int, ticked bool) *harness {
	def := strings.Replace(ownerBlogDef, "AI Security, Building with AI, Personal", "A topic with a long name, Other", 1) +
		"\t- Done: No\n\t\t- type: checkbox\n"
	note := "#[[Blog Post]]\nStatus: Published\nPublished: 2026-02-11\nTopic: A topic with a long name\nStage: seedling\n" +
		"Series: A long text value of a series\nDone: " + pick(ticked, "Yes", "No") + "\n\n- body\n"
	h := open(t, "pages/Note.md", map[string]string{"pages/Blog Post.md": def, "pages/Note.md": note})
	h.a.settingsFile = t.TempDir() + "/settings.json"
	h.tt.SetSize(w, 900)
	h.tt.Frame()
	h.openTagTable("Blog Post")
	h.click("Cards view")
	h.tt.Frame()
	h.tt.Frame()
	h.tt.Frame()
	return h
}

// The foot is one line: choices as chips (the value alone), then a date,
// a ticked box, other fields if room remains; nothing cut, the rest
// counted; an unticked box not shown.
func TestCardFootIsOneLineAndNothingIsCut(t *testing.T) {
	for _, w := range []int{1300, 900, 560} {
		for _, ticked := range []bool{true, false} {
			h := footCard(t, w, ticked)
			card, _ := h.cardOf("Note")
			labels := []string{"Status: Published", "Published: " + h.a.g.dayName("2026-02-11"),
				"Topic: A topic with a long name", "Stage: seedling", "Series: A long text value of a series"}
			if ticked {
				labels = append(labels, "Done: Yes")
			}
			shown, ys := 0, map[float32]bool{}
			var order []float32
			for _, l := range labels {
				r, ok := h.tt.Find(l)
				if !ok {
					continue
				}
				shown++
				ys[r.Y+r.H/2] = true
				order = append(order, r.Y*10000+r.X) // reading order: wrapped lines
				if r.X+r.W > card.X+card.W-cardPad+0.5 || r.Y+r.H > card.Y+card.H {
					t.Fatalf("w %d: %q runs out of the card: %v in %v", w, l, r, card)
				}
			}
			if _, ok := h.tt.Find("Done: No"); ok {
				t.Fatal("an unticked box shown")
			}
			if shown == 0 || len(ys) > cardFootMax { // the foot wraps under, a line a part at most
				t.Fatalf("w %d: %d fields on %d lines", w, shown, len(ys))
			}
			for k := 1; k < len(order); k++ {
				if order[k] < order[k-1] {
					t.Fatalf("w %d: out of order %v", w, order)
				}
			}
			if shown > cardFootMax {
				t.Fatalf("w %d: %d parts on the foot", w, shown)
			}
		}
	}
}

// Chips show the value alone, never "Status".
func TestCardFootShowsStateNotLabels(t *testing.T) {
	h := ownerHarness(t, 1300, "", false, false)
	for _, s := range h.tt.Texts() {
		if strings.HasPrefix(s, "Status") || strings.HasPrefix(s, "Topic") || strings.HasPrefix(s, "Stage") {
			if r, _ := h.tt.Find(s); r.X >= sidebarW && r.W > 0 && !strings.Contains(s, ": ") {
				t.Fatalf("a label drawn: %q", s)
			}
		}
	}
	if _, ok := h.tt.Find("Status: Draft"); !ok {
		t.Fatal("no Status chip")
	}
}

// TestRenderCardsV2 writes the owner's cards to $GROVE_RENDER_DIR:
// Classic light and dark, Paper Mono and a proportional face, at 1300
// and 900; every theme, light and dark, in Paper Mono at 1300.
func TestRenderCardsV2(t *testing.T) {
	if os.Getenv("GROVE_RENDER_DIR") == "" {
		t.Skip("GROVE_RENDER_DIR not set")
	}
	shot := func(look string, w int, dark, prop bool) {
		h := ownerHarness(t, w, look, dark, prop)
		h.tt.SetTitleBar(lightsBar)
		h.tt.Frame()
		name := fmt.Sprintf("cards-v2-%s-%s-%s-%d.png", pick(look == "", "classic", look), pick(dark, "dark", "light"), pick(prop, "sans", "mono"), w)
		renderTo(t, h, name)
	}
	for _, w := range []int{1300, 900} {
		for _, dark := range []bool{false, true} {
			for _, prop := range []bool{false, true} {
				shot("", w, dark, prop)
			}
		}
	}
	for _, look := range []string{"moon", "ink", "reading"} {
		for _, dark := range []bool{false, true} {
			shot(look, 1300, dark, false)
		}
	}
}

var _ = ui.Rect{}
