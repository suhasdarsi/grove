package main

import (
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSupertagFieldsUseOrdinaryOutlineBlocks(t *testing.T) {
	h := links(t, "- TODO Confirm the meeting agenda\n  - Due: 2026-12-03\n  - Ask everyone for availability\n", map[string]string{
		"pages/Action Item.md": "- Supertag fields\n  supertag-template:: true\n  - Owner: Alex\n",
	})
	const title = "TODO Confirm the meeting agenda"
	h.editAt(title, runeLen(title))
	h.typeEach(" #act")
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Frame()

	b := h.a.editing
	if b == nil || b.Content != "TODO Confirm the meeting agenda #[[Action Item]]" {
		t.Fatalf("did not apply the supertag: %v", b)
	}
	var got []string
	for _, child := range b.Children {
		got = append(got, child.Content)
	}
	if want := "Due: 2026-12-03|Ask everyone for availability|Owner: Alex|Captured:|Source:"; strings.Join(got, "|") != want {
		t.Fatalf("unexpected fields: %v", got)
	}
	if taskField(b, taskDue, "due") != "2026-12-03" || len(b.Properties) != 0 {
		t.Fatal("applying a supertag changed a due date or stored fields as properties")
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	b = h.a.editing
	if b == nil || strings.Contains(b.Content, "#") || len(b.Children) != 2 {
		t.Fatal("undo did not restore the original outline")
	}
}

func TestConfigureSupertagFromPageMenu(t *testing.T) {
	h := open(t, "pages/Book.md", map[string]string{"pages/Book.md": "- Discussed in the book club\n"})
	h.tt.Frame()
	h.click("More")
	h.click("Configure supertag")
	h.tt.Advance(time.Second)
	h.shown("Definition", "Field", "Default value", "Discussed in the book club")
	h.click("Add field")
	h.tt.Type("Author")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.click("Default for Author")
	h.tt.Type("Toni Morrison")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	fields := h.a.supertagFields("Book")
	if len(fields) != 1 || fields[0] != (supertagField{name: "Author", value: "Toni Morrison"}) {
		t.Fatalf("template field was not recorded: %v", fields)
	}
}

func TestSupertagDefinitionColorStylesOutlineChips(t *testing.T) {
	const outline = "- Reading #[[bOoK]] #Other\n"
	h := open(t, "pages/Book.md", map[string]string{"pages/Book.md": outline})
	checkChips := func(h *harness, teal bool) {
		t.Helper()
		th := h.a.th
		runs := h.a.noteRuns(h.a.shown.doc.Blocks[0])
		var chips []ui.Span
		for _, r := range runs {
			if r.kind == tokTag {
				chips = append(chips, r.span)
			}
		}
		if len(chips) != 2 || chips[0].Text != "#Book" || chips[1] != supertagSpan("#Other", th) {
			t.Fatalf("unexpected outline chips: %+v", chips)
		}
		base := supertagSpan("#Book", th)
		if teal {
			if chips[0].Color == base.Color || chips[0].Background == base.Background {
				t.Fatal("Teal did not change the chip's foreground and background")
			}
			base.Color, base.Background = chips[0].Color, chips[0].Background
		}
		if chips[0] != base {
			t.Fatalf("unexpected Book chip: %+v", chips[0])
		}
	}
	h.tt.Frame()
	h.click("More")
	h.click("Configure supertag")
	h.tt.Advance(time.Second)
	h.click("Default")
	h.wantFile(outline)
	checkChips(h, false)
	h.click("Teal")
	h.tt.Frame()
	checkChips(h, true)
	saved := h.file()
	if !strings.Contains(saved, "supertag-template:: true\n  supertag-color:: teal\n") {
		t.Fatalf("Teal was not saved on the definition: %q", saved)
	}
	reopened := open(t, "pages/Book.md", map[string]string{"pages/Book.md": saved})
	reopened.tt.Frame()
	checkChips(reopened, true)
	h.click("Default")
	h.tt.Frame()
	checkChips(h, false)
	if strings.Contains(h.file(), "supertag-color::") {
		t.Fatal("Default did not clear the saved color")
	}
}

func TestSupertagDirectoryOpensResultsAndDefinitions(t *testing.T) {
	h := open(t, "journals/2026_12_01.md", map[string]string{
		"journals/2026_12_01.md": "- Ship the release #launch\n",
		"pages/Project.md":       "- Supertag fields\n  supertag-template:: true\n  - Owner: Alex\n",
		"pages/Plain page.md":    "- Just a note\n",
	})
	h.click("Supertags")
	h.tt.Frame()
	h.shown("Action Item", "launch", "Project")
	h.notShown("Ship the release", "Edit definition for Plain page")
	items := h.a.sideItems()
	if selected := h.a.markIndex(items); !h.a.supertagDirectory || selected < 0 || items[selected].kind != sideSupertags {
		t.Fatal("the Supertags sidebar entry is not selected")
	}

	if path := os.Getenv("GROVE_SUPERTAG_DIRECTORY_PREVIEW"); path != "" {
		h.tt.SetSize(1040, 650)
		h.tt.SetScale(2)
		h.tt.SetDark(false)
		h.tt.SetTitleBar(lightsBar)
		h.tt.Advance(time.Second)
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, h.tt.Image()); err != nil {
			t.Fatal(err)
		}
	}

	filter, ok := h.tt.AccessByRole(ui.RoleTextField, "Filter supertags")
	if !ok {
		t.Fatal("missing supertag filter")
	}
	h.tt.ClickAt(filter.Bounds.X+20, filter.Bounds.Y+filter.Bounds.H/2)
	h.tt.Type("#LAUN")
	h.tt.Frame()
	h.shown("#launch")
	h.notShown("#Action Item", "Edit definition for Project")
	h.click("launch")
	h.tt.Frame()
	h.shown("Tagged block", "Ship the release #launch")
	h.notShown("Unlinked references")
	h.click("Back")
	h.tt.Frame()
	if !h.a.supertagDirectory {
		t.Fatal("Back did not return to Supertags")
	}
	h.a.supertagQuery = ""
	h.tt.Frame()
	h.click("Edit definition for Project")
	h.tt.Advance(time.Second)
	h.shown("Definition", "Field", "Default value", "Alex", "No tagged blocks")
	if !h.a.supertagDetail || h.a.shown != h.a.g.find("Project") {
		t.Fatal("the directory gear did not open the definition beside results")
	}
	h.click("Journals")
	h.tt.Frame()
	if !h.a.journal || h.a.supertagDirectory {
		t.Fatal("Journals did not return to the journal")
	}
}

func TestSupertagDetailShowsEachTaggedBlockAndItsOwnFieldValues(t *testing.T) {
	h := open(t, "journals/2026_12_01.md", map[string]string{
		"journals/2026_12_01.md": "- TODO Ship the launch #Project\n  - Owner: Morgan\n  - Confirm the date #project\n- See [[Project]]\n",
		"pages/Project.md":       "- Supertag fields\n  supertag-template:: true\n  - Owner: Default\n  - Sample #project\n",
		"pages/Release Plan.md":  "- Prepare release notes #project\n  - Owner: Sam\n",
	})
	h.tt.SetSize(1040, 650)
	h.a.clock = func() time.Time { return time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local) }
	h.tt.Frame()
	h.click("Supertags")
	h.tt.Frame()
	h.click("#Project")
	h.tt.Frame()
	h.shown("Tagged block", "Owner", "Page", "Ship the launch #Project", "Morgan", "Confirm the date #Project", "Prepare release notes #Project", "Sam", "Empty")
	h.notShown("See [[Project]]", "Sample #project", "Default")
	if len(h.a.g.taggedBlocks("Project")) != 3 {
		t.Fatal("each tagged block should have its own row")
	}
	h.click("TODO")
	h.tt.Frame()
	if !h.a.supertagDetail || marker(h.a.g.taggedBlocks("Project")[0].b.Content) != "DONE" {
		t.Fatal("the checkbox should update the original task and keep the table open")
	}
	h.key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	if !h.a.supertagDetail || marker(h.a.g.taggedBlocks("Project")[0].b.Content) != "TODO" {
		t.Fatal("Undo should restore the original task and keep the table open")
	}
	h.click("Confirm the date #Project")
	h.tt.Frame()
	h.tt.Frame()
	if h.a.supertagDetail || h.a.zoom == nil || h.a.zoom.Content != "Confirm the date #project" {
		t.Fatal("the row did not open its original block")
	}
}

func TestSupertagChipDirectoryAndPageLinkKeepTheirOwnDestinations(t *testing.T) {
	const src = "- First #Project\n- Second #[[pRoJeCt]]\n- Other #Unconfigured\n- Visit [[project]]\n"
	h := links(t, src, map[string]string{"pages/Project.md": "- Existing page content\n"})
	h.clickPart(0, "First #Project", "#Project")
	h.shown("First #Project", "Second #Project")
	tag := h.a.shown
	if !h.a.supertagDetail {
		t.Fatal("inline tag did not open tag results")
	}
	h.click("Back")
	h.tt.Frame()
	x, y := h.atRuns(restRuns("Second #[[pRoJeCt]]", h.a.th, h.a.g.resolve, h.a.g.supertagChip), "#Project", 15, 1.5)
	h.tt.ClickAt(x, y)
	h.tt.Frame()
	if !h.a.supertagDetail || h.a.shown != tag {
		t.Fatal("bracketed tag did not open the same results")
	}
	h.click("Supertags")
	h.tt.Frame()
	h.click("#Project")
	h.tt.Frame()
	if !h.a.supertagDetail || h.a.shown != tag {
		t.Fatal("directory did not open the same results")
	}
	h.a.openPage(h.a.g.find("p"))
	h.tt.Frame()
	h.clickPart(0, "Visit [[project]]", "project")
	h.shown("Existing page content")
	if h.a.supertagDetail || h.a.shown != tag {
		t.Fatal("a page link did not open the same-name page")
	}
	h.a.openPage(h.a.g.find("p"))
	h.tt.Frame()
	h.clickPart(0, "Other #Unconfigured", "#Unconfigured")
	h.tagDefinitionMenu()
	h.tt.Advance(time.Second)
	h.noFile("pages/Unconfigured.md")
	if h.a.shown.st != nil {
		t.Fatal("read-only tag navigation opened a writer")
	}
	data, err := os.ReadFile(h.a.g.find("p").st.path)
	if err != nil || string(data) != src {
		t.Fatalf("navigation rewrote the authored Markdown: %q, %v", data, err)
	}
}

func TestSupertagWorkflowEditsFieldsAndCreatesTodayBlock(t *testing.T) {
	const journal = "- TODO Alpha #Project\n  - Owner: Morgan\n  collapsed:: true\n- Control [[Project]]\n"
	const release = "- Beta #[[project]]\n  - Owner: Sam\n"
	h := open(t, "journals/2026_12_01.md", map[string]string{
		"journals/2026_12_01.md": journal,
		"pages/Project.md":       "- Same-name content\n- Supertag fields\n  supertag-template:: true\n  - Owner: Alex\n",
		"pages/Release Plan.md":  release,
	})
	h.a.clock = func() time.Time { return time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local) }
	h.tt.SetSize(1440, 760)
	h.tt.Frame()
	h.click("Supertags")
	h.tt.Frame()
	h.click("#Project")
	h.tt.Frame()
	h.click("Add field")
	h.tt.Type("Status")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.shown("Status", "Empty", "Morgan", "Sam")
	h.tt.Advance(time.Second)
	for rel, want := range map[string]string{"journals/2026_12_01.md": journal, "pages/Release Plan.md": release} {
		data, err := os.ReadFile(h.a.dir + "/" + rel)
		if err != nil || string(data) != want {
			t.Fatalf("adding the field changed %s: %q, %v", rel, data, err)
		}
	}

	h.click("Sam")
	h.tt.Type("Lee")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.shown("Lee", "Morgan")
	h.key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	h.shown("Sam", "Morgan")
	h.notShown("Lee")
	h.key(ui.Cmd|ui.Shift, ui.KeyZ)
	h.tt.Frame()
	h.shown("Lee")
	h.click("Lee")
	h.tt.Type("Discard")
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	h.shown("Lee")
	h.notShown("Discard")
	h.tt.Advance(time.Second)
	releasePage := h.a.g.find("Release Plan")
	releasePage.st.flush()
	if data, err := os.ReadFile(releasePage.st.path); err != nil || string(data) != strings.Replace(release, "Sam", "Lee", 1) {
		t.Fatalf("cell edit did not persist as an outline field: %q, %v", data, err)
	}
	status, _ := h.tt.Find("Status")
	beta, _ := h.tt.Find("Beta #Project")
	h.tt.ClickAt(status.X+20, beta.Y+beta.H/2)
	h.tt.Type("Ready")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.shown("Ready", "Empty")
	h.tt.Advance(time.Second)
	releasePage.st.flush()
	if data, err := os.ReadFile(releasePage.st.path); err != nil || string(data) != "- Beta #[[project]]\n  - Owner: Lee\n  - Status: Ready\n" {
		t.Fatalf("filling an empty cell did not append a field: %q, %v", data, err)
	}
	h.shown("Alpha #Project", "Beta #Project")
	h.notShown("Control [[Project]]")
	renderSupertag(t, h, "GROVE_SUPERTAG_DETAIL_PREVIEW")

	h.tagDefinitionMenu()
	h.tt.Advance(time.Second)
	h.shown("Definition", "Field", "Default value", "Alex", "Morgan", "Lee", "Status")
	h.click("Default for Owner")
	h.tt.Type("Taylor")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.shown("Taylor", "Morgan", "Lee")
	h.notShown("Alex")
	renderSupertag(t, h, "GROVE_SUPERTAG_DEFINITION_PREVIEW")
	h.tt.SetSize(1040, 650)
	h.tt.Advance(time.Second)
	renderSupertag(t, h, "GROVE_SUPERTAG_NARROW_PREVIEW")
	h.tt.SetSize(1440, 760)
	h.tt.Advance(time.Second)

	h.click("Close definition")
	h.tt.Advance(time.Second)
	h.click("New")
	h.tt.Frame()
	if h.input() != "Untitled #Project" || h.a.zoom != h.a.editing || h.a.shown.date() != "2026-12-01" {
		t.Fatalf("did not open the new block in Today: %q", h.input())
	}
	h.tt.Type("Gamma")
	h.tt.Frame()
	if h.input() != "Gamma #Project" {
		t.Fatalf("editing the new title lost the tag: %q", h.input())
	}
	b := h.a.editing
	if len(b.Children) != 2 || valueOfSupertagField(b, "Owner") != "Taylor" || valueOfSupertagField(b, "Status") != "" {
		t.Fatalf("new block defaults: %v", b)
	}
	h.shown("Owner", "Taylor", "Status", "Empty")
	renderSupertag(t, h, "GROVE_SUPERTAG_NEW_PREVIEW")
	if got := h.file(); !strings.Contains(got, journal) || strings.Count(got, "Owner: Taylor") != 1 ||
		!strings.Contains(got, "- Gamma #Project\n  - Owner: Taylor\n  - Status:\n") {
		t.Fatalf("unexpected Today journal: %q", got)
	}
	h.click("Back")
	h.tt.Frame()
	h.shown("Gamma #Project", "Taylor", "Morgan", "Lee")
}

func TestSupertagDefinitionToggleKeepsResultsAndOtherPanes(t *testing.T) {
	h := links(t, "- Alpha #Project\n  - Owner: Morgan\n", map[string]string{
		"pages/Project.md": "- Supertag fields\n  supertag-template:: true\n  - Owner: Alex\n",
		"pages/Other.md":   "- Other note\n",
	})
	h.clickPart(0, "Alpha #Project", "#Project")
	h.tt.SetSize(1040, 650)
	h.tt.Frame()
	checkOpen := func(open bool) {
		t.Helper()
		if _, ok := h.tt.AccessByRole(ui.RoleMenuButton, "Supertag options"); !ok {
			t.Fatal("missing Supertag options menu")
		}
		if (h.a.supertagDefinitionSheet(h.a.shown) != nil) != open {
			t.Fatalf("definition menu pane state did not become %v", open)
		}
		h.shown("Tagged block", "Alpha #Project", "Morgan")
	}
	checkOpen(false)
	h.tagDefinitionMenu()
	h.tt.Advance(time.Second)
	checkOpen(true)
	h.shown("Close definition", "Existing blocks keep their values.")
	h.notShown("Close sidebar")
	for _, pair := range [][2]string{{"Owner", "Morgan"}, {"Default value", "Alex"}} {
		heading, headOK := h.tt.Find(pair[0])
		value, valueOK := h.tt.Find(pair[1])
		if !headOK || !valueOK || heading.X != value.X {
			t.Fatalf("%q starts at %v, %q starts at %v", pair[0], heading.X, pair[1], value.X)
		}
	}
	h.tagDefinitionMenu()
	h.tt.Advance(time.Second)
	checkOpen(false)
	if len(h.a.pane) != 0 {
		t.Fatal("the toggle left a definition pane open")
	}
	h.tagDefinitionMenu()
	h.tt.Advance(time.Second)
	h.click("Close definition")
	h.tt.Advance(time.Second)
	checkOpen(false)

	h.a.openBeside("Other", tokLink)
	h.tt.Advance(time.Second)
	h.tagDefinitionMenu()
	h.tt.Advance(time.Second)
	checkOpen(true)
	h.shown("Close sidebar", "Close definition", "Other note")
	h.tagDefinitionMenu()
	h.tt.Advance(time.Second)
	checkOpen(false)
	h.shown("Other note", "Close sidebar")
	if len(h.a.pane) != 1 || h.a.pane[0].p.name != "Other" {
		t.Fatal("the toggle closed another sidebar entry")
	}
}

func TestSupertagAddFieldFitsAnEmptyTableInTheSmallestWindow(t *testing.T) {
	h := links(t, "- Main note\n", map[string]string{
		"pages/Project.md": "- Supertag fields\n  supertag-template:: true\n  - Owner: Alex\n",
	})
	h.a.navigate(h.a.supertagPlace("Project"))
	h.a.openSupertagDefinition(h.a.shown)
	h.tt.SetSize(640, 400)
	h.tt.Advance(time.Second)
	h.shown("No tagged blocks", "Close definition")
	toolbar, ok := h.tt.AccessByRole(ui.RoleToolbar, "Fields on #Project")
	if !ok {
		t.Fatal("missing the tag table fields toolbar")
	}
	button, ok := h.tt.Find("Add field")
	if !ok || button.X < toolbar.Bounds.X || button.X+button.W > toolbar.Bounds.X+toolbar.Bounds.W {
		t.Fatalf("Add field is outside the table toolbar: %v in %v", button, toolbar.Bounds)
	}
	h.click("Add field")
	h.tt.Type("Status")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	fields := h.a.supertagFields("Project")
	if len(fields) != 2 || fields[1].name != "Status" {
		t.Fatalf("the narrow toolbar did not add the field: %v", fields)
	}
}

func TestSupertagTableScrollsColumnsTogetherWhenTheyOverflow(t *testing.T) {
	h := links(t, "- Alpha #Project\n  - Status: Ready\n", map[string]string{
		"pages/Project.md": "- Supertag fields\n  supertag-template:: true\n  - Owner:\n  - Scope:\n  - Status:\n",
	})
	h.clickPart(0, "Alpha #Project", "#Project")
	h.tt.SetSize(1440, 760)
	h.tt.Advance(time.Second)
	if h.a.supertagScroll.MaxX != 0 {
		t.Fatalf("table scrolls sideways even though all columns fit: %v", h.a.supertagScroll.MaxX)
	}
	h.tagDefinitionMenu()
	h.tt.SetSize(1040, 650)
	h.tt.Advance(time.Second)
	if h.a.supertagScroll.MaxX <= 0 {
		t.Fatal("table has no horizontal overflow at a narrow width")
	}
	renderSupertag(t, h, "GROVE_SUPERTAG_SCROLL_START_PREVIEW")
	head, headOK := h.tt.Find("Status")
	cell, cellOK := h.tt.Find("Ready")
	alpha, alphaOK := h.tt.Find("Alpha #Project")
	toolbar, toolbarOK := h.tt.Find("Add field")
	if !headOK || !cellOK || !alphaOK || !toolbarOK || head.X != cell.X {
		t.Fatalf("field heading and value do not start together: %v, %v", head, cell)
	}
	h.tt.Scroll(alpha.X+30, alpha.Y+alpha.H/2, h.a.supertagScroll.MaxX, 0)
	h.tt.Frame()
	afterHead, headOK := h.tt.Find("Status")
	afterCell, cellOK := h.tt.Find("Ready")
	afterToolbar, toolbarOK := h.tt.Find("Add field")
	if !headOK || !cellOK || !toolbarOK || afterHead.X >= head.X || afterHead.X != afterCell.X || afterToolbar.X != toolbar.X {
		t.Fatalf("heading and cell should scroll together while Add field stays put: %v, %v, %v", afterHead, afterCell, afterToolbar)
	}
	renderSupertag(t, h, "GROVE_SUPERTAG_SCROLLED_PREVIEW")
	h.click("Ready")
	h.tt.Type("Done")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if rows := h.a.g.taggedBlocks("Project"); len(rows) != 1 || valueOfSupertagField(rows[0].b, "Status") != "Done" {
		t.Fatal("the scrolled cell did not update its original block")
	}
}

func TestSupertagCreateInAnUnwrittenJournal(t *testing.T) {
	h := links(t, "- Earlier #Intro\n", nil)
	h.a.clock = func() time.Time { return time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local) }
	h.clickPart(0, "Earlier #Intro", "#Intro")
	h.click("New")
	h.tt.Frame()
	if h.input() != "Untitled #Intro" || len(h.a.shown.doc.Blocks) != 1 {
		t.Fatalf("new journal should have only the new tagged block: %q", h.file())
	}
	h.noFile("pages/Intro.md")
	h.key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	h.click("Back")
	h.tt.Frame()
	h.notShown("Untitled #Intro")
	h.shown("Earlier #Intro")
}

func TestSupertagDefaultsApplyOnlyToNewApplications(t *testing.T) {
	h := links(t, "- Existing #Project\n- New\n", map[string]string{
		"pages/Project.md": "- Supertag fields\n  supertag-template:: true\n  - Owner: Taylor\n",
	})
	h.editAt("Existing #Project", runeLen("Existing #Project"))
	h.tt.Type(" updated")
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	h.editAt("New", runeLen("New"))
	h.tt.Type(" #project")
	h.key(0, ui.KeyEscape)
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	blocks := h.a.shown.doc.Blocks
	if len(blocks[0].Children) != 0 || len(blocks[1].Children) != 1 || valueOfSupertagField(blocks[1], "Owner") != "Taylor" {
		t.Fatalf("defaults were not limited to the newly tagged block: %s", h.file())
	}
	h.key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	blocks = h.a.shown.doc.Blocks
	if blocks[1].Content != "New" || len(blocks[1].Children) != 0 {
		t.Fatalf("tag and defaults should undo together: %s", h.file())
	}
}

func renderSupertag(t *testing.T, h *harness, env string) {
	t.Helper()
	path := os.Getenv(env)
	if path == "" {
		return
	}
	h.tt.SetScale(2)
	h.tt.SetDark(false)
	h.tt.SetTitleBar(lightsBar)
	h.tt.Move(3, 3)
	h.tt.Advance(time.Second)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, h.tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestSupertagFieldValueReturnsToItsColumnAfterEditing(t *testing.T) {
	h := links(t, "- TODO Confirm the agenda #[[Action Item]]\n  - Due:\n  - Captured: 2026-12-01\n  - Ask everyone for availability\n", nil)
	h.tt.Frame()
	h.click("Empty")
	h.typeEach(" 2026-12-03")
	h.tt.Key(0, ui.KeyEscape)
	h.tt.Frame()
	h.shown("Due", "Captured", "2026-12-03", "2026-12-01", "Ask everyone for availability")
	h.notShown("Due: 2026-12-03")
	due, _ := h.tt.Find("2026-12-03")
	capture, _ := h.tt.Find("2026-12-01")
	label, _ := h.tt.Find("Due")
	if due.X <= label.X+label.W || due.X != capture.X {
		t.Fatalf("values should share a column after editing: due %v, captured %v, label %v", due, capture, label)
	}
}

func TestSupertagOutlinePreview(t *testing.T) {
	path := os.Getenv("GROVE_SUPERTAG_PREVIEW")
	if path == "" {
		t.Skip("set GROVE_SUPERTAG_PREVIEW to render the headless preview")
	}
	h := open(t, "journals/2026_12_01.md", map[string]string{
		"journals/2026_12_01.md": `- [[Action Item]]
  - TODO Confirm the meeting agenda #[[Action Item]]
    - Due: 2026-12-03
    - Captured: 2026-12-01
    - Source: https://example.org/meeting
    - @agent Draft a reply with two possible times
  - TODO Review the launch notes #[[Action Item]]
    - Due: 2026-12-04
- Notes
  - Bring the customer questions to Thursday’s review. #planning
`,
	})
	h.a.clock = func() time.Time { return time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local) }
	h.tt.SetSize(1120, 700)
	h.tt.SetScale(2)
	h.tt.SetDark(false)
	h.tt.Frame()
	h.tt.Advance(time.Second)
	h.shown("Due", "2026-12-03", "Captured", "2026-12-01", "@agent Draft a reply with two possible times")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, h.tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func (h *harness) tagDefinitionMenu() {
	h.t.Helper()
	action := pick(h.a.supertagDefinitionSheet(h.a.shown) == nil, "Edit definition", "Close definition")
	h.click("Supertag options")
	h.chooseMenu(action)
}

func (h *harness) chooseMenu(action string) {
	h.t.Helper()
	if err := h.tt.ChooseMenuItem(action); err != nil {
		h.t.Fatalf("choose %q in %v: %v", action, h.tt.Menu(), err)
	}
	h.tt.Frame()
}

func TestSupertagAgentCellOpensOwnerAndEditsOriginalField(t *testing.T) {
	h := dailyHarness(t, map[string]string{
		"pages/Guide.md": "- Return a bulleted summary #memories\n  - Agent: [[agents/editor]]\n",
	})
	a := h.a
	editor := addTestAgent(t, a.daily, "editor", "")
	owner, err := a.agentNote(editor)
	if err != nil {
		t.Fatal(err)
	}
	h.tt.SetSize(1200, 780)
	a.navigate(a.supertagPlace("memories"))
	h.tt.Frame()
	h.shown("Agent", "Open agent @editor", "Edit Agent", "New")
	h.tabTo("Open agent @editor")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if a.shown != owner {
		t.Fatal("the Agent link did not open its typed note")
	}
	a.goBack()
	h.tt.Frame()
	h.click("Edit Agent")
	h.tt.Type("Missing owner")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	entry := a.g.taggedBlocks("memories")[0]
	if got := valueOfSupertagField(entry.b, agentField); got != "Missing owner" {
		t.Fatalf("Agent editing changed the wrong field: %q", got)
	}
	h.shown("Missing owner", "Edit Agent")
	h.notShown("Open agent @editor")
	h.click("Edit Agent")
	h.tt.Type("")
	h.key(0, ui.KeyBackspace)
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.shown("Empty", "Edit Agent")
	if valueOfSupertagField(entry.b, agentField) != "" {
		t.Fatal("the empty Agent value was lost")
	}
}
