package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

const typedBlogDef = "- Supertag fields\n  supertag-template:: true\n" +
	"\t- Status: Draft\n\t\t- type: choice\n\t\t- options: Draft, In review, Published\n" +
	"\t- Published:\n\t\t- type: date\n" +
	"\t- Words:\n\t\t- type: number\n" +
	"\t- Featured: No\n\t\t- type: checkbox\n"

// typedGraph has one tagged page per row of the tag's results, each with
// values of its own so a test can click them by their text.
func typedGraph(t *testing.T) *harness {
	h := open(t, "journals/2026_12_01.md", map[string]string{
		"pages/Blog Post.md":     typedBlogDef,
		"pages/Alpha.md":         "#[[Blog Post]]\nStatus: Draft\nWords: 1200\nFeatured: No\n\n- body\n",
		"pages/Beta.md":          "#[[Blog Post]]\nStatus:  in REVIEW \nWords: many\nFeatured: maybe\nPublished: soon\n\n- body\n",
		"journals/2026_12_01.md": "- Gamma #[[Blog Post]]\n\t- Status: draft\n\t- Published: [[Dec 2nd, 2026]]\n",
	})
	h.a.clock = func() time.Time { return time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local) }
	h.tt.SetSize(1300, 760)
	h.tt.Frame()
	return h
}

func (h *harness) openTagTable(tag string) {
	h.t.Helper()
	h.click("Tag " + tag) // the sidebar's row
	h.tt.Frame()
}

// flushAll lets the save delay pass and writes every page.
func (h *harness) flushAll() {
	h.tt.Advance(time.Second)
	for _, p := range h.a.g.byName {
		if p.st != nil {
			p.st.flush()
		}
	}
}

func TestChoiceFieldOffersItsOptionsKeyboardFirst(t *testing.T) {
	h := typedGraph(t)
	h.openTagTable("Blog Post")
	beta := h.fileOf("pages/Beta.md")

	// Alpha's Status: the options hang under the input, all of them.
	h.clickNth("Edit Status", 1) // rows run Gamma, Alpha, Beta: Alpha is "Draft"
	h.tt.Frame()
	h.shown("Draft", "In review", "Published")
	if edit := h.a.supertagEdit; edit == nil || edit.hi != 0 {
		t.Fatal("the option the value is should be the one reached")
	}
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyDown) // round to the first again
	h.key(0, ui.KeyDown)
	h.tt.Frame()
	if h.a.supertagEdit.hi != 1 {
		t.Fatalf("arrows reached %d", h.a.supertagEdit.hi)
	}
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/Alpha.md"); !strings.Contains(got, "\nStatus: In review\n") {
		t.Fatalf("Enter did not take the option reached: %q", got)
	}

	// Typing filters; Enter writes the option's own spelling.
	h.clickNth("Edit Status", 1) // The unsorted list keeps pages alphabetical after edits.
	if edit := h.a.supertagEdit; edit == nil || edit.p != h.a.g.find("Alpha") {
		t.Fatal("expected to reopen Alpha's status")
	}
	h.tt.Frame()
	h.tt.Type("PUB")
	h.tt.Frame()
	if shown := h.a.supertagEdit.shown(); len(shown) != 1 || shown[0] != "Published" { // other rows still show their pills
		t.Fatalf("typing PUB leaves the options %q", shown)
	}
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/Alpha.md"); !strings.Contains(got, "\nStatus: Published\n") {
		t.Fatalf("typed filter: %q", got)
	}
	if h.fileOf("pages/Beta.md") != beta {
		t.Fatal("editing one page's value changed another")
	}
}

func TestCheckboxNumberAndDateFields(t *testing.T) {
	h := typedGraph(t)
	h.openTagTable("Blog Post")

	// A checkbox ticks on a click, and Space unticks it. The first row is
	// Gamma, in the journal, which has no Featured yet: an empty box.
	box, ok := h.tt.AccessByRole(ui.RoleCheckBox, "Edit Featured")
	if !ok || box.Checked {
		t.Fatalf("Gamma's Featured is an unticked box: %+v %v", box, ok)
	}
	if err := h.tt.Click("Edit Featured"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("journals/2026_12_01.md"); !strings.Contains(got, "\t- Featured: Yes\n") {
		t.Fatalf("click: %q", got)
	}
	if box, _ := h.tt.AccessByRole(ui.RoleCheckBox, "Edit Featured"); !box.Checked {
		t.Fatal("the box shows ticked")
	}
	h.key(0, ui.KeySpace)
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("journals/2026_12_01.md"); !strings.Contains(got, "\t- Featured: No\n") {
		t.Fatalf("Space: %q", got)
	}

	// A number accepts only a number.
	h.click("1200")
	h.tt.Type("lots")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if !strings.Contains(h.a.notice, `"lots" is not a value Words takes: it takes a number`) {
		t.Fatalf("notice %q", h.a.notice)
	}
	h.flushAll()
	if !strings.Contains(h.fileOf("pages/Alpha.md"), "\nWords: 1200\n") {
		t.Fatal("a refused number was written")
	}
	h.click("1200")
	h.tt.Type("1500")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.flushAll()
	if !strings.Contains(h.fileOf("pages/Alpha.md"), "\nWords: 1500\n") {
		t.Fatal("a number was not written")
	}

	// A date opens the calendar; a day writes a link to its journal.
	h.click("Dec 2, 2026") // shown as its day, without brackets
	h.tt.Frame()
	if !h.a.calOpen || h.a.calPick == nil || h.a.calPick.day != "2026-12-02" {
		t.Fatalf("the calendar did not open on the value's day: %+v", h.a.calPick)
	}
	h.click("Day 2026-12-05")
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("journals/2026_12_01.md"); got != "- Gamma #[[Blog Post]]\n\t- Status: draft\n\t- Published: [[Dec 5th, 2026]]\n\t- Featured: No\n" {
		t.Fatalf("date: %q", got)
	}
	if h.a.calOpen || h.a.zoom != nil || !h.a.supertagDetail {
		t.Fatal("picking a date navigated")
	}
}

func TestValuesThatDontFitAreShownAndKept(t *testing.T) {
	h := typedGraph(t)
	beta := h.fileOf("pages/Beta.md")
	h.a.navigate(place{p: h.a.g.find("Beta")})
	h.tt.Frame()
	h.tt.Frame()
	h.shown("in REVIEW", "many", "maybe", "soon")
	for _, why := range []string{
		"Doesn't match Words: it takes a number, such as 3 or 4.5",
		"Doesn't match Featured: it takes Yes or No",
		"Doesn't match Published: it takes a date, such as 2026-12-05 or [[Dec 5th, 2026]]",
	} {
		if _, ok := h.tt.Access(why); !ok {
			t.Errorf("no quiet mark %q", why)
		}
	}
	if _, ok := h.tt.Access("Doesn't match Status: it takes one of: Draft, In review, Published"); ok {
		t.Error("a choice in another case and with spaces fits")
	}
	h.openTagTable("Blog Post")
	h.shown("soon") // on its card's one-line foot; the rest in the list
	h.a.setTagView("Blog Post", tableView{})
	h.tt.Frame()
	h.shown("many", "maybe", "soon")
	h.flushAll()
	if h.fileOf("pages/Beta.md") != beta {
		t.Fatal("showing values that don't fit changed the file")
	}
}

func TestConfigureSupertagSetsTypesAndOptions(t *testing.T) {
	h := typedGraph(t)
	h.a.navigate(place{p: h.a.g.find("Blog Post")})
	h.tt.Frame()
	h.click("More")
	h.click("Configure supertag")
	h.tt.Advance(time.Second)
	h.shown("Field and type", "Single select", "Date", "Number", "Checkbox", "Draft", "In review", "Published", "Add option")

	h.click("Type of Words")
	h.chooseMenu("Text")
	h.click("Type of Status")
	h.chooseMenu("Text")
	h.flushAll()
	if got := h.fileOf("pages/Blog Post.md"); strings.Contains(got, "type: number") || strings.Contains(got, "type: choice") ||
		!strings.Contains(got, "options: Draft, In review, Published") {
		t.Fatalf("text: %q", got)
	}
	h.click("Type of Status")
	h.chooseMenu("Single select")
	h.click("Add option")
	h.tt.Type("Archived")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/Blog Post.md"); !strings.Contains(got, "\t- Status: Draft\n\t\t- options: Draft, In review, Published, Archived\n\t\t- type: choice\n") {
		t.Fatalf("add option: %q", got)
	}
	if err := h.tt.Click("Remove option In review"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	h.click("Add option")
	h.tt.Type("A, B")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if !strings.Contains(h.a.notice, "comma") {
		t.Fatalf("notice %q", h.a.notice)
	}
	h.flushAll()
	if got := h.fileOf("pages/Blog Post.md"); !strings.Contains(got, "options: Draft, Published, Archived\n") {
		t.Fatalf("remove option: %q", got)
	}
	// Removing the default's option takes the default too.
	if err := h.tt.Click("Remove option Draft"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/Blog Post.md"); !strings.Contains(got, "\t- Status:\n") || !strings.Contains(got, "options: Published, Archived\n") {
		t.Fatalf("remove the default's option: %q", got)
	}
	// Beta's "in REVIEW" no longer fits; it is kept as written.
	if !strings.Contains(h.fileOf("pages/Beta.md"), "Status:  in REVIEW \n") {
		t.Fatal("removing an option changed a note")
	}
}

func TestRenamingAnOptionOffersToUpdateTheNotes(t *testing.T) {
	h := typedGraph(t)
	h.a.navigate(place{p: h.a.g.find("Blog Post")})
	h.tt.Frame()
	h.click("More")
	h.click("Configure supertag")
	h.tt.Advance(time.Second)

	// Only the option: the notes keep "Draft", now not matching.
	h.click("Option Draft")
	h.tt.Type("Drafting")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.shown(`2 notes have Status "Draft". Change them to "Drafting" too? Each file is kept in grove/bak first.`)
	h.click("Rename only the option")
	h.tt.Frame()
	h.flushAll()
	if !strings.Contains(h.fileOf("pages/Blog Post.md"), "\t- Status: Drafting\n\t\t- type: choice\n\t\t- options: Drafting, In review, Published") ||
		!strings.Contains(h.fileOf("pages/Alpha.md"), "Status: Draft\n") {
		t.Fatal("renaming only the option")
	}
	// Back to Draft: no note says Drafting, so nothing asks.
	h.click("Option Drafting")
	h.tt.Type("Draft")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.flushAll()
	if h.a.optionRename != nil || !strings.Contains(h.fileOf("pages/Blog Post.md"), "options: Draft, In review") {
		t.Fatal("a rename no note uses should just happen")
	}

	// And the notes, each kept in grove/bak first.
	alpha, journal := h.fileOf("pages/Alpha.md"), h.fileOf("journals/2026_12_01.md")
	h.click("Option Draft")
	h.tt.Type("Drafting")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.click("Update 2 notes")
	h.tt.Frame()
	if !strings.Contains(h.a.notice, `Renamed "Draft" to "Drafting" in the definition (its default too) and 2 notes.`) {
		t.Fatalf("notice %q", h.a.notice)
	}
	if got := h.fileOf("pages/Alpha.md"); got != strings.Replace(alpha, "Status: Draft", "Status: Drafting", 1) {
		t.Fatalf("Alpha %q", got)
	}
	if got := h.fileOf("journals/2026_12_01.md"); got != strings.Replace(journal, "Status: draft", "Status: Drafting", 1) {
		t.Fatalf("journal %q", got)
	}
	var kept []string
	filepath.Walk(filepath.Join(h.a.dir, "grove", "bak"), func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			data, _ := os.ReadFile(p)
			kept = append(kept, string(data))
		}
		return nil
	})
	if !contains(kept, alpha) || !contains(kept, journal) {
		t.Fatalf("no backups of the notes as they were: %d files", len(kept))
	}
	// What the app shows is what the files hold.
	if v := h.a.fieldValue(h.a.g.find("Alpha").doc.Pre(), "Status"); v != "Drafting" {
		t.Fatalf("the app shows %q", v)
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func TestQueryMatchesAChoiceWhateverItsCase(t *testing.T) {
	h := typedGraph(t)
	h.a.navigate(place{p: h.a.g.find("Blog Post")})
	h.tt.Frame()
	q := h.a.querySupertags(supertagQuery{tag: "Blog Post", field: "Status", value: "DRAFT", valid: true})
	var names []string
	for _, e := range q {
		names = append(names, e.p.name)
	}
	if len(names) != 2 || !contains(names, "Alpha") || !contains(names, "Dec 1st, 2026") {
		t.Fatalf("Status = DRAFT matched %q", names)
	}
	q = h.a.querySupertags(supertagQuery{tag: "Blog Post", field: "Published", value: "2026-12-02", valid: true})
	if len(q) != 1 {
		t.Fatalf("a date query matches the day however it is written: %d", len(q))
	}
}

// TestRenderFieldTypes writes the choice editor and the configure screen,
// light and dark, to $GROVE_RENDER_DIR (nothing without it).
func TestRenderFieldTypes(t *testing.T) {
	if os.Getenv("GROVE_RENDER_DIR") == "" {
		t.Skip("GROVE_RENDER_DIR not set")
	}
	for _, dark := range []bool{false, true} {
		suffix := pick(dark, "-dark", "-light")
		h := typedGraph(t)
		h.tt.SetDark(dark)
		h.tt.SetTitleBar(lightsBar)
		h.openTagTable("Blog Post")
		h.clickNth("Edit Status", 1)
		h.tt.Frame()
		h.key(0, ui.KeyDown)
		h.tt.Frame()
		renderTo(t, h, "field-choice-editor"+suffix+".png")
		h.key(0, ui.KeyEscape)
		h.tt.Frame()
		h.a.navigate(place{p: h.a.g.find("Blog Post")})
		h.tt.Frame()
		h.click("More")
		h.click("Configure supertag")
		h.tt.Advance(time.Second)
		renderTo(t, h, "field-configure"+suffix+".png")
	}
}
