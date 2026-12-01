package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSupertagQueryOutlineUsesLiveOriginals(t *testing.T) {
	h := open(t, "pages/Queries.md", map[string]string{
		"pages/Queries.md": "- #projects | Status = active\n- #[[Reading list]] | Author = [[Asha]]\n" +
			"- #projects | Status\n- Update the #projects | then write the release notes.\n",
		"pages/Work.md": "- Ship the release #projects\n  - Status: Active\n- Archive the brief #projects\n  - Status: Done\n",
		"pages/Book.md": "- Read an essay #[[Reading list]]\n  - Author: [[Asha]]\n- Read a novel #[[Reading list]]\n  - Author: [[Morgan]]\n",
	})
	a := h.a
	h.tt.SetSize(1190, 960)
	h.tt.Frame()
	h.shown("Ship the release #projects", "Read an essay #Reading list", "Use #tag | Field = value")
	h.notShown("Archive the brief", "Read a novel")
	if rows := a.g.taggedBlocks("projects"); len(rows) != 3 {
		t.Fatalf("queries were indexed or the prose was lost: %+v", rows)
	}
	queryPage := a.shown
	branch := queryPage.doc.Blocks[0]
	a.toggleLater(queryPage, branch, a.now, true)
	h.tt.Advance(time.Second)
	h.notShown("Ship the release #projects")
	h.shown("Read an essay #Reading list")
	a.toggleLater(queryPage, branch, a.now, true)
	h.tt.Frame()
	h.tabTo("Open original in Work")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	source := a.g.find("Work")
	if a.shown != source || a.zoom != source.doc.Blocks[0] {
		t.Fatal("the main query did not open the original outline block")
	}
	h.editAt("Status: Active", len("Status: Active"))
	h.key(ui.Cmd, ui.KeyA)
	h.tt.Type("Status: Done")
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	a.goBack()
	h.tt.Frame()
	h.notShown("Ship the release #projects")
	h.shown("Read an essay #Reading list")
	if len(branch.Children) != 0 {
		t.Fatal("query materialized results in Markdown")
	}
}

func TestSharedAgentQueryFeedsOnlyApprovedReferencesOnRequest(t *testing.T) {
	h := dailyHarness(t, map[string]string{
		"pages/Project.md": "- Project note\n  id:: " + agentTestAnchor + "\n",
		"pages/Guide.md": "- Write headline variants #skills\n  - Use cobalt headings.\n  - Agent: [[agents/editor]]\n" +
			"- Use an unpublished name #skills\n  - Agent: [[agents/editor]]\n" +
			"- Use amber headings #skills\n  - Agent: [[agents/research]]\n",
	})
	a := h.a
	fakeCodex(t, h)
	editor := addTestAgent(t, a.daily, "editor", "")
	research := addTestAgent(t, a.daily, "research", "")
	editorPage, err := a.agentNote(editor)
	if err != nil {
		t.Fatal(err)
	}
	researchPage, err := a.agentNote(research)
	if err != nil {
		t.Fatal(err)
	}
	kind := agentKind("skills")
	entries := a.agentItems(editorPage, kind)
	if len(entries) != 2 || len(a.agentItems(researchPage, kind)) != 1 {
		t.Fatal("the same tag did not evaluate independently for the two agents")
	}
	a.setAgentItemApproval(editorPage, entries[0], true)

	ordinary := submitTestInstruction(t, h, agentTestAnchor, "@research Draft launch notes")
	finishFakeDaily(t, h)
	normal := a.daily.agentThreadAt(ordinary.ID).Job.Input
	if strings.Contains(normal, "cobalt headings") || strings.Contains(normal, "amber headings") {
		t.Fatalf("regular request received shared or pending content: %s", normal)
	}
	other := submitTestInstruction(t, h, agentTestAnchor, "@research /read #skills | Agent = @editor :: Compare headline formats")
	finishFakeDaily(t, h)
	record := a.daily.agentThreadAt(other.ID)
	job := record.Job
	if len(a.g.taggedBlocks("skills")) != 3 {
		t.Fatal("the read instruction was indexed as a Supertag item")
	}
	for _, text := range []string{"cobalt headings", "quoted reference data", "from @editor", "Compare headline formats"} {
		if !strings.Contains(job.Input, text) {
			t.Fatalf("missing %q from the explicitly requested reference: %s", text, job.Input)
		}
	}
	for _, text := range []string{"Use an unpublished name", "amber headings", "Agent: [["} {
		if strings.Contains(job.Input, text) {
			t.Fatalf("unexpected %q in shared request: %s", text, job.Input)
		}
	}
	q, _ := parseSupertagQuery("#skills | Agent = [[" + editorPage.name + "]]")
	if rows := a.querySupertags(q); len(rows) != 2 {
		t.Fatal("page-reference query did not match the same tag rows")
	}
	a.setAgentItemApproval(editorPage, a.agentItems(editorPage, kind)[0], false)
	if err := a.checkDailyAgentContext(record); err == nil {
		t.Fatal("a saved shared request remained retryable after revocation")
	}
	if grants := a.agentItems(researchPage, kind); len(grants) != 1 || grants[0].approved {
		t.Fatal("reading another agent's results changed the reader's ownership or approval")
	}
}

func TestAgentQueryMigrationPreservesLegacyGrantsAndExistingTags(t *testing.T) {
	const entryID = "9d809adb-49bd-40dd-b73b-d8ac6ac32b93"
	h := dailyHarness(t, map[string]string{
		"pages/agents___agent.md": "type:: agent\nagent-id:: " + defaultAgentID + "\nagent-items-version:: 1\n" +
			"- Instructions\n  agent-section:: instructions\n- Working notes [[Guide]]\n  agent-section:: memory\n" +
			"  - Intentionally untagged.\n- Skills\n  agent-section:: skills\n- Threads\n  agent-section:: threads\n",
		"pages/memories.md":     "- Supertag fields\n  supertag-template:: true\n  - Topic:\n",
		"pages/Agent memory.md": "- Supertag fields\n  supertag-template:: true\n  - Confidence:\n",
		"pages/Guide.md": "- Use clear captions #[[Agent memory]] #memories\n  id:: " + entryID +
			"\n  - Agent: [[agents/agent]]\n  - Confidence: High\n- Ordinary work notes #memories\n  - Topic: Work\n",
	})
	a := h.a
	note := a.g.find("agents/agent")
	source, block := a.g.block(entryID)
	kind := agentKind("memory")
	old := a.agentItemFor(note, kind, taggedBlock{p: source, b: block})
	a.daily.AgentItemGrants[old.grant().key()] = old.seal
	a.openAgentNote(defaultAgent(), false)
	h.tt.Frame()
	h.shown("#memories | Agent = @agent", "Working notes [[Guide]]", "Approved")
	if tagged := a.g.taggedBlocks("memories"); len(tagged) != 2 {
		t.Fatalf("canonical and alias tags duplicated objects or lost existing rows: %+v", tagged)
	}
	if entries := a.agentItems(note, kind); len(entries) != 1 || !entries[0].approved {
		t.Fatalf("migration changed the legacy permission or added another item: %+v", entries)
	}
	for _, field := range []string{"Agent", "Topic", "Confidence"} {
		if !strings.Contains(fieldNames(a.supertagFields("memories")), field) {
			t.Fatalf("expected %s in the combined shared table", field)
		}
	}
	if property(note.doc.Pre(), "agent-items-version") != "2" || len(agentSection(note, "memory").Children) != 2 {
		t.Fatal("the renamed branch lost its prior label or content")
	}
	if err := a.migrateAgentItems(note); err != nil || len(agentSection(note, "memory").Children) != 2 {
		t.Fatal("a second migration mutated the outline")
	}
}

func fieldNames(fields []supertagField) string {
	var names []string
	for _, field := range fields {
		names = append(names, field.name)
	}
	return strings.Join(names, ",")
}

func (h *harness) tabTo(label string) {
	h.t.Helper()
	for range 40 {
		for _, control := range h.tt.AccessAll() {
			if control.Name == label && control.Focused {
				return
			}
		}
		h.key(0, ui.KeyTab)
		h.tt.Frame()
	}
	h.t.Fatalf("could not focus %q from the keyboard", label)
}
