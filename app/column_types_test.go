package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

func blogColumns(t *testing.T) *harness {
	h := open(t, "pages/Blogs.md", map[string]string{
		"pages/Blogs.md":                   "- Supertag fields\n  supertag-template:: true\n\t- Status:\n\t- Published:\n\t- Topic:\n\t- Stage:\n\t- URL:\n\t- Description:\n",
		"pages/After the rain.md":          "#Blogs\nStatus: Published\nPublished: 2026-08-14\nTopic: Travel\nStage: budding\nURL: https://rain.example/essay\nDescription: A walk by the river\n\n- body\n",
		"pages/Fieldwork in the valley.md": "#Blogs\nStatus: Draft\nTopic: Travel\nStage: seedling\nDescription: An autumn visit\n\n- body\n",
		"pages/The print room.md":          "#Blogs\nStatus: Published\nPublished: 2026-11-20\nTopic: Design\nStage: budding\nURL: https://press.example\nDescription: Behind the scenes\n\n- body\n",
	})
	h.a.prefs.Look = "moon"
	h.tt.SetSize(1280, 705)
	h.tt.SetDark(true)
	h.tt.Frame()
	h.openTagTable("Blogs")
	h.tt.Advance(time.Second)
	return h
}

func (h *harness) chooseProperty(name, typ string) {
	h.t.Helper()
	h.click("Property " + name)
	if err := h.tt.ChooseMenuItem("Property type", typ); err != nil {
		h.t.Fatal(err)
	}
	h.tt.Frame()
}

func TestTableChangePropertyType(t *testing.T) {
	h := blogColumns(t)
	before := h.fileOf("pages/After the rain.md")
	h.notShown("Suggest types", "Column type of Status")
	h.chooseProperty("Status", "Single select")
	h.chooseProperty("Published", "Date")
	h.chooseProperty("URL", "URL")
	h.chooseProperty("Topic", "Single select")
	h.chooseProperty("Stage", "Multi-select")
	h.tt.Frame()
	if def := h.a.fieldDefOf("Blogs", "Status"); def.TypeOf() != core.TypeChoice || len(def.Options) != 2 {
		t.Fatal(def)
	}
	if h.a.supertagScroll.MaxX > 0 {
		t.Errorf("six columns overflow by %v", h.a.supertagScroll.MaxX)
	}
	h.flushAll()
	if !strings.Contains(h.fileOf("pages/Blogs.md"), "type: multi-select") || h.fileOf("pages/After the rain.md") != before {
		t.Fatal("definition or values changed incorrectly")
	}
	if h.a.tagView("Blogs").Sort != "" {
		t.Fatal("type picker changed sort")
	}
}

func TestTableTypeFollowsSelectedTag(t *testing.T) {
	h := links(t, "- Plan #Work #Team\n\t- Priority: Open\n", map[string]string{
		"pages/Team.md": "- Supertag fields\n  supertag-template:: true\n\t- Priority:\n",
		"pages/Work.md": "- Supertag fields\n  supertag-template:: true\n\t- Priority:\n\t\t- type: number\n"})
	h.tt.Frame()
	h.openTagTable("Team")
	h.chooseProperty("Priority", "Single select")
	h.tt.Frame()
	h.click("Edit Priority")
	if h.a.supertagEdit == nil || strings.Join(h.a.supertagEdit.choices, ",") != "Open" {
		t.Fatal("wrong tag type in editor")
	}
}

func TestFoldLinkedReferencesKeepsEdits(t *testing.T) {
	h := gardening(t)
	h.tt.Frame()
	h.editAt("see [[gardening]]", 17)
	h.tt.Type(" today")
	h.tt.Frame()
	h.click("3 linked references")
	h.tt.Frame()
	h.notShown("From apples", "From bees")
	h.shown("1 unlinked reference")
	h.click("3 linked references")
	h.tt.Frame()
	h.shown("From apples", "From bees")
	h.wantFileOf("pages/apples.md", "- see [[gardening]] today\n  - child under it\n- no link here\n")
}

func TestSelectConversionExplainsIncompatibleValues(t *testing.T) {
	h := open(t, "pages/Blog.md", map[string]string{"pages/Blog.md": "- Supertag fields\n  supertag-template:: true\n\t- Topic:\n", "pages/Note.md": "#Blog\nTopic: Art, Music\n\n- body\n"})
	h.tt.Frame()
	h.openTagTable("Blog")
	original := h.fileOf("pages/Note.md")
	h.chooseProperty("Topic", "Single select")
	h.tt.Frame()
	h.shown("Topic: A value contains a comma, vertical bar or line break. Add options manually in Fields and options. Existing values are unchanged.", "Close definition")
	h.flushAll()
	if h.fileOf("pages/Note.md") != original {
		t.Fatal("conversion rewrote the note")
	}
}

func TestPropertyAcrossTableCardsAndDisk(t *testing.T) {
	h := blogColumns(t)
	before := h.fileOf("pages/After the rain.md")
	h.click("Cards view")
	h.tt.Frame()
	h.click("Table view")
	h.chooseProperty("Status", "Single select")
	h.chooseProperty("Published", "Date")
	h.click("Cards view")
	h.tt.Frame()
	h.shown("Status: Published", "Published: "+shownDay("2026-08-14"))
	h.click("Table view")
	h.tt.Frame()
	h.shown("Published", shownDay("2026-08-14"))
	h.flushAll()
	if h.fileOf("pages/After the rain.md") != before || !strings.Contains(h.fileOf("pages/Blogs.md"), "options: Published, Draft") {
		t.Fatal(h.fileOf("pages/Blogs.md"))
	}

	h.clickNth("Edit Status", 0)
	h.tt.Frame()
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.click("Cards view")
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/After the rain.md"); got != strings.Replace(before, "Status: Published", "Status: Draft", 1) {
		t.Fatalf("unexpected saved Markdown: %q", got)
	}
	_, texts := h.cardOf("After the rain")
	if !slices.Contains(texts, "Status: Draft") {
		t.Fatalf("stale status on the card: %q", texts)
	}
}

func TestTableHoverBetweenRepeatedValues(t *testing.T) {
	h := open(t, "pages/Posts.md", map[string]string{
		"pages/Posts.md":  "- Supertag fields\n  supertag-template:: true\n\t- Topic:\n\t\t- type: multi-select\n\t\t- options: Travel, Architecture, Photography\n\t- Date:\n\t- Stage:\n",
		"pages/First.md":  "#Posts\nTopic: Travel, Architecture, Photography\n",
		"pages/Second.md": "#Posts\nTopic: Travel, Architecture, Photography\n",
	})
	h.tt.SetSize(960, 700)
	h.tt.Frame()
	h.openTagTable("Posts")
	h.tt.Move(2, 2)
	h.tt.Advance(time.Second)
	h.tt.Frame()
	a, _ := h.tt.Find("First")
	b, _ := h.tt.Find("Second")
	pill, ok := h.tt.Find("Travel")
	if !ok || a.Y == b.Y {
		t.Fatal("missing table rows")
	}
	h.shown("+2")
	pixel := func(y float32) [4]uint32 {
		r, g, b, a := h.tt.Image().At(int(a.X+a.W-9), int(y)).RGBA()
		return [4]uint32{r, g, b, a}
	}
	y1, y2 := a.Y+a.H/2, b.Y+b.H/2
	base := pixel(y1)
	for _, y := range []float32{y1, y2} {
		h.tt.Move(pill.X+5, y)
		h.tt.Frame()
		if after, _ := h.tt.Find("Travel"); after != pill {
			t.Fatalf("pill shifted from %v to %v", pill, after)
		}
		if pixel(y) == base {
			t.Fatal("hover did not follow the pointer")
		}
	}
	if pixel(y1) != base {
		t.Fatal("previous row stayed highlighted")
	}

	h.tt.Advance(time.Second)
	h.tt.Frame()
	h.shown("Architecture", "Photography")
	h.tt.Move(2, 2)
	h.tt.Frame()
	h.notShown("Architecture", "Photography")
}
