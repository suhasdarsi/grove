package main

import (
	"regexp"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Each editor and list of fields and types, left open over a change to a
// page listed under the references: how it is opened on Notes, how it is
// finished, and what Notes then holds.
var openEditors = []struct {
	name, notes  string
	open, finish func(*harness)
	want         string
}{
	{
		name:  "empty field row",
		notes: kettle + "- Dune #Book\n  - Press: Ace\n",
		open: func(h *harness) {
			h.click("Set Status")
			h.tt.Frame()
			h.typeEach("rea")
		},
		finish: func(h *harness) {
			h.typeEach("d")
			h.key(0, ui.KeyEnter)
		},
		want: kettle + "- Dune #Book\n  - Press: Ace\n  - Status: read\n",
	},
	{
		name:  "from type field",
		notes: kettle + "- Dune #Book\n  - Status: read\n",
		open: func(h *harness) {
			h.editPress(nil, "Set Press")
			h.typeEach("ac")
		},
		finish: func(h *harness) { h.key(0, ui.KeyEnter) },
		want:   kettle + "- Dune #Book\n  - Status: read\n  - Press: [[Ace]]\n",
	},
	{
		name:  "@ list",
		notes: "- Dune\n",
		open: func(h *harness) {
			h.editAt("Dune", 4)
			h.typeEach(" @Ac")
		},
		finish: func(h *harness) { h.key(0, ui.KeyEnter) },
		want:   "- Dune [[Ace]]\n",
	},
	{
		name:  "> list",
		notes: "- Dune #Book\n  - \n",
		open: func(h *harness) {
			h.emptyChild()
			h.typeEach(">Sta")
		},
		finish: func(h *harness) {
			h.key(0, ui.KeyEnter)
			h.tt.Frame()
			h.typeEach("read")
		},
		want: "- Dune #Book\n  - Status: read\n",
	},
	{
		name:  "property editor",
		notes: "- Dune\n  colour:: red\n",
		open:  editColour,
		finish: func(h *harness) {
			h.typeEach("sh")
			h.key(0, ui.KeyEnter)
		},
		want: "- Dune\n  colour:: reddish\n",
	},
}

// editColour opens the editor of the first block's property and types on.
func editColour(h *harness) {
	b := h.a.cur.doc.Blocks[0]
	h.a.editProp(h.a.cur, b, 0, b.Properties[0])
	h.tt.Frame()
	h.tt.Frame()
	h.key(0, ui.KeyRight)
	h.typeEach("di")
}

// An editor or list open while a page listed under the references is
// changed or removed outside goes on writing its own page only.
func TestAnOpenFieldEditorOrListAfterAReferencingPageChanges(t *testing.T) {
	for _, e := range openEditors {
		for change, act := range referrerChanges {
			t.Run(e.name+" "+change, func(t *testing.T) {
				h := makerGraph(t, e.notes, map[string]string{"pages/q.md": "- see [[Notes]]\n"})
				h.tt.Frame()
				e.open(h)
				act(h)
				e.finish(h)
				h.commit()
				h.wantFileOf("pages/Notes.md", e.want)
				h.unchangedReferrer(change)
			})
		}
	}
}

// A block of the reloaded page chosen from an @ list already open is the
// one referred to.
func TestAnAtListOffersTheBlockOfAReloadedPage(t *testing.T) {
	const pot = "- Red Pot #Maker\n"
	h := makerGraph(t, "- Dune\n", map[string]string{"pages/q.md": "- see [[Notes]]\n" + pot})
	h.tt.Frame()
	h.editAt("Dune", 4)
	h.typeEach(" @Red")
	h.syncedIn("pages/q.md", "- see [[Notes]], synced\n"+pot)
	h.scanDisk()
	h.key(0, ui.KeyEnter)
	h.commit()
	m := regexp.MustCompile(`^- Dune ` + blockLink + `\n$`).FindStringSubmatch(h.fileOf("pages/Notes.md"))
	if m == nil {
		t.Fatalf("Notes: %q", h.fileOf("pages/Notes.md"))
	}
	h.wantFileOf("pages/q.md", "- see [[Notes]], synced\n"+pot+"  id:: "+m[1]+"\n")
}

// Two blocks of one first line: the one chosen in an open list is the one
// linked after its page is read again; when it cannot be told for certain,
// nothing is chosen and Enter neither links nor splits the line.
func TestAnOpenListKeepsToTheBlockChosen(t *testing.T) {
	const pot, id = "- Red Pot #Maker\n", "6566b2a0-0000-4000-8000-0000000000"
	withID := func(n string) string { return pot + "  id:: " + id + n + "\n" }
	const head = "- see [[Notes]]\n"
	cases := []struct {
		name      string
		q, r      string // before
		synced    string // the page written over, q or r
		now       string
		want      string // the block chosen, linked: "" nothing
		page      string // the page that block is on
		unchanged bool
	}{
		{name: "second of two", q: head + pot + pot, synced: "q", now: head + pot + pot, want: "second", page: "q"},
		{name: "another page", q: head + pot, r: pot, synced: "r", now: pot + "- more\n", want: "first", page: "r"},
		{name: "unread page", q: head + pot, r: pot, synced: "q", now: head + pot + "- more\n", want: "first", page: "r"},
		{name: "by id", q: head + withID("aa") + withID("bb"), synced: "q", now: head + withID("bb") + withID("aa"), want: id + "bb", page: "q"},
		{name: "one of the two gone", q: head + pot + pot, synced: "q", now: head + pot},
		{name: "a third", q: head + pot + pot, synced: "q", now: head + pot + pot + pot},
		{name: "all gone", q: head + pot + pot, synced: "q", now: head},
		{name: "its id gone", q: head + withID("aa") + withID("bb"), synced: "q", now: head + withID("aa")},
	}
	for _, list := range []string{"@", "(("} {
		for _, c := range cases {
			t.Run(list+" "+c.name, func(t *testing.T) {
				more := map[string]string{"pages/q.md": c.q}
				if c.r != "" {
					more["pages/r.md"] = c.r
				}
				h := makerGraph(t, "- Dune\n", more)
				h.tt.Frame()
				h.editAt("Dune", 4)
				h.typeEach(" " + list + "Red")
				h.key(0, ui.KeyDown) // the second
				h.tt.Frame()
				h.syncedIn("pages/"+c.synced+".md", c.now)
				h.scanDisk()
				h.tt.Frame()
				h.key(0, ui.KeyEnter)
				h.commit()
				notes := h.fileOf("pages/Notes.md")
				if c.want == "" {
					typed := "- Dune " + list + "Red" + pick(list == "((", "))", "") + "\n"
					if notes != typed {
						t.Fatalf("Notes: %q, want %q", notes, typed)
					}
					h.wantFileOf("pages/q.md", c.now)
					return
				}
				m := regexp.MustCompile(`^- Dune ` + blockLink + `\n$`).FindStringSubmatch(notes)
				if m == nil {
					t.Fatalf("Notes: %q", notes)
				}
				other := pick(c.page == "q", "r", "q")
				wrote := h.fileOf("pages/" + c.page + ".md")
				switch c.want {
				case "second":
					if wrote != c.now+"  id:: "+m[1]+"\n" {
						t.Fatalf("q: %q", wrote)
					}
				case "first":
					if !strings.Contains(wrote, pot+"  id:: "+m[1]+"\n") {
						t.Fatalf("%s: %q", c.page, wrote)
					}
				default:
					if m[1] != c.want {
						t.Fatalf("linked %s, want %s", m[1], c.want)
					}
				}
				if c.r != "" && strings.Contains(h.fileOf("pages/"+other+".md"), "id::") {
					t.Fatalf("%s: %q", other, h.fileOf("pages/"+other+".md"))
				}
			})
		}
	}
}

// Reading a page again gives the keys back only to an editor that had
// them: a table's New title left open stays as typed.
func TestAReloadLeavesTheKeysOnTheChosenBlock(t *testing.T) {
	h := open(t, "pages/Book.md", map[string]string{
		"pages/Book.md": pressDef,
		"pages/p.md":    "- one\n- two\n",
		"pages/r.md":    "- x\n",
		"pages/t.md":    "- Dune #Book\n",
	})
	h.openTagTable("Book")
	h.sideEntry("p")
	h.click("New")
	h.tt.Frame()
	h.tt.Type("Title")
	h.tt.Frame()
	h.click("one")
	h.tt.Frame()
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	h.syncedIn("pages/r.md", "- x, synced\n")
	h.scanDisk()
	h.tt.Frame()
	h.key(0, ui.KeyBackspace)
	h.tt.Frame()
	if e := h.a.supertagEdit; e == nil || e.text != "Title" {
		t.Fatalf("title %+v", e)
	}
	h.a.flushNow()
	h.wantFileOf("pages/p.md", "- two\n")
}

// The caret and the selection of a field or property being typed stay
// where they were when another page is read again.
func TestAnEditorKeepsItsSelectionOverAReload(t *testing.T) {
	const status, colour = "- Dune #Book\n  - Status: hello\n", "- Dune\n  colour:: hello\n"
	editors := []struct {
		name, notes string
		open        func(*harness)
		want        func(typed string) string
	}{
		{"field", status, func(h *harness) {
			h.openTagTable("Book")
			h.tt.Frame()
			h.click("hello")
			h.tt.Frame()
			h.tt.Frame()
			if h.a.supertagEdit == nil {
				h.t.Fatal("no field editor")
			}
		}, func(v string) string { return "- Dune #Book\n  - Status: " + v + "\n" }},
		{"property", colour, func(h *harness) {
			b := h.a.cur.doc.Blocks[0]
			h.a.editProp(h.a.cur, b, 0, b.Properties[0])
			h.tt.Frame()
			h.tt.Frame()
			h.key(ui.Cmd, ui.KeyA)
		}, func(v string) string { return "- Dune\n  colour:: " + v + "\n" }},
	}
	selections := []struct {
		name   string
		choose func(*harness)
		typed  string
	}{
		{"all", func(*harness) {}, "bye"},
		{"caret", func(h *harness) {
			h.key(0, ui.KeyRight)
			h.key(0, ui.KeyLeft)
			h.key(0, ui.KeyLeft)
		}, "helbyelo"},
		{"part", func(h *harness) {
			h.key(0, ui.KeyRight)
			h.key(ui.Shift, ui.KeyLeft)
			h.key(ui.Shift, ui.KeyLeft)
		}, "helbye"},
	}
	for _, e := range editors {
		for _, s := range selections {
			t.Run(e.name+" "+s.name, func(t *testing.T) {
				h := makerGraph(t, e.notes, map[string]string{"pages/q.md": "- see [[Notes]]\n"})
				h.tt.Frame()
				e.open(h)
				s.choose(h)
				h.tt.Frame()
				h.syncedIn("pages/q.md", "- see [[Notes]], synced\n")
				h.scanDisk()
				h.typeEach("bye")
				h.key(0, ui.KeyEnter)
				h.commit()
				h.wantFileOf("pages/Notes.md", e.want(s.typed))
			})
		}
	}
}
