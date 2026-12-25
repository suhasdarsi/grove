package main

import (
	"regexp"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

const (
	pressDef  = "- Supertag fields\n  supertag-template:: true\n\t- Press:\n\t\t- type: reference\n\t\t- from: Maker\n\t- Status:\n"
	makerDef  = "- Supertag fields\n  supertag-template:: true\n\t- Town: Leeds\n"
	kettle    = "- Blue Kettle #Maker\n  - Town: Hull\n"
	unfilled  = kettle + "- Dune #Book\n  - Press:\n  - Status: read\n"
	blockLink = `\(\(([0-9a-f-]{36})\)\)`
)

func makerGraph(t *testing.T, notes string, more ...map[string]string) *harness {
	t.Helper()
	files := map[string]string{
		"pages/Notes.md": notes,
		"pages/Book.md":  pressDef,
		"pages/Maker.md": makerDef,
		"pages/Ace.md":   "#Maker\nTown: York\n\n- x\n",
		"pages/Loose.md": "- not a maker\n",
	}
	for _, m := range more {
		for k, v := range m {
			files[k] = v
		}
	}
	h := open(t, "pages/Notes.md", files)
	h.tt.Frame()
	return h
}

// The places a reference field is filled in: how each is shown, and what
// is clicked there to edit an empty Press.
var pressPlaces = []struct {
	name, notes, click string
	show               func(*harness)
}{
	{"page header", "#Book\nPress:\nStatus: read\n\n- Blue Kettle #Maker\n  - Town: Hull\n", "Empty", nil},
	{"table cell", unfilled, "Edit Press", func(h *harness) { h.a.navigate(h.a.supertagPlace("Book")) }},
	{"query cell", "- #Book | Status = read\n" + unfilled, "Press of Dune", nil},
	{"block row", unfilled, "Empty", nil},
	{"virtual row", kettle + "- Dune #Book\n  - Status: read\n", "Set Press", nil},
	{"zoomed block", unfilled, "Empty", func(h *harness) { h.a.zoomTo(h.a.shown.doc.Blocks[1]) }},
}

// editPress shows a place and opens Press's editor there.
func (h *harness) editPress(show func(*harness), click string) {
	h.t.Helper()
	if show != nil {
		show(h)
		h.tt.Frame()
		h.tt.Frame()
	}
	h.unfold()
	h.click(click)
	h.tt.Frame()
	h.tt.Frame()
	if e := h.a.supertagEdit; e == nil || e.field != "Press" {
		editing := ""
		if h.a.editing != nil {
			editing = h.a.editing.Content
		}
		h.t.Fatalf("not editing Press: edit %+v block %q ref %q", h.a.supertagEdit, editing, h.a.refType(h.a.fieldDefOf("Book", "Press")))
	}
}

// offered are the names the list under the field offers.
func (h *harness) offered() []string {
	if h.a.ac == nil {
		return nil
	}
	out := []string{}
	for _, it := range h.a.ac.items {
		out = append(out, pick(it.create, "+", "")+it.name)
	}
	return out
}

func (h *harness) offers(want ...string) {
	h.t.Helper()
	if got := strings.Join(h.offered(), ", "); got != strings.Join(want, ", ") {
		h.t.Fatalf("offered %q, want %q", got, strings.Join(want, ", "))
	}
}

func (h *harness) commit() {
	h.t.Helper()
	h.tt.Frame()
	h.tt.Frame()
	h.flushAll()
}

// Everywhere a field is filled, a reference offers only its type's pages
// and blocks. A page is written as a link, a block as a reference to it,
// which gets an id. It is one step of undo.
func TestAReferenceFieldOffersItsType(t *testing.T) {
	for _, place := range pressPlaces {
		t.Run(place.name, func(t *testing.T) {
			phones(t, func(t *testing.T, size func(*harness)) {
				// A page, with the keys.
				h := makerGraph(t, place.notes)
				size(h)
				if place.name == "query cell" && h.a.phone {
					t.Skip("a query shows no field cells at a phone's width")
				}
				h.editPress(place.show, place.click)
				h.offers("Ace", "Blue Kettle")
				h.shown("Blue Kettle")
				h.typeEach("ac")
				h.offers("Ace", "+ac")
				h.key(0, ui.KeyEnter)
				h.commit()
				got := h.fileOf("pages/Notes.md")
				if !strings.Contains(got, "Press: [[Ace]]\n") {
					t.Fatalf("%q", got)
				}
				h.a.undoStep()
				h.commit()
				h.wantFileOf("pages/Notes.md", place.notes)

				// A block, with a click.
				h = makerGraph(t, place.notes)
				size(h)
				h.editPress(place.show, place.click)
				h.typeEach("kett")
				h.clickPick("Blue Kettle")
				h.commit()
				got = h.fileOf("pages/Notes.md")
				id := regexp.MustCompile(`Press: ` + blockLink).FindStringSubmatch(got)
				if id == nil {
					t.Fatalf("no reference: %q", got)
				}
				if !strings.Contains(got, "- Blue Kettle #Maker\n  id:: "+id[1]+"\n  - Town: Hull\n") {
					t.Fatalf("the block has no id: %q", got)
				}
				if h.a.supertagEdit != nil {
					t.Fatal("still editing after a pick")
				}
			})
		})
	}
}

// clickPick clicks a row of the list.
func (h *harness) clickPick(name string) {
	h.t.Helper()
	h.tt.Advance(popMotion.Duration)
	box, ok := h.tt.Find("Suggestions")
	if !ok {
		h.t.Fatalf("no list: %q", h.tt.Texts())
	}
	for i, it := range h.a.ac.items {
		if it.name == name {
			h.tt.ClickAt(box.X+60, box.Y+acPadding+float32(i*acRowH)+acRowH/2)
			h.tt.Frame()
			return
		}
	}
	h.t.Fatalf("%q is not offered: %q", name, h.offered())
}

// Making a new one from the typed name is one action: the page is made as
// New makes it, with its type's fields, and fills the field.
func TestAReferenceFieldMakesANewOne(t *testing.T) {
	for _, place := range pressPlaces {
		t.Run(place.name, func(t *testing.T) {
			h := makerGraph(t, place.notes)
			h.editPress(place.show, place.click)
			h.typeEach("Tor")
			h.offers("+Tor")
			h.key(0, ui.KeyDown) // a new one is made only when chosen
			h.key(0, ui.KeyEnter)
			h.commit()
			if got := h.fileOf("pages/Notes.md"); !strings.Contains(got, "Press: [[Tor]]\n") {
				t.Fatalf("%q", got)
			}
			made := h.fileOf("pages/Tor.md")
			if !strings.HasPrefix(made, "#Maker\n") || !strings.Contains(made, "Town: Leeds\n") {
				t.Fatalf("the new page is %q", made)
			}
		})
	}
}

// The list guides only: Escape keeps what was typed as text, and a name a
// page already has is not offered as a new one.
func TestAReferenceFieldTakesAnyText(t *testing.T) {
	h := makerGraph(t, unfilled)
	h.editPress(nil, "Empty")
	h.typeEach("Loose")
	h.offers()
	h.key(0, ui.KeyEnter)
	h.commit()
	want := strings.Replace(unfilled, "Press:", "Press: Loose", 1)
	h.wantFileOf("pages/Notes.md", want)

	h = makerGraph(t, unfilled)
	h.editPress(nil, "Empty")
	h.typeEach("Tor")
	h.key(0, ui.KeyEscape)
	h.key(0, ui.KeyEnter)
	h.commit()
	h.wantFileOf("pages/Notes.md", strings.Replace(unfilled, "Press:", "Press: Tor", 1))
	if h.a.g.find("Tor") != nil {
		t.Fatal("made a page")
	}
}

// What a file already holds shows and stays, whatever its type: another
// type's page, plain text, a link to no page. Opening the field and
// leaving it changes nothing.
func TestAReferenceFieldKeepsWhatIsWritten(t *testing.T) {
	for _, value := range []string{"[[Loose]]", "somewhere else", "[[Nowhere]]", "((00000000-0000-0000-0000-000000000000))", "[[Ace]], [[Loose]]"} {
		notes := "- Dune #Book\n  - Press: " + value + "\n  - Status: read\n"
		h := makerGraph(t, notes)
		h.tt.SetSize(1280, 800) // room in the cell beside two links
		h.a.navigate(h.a.supertagPlace("Book"))
		h.tt.Frame()
		h.tt.Frame()
		box, ok := h.tt.Find("Edit Press") // beside the value, not on its link
		if !ok {
			t.Fatalf("%s: no cell", value)
		}
		h.tt.ClickAt(box.X+box.W-6, box.Y+box.H/2)
		h.tt.Frame()
		h.tt.Frame()
		if h.a.supertagEdit == nil {
			t.Fatalf("%s: not editing", value)
		}
		h.key(0, ui.KeyEnter)
		h.commit()
		if e := h.a.supertagEdit; e != nil {
			t.Fatalf("%s: still editing", value)
		}
		h.wantFileOf("pages/Notes.md", notes)
	}
}

// On the field's line in the outline the list comes with what is typed.
// Enter takes the chosen thing; a new one is taken only when chosen, so
// Enter after other text is still a new line.
func TestAReferenceFieldOnItsOutlineLine(t *testing.T) {
	const line = kettle + "- Dune #Book\n  - Press: \n  - Status: read\n"
	for _, zoomed := range []bool{false, true} {
		phones(t, func(t *testing.T, size func(*harness)) {
			start := func() *harness {
				h := makerGraph(t, line)
				size(h)
				if zoomed {
					h.a.zoomTo(h.a.shown.doc.Blocks[1])
					h.tt.Frame()
					h.tt.Frame()
				}
				h.editAt("Press: ", 7)
				return h
			}
			h := start()
			h.offers()
			h.typeEach("kett")
			h.offers("Blue Kettle", "+kett")
			h.key(0, ui.KeyEnter)
			h.commit()
			got := h.fileOf("pages/Notes.md")
			if id := regexp.MustCompile(`Press: ` + blockLink).FindStringSubmatch(got); id == nil || !strings.Contains(got, "id:: "+id[1]) {
				t.Fatalf("%q", got)
			}
			h.a.undoStep()
			h.commit()
			if got := h.fileOf("pages/Notes.md"); !strings.Contains(got, "Press: kett\n") {
				t.Fatalf("after undo: %q", got)
			}

			h = start()
			h.typeEach("Tor")
			h.offers("+Tor")
			h.key(0, ui.KeyDown)
			h.key(0, ui.KeyEnter)
			h.commit()
			if got := h.fileOf("pages/Notes.md"); !strings.Contains(got, "Press: [[Tor]]\n") {
				t.Fatalf("%q", got)
			}
			if made := h.fileOf("pages/Tor.md"); !strings.HasPrefix(made, "#Maker\n") || !strings.Contains(made, "Town: Leeds\n") {
				t.Fatalf("the new page is %q", made)
			}

			h = start()
			h.typeEach("Tor")
			h.key(0, ui.KeyEnter)
			h.commit()
			if got := h.fileOf("pages/Notes.md"); !strings.Contains(got, "Press: Tor\n") || h.a.g.find("Tor") != nil {
				t.Fatalf("%q", got)
			}
		})
	}
}

// The type a field takes is chosen in the type menu: two lines in the
// definition, one step of undo.
func TestChoosingAReferenceFieldsType(t *testing.T) {
	const plain = "- Supertag fields\n  supertag-template:: true\n\t- Press:\n\t- Status:\n"
	h := makerGraph(t, unfilled, map[string]string{"pages/Book.md": plain})
	h.a.navigate(h.a.supertagPlace("Book"))
	h.tt.Frame()
	h.tt.Frame()
	h.unfold()
	h.click("Property Press")
	if err := h.tt.ChooseMenuItem("Property type", "From type", "Maker"); err != nil {
		t.Fatalf("%v: %v", err, h.tt.Menu())
	}
	h.commit()
	h.wantFileOf("pages/Book.md", strings.Replace(plain, "\t- Press:\n", "\t- Press:\n\t\t- type: reference\n\t\t- from: Maker\n", 1))
	h.shown("Property Press")
	h.a.undoStep()
	h.commit()
	h.wantFileOf("pages/Book.md", plain)
}

// Renaming the type renames it in the definition; deleting it leaves the
// field a text field, and its values.
func TestRenamingAndDeletingAReferenceFieldsType(t *testing.T) {
	notes := "- Dune #Book\n  - Press: [[Ace]]\n  - Status: read\n"
	for _, old := range []bool{false, true} {
		def := pressDef
		if old {
			def = strings.Replace(pressDef, "type: reference\n\t\t- from: Maker", "type: relation\n\t\t- relation-tag: Maker", 1)
		}
		h := makerGraph(t, notes, map[string]string{"pages/Book.md": def})
		press := func() core.Field { return h.a.tagDefs("Book")[0] }
		if got := h.a.refType(press()); got != "Maker" {
			t.Fatalf("takes %q", got)
		}
		h.wantFileOf("pages/Book.md", def) // read as it is written
		if !h.a.renamePage(h.a.g.find("Maker"), "Press house") {
			t.Fatal(h.a.notice)
		}
		h.commit()
		renamed := strings.Replace(def, ": Maker\n", ": Press house\n", 1)
		h.wantFileOf("pages/Book.md", renamed)
		if got := h.a.refType(press()); got != "Press house" {
			t.Fatalf("takes %q after the rename", got)
		}

		h.a.deletePage(h.a.g.find("Press house"))
		h.commit()
		h.wantFileOf("pages/Book.md", renamed)
		h.wantFileOf("pages/Notes.md", notes)
		if got := h.a.refType(press()); got != "" {
			t.Fatalf("still takes %q", got)
		}
		h.a.navigate(h.a.supertagPlace("Book"))
		h.tt.Frame()
		h.tt.Frame()
		h.shown("Ace")
		box, ok := h.tt.Find("Edit Press")
		if !ok {
			t.Fatalf("no cell: %q", h.tt.Texts())
		}
		h.tt.ClickAt(box.X+box.W-6, box.Y+box.H/2)
		h.tt.Frame()
		h.tt.Frame()
		if e := h.a.supertagEdit; e == nil || e.text != "[[Ace]]" || h.a.ac != nil {
			t.Fatalf("not a text field: %+v", e)
		}
		h.typeEach("Mill") // as any text field: the value was selected
		h.offers()
		h.key(0, ui.KeyEnter)
		h.commit()
		h.wantFileOf("pages/Notes.md", strings.Replace(notes, "[[Ace]]", "Mill", 1))
	}
}

// Sorting, filtering and grouping go by the name a value links to.
func TestReferenceValuesSortFilterAndGroupByName(t *testing.T) {
	const id = "11111111-1111-1111-1111-111111111111"
	notes := "- Zinc #Maker\n  id:: " + id + "\n" +
		"- Dune #Book\n  - Press: ((" + id + "))\n" +
		"- Ubik #Book\n  - Press: [[Ace]]\n" +
		"- Emma #Book\n  - Press: Mill\n"
	h := makerGraph(t, notes)
	h.a.navigate(h.a.supertagPlace("Book"))
	h.tt.Frame()
	h.tt.Frame()
	h.click("Property Press")
	h.chooseMenu("Sort ascending")
	h.tt.Frame()
	order := func() string {
		var out []string
		for _, text := range h.tt.Texts() {
			if text == "Dune" || text == "Ubik" || text == "Emma" {
				out = append(out, text)
			}
		}
		return strings.Join(out, " ")
	}
	if got := order(); got != "Ubik Emma Dune" { // Ace, Mill, Zinc
		t.Fatalf("sorted %q: %q", got, h.tt.Texts())
	}
	h.click("Group by")
	h.chooseMenu("Press")
	for _, group := range []string{"Ace, 1", "Mill, 1", "Zinc, 1"} {
		if _, ok := h.tt.Access(group); !ok {
			t.Fatalf("no group %q: %q", group, h.tt.Texts())
		}
	}
	h.click("Filter")
	h.tt.Frame()
	h.tt.Type("zinc") // in no title, only in the linked block's name
	h.tt.Frame()
	h.tt.Frame()
	if got := order(); got != "Dune" {
		t.Fatalf("filtered %q: %q", got, h.tt.Texts())
	}
	h.wantFileOf("pages/Notes.md", notes)
}

// A query's condition matches a reference by the linked name.
func TestAQueryMatchesAReferenceByName(t *testing.T) {
	const id = "11111111-1111-1111-1111-111111111111"
	notes := "- #Book | Press = \"Blue Kettle\"\n- Blue Kettle #Maker\n  id:: " + id + "\n  - Town: Hull\n" +
		"- Dune #Book\n  - Press: ((" + id + "))\n  - Status: read\n" +
		"- Ubik #Book\n  - Press: [[Ace]]\n  - Status: read\n"
	h := makerGraph(t, notes)
	h.shown("Status of Dune")
	h.notShown("Status of Ubik")
}

// With [[, (( or @ open and nothing of the type matching, the usual list
// is there: Enter and Tab link as on any line, and never split it.
func TestAReferenceFieldsLineLinksAsAnyLine(t *testing.T) {
	const id = "22222222-2222-2222-2222-222222222222"
	const line = kettle + "- Plain block\n  id:: " + id + "\n- Dune #Book\n  - Press: \n  - Status: read\n"
	cases := []struct{ typed, want string }{
		{"[[Loose", "[[Loose]]"}, {"[[Newname", "[[Newname]]"}, {"[[Plain", "[[Plain]]"},
		{"((Plain", "((" + id + "))"},
		{"@Loose", "[[Loose]]"}, {"@Newname", "@Newname"}, {"@Plain", "@Plain"},
		{"see [[Loose", "see [[Loose]]"},
		// (( finds blocks: with none of the name, it is as on any line,
		// where Enter is the line's.
		{"((Loose", "((Loose))"}, {"((Newname", "((Newname))"},
		// Of the type: the type's list, the first chosen.
		{"[[", "[[Ace]]"}, {"[[Ac", "[[Ace]]"}, {"@Ac", "[[Ace]]"},
	}
	for _, key := range []ui.Key{ui.KeyEnter, ui.KeyTab} {
		for _, tc := range cases {
			h := makerGraph(t, line)
			h.editAt("Press: ", 7)
			h.typeEach(tc.typed)
			h.key(0, key)
			h.commit()
			want := strings.Replace(line, "Press: ", "Press: "+tc.want, 1)
			if key == ui.KeyEnter && (tc.typed == "((Loose" || tc.typed == "((Newname") {
				want = strings.Replace(line, "Press: ", "Press: "+tc.typed+"\n  - ))", 1)
			}
			got := h.fileOf("pages/Notes.md")
			if tc.typed == tc.want { // @ lists nothing for it: Enter is the line's, after the text
				got = strings.Replace(got, tc.want+"\n  - \n", tc.want+"\n", 1)
			}
			if got != want {
				t.Fatalf("%v after %q: %q, want %q", key, tc.typed, got, want)
			}
		}
	}
	// In the field's editor too: (( finds any block, and makes no page.
	h := makerGraph(t, line)
	h.editPress(nil, "Empty")
	h.typeEach("((Plain")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.key(0, ui.KeyEnter)
	h.commit()
	h.wantFileOf("pages/Notes.md", strings.Replace(line, "Press: ", "Press: (("+id+"))", 1))
	if h.a.g.find("Plain") != nil {
		t.Fatal("made a page")
	}
}

// / and # on the line open their own lists.
func TestAReferenceFieldsLineHasTheSlashAndTagLists(t *testing.T) {
	for typed, kind := range map[string]tokKind{"/": tokSlash, "#": tokTag, "x /to": tokSlash, "x #Ma": tokTag} {
		h := makerGraph(t, kettle+"- Dune #Book\n  - Press: \n  - Status: read\n")
		h.editAt("Press: ", 7)
		h.typeEach(typed)
		if h.a.ac == nil || h.a.ac.kind != kind {
			t.Fatalf("%q: %+v", typed, h.a.ac)
		}
	}
}

// A pick replaces the link being edited, and no other.
func TestAPickReplacesOneLinkOfSeveral(t *testing.T) {
	const two = "- Dune #Book\n  - Press: [[Ace]], [[Loose]]\n  - Status: read\n"
	notes := kettle + two
	line := "Press: [[Ace]], [[Loose]]"
	for _, tc := range []struct {
		caret, erased int // where on the line, and what is deleted there
		typed, want   string
	}{
		{len("Press: [[Ace"), 3, "Blue", `((ID)), [[Loose]]`},          // in the first
		{len("Press: [[Ace]], [[Loose"), 5, "Blue", `[[Ace]], ((ID))`}, // in the second
		{len(line), 0, ", Ac", `[[Ace]], [[Loose]], [[Ace]]`},          // a third
		{len(line), 0, ", [[", `[[Ace]], [[Loose]], [[Ace]]`},
	} {
		h := makerGraph(t, notes)
		h.editAt(line, tc.caret)
		for range tc.erased {
			h.key(0, ui.KeyBackspace)
		}
		h.typeEach(tc.typed)
		h.key(0, ui.KeyEnter)
		h.commit()
		got := h.fileOf("pages/Notes.md")
		if id := regexp.MustCompile(blockLink).FindStringSubmatch(got); id != nil {
			got = strings.Replace(strings.Replace(got, "  id:: "+id[1]+"\n", "", 1), id[1], "ID", 1)
		}
		if want := strings.Replace(notes, "[[Ace]], [[Loose]]", tc.want, 1); got != want {
			t.Fatalf("%q at %d: %q, want %q", tc.typed, tc.caret, got, want)
		}
	}

	// The editor, opened on both with everything selected, offers nothing
	// to replace them with; with the caret in one, that one is replaced.
	h := makerGraph(t, notes)
	h.tt.SetSize(1280, 800) // room in the cell beside two links
	h.a.navigate(h.a.supertagPlace("Book"))
	h.tt.Frame()
	h.tt.Frame()
	box, ok := h.tt.Find("Edit Press")
	if !ok {
		t.Fatalf("no cell: %q", h.tt.Texts())
	}
	h.tt.ClickAt(box.X+box.W-6, box.Y+box.H/2)
	h.tt.Frame()
	h.tt.Frame()
	if h.a.supertagEdit == nil || h.a.ac != nil {
		t.Fatalf("edit %+v list %q", h.a.supertagEdit, h.offered())
	}
	h.key(0, ui.KeyLeft) // the caret to the start, then into the first link
	h.key(0, ui.KeyRight)
	h.key(0, ui.KeyRight)
	h.tt.Frame()
	h.offers("Ace", "Blue Kettle")
	h.clickPick("Blue Kettle")
	h.commit()
	if got := h.fileOf("pages/Notes.md"); !regexp.MustCompile(`Press: ` + blockLink + `, \[\[Loose\]\]`).MatchString(got) {
		t.Fatalf("%q", got)
	}
}

// Plain text edited in the field's editor is saved by Enter and Tab, even
// where a thing of the type holds it: one is taken only when chosen.
func TestEditingPlainTextKeepsIt(t *testing.T) {
	notes := kettle + "- Dune #Book\n  - Press: Kettle Ltd\n  - Status: read\n"
	for _, key := range []ui.Key{ui.KeyEnter, ui.KeyTab} {
		for _, typed := range []string{"Kettl", "Tor", "((Red"} {
			h := makerGraph(t, notes)
			h.a.navigate(h.a.supertagPlace("Book"))
			h.tt.Frame()
			h.tt.Frame()
			h.click("Edit Press")
			h.tt.Frame()
			h.tt.Frame()
			h.typeEach(typed) // over the selected value
			h.key(0, key)
			h.commit()
			want := typed
			if typed == "((Red" {
				want = "((Red))"
			}
			h.wantFileOf("pages/Notes.md", strings.Replace(notes, "Kettle Ltd", want, 1))
			if h.a.g.find("Tor") != nil || h.a.g.find("Red") != nil {
				t.Fatal("made a page")
			}
		}
	}
}
