package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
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
		s.agentStatus = "Signed in with ChatGPT"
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
		h.shown("Claude · Unavailable")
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
		capture("04-assignment", "Model ID (optional)", "Remove release-wiki · Checked")
		h.click("Cancel")
		h.a.openAgentTab("Agent")
		capture("05-auth", "Sign in again", "Claude runtime unavailable")
		h.shown("Signed in with ChatGPT")
		h.a.settingsTab = "Apps"
		s.openSourceSetup(wiki)
		capture("06-app-setup", "Connection name", "Agents that can use this app")
		h.a.settingsOpen = false
		h.a.focusDaily(first.ID)
		capture("10-thread", "Continue thread", "Revised project note")
		h.click("More")
		capture("07-thread-apply", "Apply proposed edit", "Dismiss proposal")
		h.tt.Key(0, ui.KeyEscape)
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
		capture("09-duplicate", "That agent handle is already taken.")
	}
}
