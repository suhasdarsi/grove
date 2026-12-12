package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Review of sorting and grouping (S1, S2, S4, S5, S7, S9) and of field
// types (T3): each test reproduces the finding.

// reviewGraph is a #T with the given definition rows and journal.
func reviewGraph(t *testing.T, defRows, journal string, extra map[string]string) *harness {
	files := map[string]string{
		"pages/T.md":             "- Supertag fields\n  supertag-template:: true\n" + defRows,
		"journals/2026_12_01.md": journal,
	}
	for k, v := range extra {
		files[k] = v
	}
	h := open(t, "journals/2026_12_01.md", files)
	h.a.clock = func() time.Time { return time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local) }
	h.a.settingsFile = filepath.Join(t.TempDir(), "settings.json")
	h.tt.SetSize(1300, 900)
	h.tt.Frame()
	return h
}

func (h *harness) arrangedT(v tableView) (string, string) {
	rows, groups := h.a.arrange("T", h.a.g.taggedBlocks("T"), v)
	var names, heads []string
	for _, r := range rows {
		names = append(names, strings.Fields(r.b.Content)[0])
	}
	for _, g := range groups {
		heads = append(heads, g.label+" "+itoa(g.count))
	}
	return strings.Join(names, " "), strings.Join(heads, ", ")
}

// S1: fields named Title and Page are columns of their own.
func TestFieldsNamedTitleAndPageAreTheirOwnColumns(t *testing.T) {
	listByDefault(t) // a test of the list
	h := reviewGraph(t, "\t- Title:\n\t- Page:\n",
		"- b-one #T\n\t- Title: 2\n\t- Page: z\n- a-two #T\n\t- Title: 1\n\t- Page: y\n", nil)
	h.openTagTable("T") // two headings of one key panicked here
	// The Page field is its own column; the one for the source page is "From page".
	for name, want := range map[string]int{"Sort by Title": 1, "Property Title": 1, "Property Page": 1, "Sort by From page": 1} {
		n := 0
		for _, info := range h.tt.AccessAll() {
			if info.Name == name {
				n++
			}
		}
		if n != want {
			t.Fatalf("%s: %d headings, want %d", name, n, want)
		}
	}
	if got, _ := h.arrangedT(tableView{Sort: columnTitle}); got != "a-two b-one" {
		t.Fatalf("by the Title column: %s", got)
	}
	if got, _ := h.arrangedT(tableView{Sort: "Title", Desc: true}); got != "b-one a-two" {
		t.Fatalf("by the Title field: %s", got)
	}
}

// S2: a missing value and the text "No Status" are two groups.
func TestAMissingValueIsNotTheTextNoStatus(t *testing.T) {
	h := reviewGraph(t, "\t- Status:\n", "- one #T\n- two #T\n\t- Status: No Status\n- #T | Status = No Status | group Status\n", nil)
	if _, heads := h.arrangedT(tableView{Group: "Status"}); heads != "No Status 1, No Status 1" {
		t.Fatalf("groups %s", heads)
	}
	h.a.prefs.TagViews = map[string]tableView{tagViewKey(h.a.dir, "T"): {Group: "Status"}}
	h.openTagTable("T") // two groups of one key panicked here
	h.a.navigate(place{p: h.a.g.find(h.a.g.dayName("2026-12-01"))})
	h.tt.Frame()
	h.tt.Frame()
}

// S4: the direction is always written, so "Due desc" is a field's name.
func TestASortOnAFieldEndingInDescReadsBack(t *testing.T) {
	h := reviewGraph(t, "\t- Due desc:\n\t\t- type: number\n\t- Due:\n\t\t- type: number\n\t- Status:\n",
		"- #T | Status = x\n- p #T\n\t- Status: x\n\t- Due desc: 20\n\t- Due: 1\n- q #T\n\t- Status: x\n\t- Due desc: 3\n\t- Due: 2\n", nil)
	journal := h.a.g.find(h.a.g.dayName("2026-12-01"))
	h.click("Sort by Due desc")
	h.tt.Frame()
	if c := journal.doc.Blocks[0].Content; c != "#T | Status = x | sort Due desc asc" {
		t.Fatalf("written %q", c)
	}
	q, _ := parseSupertagQuery(journal.doc.Blocks[0].Content)
	if q.sort != "Due desc" || q.desc {
		t.Fatalf("read back %+v", q)
	}
	h.click("Sort by Due desc")
	h.tt.Frame()
	if c := journal.doc.Blocks[0].Content; c != "#T | Status = x | sort Due desc desc" {
		t.Fatalf("written %q", c)
	}
	h.click("Sort by Due")
	h.tt.Frame()
	if c := journal.doc.Blocks[0].Content; c != "#T | Status = x | sort Due asc" {
		t.Fatalf("written %q", c)
	}
}

// S5: a sort or group on a field the tag doesn't define is a query
// error; in the table's settings it is dropped.
func TestASortOrGroupOnNoFieldIsAnError(t *testing.T) {
	h := reviewGraph(t, "\t- Status:\n", "- #T | Status = x | group Missing\n- #T | Status = x | sort Gone desc\n- p #T\n\t- Status: x\n", nil)
	h.shown("No field Missing on #T", "No field Gone on #T")
	h.a.prefs.TagViews = map[string]tableView{tagViewKey(h.a.dir, "T"): {Sort: "Gone", Group: "Status"}}
	h.openTagTable("T")
	if v := h.a.prefs.TagViews[tagViewKey(h.a.dir, "T")]; v != (tableView{Group: "Status"}) {
		t.Fatalf("the setting kept the missing field: %+v", v)
	}
	saved, _ := loadSettings(h.a.settingsFile)
	if v := saved.TagViews[tagViewKey(h.a.dir, "T")]; v != (tableView{Group: "Status"}) {
		t.Fatalf("not cleared in the settings file: %+v", v)
	}
}

// S7: text ties keep their order; equal numbers are one group.
func TestTiesKeepOrderAndEqualNumbersGroupTogether(t *testing.T) {
	h := reviewGraph(t, "\t- Name:\n\t- N:\n\t\t- type: number\n",
		"- first #T\n\t- Name: apple\n\t- N: -2.5\n- second #T\n\t- Name: Apple\n\t- N: -2.50\n- third #T\n\t- Name: APPLE\n\t- N: 0\n", nil)
	for _, desc := range []bool{false, true} {
		if got, _ := h.arrangedT(tableView{Sort: "Name", Desc: desc}); got != "first second third" {
			t.Fatalf("desc %v: %s", desc, got)
		}
	}
	if _, heads := h.arrangedT(tableView{Group: "N"}); heads != "-2.5 2, 0 1" {
		t.Fatalf("groups %s", heads)
	}
}

// S9: a table's view is the notes folder's own, and follows a renamed tag.
func TestTheTableViewIsTheFoldersAndFollowsARename(t *testing.T) {
	h := reviewGraph(t, "\t- Status:\n", "- p #T\n\t- Status: x\n", nil)
	h.a.setTagView("T", tableView{Group: "Status"})
	if k := tagViewKey(h.a.dir, "T"); k == tagViewKey(t.TempDir(), "T") || h.a.prefs.TagViews[k] != (tableView{Group: "Status"}) {
		t.Fatalf("keyed %q: %+v", k, h.a.prefs.TagViews)
	}
	if !h.a.renamePage(h.a.g.find("T"), "U") {
		t.Fatal(h.a.notice)
	}
	if v := h.a.tagView("U"); v != (tableView{Group: "Status"}) {
		t.Fatalf("after the rename: %+v (%v)", v, h.a.prefs.TagViews)
	}
	if _, ok := h.a.prefs.TagViews[tagViewKey(h.a.dir, "T")]; ok {
		t.Fatal("the old name keeps it")
	}
}

// T3: the outline's raw text stays free to edit; a value its type doesn't
// take is kept and marked.
func TestRawOutlineEditKeepsAndMarksAValueThatDoesntFit(t *testing.T) {
	h := reviewGraph(t, "\t- Words:\n\t\t- type: number\n", "- p #T\n\t- Words: 10\n", nil)
	h.click("Open note")
	h.tt.Frame()
	h.click("Words")
	h.tt.Frame()
	if h.a.editing == nil {
		t.Fatal("the value did not open the line as text")
	}
	h.key(0, ui.KeyEnd)
	h.tt.Type("lots")
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("journals/2026_12_01.md"); got != "- p #T\n\t- Words: 10lots\n" {
		t.Fatalf("%q", got)
	}
	if _, ok := h.tt.Access("Doesn't match Words: it takes a number, such as 3 or 4.5"); !ok {
		t.Fatal("no mark")
	}
}

// S3: the list's lines come with the arrangement, made once: each
// group's heading before its results.
func TestGroupedLinesAreMadeOnceWithTheArrangement(t *testing.T) {
	h := reviewGraph(t, "\t- Status:\n", "- a #T\n\t- Status: x\n- b #T\n\t- Status: y\n- c #T\n\t- Status: x\n- d #T\n", nil)
	rows := h.a.g.taggedBlocks("T")
	arr := h.a.arrangement("T", rows, tableView{Group: "Status"})
	var got []string
	for i := 0; i < arr.count(); i++ {
		if l := arr.line(i); l < 0 {
			got = append(got, "["+arr.groups[-1-l].label+"]")
		} else {
			got = append(got, strings.Fields(arr.out[l].b.Content)[0])
		}
	}
	if strings.Join(got, " ") != "[x] a c [y] b [No Status] d" {
		t.Fatalf("%s", got)
	}
	if h.a.arrangement("T", rows, tableView{Group: "Status"}) != arr {
		t.Fatal("not kept for the next frame")
	}
}
