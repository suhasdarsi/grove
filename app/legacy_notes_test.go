package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Notes written while Grove still had agents: prompts, replies, status
// lines, the typed agent note and imported tasks. Grove reads them as the
// plain Markdown they are.
var legacyNotes = map[string]string{
	"pages/agents___editor.md": "type:: agent\nagent-id:: 0b6d7c55-1c3f-4c3e-9a51-6f2d2f6f1c11\nagent-items-version:: 2\n\n" +
		"- Instructions\n  agent-section:: instructions\n  - #instructions | Agent = @editor\n" +
		"- Memory\n  agent-section:: memory\n" +
		"  - Prefers short captions #memories\n    remembered-from:: ((6f1b2a9e-0000-4000-8000-000000000001))\n    - Agent: [[agents/editor]]\n" +
		"- Threads\n  agent-section:: threads\n",
	"pages/Project.md": "- Project note\n\tid:: 6f1b2a9e-0000-4000-8000-000000000001\n" +
		"\t- @editor Draft three headline options\n" +
		"\t\t- Codex: Here are three options:\n\t\t\t- Option A\n\t\t\t- Option B\n" +
		"\t\t- Grove status: Delivered\n" +
		"\t- @agent /read #skills | Agent = @editor :: Compare formats\n\t\t- Claude: Compared.\n" +
		"- TODO Reply to the venue #[[Action Item]]\n\tid:: 4c1f7e1a-2b3d-4e5f-8a9b-0c1d2e3f4a5b\n" +
		"\tgrove-source-id:: 4c1f7e1a-2b3d-4e5f-8a9b-0c1d2e3f4a5b\n\tgrove-mcp-task:: true\n\tgrove-source-proposal:: true\n" +
		"\t- Captured: 2026-11-28\n\t- Due: 2026-11-30\n\t- Source: https://example.org/t/4\n" +
		"\t- Why it matters: the date is not confirmed\n" +
		"\t- Grove suggestion: Agent can handle — Prepare a draft for you to edit.\n" +
		"- TODO Plain due task\n\t- Due: 2026-11-30\n",
}

func TestOldAgentNotesLoadShowAndStayByteForByte(t *testing.T) {
	for rel, content := range legacyNotes {
		if got := string(core.Serialize(core.ParseBytes([]byte(content)))); got != content {
			t.Fatalf("%s does not round-trip:\ngot:  %q\nwant: %q", rel, got, content)
		}
	}
	h := dailyHarness(t, legacyNotes)
	stamps := map[string]time.Time{}
	for rel := range legacyNotes {
		st, err := os.Stat(filepath.Join(h.a.dir, rel))
		if err != nil {
			t.Fatal(err)
		}
		stamps[rel] = st.ModTime()
	}

	// Today carries both due tasks, as projected rows; their page is not touched.
	h.a.show(place{journal: true})
	h.tt.SetSize(1200, 900)
	h.tt.Frame()
	h.shown("Reply to the venue", "Plain due task")
	h.a.show(place{p: h.a.g.find("agents/editor")})
	h.tt.Frame()
	h.shown("Instructions", "Prefers short captions", "agent-section")
	h.notShown("Agents")
	h.a.show(place{p: h.a.g.find("Project")})
	h.tt.Frame()
	h.shown("@editor Draft three headline options", "Codex: Here are three options:", "Grove status: Delivered", "Claude: Compared.", "grove-mcp-task")
	h.tt.Advance(time.Second)
	h.a.flushNow()
	for rel, content := range legacyNotes {
		path := filepath.Join(h.a.dir, rel)
		data, err := os.ReadFile(path)
		if err != nil || string(data) != content {
			t.Fatalf("%s changed without an edit: %q, %v", rel, data, err)
		}
		if st, _ := os.Stat(path); !st.ModTime().Equal(stamps[rel]) {
			t.Fatalf("%s was rewritten without an edit", rel)
		}
	}

	// An edit changes its own line and nothing else.
	h.click("Option A")
	h.tt.Type("!")
	h.key(0, ui.KeyEscape)
	want := strings.Replace(legacyNotes["pages/Project.md"], "- Option A\n", "- Option A!\n", 1)
	h.wantFile(want)
}
