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
	h.tt.Frame()
	if h.a.zoom == nil || h.a.zoom.Content != supertagTemplate || h.a.editing == nil {
		t.Fatal("template is not open for editing")
	}
	h.typeEach("Author: Toni Morrison")
	fields := h.a.supertagFields("Book")
	if len(fields) != 1 || fields[0] != (supertagField{name: "Author", value: "Toni Morrison"}) {
		t.Fatalf("template field was not recorded: %v", fields)
	}
}

func TestSupertagDirectoryOpensReferencesAndTemplates(t *testing.T) {
	h := open(t, "journals/2026_12_01.md", map[string]string{
		"journals/2026_12_01.md": "- Ship the release #launch\n",
		"pages/Project.md":       "- Supertag fields\n  supertag-template:: true\n  - Owner: Alex\n",
		"pages/Plain page.md":    "- Just a note\n",
	})
	h.click("Supertags")
	h.tt.Frame()
	h.shown("Action Item", "launch", "Project")
	h.notShown("Ship the release", "Configure Plain page")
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
	h.shown("launch")
	h.notShown("Action Item", "Configure Project")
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
	h.click("Configure Project")
	h.tt.Frame()
	if h.a.supertagDirectory || h.a.shown != h.a.g.find("Project") || h.input() != "Owner: Alex" {
		t.Fatal("Configure did not open the existing field template")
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
	h.click("Configure Project")
	h.tt.Frame()
	if h.a.supertagDetail || h.input() != "Owner: Default" {
		t.Fatal("the field definition should open separately")
	}
	h.click("Back")
	h.tt.Frame()
	h.a.navigate(place{p: h.a.g.find("Project"), tagDetail: true})
	h.tt.Frame()
	h.shown("Tagged block", "Owner", "Page", "Ship the launch #Project", "Morgan", "Confirm the date #project", "Prepare release notes #project", "Sam")
	h.notShown("See [[Project]]", "Sample #project", "Owner: Default")
	if len(h.a.g.taggedBlocks("Project")) != 3 {
		t.Fatal("each tagged block should have its own row")
	}
	if path := os.Getenv("GROVE_SUPERTAG_DETAIL_PREVIEW"); path != "" {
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
	h.click("Confirm the date #project")
	h.tt.Frame()
	h.tt.Frame()
	if h.a.supertagDetail || h.a.zoom == nil || h.a.zoom.Content != "Confirm the date #project" {
		t.Fatal("the row did not open its original block")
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
