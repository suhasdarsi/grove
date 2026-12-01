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
