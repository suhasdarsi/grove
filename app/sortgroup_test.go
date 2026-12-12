package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"grove/core"
)

const sortJournal = "- Alpha #[[Blog Post]]\n\t- Status: Published\n\t- Words: 10\n\t- Published: 2026-01-05\n" +
	"- Bravo #[[Blog Post]]\n\t- Status: draft\n\t- Words: 9\n\t- Published: [[Dec 5th, 2025]]\n" +
	"- Charlie #[[Blog Post]]\n" +
	"- Delta #[[Blog Post]]\n\t- Status: bogus\n\t- Words: many\n\t- Published: soon\n" +
	"- Echo #[[Blog Post]]\n\t- Status: In review\n\t- Words: 2.5\n\t- Published: [[2026-01-01]]\n" +
	"- Foxtrot #[[Blog Post]]\n\t- Status: Draft\n\t- Words: 100\n\t- Published: 2026-02-01\n"

func sortGraph(t *testing.T, extra map[string]string) *harness {
	files := map[string]string{"pages/Blog Post.md": typedBlogDef, "journals/2026_12_01.md": sortJournal}
	for k, v := range extra {
		files[k] = v
	}
	h := open(t, "journals/2026_12_01.md", files)
	h.a.clock = func() time.Time { return time.Date(2026, 12, 1, 10, 0, 0, 0, time.Local) }
	h.tt.SetSize(1300, 900)
	h.tt.Frame()
	return h
}

func (h *harness) arranged(v tableView) (string, string) {
	rows, groups := h.a.arrange("Blog Post", h.a.g.taggedBlocks("Blog Post"), v)
	var names, heads []string
	for _, r := range rows {
		names = append(names, strings.Fields(r.b.Content)[0])
	}
	for _, g := range groups {
		heads = append(heads, g.label+" "+itoa(g.count))
	}
	return strings.Join(names, " "), strings.Join(heads, ", ")
}

func TestSortFollowsTheFieldType(t *testing.T) {
	h := sortGraph(t, nil)
	cases := []struct {
		v    tableView
		want string
	}{
		{tableView{}, "Alpha Bravo Charlie Delta Echo Foxtrot"},
		{tableView{Sort: "Words"}, "Echo Bravo Alpha Foxtrot Delta Charlie"},             // numbers by number; "many" after; empty last
		{tableView{Sort: "Words", Desc: true}, "Foxtrot Alpha Bravo Echo Delta Charlie"}, // empty still last
		{tableView{Sort: "Published"}, "Bravo Echo Alpha Foxtrot Delta Charlie"},         // days however written
		{tableView{Sort: "Published", Desc: true}, "Foxtrot Alpha Echo Bravo Delta Charlie"},
		{tableView{Sort: "Status"}, "Bravo Foxtrot Echo Alpha Delta Charlie"}, // option order, case ignored; ties keep their order
		{tableView{Sort: columnTitle, Desc: true}, "Foxtrot Echo Delta Charlie Bravo Alpha"},
		{tableView{Sort: "Featured"}, "Alpha Bravo Charlie Delta Echo Foxtrot"}, // all empty: as they were
	}
	for _, c := range cases {
		if got, _ := h.arranged(c.v); got != c.want {
			t.Errorf("%+v: %s, want %s", c.v, got, c.want)
		}
	}
}

func TestGroupingWithEmptyValues(t *testing.T) {
	h := sortGraph(t, nil)
	rows, heads := h.arranged(tableView{Group: "Status", Sort: "Words", Desc: true})
	if heads != "Draft 2, In review 1, Published 1, bogus 1, No Status 1" {
		t.Fatalf("groups %s", heads)
	}
	if rows != "Foxtrot Bravo Echo Alpha Delta Charlie" {
		t.Fatalf("rows %s", rows)
	}
	if _, heads := h.arranged(tableView{Group: "Published"}); heads != "[[Dec 5th, 2025]] 1, [[2026-01-01]] 1, 2026-01-05 1, 2026-02-01 1, soon 1, No Published 1" {
		t.Fatalf("date groups %s", heads)
	}
}

func TestTheTableSortsAndGroupsAndRemembers(t *testing.T) {
	listByDefault(t) // a test of the list
	h := sortGraph(t, nil)
	h.a.settingsFile = filepath.Join(t.TempDir(), "settings.json")
	journal := h.fileOf("journals/2026_12_01.md")
	h.openTagTable("Blog Post")
	h.click("Property Words")
	h.chooseMenu("Sort ascending")
	h.tt.Frame()
	if v := h.a.prefs.TagViews[tagViewKey(h.a.dir, "Blog Post")]; v != (tableView{Sort: "Words"}) {
		t.Fatalf("view %+v", v)
	}
	h.shown("Words ↑")
	echo, _ := h.tt.Find("Echo")
	fox, _ := h.tt.Find("Foxtrot")
	if echo.Y > fox.Y {
		t.Fatal("the table is not sorted by Words")
	}
	h.click("Property Words")
	h.chooseMenu("Sort descending")
	h.tt.Frame()
	h.shown("Words ↓")
	h.click("Group by")
	h.chooseMenu("Status")
	h.shown("Group: Status", "No Status", "In review")
	if _, ok := h.tt.Access("Draft, 2"); !ok {
		t.Fatal("no Draft group with its count")
	}
	if v := h.a.prefs.TagViews[tagViewKey(h.a.dir, "Blog Post")]; v != (tableView{Sort: "Words", Desc: true, Group: "Status"}) {
		t.Fatalf("view %+v", v)
	}
	// Kept in the settings, not the notes: a new window of the same
	// settings shows it so.
	saved, err := loadSettings(h.a.settingsFile)
	if err != nil || saved.TagViews[tagViewKey(h.a.dir, "Blog Post")] != h.a.prefs.TagViews[tagViewKey(h.a.dir, "Blog Post")] {
		t.Fatalf("not in the settings file: %+v %v", saved.TagViews, err)
	}
	h.click("Property Words")
	h.chooseMenu("Clear sort")
	h.tt.Frame()
	h.notShown("Words ↑", "Words ↓")
	h.flushAll()
	if h.fileOf("journals/2026_12_01.md") != journal || h.fileOf("pages/Blog Post.md") != typedBlogDef {
		t.Fatal("sorting or grouping wrote to a note")
	}
}

func TestQuerySortAndGroupLiveInItsText(t *testing.T) {
	h := sortGraph(t, map[string]string{"pages/Posts.md": "- #[[Blog Post]] | Featured = No | sort Words desc\n- other\n"})
	h.tt.SetSize(1300, 900)
	h.a.navigate(place{p: h.a.g.find("Posts")})
	h.tt.Frame()
	h.tt.Frame()
	order := func() string {
		h.a.flatten()
		var out []string
		for _, it := range h.a.items {
			switch it.kind {
			case itemQueryResult:
				out = append(out, strings.Fields(it.projection.b.Content)[0])
			case itemQueryGroup:
				out = append(out, "["+it.label+" "+itoa(it.row)+"]")
			}
		}
		return strings.Join(out, " ")
	}
	// Featured defaults to No in the definition, but none of these has it.
	if got := order(); got != "" {
		t.Fatalf("Featured = No: %s", got)
	}
	posts := h.a.g.find("Posts")
	h.a.cur = posts
	h.a.do(setContent(posts, 0, "#[[Blog Post]] | Status = draft | sort Words desc"))
	h.tt.Frame()
	if got := order(); got != "Foxtrot Bravo" {
		t.Fatalf("sorted: %s", got)
	}
	h.shown("Words ↓")
	h.click("Sort by Words")
	h.tt.Frame()
	if c := posts.doc.Blocks[0].Content; c != "#[[Blog Post]] | Status = draft" {
		t.Fatalf("the query's text: %q", c)
	}
	h.click("Group by")
	h.chooseMenu("Words")
	if c := posts.doc.Blocks[0].Content; c != "#[[Blog Post]] | Status = draft | group Words" {
		t.Fatalf("the query's text: %q", c)
	}
	if got := order(); got != "[9 1] Bravo [100 1] Foxtrot" {
		t.Fatalf("grouped: %s", got)
	}
	h.flushAll()
	if h.fileOf("pages/Posts.md") != "- #[[Blog Post]] | Status = draft | group Words\n- other\n" ||
		h.fileOf("journals/2026_12_01.md") != sortJournal {
		t.Fatal("only the query's own text is written")
	}
}

func TestQuerySortAndGroupSyntax(t *testing.T) {
	cases := []struct {
		text  string
		want  supertagQuery
		valid bool
	}{
		{"#T | A = b", supertagQuery{tag: "T", field: "A", value: "b"}, true},
		{"#T | A = b | sort Published at desc | group Status", supertagQuery{tag: "T", field: "A", value: "b", sort: "Published at", desc: true, group: "Status"}, true},
		{"#T | A = b | SORT Words ASC", supertagQuery{tag: "T", field: "A", value: "b", sort: "Words"}, true},
		{"#T | A = b | sort Words | sort Status", supertagQuery{}, false},
		{"#T | A = b | order Words", supertagQuery{}, false},
		{"#T | A = b | group", supertagQuery{}, false},
	}
	for _, c := range cases {
		q, ok := parseSupertagQuery(c.text)
		if !ok || q.valid != c.valid {
			t.Errorf("%q: %+v", c.text, q)
			continue
		}
		if c.valid {
			c.want.valid = true
			if q != c.want {
				t.Errorf("%q: %+v, want %+v", c.text, q, c.want)
			}
		}
	}
	if got := queryLine("#T|A = b | sort X", tableView{Group: "Y"}); got != "#T | A = b | group Y" {
		t.Fatal(got)
	}
}

func setContent(p *pageState, i int, text string) core.Op {
	return core.Op{Op: "set_content", At: []int{i}, Content: text}
}

// TestRenderSortedGroupedTable writes the tag's table sorted by Words,
// descending, and grouped by Status, light and dark, to
// $GROVE_RENDER_DIR (nothing without it).
func TestRenderSortedGroupedTable(t *testing.T) {
	if os.Getenv("GROVE_RENDER_DIR") == "" {
		t.Skip("GROVE_RENDER_DIR not set")
	}
	for _, dark := range []bool{false, true} {
		h := sortGraph(t, map[string]string{"pages/Posts.md": "- #[[Blog Post]] | Status = draft | sort Words desc | group Published\n"})
		h.tt.SetDark(dark)
		h.tt.SetTitleBar(lightsBar)
		h.a.prefs.TagViews = map[string]tableView{tagViewKey(h.a.dir, "Blog Post"): {Sort: "Words", Desc: true, Group: "Status"}}
		h.openTagTable("Blog Post")
		renderTo(t, h, "table-sorted-grouped"+pick(dark, "-dark", "-light")+".png")
		h.a.navigate(place{p: h.a.g.find("Posts")})
		h.tt.Frame()
		renderTo(t, h, "query-sorted-grouped"+pick(dark, "-dark", "-light")+".png")
	}
}
