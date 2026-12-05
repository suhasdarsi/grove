package main

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	auvikJournal    = "journals/2026_12_05.md"
	auvikBlock      = "- Auvik #Organization\n  - Category:Cybersecurity\n  - Website:https://www.auvik.com/\n  - Topics:\n  - Related:\n"
	auvikBody       = "  - Verify the asset inventory.\n- Separate journal entry\n"
	organizationTag = "- Supertag fields\n  supertag-template:: true\n  supertag-icon:: shop\n  supertag-color:: green\n  - Category:\n    - type: choice\n    - options: Cybersecurity, Networking\n  - Website:\n  - Topics:\n  - Related:\n"
	feedzaiPage     = "#Organization\nCategory: Fraud technology\nWebsite:\nTopics:\nRelated:\n\n- Fraud engine\n"
)

func organizationFixture(t *testing.T, journal string) *harness {
	t.Helper()
	listByDefault(t)
	return open(t, auvikJournal, map[string]string{
		auvikJournal:            journal,
		"pages/Organization.md": organizationTag,
		"pages/Feedzai.md":      feedzaiPage,
	})
}

func TestZoomedOrganizationBlockShowsChipsAndEditsItsOwnFields(t *testing.T) {
	h := organizationFixture(t, auvikBlock+auvikBody)
	h.tt.SetSize(1440, 760)
	h.tt.Frame()
	page := h.a.shown
	block := page.doc.Blocks[0]
	h.shown("Auvik #Organization") // the ordinary journal outline stays inline
	h.notShown("Verify the asset inventory.", "Cybersecurity")
	h.tt.ClickAt(h.a.boxes[block].X+h.a.gut+bulletW/2, h.a.boxes[block].Y+tsBody.line/2)
	h.tt.Advance(time.Second)
	if h.a.shown != page || h.a.zoom != block {
		t.Fatal("the journal bullet did not zoom to Auvik")
	}
	h.shown("Auvik", "Category", "Cybersecurity", "Website", "https://www.auvik.com/", "Topics", "Related", "Verify the asset inventory.")
	h.notShown("Auvik #Organization")
	chip, ok := h.tt.AccessByRole(ui.RoleButton, "#Organization")
	if !ok {
		t.Fatalf("no Organization chip: %q", h.tt.Texts())
	}
	if icon := h.a.tagIconName("Organization"); icon != "shop" {
		t.Fatalf("fixture did not resolve the Organization icon: %q", icon)
	}
	category := findIn(h, "Category", sidebarW+1)
	title := findIn(h, "Auvik", sidebarW+1)
	if chip.Bounds.Y < title.Y || category.Y < chip.Bounds.Y+chip.Bounds.H || category.X != title.X {
		t.Fatalf("zoomed layout: title %v, chip %v, field %v", title, chip.Bounds, category)
	}
	related := h.a.boxes[block.Children[3]]
	body := h.a.boxes[block.Children[4]]
	if title.H != tsTitle.line || category.H != tsBody.line || body.Y-(related.Y+related.H) < zoomNoteGap-0.5 {
		t.Fatalf("title, field typography and note spacing: title %v, Category %v, Related %v, note %v", title, category, related, body)
	}
	h.wantFile(auvikBlock + auvikBody)
	if path := os.Getenv("GROVE_AUVIK_ZOOM_PREVIEW"); path != "" {
		h.tt.SetDark(true)
		h.tt.SetScale(2)
		h.tt.Move(3, 3)
		h.tt.Advance(time.Second)
		writePNG(t, h, path)
	}

	h.tt.ClickAt(chip.Bounds.X+chip.Bounds.W/2, chip.Bounds.Y+chip.Bounds.H/2)
	h.tt.Advance(time.Second)
	if !h.a.supertagDetail {
		t.Fatal("the chip did not open the Organization view")
	}
	h.shown("Auvik", "Feedzai")
	h.click("Auvik")
	h.tt.Advance(time.Second)
	if h.a.shown != page || h.a.zoom != block {
		t.Fatal("the Organization result did not return to the journal block")
	}

	h.click("Cybersecurity")
	h.tt.Advance(time.Second)
	h.shown("Options for Category", "Networking")
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyEnter)
	h.tt.Advance(time.Second)
	h.shown("Networking")
	website := findIn(h, "https://www.auvik.com/", sidebarW+1)
	topics := findIn(h, "Topics", sidebarW+1)
	h.tt.ClickAt(website.X+4, topics.Y+topics.H/2)
	h.tt.Frame()
	if !h.tt.Focused("Topics") {
		t.Fatal("the empty Topics value did not open its field editor")
	}
	h.tt.Type("Network monitoring")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	edited := strings.Replace(auvikBlock, "Category:Cybersecurity", "Category: Networking", 1)
	edited = strings.Replace(edited, "Topics:", "Topics: Network monitoring", 1)
	h.wantFile(edited + auvikBody)
	h.wantFileOf("pages/Feedzai.md", feedzaiPage)

	title = findIn(h, "Auvik", sidebarW+1)
	h.tt.ClickAt(title.X+2, title.Y+title.H/2)
	h.tt.Frame()
	if h.input() != "Auvik #Organization" {
		t.Fatal("title editing lost the source tag")
	}
	h.key(ui.Cmd, ui.KeyLeft)
	h.tt.Type("About ")
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	h.wantFile(strings.Replace(edited, "Auvik", "About Auvik", 1) + auvikBody)
}

func TestSupertagNoteBodyStaysInsideTheNote(t *testing.T) {
	const other = "- Ordinary outline #topic\n  - Ordinary child\n"
	journal := other + auvikBlock
	h := organizationFixture(t, journal)
	h.tt.Frame()
	h.shown("Ordinary child", "Auvik #Organization")
	h.notShown("Cybersecurity")
	h.click("Open note")
	h.tt.Frame()
	h.click("Start writing")
	h.tt.Type("Inside Auvik")
	h.tt.Frame()
	h.a.zoomOut()
	h.tt.Frame()
	if h.a.editing != nil {
		t.Fatal("leaving the note kept an editor in the hidden body")
	}
	h.wantFile(journal + "  - Inside Auvik\n")
	h.shown("Ordinary child", "Auvik #Organization")
	h.notShown("Inside Auvik")
	h.click("Open note")
	h.tt.Frame()
	h.shown("Inside Auvik", "Cybersecurity")
	h.wantFile(journal + "  - Inside Auvik\n")
}

func TestTypingBesideASupertagNoteDoesNotEditItsBody(t *testing.T) {
	const title = "#Organization Auvik"
	journal := strings.Replace(auvikBlock, "Auvik #Organization", title, 1) + "  - Inside Auvik\n"
	h := organizationFixture(t, journal)
	h.tt.Frame()
	h.editAt(title, runeLen(title))
	h.key(0, ui.KeyEnter)
	h.tt.Type("Journal entry")
	h.key(0, ui.KeyEscape)
	h.wantFile(journal + "- Journal entry\n")
	h.shown("Journal entry")
	h.notShown("Inside Auvik")
	h.editAt("Journal entry", 0)
	h.key(0, ui.KeyTab)
	h.tt.Frame()
	if h.input() != "Journal entry" {
		t.Fatal("Tab moved the editor into the hidden note body")
	}
	h.wantFile(journal + "- Journal entry\n")
	h.key(0, ui.KeyBackspace)
	h.key(0, ui.KeyEscape)
	h.wantFile(strings.Replace(journal, title, title+"Journal entry", 1))
	h.notShown("Inside Auvik")
}

func TestZoomedOrganizationStartsWritingBelowItsFields(t *testing.T) {
	for _, how := range []string{"writing prompt", "enter from title"} {
		t.Run(how, func(t *testing.T) {
			const sibling = "- Separate journal entry\n"
			h := organizationFixture(t, auvikBlock+sibling)
			block := h.a.shown.doc.Blocks[0]
			h.a.zoomTo(block)
			h.tt.Frame()
			h.shown("Start writing")
			h.wantFile(auvikBlock + sibling)
			if how == "writing prompt" {
				renderSupertag(t, h, "GROVE_AUVIK_EMPTY_NOTE_PREVIEW")
				h.click("Start writing")
			} else {
				title := findIn(h, "Auvik", sidebarW+1)
				h.tt.ClickAt(title.X+2, title.Y+title.H/2)
				h.tt.Frame()
				h.key(ui.Cmd, ui.KeyRight)
				h.key(0, ui.KeyEnter)
			}
			h.tt.Frame()
			if len(block.Children) != 5 || h.a.editing != block.Children[4] || h.input() != "" {
				t.Fatalf("writing did not open a new note below the fields, children=%d, edit=%v", len(block.Children), h.a.editing)
			}
			h.notShown("Start writing")
			h.tt.Type("Meeting notes")
			h.key(0, ui.KeyEscape)
			h.wantFile(auvikBlock + "  - Meeting notes\n" + sibling)
		})
	}
}

func TestOrganizationTypedOrCompletedInZoomedTitleTagsTheBlock(t *testing.T) {
	for _, how := range []string{"typed", "completed"} {
		t.Run(how, func(t *testing.T) {
			const journal = "- Auvik\n  - Website:https://www.auvik.com/\n"
			h := organizationFixture(t, journal)
			h.tt.Frame()
			p := h.a.shown
			h.a.zoomTo(p.doc.Blocks[0])
			h.tt.Frame()
			h.editAt("Auvik", runeLen("Auvik"))
			if how == "completed" {
				h.typeEach(" #Org")
				h.key(0, ui.KeyEnter)
				h.tt.Frame()
			} else {
				h.typeEach(" #Organization")
				h.key(0, ui.KeyEscape) // close the completion list
			}
			if h.input() != "Auvik #Organization" {
				t.Fatalf("original block editor: %q", h.input())
			}
			h.key(0, ui.KeyEscape)
			h.tt.Frame()
			chip, ok := h.tt.AccessByRole(ui.RoleButton, "#Organization")
			if !ok {
				t.Fatalf("no block chip after %s tag: %q", how, h.tt.Texts())
			}
			h.tt.ClickAt(chip.Bounds.X+chip.Bounds.W/2, chip.Bounds.Y+chip.Bounds.H/2)
			h.tt.Advance(time.Second)
			h.shown("Auvik", "Feedzai")
			h.wantFileOf(auvikJournal, "- Auvik #Organization\n  - Website:https://www.auvik.com/\n  - Category:\n  - Topics:\n  - Related:\n")
			for _, entry := range h.a.tagged("Organization") {
				if entry.p == p && entry.b == p.doc.Blocks[0] {
					return
				}
			}
			t.Fatal("the tag view did not index the original block")
		})
	}
}

func TestZoomedOrganizationKeepsComplexFieldRowsInTheOutline(t *testing.T) {
	const journal = "- Auvik #[[organization]]\n" +
		"  - Category: Cybersecurity\n    - Explanation of the classification\n" +
		"  - Website: primary\n    On a continuation line\n  - Website: alternate\n" +
		"  - Topics: research\n    More about the topics\n"
	h := organizationFixture(t, journal)
	h.tt.Frame()
	block := h.a.shown.doc.Blocks[0]
	h.a.zoomTo(block)
	h.tt.Frame()
	h.shown("Auvik", "Category", "Cybersecurity", "Explanation of the classification",
		"primary\nOn a continuation line", "alternate", "research\nMore about the topics")
	if len(h.a.rows) != 1+len(block.Children)+1 {
		t.Fatalf("zoomed outline lost field rows: %+v", h.a.rows)
	}
	h.click("Website")
	h.tt.Frame()
	if h.input() != "Website: primary\nOn a continuation line" {
		t.Fatal("the repeated field's original text is inaccessible")
	}
	h.key(0, ui.KeyEscape)
	h.wantFile(journal)
}
