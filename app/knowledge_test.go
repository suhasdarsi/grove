package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

const knowledgeFixture = `{"facts":[
 {"kind":"Companies","name":"Razorpay","quote":"Rahul at Razorpay","summary":"The team needs visibility into AI usage."},
 {"kind":"People","name":"Rahul Mehta","quote":"Rahul at Razorpay","related":["Razorpay"]},
 {"kind":"People","name":"Rahul Rao","quote":"Rahul Rao has the deck."},
 {"kind":"People","name":"Rahul","quote":"Ask Rahul for slides."},
 {"kind":"Tasks","name":"Send demo","quote":"Send demo","due":"2026-12-03"}
]}`
const captureFixture = "- Rahul at Razorpay\n  - Send demo\n- Rahul Rao has the deck.\n- Ask Rahul for slides.\n"

func knowledgeHarness(t *testing.T) *harness {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	installClaudeFixture(t, filepath.Join(home, ".local", "bin"))
	t.Setenv("GROVE_TEST_FACTS", knowledgeFixture)
	h := openJournal(t, map[string]string{"journals/2026_11_30.md": captureFixture})
	h.tt.SetSize(1320, 850)
	h.tt.Frame()
	h.tt.Frame()
	return h
}
func waitKnowledge(h *harness) {
	h.t.Helper()
	until := time.Now().Add(8 * time.Second)
	for h.a.knowledge.result != nil && time.Now().Before(until) {
		time.Sleep(10 * time.Millisecond)
		h.tt.Frame()
	}
	if k := &h.a.knowledge; k.result != nil || k.problem != "" {
		h.t.Fatalf("organizer running %v problem %s", k.result != nil, k.problem)
	}
	h.tt.Frame()
}
func TestKnowledgeWorkflow(t *testing.T) {
	h := knowledgeHarness(t)
	a := h.a
	k := &a.knowledge
	h.click("Organize now")
	waitKnowledge(h)
	h.shown("#Razorpay", "Needs review", "#Tasks · Dec 3")
	h.shown("Organized", "Keep writing…")
	h.notShown("4 linked references")
	for _, it := range a.items {
		if it.kind == itemRefs || it.kind == itemRefPage || it.kind == itemUnlinked {
			t.Fatal("reference section in scratchpad")
		}
	}
	if k.reviewCount() != 1 || a.g.find("Rahul") != nil {
		t.Fatalf("review count %v", k.reviewCount())
	}
	if n := len(a.tagged("Person")); n != 2 {
		t.Fatalf("person count %d", n)
	}
	p := a.g.find("Send demo")
	if p == nil {
		t.Fatal("missing task")
	}
	if due, ok := core.HeaderField(p.doc, "Due", a.tagDefs); !ok || due == "" {
		t.Fatal(string(core.Serialize(p.doc)))
	}
	h.click("Companies")
	h.tt.Frame()
	h.tt.Frame()
	if !a.supertagDetail || a.shown.name != "Company" || len(a.tagged("Company")) != 1 {
		t.Fatal("Companies must open the native table")
	}
	h.click("Review")
	h.tt.Frame()
	h.tt.Frame()
	h.click("Rahul Mehta")
	h.tt.Frame()
	if k.reviewCount() != 0 {
		t.Fatal("link not resolved")
	}
	h.click("Undo")
	h.tt.Frame()
	if k.reviewCount() != 1 {
		t.Fatal("undo did not restore review")
	}
	h.click("Today")
	h.tt.Frame()
	h.tt.Frame()
	if string(core.Serialize(a.shown.doc)) != captureFixture {
		t.Fatal("source changed")
	}
	a.loadOrganizer()
	if a.knowledge.reviewCount() != 1 {
		t.Fatal("review did not persist")
	}
	h.click("Undo")
	h.tt.Frame()
	if a.g.find("Razorpay").exists || len(k.Sources) > 0 {
		t.Fatal("undo did not remove generated notes")
	}
	if got, err := os.ReadFile(filepath.Join(a.dir, "journals/2026_11_30.md")); err != nil || string(got) != captureFixture {
		t.Fatal("source changed on disk")
	}
}
func TestKnowledgeGuardrails(t *testing.T) {
	h := knowledgeHarness(t)
	a := h.a
	k := &a.knowledge
	if _, err := parseObservations(knowledgeFixture, []byte("unrelated")); err == nil {
		t.Fatal("accepted invented citation")
	}
	if k.Automatic || k.result != nil {
		t.Fatal("sent before opt-in")
	}
	h.click("Organize now")
	if err := core.ApplyOps(a.shown.doc, []core.Op{{Op: "set_content", At: []int{0}, Content: "different"}}); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(6 * time.Second)
	for k.result != nil && time.Now().Before(until) {
		time.Sleep(10 * time.Millisecond)
		h.tt.Frame()
	}
	if !strings.Contains(k.problem, "changed") || len(k.Sources) > 0 {
		t.Fatalf("expected stale rejection: %q", k.problem)
	}
}
func TestKnowledgeAutomatic(t *testing.T) {
	h := knowledgeHarness(t)
	a := h.a
	k := &a.knowledge
	k.automatic(true)
	a.markDirty(a.shown)
	a.save(a.shown)
	h.tt.Advance(16 * time.Second)
	h.tt.Frame()
	waitKnowledge(h)
	if len(k.Sources) != 1 {
		t.Fatal("automatic extraction failed")
	}
	h.shown("Organized", "#Razorpay", "#Rahul Mehta", "Which Rahul?")
	h.notShown("4 linked references", "Create a new panel")
	for _, label := range h.tt.Texts() {
		if label == "Added to #Rahul" {
			t.Fatal("ambiguous name shown as resolved")
		}
	}
	h.click("Close panel")
	h.tt.Frame()
	a.organize(a.shown)
	if k.result != nil || len(k.History) != 1 {
		t.Fatal("unchanged source reprocessed")
	}
	p := a.g.find("Razorpay")
	path := filepath.Join(a.dir, p.rel)
	if err := os.WriteFile(path, []byte("- user change\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a.undoOrganization()
	if data, err := os.ReadFile(path); err != nil || string(data) != "- user change\n" {
		t.Fatal("undo removed a modified file")
	}
}
func TestKnowledgeTemplates(t *testing.T) {
	h := openPage(t, "- test\n")
	for _, name := range collections {
		p, err := h.a.prepareTag(name)
		if err != nil || templateBlock(p) == nil {
			t.Fatalf("%s: %v", name, err)
		}
		if h.a.tagColorName(p.name) != collectionColors[name] || h.a.tagIconName(p.name) != collectionIcons[name] {
			t.Fatalf("missing default icon or color for %s", name)
		}
		if got := h.a.tagDefs(p.name); len(got) < 2 {
			t.Fatalf("missing fields for %s", p.name)
		}
		if p.exists {
			t.Fatal("opening a group created a file")
		}
	}
}
func TestKnowledgeLargeIndex(t *testing.T) {
	k := organizer{library: library{Sources: map[string]extraction{}}}
	for i := range 2000 {
		x := extraction{}
		for j := range 100 {
			x.Facts = append(x.Facts, observation{Kind: "Topics", Name: fmt.Sprintf("Topic %d", j)})
		}
		k.Sources[fmt.Sprint(i)] = x
	}
	start := time.Now()
	idx := k.lookup()
	t.Log("200k indexing", time.Since(start))
	if len(idx.all) != 200000 || len(idx.objects["Topics/topic 1"]) != 2000 || idx != k.lookup() {
		t.Fatal("index")
	}
	if n := testing.AllocsPerRun(100, func() { _ = k.reviewCount() }); n != 0 {
		t.Fatal(n)
	}
}

func TestPredefinedTagEditing(t *testing.T) {
	h := knowledgeHarness(t)
	h.notShown("All pages", "Untagged", "Tags", "Notes")
	h.click("People")
	h.tt.Frame()
	h.tt.Frame()
	if !h.a.supertagDetail || h.a.shown.name != "Person" {
		t.Fatal("did not open #Person")
	}
	h.click("Today")
	h.tt.Frame()
	h.tt.Frame()
	h.click("Keep writing")
	h.tt.Frame()
	if h.a.editing == nil {
		t.Fatal("no new bullet")
	}
	h.tt.Type("Meet Alex")
	h.key(0, ui.KeyEnter)
	h.key(0, ui.KeyTab)
	h.tt.Type("Discuss demo")
	h.tt.Frame()
	bs := h.a.shown.doc.Blocks
	last := bs[len(bs)-1]
	if last.Content != "Meet Alex" || len(last.Children) != 1 || last.Children[0].Content != "Discuss demo" {
		t.Fatal(string(core.Serialize(h.a.shown.doc)))
	}
}
func TestPreserveCustomCompany(t *testing.T) {
	h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- source\n", "pages/Companies.md": "- Supertag fields\n  supertag-template:: true\n  - Owner: \n", "pages/Acme.md": "#Companies\nOwner: Sam\n- Existing details\n"})
	a := h.a
	h.tt.SetSize(1320, 850)
	h.tt.Frame()
	if a.predefined("Companies") != "Companies" {
		t.Fatal(a.predefined("Companies"))
	}
	p := a.g.find("Acme")
	before := string(core.Serialize(p.doc))
	a.applyExtraction(a.shown, extraction{"source", []observation{{Kind: "Companies", Name: "Acme", Quote: "source"}, {Kind: "Companies", Name: "Bright", Quote: "source"}}})
	if string(core.Serialize(p.doc)) != before || len(a.tagged("Companies")) != 2 {
		t.Fatalf("custom table lost a row: %v", a.knowledge.problem)
	}
	if a.g.find("Company") != nil {
		t.Fatal("created duplicate singular type")
	}
}

func TestTodayDestinationCard(t *testing.T) {
	h := knowledgeHarness(t)
	h.click("Organize now")
	waitKnowledge(h)
	h.click("Added to #Razorpay")
	h.tt.Frame()
	h.tt.Frame()
	h.shown("Razorpay", "Open note")
	h.click("Open note")
	h.tt.Frame()
	h.showing("Razorpay")
}

func TestTodayThoughtRouting(t *testing.T) {
	input := "- Discussed rollout with Rahul at Razorpay.\n  - Send demo\n- Razorpay asked for pricing.\n"
	facts := sourceOrder(input, []observation{
		{Kind: "Tasks", Name: "Send demo", Quote: "Send demo"},
		{Kind: "People", Name: "Rahul", Quote: "Rahul"},
		{Kind: "Companies", Name: "Razorpay", Quote: "Razorpay asked"},
		{Kind: "Companies", Name: "Razorpay", Quote: "at Razorpay"},
	})
	if len(facts) != 4 || facts[0].Quote != "Discussed rollout with Rahul at Razorpay." || facts[1].Quote != facts[0].Quote || facts[2].Quote != "Send demo" || facts[3].Quote != "Razorpay asked for pricing." {
		t.Fatalf("lost thought or context: %+v", facts)
	}
	h := knowledgeHarness(t)
	h.click("Organize now")
	waitKnowledge(h)
	h.click("Added to #Tasks · Dec 3")
	h.tt.Frame()
	h.tt.Frame()
	if !h.a.supertagDetail || h.a.shown.name != "Task" {
		t.Fatal("task card did not open Tasks")
	}
	h.shown("Send demo")
}
func TestReviewExactThought(t *testing.T) {
	h := knowledgeHarness(t)
	a := h.a
	p := a.shown
	first := observation{Kind: "People", Name: "Rahul", Quote: "Rahul at Razorpay", Candidates: []string{"Rahul Mehta", "Rahul Rao"}}
	second := first
	second.Quote = "Ask Rahul for slides."
	a.knowledge.replace(p.rel, "Organized", extraction{sourceHash(core.Serialize(p.doc)), []observation{first, second}}, a.clock())
	a.browse("Review", second.reviewKey(p.rel))
	h.tt.Frame()
	h.tt.Frame()
	h.shown("“Ask Rahul for slides.”")
	h.click("Rahul Mehta")
	h.tt.Frame()
	got := a.knowledge.Sources[p.rel].Facts
	if got[0].Name != "Rahul" || got[1].Name != "Rahul Mehta" {
		t.Fatal("resolved the wrong mention")
	}
}

func TestReviewActivityNavigation(t *testing.T) {
	h := knowledgeHarness(t)
	h.tt.SetSize(2560, 1409)
	h.tt.Frame()
	h.click("Review")
	h.tt.Frame()
	h.tt.Frame()
	h.shown("No open questions.")
	h.notShown("Possible matches", "View activity")
	h.click("Today")
	h.tt.Frame()
	h.tt.Frame()
	h.click("Organize now")
	waitKnowledge(h)
	h.click("Review")
	h.tt.Frame()
	h.tt.Frame()
	h.click("Skip this mention")
	h.tt.Frame()
	h.shown("No open questions.", "Skipped Rahul")
	h.click("Undo")
	h.tt.Frame()
	h.shown("Which Rahul?")
	h.click("Activity")
	h.tt.Frame()
	h.tt.Frame()
	h.shown("Organized · Nov 30, 2026", "Undo last change")
	h.notShown("Connections", "View activity")
	h.click("Undo last change")
	h.tt.Frame()
	h.shown("Organization and review changes will appear here.")
	if len(h.a.knowledge.History) != 0 {
		t.Fatal("activity undo did not clear the last change")
	}
}

func TestEmptyIdeasToNote(t *testing.T) {
	h := knowledgeHarness(t)
	h.click("Ideas")
	h.tt.Frame()
	h.tt.Frame()
	h.shown("Nothing has this tag yet")
	h.click("New")
	h.tt.Frame()
	h.notShown("Nothing has this tag yet")
	h.tt.Type("Offline sketches")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.flushAll()
	h.showing("Offline sketches")
	h.click("Ideas")
	h.tt.Frame()
	h.tt.Frame()
	h.shown("Offline sketches")
	h.notShown("Empty", "Nothing has this tag yet")
}

// Private pages and blocks are never sent to Claude, as never published.
func TestTheOrganizerNeverSendsPrivateNotes(t *testing.T) {
	doc := core.ParseBytes([]byte("- open note\n- secret\n  private:: true\n  - under it\n- after\n"))
	got := string(withoutPrivate(doc))
	if strings.Contains(got, "secret") || strings.Contains(got, "under it") || !strings.Contains(got, "open note") || !strings.Contains(got, "after") {
		t.Fatalf("sent %q", got)
	}
	h := openPage(t, "private:: true\n\n- my diary\n")
	h.a.organize(h.a.shown)
	if h.a.knowledge.result != nil {
		t.Fatal("a private page was sent")
	}
}

// A page with a private block is organized from the rest: the result is
// not refused as "changed", and the page reads as organized after.
func TestAPageWithAPrivateBlockIsOrganized(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	installClaudeFixture(t, filepath.Join(home, ".local", "bin"))
	t.Setenv("GROVE_TEST_FACTS", knowledgeFixture)
	h := openJournal(t, map[string]string{"journals/2026_11_30.md": captureFixture + "- secret\n  private:: true\n"})
	h.tt.SetSize(1320, 850)
	h.tt.Frame()
	h.tt.Frame()
	h.click("Organize now")
	waitKnowledge(h)
	p := h.a.shown
	if !h.a.knowledge.currentSource(p, h.a.knowledge.Sources[p.rel]) {
		t.Fatal("organized, yet not current")
	}
}

// Private pages' names stay out of the catalog sent with each note.
func TestTheOrganizerCatalogLeavesOutPrivatePages(t *testing.T) {
	h := openJournal(t, map[string]string{
		"pages/Person.md":   "- template\n",
		"pages/Ana Ruiz.md": "#Person\n\n- met\n",
		"pages/Dr Chen.md":  "private:: true\n#Person\n\n- notes\n",
	})
	got := h.a.knownObjects()["People"]
	if !slices.Contains(got, "Ana Ruiz") || slices.Contains(got, "Dr Chen") {
		t.Fatalf("catalog %v", got)
	}
}

// A page's organized facts follow it: renamed, they move to the new
// path (never kept twice); deleted, they go; made private, they clear.
func TestOrganizedFactsFollowTheirPage(t *testing.T) {
	h := knowledgeHarness(t)
	k := &h.a.knowledge
	facts := extraction{"h", []observation{{Kind: "Topics", Name: "Gardens", Quote: "a page"}}}
	k.persist(library{Sources: map[string]extraction{"pages/p.md": facts, "journals/2026_11_30.md": facts},
		History: []revision{{Page: "pages/p.md", Action: "Organized"}}})
	p := h.a.g.find("p")
	if !h.a.renamePage(p, "Renamed") {
		t.Fatal(h.a.notice)
	}
	if _, old := k.Sources["pages/p.md"]; old || k.Sources["pages/Renamed.md"].Hash != "h" || k.History[0].Page != "pages/Renamed.md" {
		t.Fatalf("after rename %v %v", k.Sources, k.History)
	}
	h.a.deletePage(p)
	if _, kept := k.Sources["pages/Renamed.md"]; kept || len(k.History) != 0 || len(k.Sources) != 1 {
		t.Fatalf("after delete %v %v", k.Sources, k.History)
	}
	j := h.a.shown
	k.persist(library{Sources: map[string]extraction{j.rel: facts}, History: []revision{{Page: j.rel, Action: "Organized"}}})
	j.doc = core.ParseBytes(append([]byte("private:: true\n\n"), core.Serialize(j.doc)...))
	h.a.organize(j)
	if _, kept := k.Sources[j.rel]; kept || k.result != nil || len(k.History) != 0 {
		t.Fatalf("private page kept %v %v", k.Sources, k.History) // nor anything Undo could bring back
	}
}

// A page made private while it is being organized gives nothing; a page
// removed on disk takes its facts with it.
func TestAPageMadePrivateDuringOrganizingGivesNothing(t *testing.T) {
	h := knowledgeHarness(t)
	k := &h.a.knowledge
	j := h.a.shown
	h.click("Organize now")
	j.doc = core.ParseBytes(append([]byte("private:: true\n\n"), core.Serialize(j.doc)...))
	waitKnowledge(h)
	if len(k.Sources) != 0 {
		t.Fatalf("kept %v", k.Sources)
	}
	k.persist(library{Sources: map[string]extraction{"pages/p.md": {"h", nil}}})
	os.Remove(filepath.Join(h.a.dir, "pages", "p.md"))
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	if _, kept := k.Sources["pages/p.md"]; kept {
		t.Fatal("a page removed on disk kept its facts")
	}
}

// A page marked private on disk loses its organized facts when read
// again, with no organize run needed.
func TestAPageMarkedPrivateOnDiskLosesItsFacts(t *testing.T) {
	h := knowledgeHarness(t)
	k := &h.a.knowledge
	k.persist(library{Sources: map[string]extraction{"pages/p.md": {"h", nil}}, History: []revision{{Page: "pages/p.md", Action: "Organized"}}})
	h.a.open(h.a.g.find("p"))
	h.tt.Advance(time.Second)
	os.WriteFile(filepath.Join(h.a.dir, "pages", "p.md"), []byte("private:: true\n\n- a page\n"), 0o644)
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	if _, kept := k.Sources["pages/p.md"]; kept || len(k.History) != 0 {
		t.Fatalf("kept %v %v", k.Sources, k.History)
	}
}

// A page marked private while Grove was closed, or before it is next
// scanned, loses its facts: on opening it, and at launch.
func TestPrivateOnOpenAndAtLaunchLosesFacts(t *testing.T) {
	h := knowledgeHarness(t)
	k := &h.a.knowledge
	k.persist(library{Sources: map[string]extraction{"pages/p.md": {"h", nil}}})
	file := filepath.Join(h.a.dir, "pages", "p.md")
	os.WriteFile(file, []byte("private:: true\n\n- a page\n"), 0o644)
	later := time.Now().Add(time.Hour)
	os.Chtimes(file, later, later)
	h.a.open(h.a.g.find("p"))
	if _, kept := k.Sources["pages/p.md"]; kept {
		t.Fatal("opening the private file kept its facts")
	}
	k.persist(library{Sources: map[string]extraction{"pages/p.md": {"h", nil}}})
	h.a.pruneSources()
	if _, kept := k.Sources["pages/p.md"]; kept {
		t.Fatal("launch kept a private page's facts")
	}
}

// At launch, facts from a file deleted while Grove was closed go; a file
// in a folder that can't be read, or evicted to iCloud, keeps them.
func TestLaunchDropsFactsOfDeletedFilesOnly(t *testing.T) {
	h := knowledgeHarness(t)
	k := &h.a.knowledge
	os.WriteFile(filepath.Join(h.a.dir, "pages", ".evicted.md.icloud"), nil, 0o644)
	k.persist(library{Sources: map[string]extraction{
		"pages/deleted.md": {"h", nil}, "pages/evicted.md": {"h", nil}, "pages/p.md": {"h", nil}, "unmounted/x.md": {"h", nil},
	}})
	h.a.pruneSources()
	_, deleted := k.Sources["pages/deleted.md"]
	if deleted || len(k.Sources) != 3 {
		t.Fatalf("sources %v", k.Sources)
	}
}

// Launch reads each organized path from disk (a day whose title another
// file took included), prunes undo history's paths too, and keeps facts
// whose folder is empty (one Grove has just made, the real one away).
func TestLaunchPruneReadsDiskAndHistory(t *testing.T) {
	h := knowledgeHarness(t)
	k := &h.a.knowledge
	os.WriteFile(filepath.Join(h.a.dir, "journals", "2026_11_01.md"), []byte("private:: true\n\n- old day\n"), 0o644)
	os.MkdirAll(filepath.Join(h.a.dir, "emptied"), 0o755)
	k.persist(library{
		Sources: map[string]extraction{"journals/2026_11_01.md": {"h", nil}, "emptied/x.md": {"h", nil}},
		History: []revision{{Page: "pages/history-only.md", Action: "Cleared"}},
	})
	h.a.pruneSources()
	if _, kept := k.Sources["journals/2026_11_01.md"]; kept {
		t.Fatal("a private day's facts were kept")
	}
	if _, kept := k.Sources["emptied/x.md"]; !kept {
		t.Fatal("an empty folder's facts were dropped")
	}
	if len(k.History) != 0 {
		t.Fatalf("history kept %v", k.History)
	}
}

// Launch keeps facts for a folder holding only Grove's Getting started
// page (it has just made it) and for a link to a disk that is away; and
// drops private facts from memory even when the index can't be written.
func TestLaunchPruneKeepsWhatIsOnlyAway(t *testing.T) {
	h := knowledgeHarness(t)
	k := &h.a.knowledge
	fresh := filepath.Join(h.a.dir, "fresh")
	os.MkdirAll(fresh, 0o755)
	os.WriteFile(filepath.Join(fresh, gettingStartedName+".md"), []byte("- hi\n"), 0o644)
	os.Symlink(filepath.Join(t.TempDir(), "unplugged", "Project.md"), filepath.Join(h.a.dir, "pages", "Project.md"))
	k.persist(library{Sources: map[string]extraction{"fresh/old.md": {"h", nil}, "pages/Project.md": {"h", nil}}})
	h.a.pruneSources()
	if len(k.Sources) != 2 {
		t.Fatalf("dropped %v", k.Sources)
	}
	os.WriteFile(filepath.Join(h.a.dir, "pages", "secret.md"), []byte("private:: true\n\n- s\n"), 0o644)
	k.persist(library{Sources: map[string]extraction{"pages/secret.md": {"h", nil}}})
	k.readOnly = true
	h.a.pruneSources()
	if _, kept := k.Sources["pages/secret.md"]; kept {
		t.Fatal("private facts stayed in memory when the index couldn't be written")
	}
}

// A page that is a link to a disk now away keeps its facts through the
// watcher's scans too, not only at launch.
func TestALinkedPageAwayKeepsItsFactsThroughAScan(t *testing.T) {
	h := knowledgeHarness(t)
	k := &h.a.knowledge
	away := filepath.Join(t.TempDir(), "Project.md")
	os.WriteFile(away, []byte("- on the disk\n"), 0o644)
	os.Symlink(away, filepath.Join(h.a.dir, "pages", "Project.md"))
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	k.persist(library{Sources: map[string]extraction{"pages/Project.md": {"h", nil}}})
	os.Remove(away)
	h.tt.Advance(time.Minute)
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	if _, kept := k.Sources["pages/Project.md"]; !kept {
		t.Fatal("a scan dropped the facts of a page whose disk is away")
	}
}

// Automatic organizing waits for a pause in writing (not for the caret
// to leave), then runs; a save that changes what a run reads stops it,
// one that doesn't lets it go on; a stopped run that was asked for says so.
func TestOrganizingWaitsForAPause(t *testing.T) {
	h := knowledgeHarness(t)
	a, k := h.a, &h.a.knowledge
	k.automatic(true)
	p := a.shown
	a.flatten()
	a.edit(p.doc.Blocks[0], 0)
	h.tt.Frame()
	h.tt.Type("x") // written in: the page notes when
	h.tt.Frame()
	if !p.editedAt.Equal(a.now) {
		t.Fatalf("edited at %v, now %v", p.editedAt, a.now)
	}
	k.pending[p] = a.now
	h.tt.Frame()
	if k.running != nil {
		t.Fatal("organized mid-writing")
	}
	h.tt.Advance(16 * time.Second) // the caret stays; the writing has paused
	h.tt.Frame()
	if k.running != p {
		t.Fatal("an idle caret kept it from ever organizing")
	}
	waitKnowledge(h)
	// Typed but not yet taken into the page: that is writing too.
	p.editedAt = a.now.Add(-time.Minute)
	a.text += "y"
	k.pending[p] = a.now
	asked := a.now
	h.tt.Frame()
	if due, ok := k.pending[p]; k.running != nil || !ok || !due.After(asked) {
		t.Fatalf("over text not yet taken in: running %v, due %v", k.running != nil, due)
	}
	a.stopEditing()

	k.Sources = map[string]extraction{}
	a.organize(p)
	k.runManual = true
	a.save(p) // nothing it reads changed
	if k.running != p {
		t.Fatal("a save of the same text stopped the run")
	}
	a.cur = p
	a.do(core.Op{Op: "set_content", At: []int{0}, Content: "changed"})
	a.save(p)
	if k.running != nil || !strings.Contains(k.problem, "changed during organization") {
		t.Fatalf("running %v, problem %q", k.running != nil, k.problem)
	}
}

// A result that comes back for text since changed is dropped; only a run
// that was asked for says so, a run of its own is queued to go again.
func TestChangedResultSpeaksOnlyForAskedRuns(t *testing.T) {
	for _, manual := range []bool{false, true} {
		h := knowledgeHarness(t)
		a, k := h.a, &h.a.knowledge
		k.automatic(true)
		p := a.shown
		k.Sources = map[string]extraction{}
		clear(k.pending)
		a.organize(p)
		k.runManual = manual
		a.cur = p
		a.do(core.Op{Op: "set_content", At: []int{0}, Content: "changed"}) // not saved yet
		until := time.Now().Add(8 * time.Second)
		for k.result != nil && time.Now().Before(until) {
			time.Sleep(10 * time.Millisecond)
			h.tt.Frame()
		}
		if k.result != nil {
			t.Fatal("the run never finished")
		}
		said := strings.Contains(k.problem, "changed during organization")
		_, queued := k.pending[p]
		if said != manual || queued == manual {
			t.Fatalf("manual %v: problem %q, queued %v", manual, k.problem, queued)
		}
	}
}
