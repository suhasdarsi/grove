package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"testing"
	"time"
)

func TestMCPTasksFromResourceAndReadOnlyTool(t *testing.T) {
	for _, kind := range []string{"Resource", "Tool"} {
		t.Run(kind, func(t *testing.T) {
			client, server := net.Pipe()
			defer client.Close()
			defer server.Close()
			deadline := time.Now().Add(5 * time.Second)
			_ = client.SetDeadline(deadline)
			_ = server.SetDeadline(deadline)
			result := make(chan error, 1)
			go func() { result <- serveTaskSource(server, kind) }()
			r := codexRPC{in: client, out: bufio.NewScanner(client)}
			source := mcpTaskSource{Server: "tasks", Kind: kind, Target: "tasks://assigned", Arguments: `{"mine":true}`, Path: "data.groups.*.cards",
				IDKey: "number", TitleKey: "display.label", StatusKey: "progress", DueKey: "dueAt", LinkKey: "link"}
			if kind == "Tool" {
				source.Target = "list_tasks"
			}
			items, err := readMCPTasks(&r, t.TempDir(), source, todayDaily)
			if err != nil {
				t.Fatal(err)
			}
			if err := <-result; err != nil {
				t.Fatal(err)
			}
			if len(items) != 1 || items[0].Title != "Sample task" || items[0].Due != "2026-12-02" || !items[0].Connected ||
				items[0].URL != "https://example.org/tasks/42" {
				t.Fatalf("bad task import: %+v", items)
			}
		})
	}
}

func serveTaskSource(server net.Conn, kind string) error {
	decoder, encoder := json.NewDecoder(server), json.NewEncoder(server)
	methods := []string{"mcpServer/resource/read"}
	if kind == "Tool" {
		methods = []string{"thread/start", "mcpServerStatus/list", "mcpServer/tool/call"}
	}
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
		taskData := json.RawMessage(`{"data":{"groups":[{"cards":[
			{"number":42,"display":{"label":"Sample task"},"dueAt":"2026-12-02T00:00:00Z","link":"https://example.org/tasks/42"},
			{"number":43,"display":{"label":"Done"},"progress":"closed"}
		]},{"isFinal":true,"cards":[{"number":44,"display":{"label":"Final column"}}]}]}}`)
		var data any
		switch want {
		case "thread/start":
			if !request.Params.Ephemeral {
				return fmt.Errorf("task lookup created a persistent thread")
			}
			data = json.RawMessage(`{"thread":{"id":"lookup"}}`)
		case "mcpServerStatus/list":
			data = json.RawMessage(`{"data":[{"name":"tasks","tools":{
				"list_tasks":{"annotations":{"readOnlyHint":true}},
				"delete_task":{"annotations":{"readOnlyHint":true,"destructiveHint":true}}
			}}]}`)
		case "mcpServer/tool/call":
			if request.Params.Tool != "list_tasks" || request.Params.Server != "tasks" || !request.Params.Arguments["mine"] {
				return fmt.Errorf("unexpected tool call: %+v", request.Params)
			}
			data = map[string]any{"structuredContent": taskData}
		case "mcpServer/resource/read":
			if request.Params.Server != "tasks" || request.Params.URI != "tasks://assigned" {
				return fmt.Errorf("unexpected resource read: %+v", request.Params)
			}
			data = map[string]any{"contents": []map[string]string{{"text": string(taskData)}}}
		}
		if err := encoder.Encode(map[string]any{"id": request.ID, "result": data}); err != nil {
			return err
		}
	}
	return nil
}

func TestConnectedTasksRefreshAndStayInTheirOriginalJournal(t *testing.T) {
	h := dailyHarness(t, nil)
	h.tt.SetSize(1200, 960)
	s := h.a.daily
	s.discoveryAttempted = true
	s.sourceServers = []string{"tasks"}
	s.inspectTaskServer = func(context.Context, string) (mcpTaskOptions, error) {
		return mcpTaskOptions{Resources: []string{"tasks://mine"}}, nil
	}
	s.readTaskSource = func(_ context.Context, source mcpTaskSource, day string) ([]sourceTask, error) {
		if source.Server != "tasks" || source.Target != "tasks://mine" {
			return nil, fmt.Errorf("wrong source: %+v", source)
		}
		return []sourceTask{{ID: "mcp:tasks:tasks://mine:1", Title: "Sample connected task", Captured: day, Status: "open", Connected: true}}, nil
	}
	h.openSettings()
	h.click("Sources")
	h.tt.Frame()
	h.click("tasks")
	h.tt.Frame()
	if ch := s.discoveryResult; ch != nil {
		select {
		case result := <-ch:
			ch <- result
		case <-time.After(5 * time.Second):
			t.Fatal("no source discovery result")
		}
	}
	h.tt.Advance(100 * time.Millisecond)
	h.click("tasks://mine")
	h.tt.Frame()
	h.click("Check tasks")
	h.tt.Frame()
	if ch := s.draftCheckResult; ch != nil {
		select {
		case result := <-ch:
			ch <- result
		case <-time.After(5 * time.Second):
			t.Fatal("no draft check result")
		}
	}
	h.tt.Advance(100 * time.Millisecond)
	h.shown("Found 1 open task")
	if len(s.Sources) != 0 || len(s.items) != 0 {
		t.Fatal("checking a source imported tasks before Connect")
	}
	h.click("Connect source")
	h.tt.Frame()
	if ch := s.sourceResult; ch != nil {
		select {
		case snapshot := <-ch:
			ch <- snapshot
		case <-time.After(5 * time.Second):
			t.Fatal("no connected task snapshot returned")
		}
	}
	h.tt.Advance(100 * time.Millisecond)
	id := importedID("mcp:tasks:tasks://mine:1")
	p, b := h.a.g.block(id)
	if b == nil || p.date() != todayDaily || !s.activeSourceTasks()[id] || len(s.Sources) != 1 {
		t.Fatal("source snapshot did not reach the journal")
	}
	h.a.refreshDaily("2026-12-02")
	if len(s.items) != 1 || s.items[0].ID != id {
		t.Fatal("open task should carry to the next day")
	}
	h.a.acceptTaskSource("2026-12-02", []taskSourceResult{{source: s.Sources[0], err: fmt.Errorf("temporarily unavailable")}})
	if !s.activeSourceTasks()[id] {
		t.Fatal("failed refresh cleared the last successful snapshot")
	}
	h.a.acceptTaskSource("2026-12-02", []taskSourceResult{{source: s.Sources[0]}})
	h.a.refreshDaily("2026-12-02")
	if len(s.items) != 0 {
		t.Fatal("task still carried after the source stopped returning it")
	}
	if _, b := h.a.g.block(id); b == nil {
		t.Fatal("the original task was removed")
	}
}
