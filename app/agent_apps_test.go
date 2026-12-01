package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestNamedAgentScopedAppRead(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/Project.md": "- Draft a rollout plan\n  id:: " + agentTestAnchor + "\n"})
	root := fakeCodex(t, h)
	s := h.a.daily
	p := addTestAgent(t, s, "editor", "")
	withRealMCP := os.Getenv("GROVE_TEST_REAL_MCP") == "1"
	var allowedReads, blockedRequests atomic.Int32
	wiki := mcpTaskSource{
		Server: "wiki", Endpoint: "http://127.0.0.1:1", Kind: "Resource",
		Target: "wiki://rollout/checklist", AgentRead: true,
	}
	blocked := mcpTaskSource{
		Server: "tickets", Endpoint: "http://127.0.0.1:2", Kind: "Resource",
		Target: "tickets://local", AgentRead: true,
	}
	if withRealMCP {
		allowed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
			serveAgentMCP(w, request, &allowedReads)
		}))
		defer allowed.Close()
		unassigned := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
			blockedRequests.Add(1)
			http.Error(w, "Unassigned app contacted", http.StatusForbidden)
		}))
		defer unassigned.Close()
		wiki.Endpoint, blocked.Endpoint = allowed.URL, unassigned.URL
	} else {
		s.readAgentApp = func(_ context.Context, source mcpTaskSource) ([]sourceContextItem, error) {
			if source != wiki {
				blockedRequests.Add(1)
				return nil, nil
			}
			allowedReads.Add(1)
			return []sourceContextItem{{ID: "rollout", Excerpt: "Sample rollout checklist has a blue marker."}}, nil
		}
	}
	s.Sources = []mcpTaskSource{wiki, blocked}
	p.Connections = []string{wiki.recordKey()}
	if _, err := s.saveAgent(p); err != nil {
		t.Fatal(err)
	}

	submitTestInstruction(t, h, agentTestAnchor, "@editor /app tickets Read the list")
	if blockedRequests.Load() != 0 || s.active != "" || !strings.Contains(h.a.notice, "isn't assigned") {
		t.Fatal("unassigned app was not blocked")
	}
	comment := submitTestInstruction(t, h, agentTestAnchor, "@editor /app wiki Summarize the rollout checklist")
	finishFakeDaily(t, h)
	r := s.agentThreadAt(comment.ID)
	if r == nil || !r.Job.Delivered || allowedReads.Load() != 1 || blockedRequests.Load() != 0 {
		if r == nil {
			t.Fatal("app invocation did not create a thread")
		}
		t.Fatalf("app scope: read %d times, unassigned contacted %d times, job %+v", allowedReads.Load(), blockedRequests.Load(), r.Job)
	}
	raw, err := os.ReadFile(filepath.Join(root, r.Thread+".json"))
	if err != nil || !strings.Contains(string(raw), "Sample rollout checklist has a blue marker.") ||
		strings.Contains(string(raw), wiki.Endpoint) || strings.Contains(string(raw), blocked.Server) {
		t.Fatalf("the model did not receive the scoped result: %s (%v)", raw, err)
	}
	firstThread := r.Thread
	submitTestInstruction(t, h, comment.ID, "@editor + Write a title")
	finishFakeDaily(t, h)
	if r.Thread == firstThread || !r.Job.Delivered || allowedReads.Load() != 1 {
		t.Fatal("continuing without an app reused app-bearing model context")
	}
}

func serveAgentMCP(w http.ResponseWriter, request *http.Request, reads *atomic.Int32) {
	if request.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var payload struct {
		ID     json.RawMessage
		Method string
		Params struct{ URI, ProtocolVersion string }
	}
	if json.NewDecoder(request.Body).Decode(&payload) != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if len(payload.ID) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	var result json.RawMessage
	switch payload.Method {
	case "initialize":
		raw, _ := json.Marshal(payload.Params.ProtocolVersion)
		result = json.RawMessage(`{"protocolVersion":` + string(raw) + `,"capabilities":{"resources":{},"tools":{}},"serverInfo":{"name":"wiki-fixture","version":"1"}}`)
	case "tools/list":
		result = json.RawMessage(`{"tools":[{"name":"mutate","inputSchema":{"type":"object"},"annotations":{"destructiveHint":true}}]}`)
	case "resources/list":
		result = json.RawMessage(`{"resources":[{"name":"Rollout checklist","uri":"wiki://rollout/checklist","mimeType":"text/plain"}]}`)
	case "resources/templates/list":
		result = json.RawMessage(`{"resourceTemplates":[]}`)
	case "resources/read":
		if payload.Params.URI == "wiki://rollout/checklist" {
			reads.Add(1)
			result = json.RawMessage(`{"contents":[{"uri":"wiki://rollout/checklist","mimeType":"text/plain","text":"Sample rollout checklist has a blue marker."}]}`)
		}
	case "ping":
		result = json.RawMessage(`{}`)
	}
	w.Header().Set("Content-Type", "application/json")
	if result == nil {
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": payload.ID, "error": map[string]any{"code": -32601, "message": "Unexpected fixture method"}})
	} else {
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": payload.ID, "result": result})
	}
}

func TestGroveLiveCodexNamedNote(t *testing.T) {
	home := os.Getenv("GROVE_TEST_LIVE_CODEX_HOME")
	if home == "" {
		t.Skip("requires explicit permission for a synthetic turn on the Grove Codex account")
	}
	h := dailyHarness(t, map[string]string{"pages/Synthetic.md": "- Synthetic sample. The sample fruit is orange.\n  id:: " + agentTestAnchor + "\n"})
	h.a.daily.buildBridge = func() (*codexBridge, error) { return localCodex(home) }
	profile := addTestAgent(t, h.a.daily, "editor", "")
	var reads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		serveAgentMCP(w, request, &reads)
	}))
	defer server.Close()
	source := mcpTaskSource{Server: "wiki", Endpoint: server.URL, AgentRead: true, Kind: "Resource", Target: "wiki://rollout/checklist"}
	h.a.daily.Sources = []mcpTaskSource{source}
	profile.Connections = []string{source.recordKey()}
	if _, err := h.a.daily.saveAgent(profile); err != nil {
		t.Fatal(err)
	}
	child := submitTestInstruction(t, h, agentTestAnchor, "@editor /app wiki In one sentence, state the marker color from the app result.")
	select {
	case result := <-h.a.daily.finished:
		h.a.finishDaily(result)
	case <-time.After(75 * time.Second):
		if h.a.daily.cancel != nil {
			h.a.daily.cancel()
		}
		t.Fatal("live Codex turn did not finish within 75 seconds")
	}
	r := h.a.daily.agentThreadAt(child.ID)
	if r == nil || !r.Job.Delivered || !strings.Contains(strings.ToLower(r.Job.Text), "blue") || reads.Load() != 1 {
		if r != nil {
			t.Fatalf("live synthetic turn failed: state %s, error %s", r.Job.State, r.Job.Error)
		}
		t.Fatal("live synthetic turn did not create a thread")
	}
	t.Log("Signed-in Codex used one synthetic MCP read and Grove saved the nested reply.")
}

func TestGroveSavedSourcesRemainReviewOnlyAfterUpgrade(t *testing.T) {
	h := dailyHarness(t, nil)
	path := h.a.daily.path
	old := []byte(`{"Sources":[{"Server":"inbox","Kind":"Resource","Target":"inbox://unread","Endpoint":"https://example.org/mcp","Purpose":"Surface requests that need a reply."}]}`)
	if err := os.WriteFile(path, old, 0o600); err != nil {
		t.Fatal(err)
	}
	reopenDaily(t, h.a, path)
	s := h.a.daily
	if !s.hasReviewSources() || len(s.Sources) != 1 || s.Sources[0].AgentRead {
		t.Fatalf("old source not migrated as review-only: %+v", s.Sources)
	}
	legacy := s.Sources[0]
	key := legacy.recordKey()
	legacy.AgentRead = true
	if _, err := normalizeTaskSource(legacy); err != nil || legacy.recordKey() != key {
		t.Fatalf("enabling agent use changed the existing Today identity: %v", err)
	}
}

func TestGroveConnectsAnAppWithoutTodayReview(t *testing.T) {
	h := dailyHarness(t, nil)
	h.tt.SetSize(1200, 1300)
	s := h.a.daily
	s.inspectTaskServer = func(context.Context, mcpTaskSource) (mcpTaskOptions, error) {
		return mcpTaskOptions{Resources: []string{"wiki://rollout/checklist"}}, nil
	}
	s.readAgentApp = func(context.Context, mcpTaskSource) ([]sourceContextItem, error) {
		return []sourceContextItem{{ID: "example", Excerpt: "Synthetic data"}}, nil
	}
	p := addTestAgent(t, s, "editor", "")
	h.openSettings()
	h.click("Apps")
	h.tt.Frame()
	h.click("Add app")
	h.tt.Advance(150 * time.Millisecond)
	fillSourceField(h, "Connection name", "wiki")
	fillSourceField(h, "MCP server URL", "https://example.org/mcp")
	h.click("Discover context")
	h.tt.Frame()
	if ch := s.discoveryResult; ch != nil {
		select {
		case item := <-ch:
			ch <- item
		case <-time.After(5 * time.Second):
			t.Fatal("no app discovery")
		}
	}
	h.tt.Advance(150 * time.Millisecond)
	h.click("Enable agent reads")
	h.tt.Frame()
	h.click("Check context")
	h.tt.Frame()
	if ch := s.draftCheckResult; ch != nil {
		select {
		case item := <-ch:
			ch <- item
		case <-time.After(5 * time.Second):
			t.Fatal("no app check")
		}
	}
	h.tt.Advance(150 * time.Millisecond)
	h.click("Connect app")
	h.tt.Advance(150 * time.Millisecond)
	if s.hasReviewSources() || s.sourceResult != nil || len(s.Sources) != 1 || !s.Sources[0].AgentRead {
		t.Fatalf("the app was not saved as agent-only: %+v", s.Sources)
	}
	s.openSourceSetup(s.Sources[0])
	h.tt.Frame()
	h.tt.Advance(350 * time.Millisecond)
	if check, ok := h.tt.AccessByRole(ui.RoleCheckBox, "@editor"); !ok || check.Checked {
		t.Fatal("the app did not expose the unchecked assignment")
	}
	h.click("@editor")
	h.tt.Frame()
	if check, ok := h.tt.AccessByRole(ui.RoleCheckBox, "@editor"); !ok || !check.Checked {
		t.Fatal("the app did not expose the checked assignment")
	}
	if connections := s.Agents[p.ID].Connections; len(connections) != 1 || connections[0] != s.Sources[0].recordKey() {
		t.Fatal("assigning from Apps did not update the agent")
	}
}
