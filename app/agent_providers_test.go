package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestGroveClaudeContinuesNoteWithScopedAppAndAppliesProposal(t *testing.T) {
	t.Setenv(claudeKeyEnv, "test-key-only")
	h := dailyHarness(t, map[string]string{"pages/Project.md": "- Original rollout plan\n  id:: " + agentTestAnchor + "\n"})
	type messageRequest struct {
		Model, System string
		Messages      []claudeMessage
		Tools         json.RawMessage
	}
	var mu sync.Mutex
	var requests []messageRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("x-api-key") != "test-key-only" || r.Header.Get("anthropic-version") != "2026-10-21" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/v1/models" && r.Method == http.MethodGet {
			if r.URL.Query().Get("after_id") == "" {
				_, _ = w.Write([]byte(`{"data":[{"id":"fixture-claude-new","display_name":"Newest Claude"}],"has_more":true,"last_id":"fixture-claude-new"}`))
			} else {
				_, _ = w.Write([]byte(`{"data":[{"id":"fixture-claude-other","display_name":"Another Claude"}],"has_more":false}`))
			}
			return
		}
		if r.URL.Path != "/v1/messages" || r.Method != http.MethodPost {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var input messageRequest
		if json.NewDecoder(r.Body).Decode(&input) != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mu.Lock()
		requests = append(requests, input)
		mu.Unlock()
		reply := "READY: The approved checklist mentions a blue marker."
		if strings.Contains(input.System, "replacement") {
			reply = `READY: {"replacement":"Rollout plan for the blue marker"}`
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "fixture-reply", "stop_reason": "end_turn",
			"content": []map[string]string{{"type": "text", "text": reply}},
		})
	}))
	defer server.Close()
	s := h.a.daily
	s.buildClaude = func() (*claudeAPI, error) {
		api, err := newClaudeAPI()
		if err != nil {
			return nil, err
		}
		api.base, api.client = server.URL, server.Client()
		return api, nil
	}
	mockApp := mcpTaskSource{Server: "wiki", AgentRead: true, Endpoint: "https://example.org/mcp", Target: "wiki://release", Kind: "Resource"}
	s.Sources = []mcpTaskSource{mockApp}
	s.readAgentApp = func(_ context.Context, source mcpTaskSource) ([]sourceContextItem, error) {
		if source != mockApp {
			return nil, errors.New("unexpected app")
		}
		return []sourceContextItem{{ID: "marker", Excerpt: "Blue marker, internal fixture-only identifier CLAUDE_APP_TEST."}}, nil
	}
	api, err := s.buildClaude()
	if err != nil {
		t.Fatal(err)
	}
	if status := api.models(context.Background()); !status.Ready || len(status.Models) != 2 {
		t.Fatalf("Claude status or pagination failed: %+v", status)
	}
	profile, err := s.saveAgent(agentProfile{Handle: "claude-editor", Name: "Claude Editor", Engine: claudeAgent, Connections: []string{mockApp.recordKey()}})
	if err != nil {
		t.Fatal(err)
	}
	first := submitTestInstruction(t, h, agentTestAnchor, "@claude-editor /app wiki Summarize the checklist")
	if s.finished != nil {
		finishFakeDaily(t, h)
	}
	r := s.agentThreadAt(first.ID)
	if r == nil || !r.Job.Delivered {
		t.Fatalf("Claude did not deliver the initial outline reply: %+v", r)
	}

	reopenDaily(t, h.a, s.path)
	h.a.daily.buildClaude, h.a.daily.readAgentApp = s.buildClaude, s.readAgentApp
	profile.Model = "fixture-claude-other"
	if _, err := h.a.daily.saveAgent(profile); err != nil {
		t.Fatal(err)
	}
	second := submitTestInstruction(t, h, first.ID, "@claude-editor + /app wiki /edit Tighten the title")
	if h.a.daily.finished != nil {
		finishFakeDaily(t, h)
	}
	r = h.a.daily.agentThreadAt(second.ID)
	if r == nil || !r.Job.Delivered || len(r.Agent.History) != 1 || r.Job.Agent.Proposal.Replacement != "Rollout plan for the blue marker" {
		t.Fatalf("Claude did not continue and propose a note edit: %+v", r)
	}
	mu.Lock()
	if len(requests) != 2 {
		t.Fatalf("got %d Messages requests", len(requests))
	}
	initial, continued := requests[0], requests[1]
	mu.Unlock()
	if initial.Model != "fixture-claude-new" || continued.Model != "fixture-claude-other" ||
		len(continued.Messages) != 3 || continued.Messages[1].Role != "assistant" ||
		len(initial.Tools) != 0 || len(continued.Tools) != 0 ||
		!strings.Contains(continued.Messages[2].Content, "CLAUDE_APP_TEST") ||
		strings.Contains(continued.Messages[0].Content, "CLAUDE_APP_TEST") ||
		strings.Contains(continued.Messages[2].Content, mockApp.Endpoint) {
		t.Fatalf("wrong model, history or scope: %+v %+v", initial, continued)
	}
	h.a.focusDaily(second.ID)
	h.tt.Frame()
	h.click("Apply proposed edit")
	h.tt.Frame()
	_, anchor := h.a.g.block(agentTestAnchor)
	if anchor.Content != "Rollout plan for the blue marker" {
		t.Fatal("approved Claude edit was not applied")
	}
	h.a.undoStep()
	_, anchor = h.a.g.block(agentTestAnchor)
	if anchor.Content != "Original rollout plan" {
		t.Fatal("Undo did not restore the original text")
	}
	data, err := os.ReadFile(h.a.daily.path)
	if err != nil || strings.Contains(string(data), "test-key-only") || strings.Contains(string(data), "CLAUDE_APP_TEST") {
		t.Fatal("the API key or raw app data leaked into Grove's persisted settings")
	}
}

func TestGroveClaudeMissingKeyAndDraftOnlyPolicy(t *testing.T) {
	t.Setenv(claudeKeyEnv, "")
	h := dailyHarness(t, map[string]string{"pages/Project.md": "- Original rollout plan\n  id:: " + agentTestAnchor + "\n"})
	s := h.a.daily
	p, err := s.saveAgent(agentProfile{Handle: "helper", Name: "Helper", Engine: claudeAgent, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	submitTestInstruction(t, h, agentTestAnchor, "@helper /edit Replace this")
	if !strings.Contains(h.a.notice, "Enable note proposals") || len(namedTestRecords(s, p)) != 0 {
		t.Fatal("draft-only access accepted an edit proposal")
	}
	child := submitTestInstruction(t, h, agentTestAnchor, "@helper Summarize this")
	r := s.agentThreadAt(child.ID)
	if r == nil || r.Job.State != "Failed" || !strings.Contains(r.Job.Error, claudeKeyEnv) || s.active != "" {
		t.Fatal("a missing key did not produce a failed run with setup instructions")
	}
}

func TestGroveCodexModelDiscoveryAndManualChoice(t *testing.T) {
	h := dailyHarness(t, nil)
	fakeCodex(t, h)
	h.tt.SetSize(1200, 1100)
	s := h.a.daily
	p := addTestAgent(t, s, "editor", "previous-manual-choice")
	h.tt.Frame()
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
	if catalog := s.agentProviders[codexAgent]; !catalog.Ready || len(catalog.Models) != 2 || !catalog.Models[0].IsDefault {
		t.Fatalf("could not load the Codex model catalog: %+v", catalog)
	}
	h.click("@editor")
	h.tt.Frame()
	h.click("Agent settings")
	h.tt.Frame()
	if s.agentDraft.Model != "previous-manual-choice" {
		t.Fatal("model discovery overwrote a manual choice")
	}
	h.click("Choose model")
	h.tt.Advance(150 * time.Millisecond)
	h.click("Other model")
	h.tt.Frame()
	if s.agentDraft.Model != "fixture-other" {
		t.Fatal("model picker did not select the discovered model")
	}
	h.click("Save agent")
	h.tt.Frame()
	if s.Agents[p.ID].Model != "fixture-other" {
		t.Fatal("model picker selection did not save")
	}
}

func TestGroveLiveCodexModelDiscovery(t *testing.T) {
	home := os.Getenv("GROVE_TEST_LIVE_CODEX_HOME")
	if home == "" {
		t.Skip("requires explicitly authorized Grove Codex home")
	}
	bridge, err := localCodex(home)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	status := bridge.models(ctx)
	if !status.Ready || status.CatalogError || len(status.Models) == 0 {
		t.Fatalf("live model discovery failed: %s", status.Status)
	}
	t.Logf("Signed-in Grove Codex returned %d picker models.", len(status.Models))
}
