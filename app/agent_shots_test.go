package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"grove/core"
)

func TestAgentShots(t *testing.T) {
	out := os.Getenv("GROVE_AGENT_SHOTS")
	if out == "" {
		t.Skip("set GROVE_AGENT_SHOTS to render the headless agent screens")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{false, true} {
		mode := pick(dark, "dark", "light")
		h := dailyHarness(t, map[string]string{"pages/Release.md": "- Draft the rollout announcement\n  id:: " + agentTestAnchor + "\n"})
		h.tt.SetSize(1240, 980)
		h.tt.SetScale(1.5)
		h.tt.SetTitleBar(lightsBar)
		h.tt.SetDark(dark)
		h.tt.Frame()
		capture := func(name string, want ...string) {
			t.Helper()
			h.tt.Frame()
			h.tt.Advance(300 * time.Millisecond)
			file, err := os.Create(filepath.Join(out, name+"-"+mode+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(file, h.tt.Image()); err != nil {
				file.Close()
				t.Fatal(err)
			}
			if err := file.Close(); err != nil {
				t.Fatal(err)
			}
			mustShow(t, h, 1.5, name, want)
		}
		s := h.a.daily
		fakeCodex(t, h)
		s.agentProviders[codexAgent] = agentProviderStatus{Status: "Signed in with ChatGPT", Ready: true, Models: []agentModel{
			{ID: "codex-sample", Name: "Codex sample default", IsDefault: true},
			{ID: "codex-sample-fast", Name: "Codex sample fast"},
		}}
		s.agentProviders[claudeAgent] = agentProviderStatus{Status: "API key needed"}
		h.click("Agents")
		capture("01-empty", "No named agents yet", "@agent")
		editor, err := s.saveAgent(agentProfile{Handle: "editor", Name: "Copy Editor", Role: "Tightens internal release notes", Engine: codexAgent, Instructions: "Use short sentences. Preserve dates, names, and decisions."})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.saveAgent(agentProfile{Handle: "researcher", Name: "Researcher", Role: "Summarizes saved rollout references", Engine: claudeAgent}); err != nil {
			t.Fatal(err)
		}
		h.a.navigate(place{p: h.a.g.find("Release")})
		first := submitTestInstruction(t, h, agentTestAnchor, "@editor /edit Tighten this announcement title")
		finishFakeDaily(t, h)
		h.a.navigate(place{agents: true})
		capture("02-directory", "@editor", "@researcher", "New agent")
		h.shown("Claude API · API key needed")
		h.click("@editor")
		capture("03-profile", "Copy Editor", "Open in note", "Needs your review")
		wiki := mcpTaskSource{Server: "release-wiki", Endpoint: "https://example.org/mcp", AgentRead: true, Kind: "Resource", Target: "wiki://releases/checklist"}
		s.Sources = []mcpTaskSource{wiki}
		s.AppChecks = map[string]appCheck{wiki.recordKey(): {Resources: 1}}
		editor.Connections = []string{wiki.recordKey()}
		if _, err := s.saveAgent(editor); err != nil {
			t.Fatal(err)
		}
		h.click("Agent settings")
		capture("04-assignment", "Model ID (optional)", "Connection checked", "Draft replies only")
		h.click("Choose model")
		capture("11-codex-models", "Codex sample fast", "Model ID (optional)")
		h.click("Cancel")
		h.a.openAgentTab("Agent")
		capture("05-auth", "Sign in again", "API key needed")
		h.shown("Signed in with ChatGPT")
		h.a.settingsTab = "Apps"
		s.openSourceSetup(wiki)
		capture("06-app-setup", "Connection name", "Agents that can use this app")
		h.a.settingsOpen = false
		h.a.focusDaily(first.ID)
		capture("07-proposal", "Continue thread", "Apply proposed edit", "Dismiss proposal", "Before", "After")
		h.click("Apply proposed edit")
		capture("10-applied", "Edit applied · Undo with ⌘Z", "Continue thread")
		h.click("Continue thread")
		if h.a.editing == nil || h.a.text != "@editor + " {
			t.Fatalf("follow-up was not inserted for editing: %q", h.a.text)
		}
		capture("12-follow-up", "Continue thread", "block")
		page, anchor := h.a.g.block(agentTestAnchor)
		h.a.focusDaily(agentTestAnchor)
		h.tt.Frame()
		child := core.AppendBlock(page.doc, anchor, "")
		h.a.dailyEdit(page)
		h.a.edit(child, 0)
		h.tt.Frame()
		h.tt.Type("@ed")
		capture("08-picker", "Suggestions@30", "@editor")
		h.click("Agents")
		h.tt.Frame()
		h.click("New agent")
		h.tt.Frame()
		fillSourceField(h, "Display name", "Second Editor")
		fillSourceField(h, "Mention handle", "editor")
		h.click("Save agent")
		capture("09-duplicate", "That agent handle is already taken.", "Note editor", "Research assistant")
		h.click("Cancel")
		h.click("@researcher")
		h.tt.Frame()
		h.click("Agent settings")
		s.agentProviders[claudeAgent] = agentProviderStatus{Status: "API key verified", Ready: true, Models: []agentModel{
			{ID: "claude-sample", Name: "Claude sample model"},
		}}
		h.a.settingsExpanded = ""
		h.tt.Frame()
		h.click("Choose model")
		capture("13-claude-models", "Claude sample model", "Newest available Claude model", "Draft replies only")
		memory := submitTestInstruction(t, h, agentTestAnchor, "@editor remember that release summaries use bullets")
		h.a.focusDaily(memory.ID)
		capture("14-memory-saved", "Grove status: Saved to", "Undo memory change", "Open memory")
		h.a.openAgentNote(s.Agents[editor.ID], false)
		capture("15-agent-note", "Copy Editor", "Instructions", "1 of 100 memory entries loaded", "Skills", "Updated by Grove")
		suggestion := submitTestInstruction(t, h, agentTestAnchor, "@editor /feedback The draft was too long")
		if s.finished != nil {
			finishFakeDaily(t, h)
		}
		h.a.focusDaily(suggestion.ID)
		capture("16-memory-suggestion", "Suggested memory", "Save to memory", "Dismiss suggestion", "Memory (1)")
	}
}
