package main

import (
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// A file written by Grove 0.10.2 has no avatar, reasoning level or built-in
// entry. It must load and save back with the same keys and values.
func TestAgentSettingsReadOlderFileUnchanged(t *testing.T) {
	old := `{"Sources":null,"MCPTaskIDs":null,"ReviewedContext":null,"PlanPending":null,"Imported":null,"Records":null,
"Agents":{"a1":{"ID":"a1","Handle":"editor","Name":"Editor","Role":"Edits notes","Instructions":"","Engine":"codex","Model":"",
"Connections":null,"Aliases":null,"Archived":false,"ReadOnly":false,"MemoryDisabled":false,"SuggestionsDisabled":false,"NoteInitialized":true}}}`
	var disk dailyDisk
	if err := json.Unmarshal([]byte(old), &disk); err != nil {
		t.Fatal(err)
	}
	again, err := json.Marshal(disk)
	if err != nil {
		t.Fatal(err)
	}
	var before, after map[string]any
	_ = json.Unmarshal([]byte(old), &before)
	_ = json.Unmarshal(again, &after)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("an older file changed on save:\n%s\n%s", old, again)
	}
	// An older Grove decodes the new fields into its own shapes and ignores them.
	type olderProfile struct {
		ID, Handle, Name, Role, Instructions, Engine, Model string
	}
	var olderDisk struct{ Agents map[string]olderProfile }
	disk.Agents["a1"] = agentProfile{ID: "a1", Handle: "editor", Name: "Editor", Engine: codexAgent, Avatar: "🦊", Effort: "high"}
	disk.DefaultAgent = &defaultAgentSettings{Name: "Helper", Avatar: "🌱"}
	newer, _ := json.Marshal(disk)
	if err := json.Unmarshal(newer, &olderDisk); err != nil || olderDisk.Agents["a1"].Handle != "editor" {
		t.Fatalf("an older reader could not load the new file: %v", err)
	}
}

func TestBuiltInAgentEditsPersistAndKeepItsHandle(t *testing.T) {
	h := dailyHarness(t, nil)
	s := h.a.daily
	if !reflect.DeepEqual(s.builtInAgent(), defaultAgent()) {
		t.Fatal("the built-in agent changed without edits")
	}
	if _, err := s.saveDefaultAgent(agentProfile{ID: defaultAgentID, Name: "Helper", Avatar: "ab"}); err == nil {
		t.Fatal("letters were accepted as an avatar")
	}
	if _, err := s.saveDefaultAgent(agentProfile{ID: defaultAgentID, Name: "Helper", Effort: "Very High"}); err == nil {
		t.Fatal("an invented reasoning level was accepted")
	}
	if _, err := s.saveDefaultAgent(agentProfile{ID: defaultAgentID, Name: "Helper", Role: "Runs my hand-offs", Avatar: "🌱",
		Model: "fixture-other", Effort: "low", Handle: "renamed", Engine: claudeAgent}); err != nil {
		t.Fatal(err)
	}
	reopenDaily(t, h.a, s.path)
	s = h.a.daily
	p, ok := s.agentByHandle("agent")
	if !ok || p.ID != defaultAgentID || p.Handle != "agent" || p.Engine != codexAgent || p.Name != "Helper" ||
		p.Role != "Runs my hand-offs" || p.Avatar != "🌱" || p.Model != "fixture-other" || p.Effort != "low" {
		t.Fatalf("the built-in edits did not persist with a fixed handle and engine: %+v", p)
	}
	if byID, _ := s.agentProfileByID(defaultAgentID); !reflect.DeepEqual(byID, p) {
		t.Fatal("lookups by id and handle disagree")
	}
	// An emptied description stays empty after reloading.
	if _, err := s.saveDefaultAgent(agentProfile{ID: defaultAgentID, Name: "Helper"}); err != nil {
		t.Fatal(err)
	}
	reopenDaily(t, h.a, s.path)
	if p := h.a.daily.builtInAgent(); p.Role != "" || p.Name != "Helper" {
		t.Fatalf("an emptied description came back: %+v", p)
	}
	// Restoring the defaults removes the entry.
	base := defaultAgent()
	if _, err := h.a.daily.saveDefaultAgent(base); err != nil || h.a.daily.DefaultAgent != nil {
		t.Fatalf("default values left an entry: %v %+v", err, h.a.daily.DefaultAgent)
	}
}

func TestAgentAvatarValues(t *testing.T) {
	for avatar, ok := range map[string]bool{
		"": true, "🦊": true, "👩‍💻": true, "🇮🇳": true, "image:" + strings.Repeat("a", 64) + ".png": true,
		"ab": false, "🦊 🦊": false, "image:../x.png": false, "image:/tmp/x.png": false, strings.Repeat("🦊", 13): false,
	} {
		if validAvatar(avatar) != ok {
			t.Errorf("validAvatar(%q) = %t", avatar, !ok)
		}
	}
}

func writeTestPNG(t *testing.T, path string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			img.Set(x, y, color.RGBA{uint8(40 + 6*x), 120, uint8(200 - 5*y), 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// A picked image is copied into the graph's image folder; the profile saves
// its content name, never the picked path. Removing it takes one action.
func TestAgentAvatarImageIsCopiedIntoGraph(t *testing.T) {
	h := dailyHarness(t, nil)
	s := h.a.daily
	p := addTestAgent(t, s, "editor", "")
	picked := filepath.Join(t.TempDir(), "face.png")
	writeTestPNG(t, picked)
	h.a.pickAvatar = func() string { return picked }
	h.tt.SetSize(1240, 1600)
	h.tt.Frame()
	h.a.navigate(place{agents: true, agentID: p.ID})
	h.a.editAgentProfile(p)
	h.tt.Frame()
	h.click("Choose image…")
	deadline := time.Now().Add(5 * time.Second)
	for h.a.avatarSelection != nil && time.Now().Before(deadline) {
		h.tt.Advance(120 * time.Millisecond)
	}
	avatar := s.agentDraft.Avatar
	name, ok := strings.CutPrefix(avatar, avatarImagePrefix)
	if !ok || !imageName.MatchString(name) || strings.Contains(avatar, picked) {
		t.Fatalf("the avatar was not stored as a graph image: %q (%s)", avatar, s.agentError)
	}
	if _, err := os.Stat(filepath.Join(h.a.dir, imageFolder, name)); err != nil {
		t.Fatalf("the image was not copied into the graph: %v", err)
	}
	h.click("Save agent")
	h.tt.Frame()
	if s.Agents[p.ID].Avatar != avatar {
		t.Fatalf("the avatar did not save: %+v", s.Agents[p.ID])
	}
	h.a.navigate(place{agents: true, agentID: p.ID})
	h.a.editAgentProfile(s.Agents[p.ID])
	h.tt.Frame()
	h.click("Remove avatar")
	h.tt.Frame()
	h.click("Save agent")
	h.tt.Frame()
	if s.Agents[p.ID].Avatar != "" {
		t.Fatal("one action did not remove the avatar")
	}
}

func loadFakeCodexCatalog(t *testing.T, h *harness) {
	t.Helper()
	s := h.a.daily
	h.click("Agents")
	h.tt.Frame()
	if pending := s.providerResults[codexAgent]; pending != nil {
		select {
		case result := <-pending:
			pending <- result
		case <-time.After(5 * time.Second):
			t.Fatal("Codex model discovery did not finish")
		}
	}
	h.tt.Advance(150 * time.Millisecond)
	catalog := s.agentProviders[codexAgent]
	if !catalog.Ready || len(catalog.Models) != 2 || len(catalog.Models[0].Efforts) != 0 ||
		!slices.Equal(catalog.Models[1].Efforts, []string{"low", "medium", "high"}) || catalog.Models[1].DefaultEffort != "medium" {
		t.Fatalf("the Codex catalog did not carry reasoning levels: %+v", catalog)
	}
}

func lastTurnParams(t *testing.T, root string) string {
	t.Helper()
	raw, _ := os.ReadFile(filepath.Join(root, "fake-turn-params"))
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	return lines[len(lines)-1]
}

// The level picked in the form is saved and sent with each run; Default sends
// nothing, and a model without levels shows no choice.
func TestAgentReasoningLevelReachesCodex(t *testing.T) {
	files := defaultTestGraph()
	files["pages/Project.md"] += "- Release note\n  id:: " + agentTestAnchor + "\n"
	h := dailyHarness(t, files)
	root := fakeCodex(t, h)
	s := h.a.daily
	p := addTestAgent(t, s, "editor", "")
	h.tt.SetSize(1240, 1600)
	h.tt.Frame()
	loadFakeCodexCatalog(t, h)
	h.click("Edit settings for @editor")
	h.tt.Frame()
	if h.tt.HasText("Extra high") || h.tt.HasText("High") {
		t.Fatal("reasoning levels were offered for a model that reports none")
	}
	h.click("Choose model")
	h.tt.Advance(150 * time.Millisecond)
	h.click("Other model")
	h.tt.Frame()
	if !h.tt.HasText("Default sends no level; Other model uses Medium.") {
		t.Fatalf("the Default level did not name the model's own level: %q", h.tt.Texts())
	}
	h.click("High")
	h.tt.Frame()
	h.click("Save agent")
	h.tt.Frame()
	if got := s.Agents[p.ID]; got.Model != "fixture-other" || got.Effort != "high" {
		t.Fatalf("the reasoning level did not save: %+v", got)
	}
	submitTestInstruction(t, h, agentTestAnchor, "@editor Draft a short release")
	finishFakeDaily(t, h)
	if got := lastTurnParams(t, root); got != "model=fixture-other effort=high sent=true" {
		t.Fatalf("the named agent's level did not reach Codex: %q", got)
	}
	// Default: no level leaves the turn without an effort key.
	saved := s.Agents[p.ID]
	saved.Effort = ""
	if _, err := s.saveAgent(saved); err != nil {
		t.Fatal(err)
	}
	submitTestInstruction(t, h, agentTestAnchor, "@editor Draft another release")
	finishFakeDaily(t, h)
	if got := lastTurnParams(t, root); got != "model=fixture-other effort= sent=false" {
		t.Fatalf("Default sent a level: %q", got)
	}
	// The built-in @agent carries its saved model and level too.
	if _, err := s.saveDefaultAgent(agentProfile{ID: defaultAgentID, Name: "Default agent", Role: "Default for task hand-offs",
		Model: "fixture-other", Effort: "low"}); err != nil {
		t.Fatal(err)
	}
	submitTestInstruction(t, h, defaultTestTask, "@agent")
	waitDefaultTurn(t, h)
	if got := lastTurnParams(t, root); got != "model=fixture-other effort=low sent=true" {
		t.Fatalf("the built-in agent's level did not reach Codex: %q", got)
	}
}

func TestClaudeReasoningLevelInRequest(t *testing.T) {
	levels := claudeEfforts(map[string]json.RawMessage{
		"supported": json.RawMessage(`true`), "low": json.RawMessage(`{"supported":true}`),
		"medium": json.RawMessage(`{"supported":false}`), "max": json.RawMessage(`{"supported":true}`),
		"turbo": json.RawMessage(`{"supported":true}`),
	})
	if !slices.Equal(levels, []string{"low", "max"}) {
		t.Fatalf("Claude levels were not read as reported: %v", levels)
	}
	if claudeEfforts(map[string]json.RawMessage{"supported": json.RawMessage(`false`), "low": json.RawMessage(`{"supported":true}`)}) != nil {
		t.Fatal("levels were offered for a model without effort support")
	}
	t.Setenv(claudeKeyEnv, "test-key-only")
	var bodies []map[string]json.RawMessage
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]json.RawMessage
		_ = json.NewDecoder(r.Body).Decode(&body)
		bodies = append(bodies, body)
		if strings.Contains(string(body["output_config"]), "max") {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"type":"error","error":{"type":"invalid_request_error","message":"output_config.effort: max is not supported"}}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "reply", "stop_reason": "end_turn",
			"content": []map[string]string{{"type": "text", "text": "READY: done"}}})
	}))
	defer server.Close()
	api, err := newClaudeAPI()
	if err != nil {
		t.Fatal(err)
	}
	api.base, api.client = server.URL, server.Client()
	run := func(effort string) codexResult {
		p := &claudeProvider{api: api, thread: "thread"}
		job := dailyJob{Input: "Hello", Agent: &agentRun{Engine: claudeAgent, Model: "fixture-claude", Effort: effort}}
		return p.run(context.Background(), job, "", filepath.Join(t.TempDir(), "checkpoint.json"))
	}
	if result := run("high"); result.Err != nil || string(bodies[0]["output_config"]) != `{"effort":"high"}` {
		t.Fatalf("the level was not sent: %v %s", result.Err, bodies[0]["output_config"])
	}
	if result := run(""); result.Err != nil || bodies[1]["output_config"] != nil {
		t.Fatalf("Default sent a level: %v %s", result.Err, bodies[1]["output_config"])
	}
	if result := run("max"); result.Err == nil || !strings.Contains(result.Err.Error(), "rejected the reasoning level") {
		t.Fatalf("a rejected level was not a visible run error: %v", result.Err)
	}
}
