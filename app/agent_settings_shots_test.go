package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestAgentSettingsShots renders the agent identity screens, light and dark:
// the Agents list with avatars, the built-in agent's settings, a named
// agent's settings with a reasoning level, and a reply row.
func TestAgentSettingsShots(t *testing.T) {
	out := os.Getenv("GROVE_AGENT_SETTINGS_SHOTS")
	if out == "" {
		t.Skip("set GROVE_AGENT_SETTINGS_SHOTS to render the agent settings screens")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{false, true} {
		mode := pick(dark, "dark", "light")
		h := dailyHarness(t, map[string]string{"pages/Release.md": "- Draft the rollout announcement\n  id:: " + agentTestAnchor + "\n"})
		h.tt.SetSize(1240, 1180)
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
		h.a.pickAvatar = func() string { return "" } // shows "Choose image…"; never opened here
		fakeCodex(t, h)
		efforts := []string{"low", "medium", "high", "xhigh"}
		s.agentProviders[codexAgent] = agentProviderStatus{Status: "Signed in with ChatGPT", Ready: true, Models: []agentModel{
			{ID: "codex-sample", Name: "Codex sample default", IsDefault: true, Efforts: efforts, DefaultEffort: "medium"},
			{ID: "codex-sample-fast", Name: "Codex sample fast", Efforts: efforts[:3], DefaultEffort: "low"},
		}}
		s.agentProviders[claudeAgent] = agentProviderStatus{Status: "API key needed"}

		picked := filepath.Join(t.TempDir(), "editor.png")
		writeTestPNG(t, picked)
		file, err := selectAttachment(picked)
		if err != nil {
			t.Fatal(err)
		}
		root, err := os.OpenRoot(h.a.dir)
		if err != nil {
			t.Fatal(err)
		}
		if err := saveAttachment(root, file); err != nil {
			t.Fatal(err)
		}
		_ = root.Close()
		editor, err := s.saveAgent(agentProfile{Handle: "editor", Name: "Copy Editor", Role: "Tightens internal release notes",
			Engine: codexAgent, Model: "codex-sample-fast", Effort: "high", Avatar: avatarImagePrefix + file.asset,
			Instructions: "Use short sentences. Preserve dates, names, and decisions."})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.saveAgent(agentProfile{Handle: "researcher", Name: "Researcher", Role: "Summarizes saved rollout references", Engine: claudeAgent}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.saveDefaultAgent(agentProfile{ID: defaultAgentID, Name: "Grove helper", Role: "Picks up task hand-offs", Avatar: "🌱"}); err != nil {
			t.Fatal(err)
		}
		h.a.navigate(place{p: h.a.g.find("Release")})
		submitTestInstruction(t, h, agentTestAnchor, "@editor Tighten this announcement title")
		finishFakeDaily(t, h)
		h.a.navigate(place{agents: true})
		capture("01-agents-list", "@agent", "Filter agents", "@editor", "@researcher")
		h.click("Edit settings for @agent")
		capture("02-built-in-settings", "Display name", "so existing notes keep working.",
			"The built-in agent runs on Codex.", "Reasoning", "Save agent")
		h.click("Cancel")
		h.a.navigate(place{agents: true, agentID: editor.ID})
		h.a.editAgentProfile(s.Agents[editor.ID])
		capture("03-named-settings", "Mention handle", "Remove avatar", "Reasoning", "High", "Note access")
		h.a.daily.agentDraft = agentProfile{}
		h.a.navigate(place{p: h.a.g.find("Release")})
		capture("04-reply-row", "@editor", "Draft the rollout announcement")
	}
}
