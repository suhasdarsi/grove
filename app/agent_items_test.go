package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

func TestAgentSupertagsMigrateExistingItemsOnlyOnce(t *testing.T) {
	const memoryID = "312a677a-84e2-4c83-829c-118a6193a314"
	h := dailyHarness(t, map[string]string{
		"pages/Release helper.md": "type:: agent\nagent-id:: " + defaultAgentID + "\n" +
			"- Instructions\n  agent-section:: instructions\n  - Use clear verbs.\n" +
			"- Memory\n  agent-section:: memory\n  - Use cobalt titles.\n    id:: " + memoryID +
			"\n    remembered-on:: 2026-12-01\n- Skills\n  agent-section:: skills\n" +
			"  - Release summary\n    - List changes.\n      - Label breaking changes.\n",
	})
	a := h.a
	page := a.g.find("Release helper")
	a.openAgentNote(defaultAgent(), false)
	h.tt.Frame()
	if page != a.shown || property(page.doc.Pre(), "agent-items-version") != "2" {
		t.Fatal("opening the agent note did not migrate it")
	}
	_, memory := a.g.block(memoryID)
	if memory == nil || agentItemTarget(memory) != page.name || property(memory, "remembered-on") != "2026-12-01" {
		t.Fatal("migration did not preserve memory identity and provenance")
	}
	if skills := a.g.taggedBlocks("Agent skill"); len(skills) != 1 || skills[0].p != page {
		t.Fatal("the migrated skill is missing from the actual Supertag index")
	}
	result, prompt, err := a.agentContext(defaultAgent(), "/skill Release summary: summarize")
	if err != nil || prompt != "summarize" || result.Memory != 1 ||
		!strings.Contains(result.Text, "Use clear verbs.") || !strings.Contains(result.Text, "Label breaking changes.") {
		t.Fatalf("migrated context: %+v %q %v", result, prompt, err)
	}
	for _, metadata := range []string{"#[[", "Agent:", "remembered-on"} {
		if strings.Contains(result.Text, metadata) {
			t.Fatalf("Supertag metadata leaked: %s", result.Text)
		}
	}
	if err := core.ApplyOps(page.doc, []core.Op{{Op: "set_content", At: page.doc.PathOf(memory), Content: "Use cobalt titles."}}); err != nil {
		t.Fatal(err)
	}
	a.dailyEdit(page)
	if err := a.dailySave(page); err != nil {
		t.Fatal(err)
	}
	a.closeAll()
	reopened, err := newApp(a.dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reopened.closeAll)
	reopened.startDailyFeature()
	result, _, err = reopened.agentContext(defaultAgent(), "check after reopening")
	if err != nil || result.Memory != 0 || len(reopened.g.taggedBlocks("Agent skill")) != 1 {
		t.Fatalf("reopening retagged or duplicated entries: %+v %v", result, err)
	}
}

func TestAgentSupertagsExternalApprovalRequiresExactSourceAndGuidance(t *testing.T) {
	h := dailyHarness(t, map[string]string{
		"pages/Project.md":         "- Project note\n  id:: " + agentTestAnchor + "\n",
		"pages/Guide.md":           "- Release checklist\n  - Use numbered headlines.\n    - Send a draft for review.\n",
		"pages/agents___editor.md": "- An ordinary note occupying the preferred path.\n",
	})
	a := h.a
	fakeCodex(t, h)
	h.tt.SetSize(1220, 1120)
	editor := addTestAgent(t, a.daily, "editor", "")
	research := addTestAgent(t, a.daily, "research", "")
	note, err := a.agentNote(editor)
	if err != nil {
		t.Fatal(err)
	}
	other, err := a.agentNote(research)
	if err != nil {
		t.Fatal(err)
	}
	guide := a.g.find("Guide")
	a.show(place{p: guide})
	h.editAt("Release checklist", runeLen("Release checklist"))
	h.typeEach(" #skills")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	block := guide.doc.Blocks[0]
	field, value := findSupertagField(block, agentField)
	if field == nil || value != "" || len(a.g.taggedBlocks("Agent skill")) > 1 {
		t.Fatal("tag picker did not make a real empty Agent field")
	}
	if err := core.ApplyOps(guide.doc, []core.Op{{Op: "set_content", At: guide.doc.PathOf(field), Content: "Agent: [[agents/editor]]"}}); err != nil {
		t.Fatal(err)
	}
	a.stopEditing()
	a.dailyEdit(guide)
	if err := a.dailySave(guide); err != nil {
		t.Fatal(err)
	}
	if len(a.agentItems(note, agentKind("skills"))) != 0 {
		t.Fatal("an ordinary page in the preferred location was mistaken for the typed agent note")
	}
	if err := core.ApplyOps(guide.doc, []core.Op{{Op: "set_content", At: guide.doc.PathOf(field), Content: "Agent: [[" + note.name + "]]"}}); err != nil {
		t.Fatal(err)
	}
	a.dailyEdit(guide)
	if err := a.dailySave(guide); err != nil {
		t.Fatal(err)
	}
	a.openAgentNote(editor, false)
	h.tt.Frame()
	h.shown("Release checklist #skills", "Pending approval", "Open original in Guide", "Threads")
	h.shown("#instructions | Agent = @editor", "#memories | Agent = @editor", "#skills | Agent = @editor")
	if _, _, err := a.agentContext(editor, "/skill Release checklist: review"); err == nil {
		t.Fatal("an external skill was usable before its approval")
	}
	h.click("Open original in Guide")
	h.tt.Frame()
	if a.shown != guide || a.zoom != block {
		t.Fatal("Source link did not open the underlying tagged block")
	}
	h.shown("Agent", note.name)
	a.openAgentNote(editor, false)
	h.tt.Frame()
	h.tabTo("Approve")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.shown("Approved")
	h.notShown("Revoke access")
	if _, visible := h.tt.AccessByRole(ui.RoleButton, "Approve"); visible {
		t.Fatal("the approval button stayed visible after approval")
	}
	job := submitTestInstruction(t, h, agentTestAnchor, "@editor /skill Release checklist: review")
	finishFakeDaily(t, h)
	input := a.daily.agentThreadAt(job.ID).Job.Input
	if !strings.Contains(input, "Send a draft for review.") || strings.Contains(input, "Agent:") || strings.Contains(input, "#[[") {
		t.Fatalf("provider did not get exactly the effective approved guidance: %s", input)
	}
	editor.Handle = "reviewer"
	editor, err = a.daily.saveAgent(editor)
	if err != nil {
		t.Fatal(err)
	}
	if !a.renamePage(note, "Release editor instructions") {
		t.Fatalf("renaming the typed page failed: %s", a.notice)
	}
	path := a.daily.path
	a.closeAll()
	reopened, err := newApp(a.dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reopened.closeAll)
	reopenDaily(t, reopened, path)
	result, _, err := reopened.agentContext(editor, "/skill Release checklist: review")
	if err != nil || !strings.Contains(result.Text, "Send a draft for review.") {
		t.Fatalf("agent rename or restart lost approval: %+v %v", result, err)
	}
	if _, _, err := reopened.agentContext(research, "/skill Release checklist: review"); err == nil {
		t.Fatal("the other agent received an unassigned skill")
	}
	guide = reopened.g.find("Guide")
	guidePath := filepath.Join(reopened.dir, guide.rel)
	raw, err := os.ReadFile(guidePath)
	if err != nil {
		t.Fatal(err)
	}
	edit := func(text string) {
		t.Helper()
		if err := os.WriteFile(guidePath, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	edit(strings.Replace(string(raw), "Send a draft for review.", "Review a new version first.", 1))
	if _, _, err := reopened.agentContext(editor, "/skill Release checklist: review"); err == nil {
		t.Fatal("editing nested guidance on disk kept an old grant usable")
	}
	edit(strings.Replace(string(raw), "[["+note.name+"]]", "[["+other.name+"]]", 1))
	if err := reopened.refreshAgentItemPage(guide); err != nil {
		t.Fatal(err)
	}
	if _, _, err := reopened.agentContext(research, "/skill Release checklist: review"); err == nil {
		t.Fatal("a grant moved to a different agent when the field changed")
	}
	edit(string(raw))
	if err := reopened.refreshAgentItemPage(guide); err != nil {
		t.Fatal(err)
	}
	h = &harness{t: t, a: reopened, tt: ui.NewTester(reopened.view, 1220, 1120)}
	reopened.openAgentNote(editor, false)
	h.tt.Frame()
	if err := h.tt.RightClick("Release checklist #skills"); err != nil {
		t.Fatal(err)
	}
	if choices := h.tt.Menu(); len(choices) != 1 || choices[0] != "Revoke access" {
		t.Fatalf("the approved result has the wrong context actions: %v", choices)
	}
	h.tt.CloseMenu()
	h.tabTo("Open original block")
	h.key(ui.Shift, ui.KeyF10)
	h.chooseMenu("Revoke access")
	h.tt.Frame()
	h.shown("Pending approval")
	if _, _, err := reopened.agentContext(editor, "/skill Release checklist: review"); err == nil {
		t.Fatal("the revoked skill was still loaded")
	}
}

func TestAgentSupertagNoteAddUsesEditableOriginal(t *testing.T) {
	h := dailyHarness(t, nil)
	a := h.a
	h.tt.SetSize(1200, 1080)
	a.openAgentNote(defaultAgent(), false)
	h.tt.Frame()
	h.shown("#memories | Agent = @agent", "0 of 100 memory entries loaded", "Threads")
	memory := agentSection(a.shown, "memory")
	a.toggleLater(a.shown, memory, a.now, true)
	h.tt.Advance(time.Second)
	h.editAt(memory.Content, runeLen(memory.Content))
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if memory.Collapsed || len(memory.Children) != 1 || a.editing != memory.Children[0] || a.zoom != nil {
		t.Fatal("Enter did not expand the branch and focus a real entry in the outline")
	}
	h.key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	memory = agentSection(a.shown, "memory")
	if !memory.Collapsed || len(memory.Children) != 0 {
		t.Fatal("Undo did not restore the empty, collapsed query")
	}
	h.key(0, ui.KeyEscape)
	if err := h.tt.RightClick(memory.Content); err != nil {
		t.Fatal(err)
	}
	h.chooseMenu("Add memory")
	if memory.Collapsed || len(memory.Children) != 1 || a.editing != memory.Children[0] {
		t.Fatal("query context menu did not focus its real new item")
	}
	h.tt.Type("Use short titles.")
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	if err := a.dailySave(a.shown); err != nil {
		t.Fatal(err)
	}
	ctx, _, err := a.agentContext(defaultAgent(), "check")
	if err != nil || ctx.Memory != 1 || !strings.Contains(ctx.Text, "Use short titles.") {
		t.Fatalf("the new original did not produce a usable memory: %+v %v", ctx, err)
	}
}

func TestAgentSupertagEnterDoesNotCreateForAnotherOwner(t *testing.T) {
	h := dailyHarness(t, nil)
	a := h.a
	editor := addTestAgent(t, a.daily, "editor", "")
	other, err := a.agentNote(editor)
	if err != nil {
		t.Fatal(err)
	}
	a.openAgentNote(defaultAgent(), false)
	h.tt.Frame()
	memory := agentSection(a.shown, "memory")
	h.editAt(memory.Content, runeLen(memory.Content))
	h.key(ui.Cmd, ui.KeyA)
	h.tt.Type("#memories | Agent = @editor")
	h.key(0, ui.KeyEscape)
	h.editAt(memory.Content, runeLen(memory.Content))
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if a.editing == nil || a.editing == memory || len(memory.Children) != 0 || len(a.agentItems(other, agentKind("memory"))) != 0 {
		t.Fatal("a query of another agent's collection created an assigned item")
	}
}

func TestAgentSupertagPreviews(t *testing.T) {
	out := os.Getenv("GROVE_AGENT_ITEM_SHOTS")
	if out == "" {
		t.Skip("set GROVE_AGENT_ITEM_SHOTS to render previews")
	}
	for _, dark := range []bool{false, true} {
		h := dailyHarness(t, map[string]string{
			"pages/Queries.md":  "- #projects | Status = Active\n",
			"pages/projects.md": "- Supertag fields\n  supertag-template:: true\n  - Status:\n",
			"pages/Launch plan.md": "- Use short product names #[[Agent memory]]\n  - Agent: [[agents/editor]]\n" +
				"- Release checklist #[[Agent skill]]\n  - Explain changes users will notice.\n  - Agent: [[agents/editor]]\n" +
				"- Prepare the launch #projects\n  - Status: Active\n",
		})
		a := h.a
		h.tt.SetSize(1220, 1020)
		h.tt.SetScale(1.5)
		h.tt.SetTitleBar(lightsBar)
		h.tt.SetDark(dark)
		editor := addTestAgent(t, a.daily, "editor", "")
		a.daily.agentProviders[codexAgent] = agentProviderStatus{Status: "Not signed in"}
		a.openAgentNote(editor, false)
		capture := func(name string, want ...string) {
			t.Helper()
			h.tt.Advance(300 * time.Millisecond)
			for _, caption := range want {
				onScreen(t, h, 1.5, caption, 0)
			}
			file, err := os.Create(filepath.Join(out, name+"-"+pick(dark, "dark", "light")+".png"))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(file, h.tt.Image())
			if closeErr := file.Close(); err == nil {
				err = closeErr
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		h.tt.Frame()
		h.click("Approve")
		capture("agent-query-outline", "#instructions | Agent = @editor", "#memories | Agent = @editor", "#skills | Agent = @editor",
			"Use short product names #memories", "Approved", "Pending approval", "Approve", "Threads")
		h.notShown("agent-items-version")
		h.click("Supertags")
		h.tt.Frame()
		h.click("#memories")
		capture("agent-query-table", "Agent", "Tagged block", "Use short product names #memories", "@editor", "Add field")
		a.navigate(place{p: a.g.find("Queries")})
		capture("ordinary-supertag-query", "#projects | Status = Active", "Prepare the launch #projects", "Open original in Launch plan")
		h.click("Open original in Launch plan")
		capture("query-original-block", "Prepare the launch #projects", "Status", "Active")
		a.openAgentNote(defaultAgent(), false)
		capture("agent-empty-query", "#memories | Agent = @agent", "No matching blocks")
	}
}

func TestAgentSupertagAssignmentsScopeInstructionsAndMemories(t *testing.T) {
	h := dailyHarness(t, map[string]string{
		"pages/Project.md": "- Project note\n  id:: " + agentTestAnchor + "\n" +
			"- TODO Original release task\n  id:: " + defaultTestTask + "\n" +
			"  - Planning notes #[[Agent instruction]]\n    - Agent: [[agents/editor]]\n    - Sort headings by impact.\n" +
			"    - Use code names #[[Agent memory]]\n      - Agent: [[agents/agent]]\n",
	})
	a := h.a
	fakeCodex(t, h)
	editor := addTestAgent(t, a.daily, "editor", "")
	editorNote, err := a.agentNote(editor)
	if err != nil {
		t.Fatal(err)
	}
	builtIn, err := a.agentNote(defaultAgent())
	if err != nil {
		t.Fatal(err)
	}
	instruction := a.agentItems(editorNote, agentKind("instructions"))
	if len(instruction) != 2 || instruction[1].approved {
		t.Fatalf("expected the local instruction and a pending external one: %+v", instruction)
	}
	memories := a.agentItems(builtIn, agentKind("memory"))
	if len(memories) != 1 || memories[0].approved {
		t.Fatalf("expected one pending external memory: %+v", memories)
	}
	a.setAgentItemApproval(editorNote, instruction[1], true)
	a.setAgentItemApproval(builtIn, memories[0], true)
	child := submitTestInstruction(t, h, agentTestAnchor, "@editor Draft a short release")
	finishFakeDaily(t, h)
	named := a.daily.agentThreadAt(child.ID).Job.Input
	if !strings.Contains(named, "Sort headings by impact.") || strings.Contains(named, "Use code names") || strings.Contains(named, "Agent:") {
		t.Fatalf("named job carried the wrong guidance: %s", named)
	}
	submitTestInstruction(t, h, defaultTestTask, "@agent")
	waitDefaultTurn(t, h)
	job := a.daily.Records[defaultTestTask].Job
	if !strings.Contains(job.Input, "Use code names") || strings.Contains(job.Input, "Sort headings by impact.") || strings.Contains(job.Input, "Agent:") {
		t.Fatalf("legacy task job carried the wrong guidance: %s", job.Input)
	}
}

func TestAgentSupertagRevocationBlocksQueuedProviderRun(t *testing.T) {
	h := dailyHarness(t, map[string]string{
		"pages/Project.md": "- Project note\n  id:: " + agentTestAnchor + "\n",
		"pages/Guide.md":   "- Use a numbered list #[[Agent memory]]\n  - Agent: [[agents/editor]]\n",
	})
	a := h.a
	editor := addTestAgent(t, a.daily, "editor", "")
	note, err := a.agentNote(editor)
	if err != nil {
		t.Fatal(err)
	}
	current := func() agentItem { return a.agentItems(note, agentKind("memory"))[0] }
	a.setAgentItemApproval(note, current(), true)
	a.daily.planning = make(chan codexResult)
	child := submitTestInstruction(t, h, agentTestAnchor, "@editor Draft an outline")
	job := a.daily.agentThreadAt(child.ID).Job
	if job.State != "Queued" || !strings.Contains(job.Input, "Use a numbered list") {
		t.Fatalf("expected a queued job with the original approval: %+v", job)
	}
	a.setAgentItemApproval(note, current(), false)
	a.daily.planning = nil
	h.tt.Frame()
	if job.State != "Failed" || !strings.Contains(job.Error, "approval changed") || a.daily.finished != nil {
		t.Fatalf("the job started after its approval was revoked: %+v", job)
	}
}
