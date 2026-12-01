package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestMCPReadsEmailContextWithoutATaskSchema(t *testing.T) {
	for _, kind := range []string{"Resource", "Tool"} {
		t.Run(kind, func(t *testing.T) {
			client, server := net.Pipe()
			defer client.Close()
			defer server.Close()
			deadline := time.Now().Add(5 * time.Second)
			_ = client.SetDeadline(deadline)
			_ = server.SetDeadline(deadline)
			result := make(chan error, 1)
			go func() { result <- serveSourceContext(server, kind) }()
			r := codexRPC{in: client, out: bufio.NewScanner(client)}
			source := mcpTaskSource{Server: "mail", Kind: kind, Target: "mail://inbox", Arguments: `{"unread":true}`}
			if kind == "Tool" {
				source.Target = "search_messages"
			}
			items, err := readMCPContext(&r, t.TempDir(), source, false)
			if err != nil {
				t.Fatal(err)
			}
			if err := <-result; err != nil {
				t.Fatal(err)
			}
			if len(items) != 2 || !strings.Contains(items[0].Excerpt, "Can you confirm Tuesday?") ||
				!strings.Contains(items[1].Excerpt, "Product newsletter") || items[0].ID == "" ||
				items[0].URL != "https://example.org/messages/42" {
				t.Fatalf("source context: %+v", items)
			}
		})
	}
	plain := decodeMCPContext("Morgan asked for a decision by Friday.")
	if len(plain) != 1 || !strings.Contains(plain[0].Excerpt, "decision") {
		t.Fatalf("plain text context: %+v", plain)
	}
}

func serveSourceContext(server net.Conn, kind string) error {
	decoder, encoder := json.NewDecoder(server), json.NewEncoder(server)
	methods := []string{"thread/start", "mcpServer/resource/read"}
	if kind == "Tool" {
		methods = []string{"thread/start", "mcpServerStatus/list", "mcpServer/tool/call"}
	}
	payload := json.RawMessage(`{"data":{"messages":[{"id":"42","subject":"Schedule","snippet":"Can you confirm Tuesday?","url":"https://example.org/messages/42"},{"id":"43","subject":"Product newsletter"}]}}`)
	for _, want := range methods {
		var request struct {
			Method string
			ID     json.RawMessage
			Params struct {
				Tool, Server, URI string
				Ephemeral         bool
				Arguments         map[string]bool
			}
		}
		if err := decoder.Decode(&request); err != nil {
			return err
		}
		if request.Method != want {
			return fmt.Errorf("received %s, want %s", request.Method, want)
		}
		var data any
		switch want {
		case "thread/start":
			if !request.Params.Ephemeral {
				return fmt.Errorf("source lookup created a persistent thread")
			}
			data = json.RawMessage(`{"thread":{"id":"lookup"}}`)
		case "mcpServerStatus/list":
			data = json.RawMessage(`{"data":[{"name":"mail","tools":{"search_messages":{"annotations":{"readOnlyHint":true}},"send_mail":{"annotations":{"destructiveHint":true}}}}]}`)
		case "mcpServer/tool/call":
			if request.Params.Tool != "search_messages" || request.Params.Server != "mail" || !request.Params.Arguments["unread"] {
				return fmt.Errorf("unexpected tool call: %+v", request.Params)
			}
			data = map[string]any{"structuredContent": payload}
		case "mcpServer/resource/read":
			if request.Params.Server != "mail" || request.Params.URI != "mail://inbox" {
				return fmt.Errorf("unexpected resource read: %+v", request.Params)
			}
			data = map[string]any{"contents": []map[string]string{{"text": string(payload)}}}
		}
		if err := encoder.Encode(map[string]any{"id": request.ID, "result": data}); err != nil {
			return err
		}
	}
	return nil
}

func TestSourceProposalRequiresRealEvidenceAndKeepsExternalActionInReview(t *testing.T) {
	items := []sourceContextItem{{ID: "one", Excerpt: "Can you confirm Tuesday?"}}
	for _, bad := range []string{`{}`, `{"proposals":[{"id":"invented","title":"Reply to Morgan","why":"Morgan asked about Tuesday","prepare":"Draft a reply"}]}`} {
		if _, err := decodeSourceProposals(bad, items); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	got, err := decodeSourceProposals(`{"proposals":[{"id":"one","title":"Send a reply to Morgan","why":"Morgan asked about Tuesday","prepare":"Send an email"}]}`, items)
	if err != nil || len(got) != 1 || got[0].Prepare != "" || got[0].Question == "" {
		t.Fatalf("external action leaked into preparation: %+v, %v", got, err)
	}
}

func TestGroveTurnsSourceContextIntoTodayProposals(t *testing.T) {
	h := dailyHarness(t, nil)
	h.tt.SetSize(1200, 1300)
	s := h.a.daily
	items := []sourceContextItem{
		{ID: "msg1", Excerpt: "Morgan asked if you can confirm Tuesday.", URL: "https://example.org/mail/1"},
		{ID: "msg2", Excerpt: "Monthly newsletter; no reply needed."},
	}
	s.inspectTaskServer = func(_ context.Context, conn mcpTaskSource) (mcpTaskOptions, error) {
		if conn.Server != "my-mail" || conn.Endpoint != "https://example.org/mcp" {
			return mcpTaskOptions{}, fmt.Errorf("unexpected connection")
		}
		return mcpTaskOptions{Resources: []string{"mail://inbox"}}, nil
	}
	s.readTaskSource = func(context.Context, mcpTaskSource) ([]sourceContextItem, error) { return items, nil }
	s.reviewSource = func(_ context.Context, source mcpTaskSource, pending []sourceContextItem) ([]sourceProposal, error) {
		if len(pending) != 2 || source.Purpose != "Surface emails that need my reply" {
			return nil, fmt.Errorf("missing review context")
		}
		return []sourceProposal{{ID: "msg1", Title: "Reply to Morgan about Tuesday", Why: "Morgan asked for confirmation", Prepare: "Draft a short reply", Question: "Does Tuesday work for you?"}}, nil
	}
	h.openSettings()
	h.click("Apps")
	h.tt.Frame()
	h.click("Add app")
	h.tt.Advance(150 * time.Millisecond)
	fillSourceField(h, "Connection name", "my-mail")
	fillSourceField(h, "MCP server URL", "https://example.org/mcp")
	h.click("Discover context")
	h.tt.Frame()
	if ch := s.discoveryResult; ch != nil {
		select {
		case result := <-ch:
			ch <- result
		case <-time.After(5 * time.Second):
			t.Fatal("no discovery result")
		}
	}
	h.tt.Advance(150 * time.Millisecond)
	fillSourceField(h, "What should become an action item?", "Surface emails that need my reply")
	h.tt.Advance(350 * time.Millisecond)
	h.click("Check context")
	h.tt.Frame()
	if ch := s.draftCheckResult; ch != nil {
		select {
		case result := <-ch:
			ch <- result
		case <-time.After(5 * time.Second):
			t.Fatal("no preview result")
		}
	}
	h.tt.Advance(150 * time.Millisecond)
	h.shown("Read 2 source items")
	if len(s.Sources) != 0 || len(s.items) != 0 {
		t.Fatal("checking context created tasks or connected a source")
	}
	h.click("Connect and review")
	h.tt.Frame()
	if ch := s.sourceResult; ch != nil {
		select {
		case result := <-ch:
			ch <- result
		case <-time.After(5 * time.Second):
			t.Fatal("no review result")
		}
	}
	h.tt.Advance(150 * time.Millisecond)
	if len(s.Sources) != 1 || len(s.items) != 1 {
		t.Fatalf("connected sources %d, tasks %d, error %s", len(s.Sources), len(s.items), s.sourceError)
	}
	source := s.Sources[0]
	id := importedID("source-proposal:" + source.recordKey() + ":msg1")
	page, block := h.a.g.block(id)
	parent := dailyParent(page)
	if block == nil || parent == nil || len(parent.Children) != 1 || parent.Children[0] != block {
		t.Fatal("proposal is outside Today’s Action Item outline")
	}
	var notes []string
	for _, child := range block.Children {
		notes = append(notes, child.Content)
	}
	if text := strings.Join(notes, "\n"); !strings.Contains(text, "Agent can prepare: Draft a short reply") ||
		!strings.Contains(text, "Needs your feedback: Does Tuesday work for you?") || !strings.Contains(text, "Source: https://example.org/mail/1") {
		t.Fatalf("proposal did not retain its source and plan: %s", text)
	}
	if unseen := pendingSourceContext(items, s.ReviewedContext[source.key()]); len(unseen) != 0 {
		t.Fatal("repeated source review would duplicate unchanged context")
	}
	h.a.refreshDaily("2026-12-02")
	if len(s.items) != 1 || s.items[0].ID != id {
		t.Fatal("proposal disappeared from Today while it was still open")
	}
	h.a.removeTaskSource(source)
	h.a.refreshDaily("2026-12-02")
	if len(s.items) != 1 {
		t.Fatal("disconnect removed an accepted local outline task")
	}
}

func fillSourceField(h *harness, label, value string) {
	h.t.Helper()
	field, ok := h.tt.AccessByRole(ui.RoleTextField, label)
	if !ok {
		h.t.Fatalf("missing field %q", label)
	}
	h.tt.ClickAt(field.Bounds.X+field.Bounds.W/2, field.Bounds.Y+field.Bounds.H/2)
	h.tt.Type(value)
	h.tt.Frame()
}
