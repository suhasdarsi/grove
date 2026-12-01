package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"testing"
	"time"
)

func TestKaneoReadsOnlyAssignedOpenTasksAcrossPages(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	deadline := time.Now().Add(5 * time.Second)
	_ = client.SetDeadline(deadline)
	_ = server.SetDeadline(deadline)
	result := make(chan error, 1)
	go func() { result <- serveTaskSource(server) }()
	r := codexRPC{in: client, out: bufio.NewScanner(client)}
	items, err := readKaneoTasks(&r, t.TempDir(), "project-1", "https://example.org/dashboard/workspace/work-1/project/project-1", todayDaily)
	if err != nil {
		t.Fatal(err)
	}
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].ID != "kaneo:project-1:1" || items[1].ID != "kaneo:project-1:2" || items[0].Due != "2026-12-02" || !items[0].Connected ||
		items[0].URL != "https://example.org/dashboard/workspace/work-1/project/project-1/task/1" {
		t.Fatalf("bad task import: %+v", items)
	}
}

func serveTaskSource(server net.Conn) error {
	decoder, encoder := json.NewDecoder(server), json.NewEncoder(server)
	methods := []string{"initialize", "initialized", "thread/start", "mcpServer/tool/call", "mcpServer/tool/call", "mcpServer/tool/call"}
	for i, want := range methods {
		var request struct {
			Method string
			ID     json.RawMessage
			Params struct {
				Tool, Server string
				Ephemeral    bool
				Arguments    struct {
					AssigneeID, ProjectID string
					Page                  int
				}
			}
		}
		if err := decoder.Decode(&request); err != nil {
			return err
		}
		if request.Method != want {
			return fmt.Errorf("method %q, want %q", request.Method, want)
		}
		var data json.RawMessage
		switch i {
		case 0:
			data = json.RawMessage(`{}`)
		case 1:
			continue
		case 2:
			if !request.Params.Ephemeral {
				return fmt.Errorf("task lookup created a persistent thread")
			}
			data = json.RawMessage(`{"thread":{"id":"lookup"}}`)
		case 3:
			if request.Params.Tool != "whoami" || request.Params.Server != "kaneo" {
				return fmt.Errorf("unexpected identity request: %+v", request.Params)
			}
			data = json.RawMessage(`{"content":[{"type":"text","text":"{\"id\":\"me\"}"}]}`)
		case 4, 5:
			args := request.Params.Arguments
			if request.Params.Tool != "list_tasks" || request.Params.Server != "kaneo" || args.AssigneeID != "me" || args.ProjectID != "project-1" || args.Page != i-3 {
				return fmt.Errorf("unexpected task request: %+v", request.Params)
			}
			data = json.RawMessage(fmt.Sprintf(`{"content":[],"structuredContent":{"pagination":{"totalPages":2},"data":{"columns":[{"isFinal":false,"tasks":[{"id":"%d","title":"My open task","assigneeId":"me","status":"todo","dueDate":"2026-12-02T00:00:00Z"},{"id":"other","title":"Another person’s task","assigneeId":"other"}]},{"isFinal":true,"tasks":[{"id":"done","title":"Finished","assigneeId":"me"}]}]}}}`, i-3))
		}
		if err := encoder.Encode(map[string]any{"id": request.ID, "result": data}); err != nil {
			return err
		}
	}
	return nil
}

func TestConnectedTasksRefreshAndStayInTheirOriginalJournal(t *testing.T) {
	h := dailyHarness(t, nil)
	h.a.daily.readTaskSource = func(_ context.Context, project, day string) ([]sourceTask, error) {
		if project != "project-1" {
			return nil, fmt.Errorf("wrong project: %s", project)
		}
		return []sourceTask{{ID: "kaneo:project-1:1", Title: "Sample Kaneo task", Captured: day, Status: "open", Connected: true}}, nil
	}
	h.openSettings()
	h.click("Daily actions")
	h.tt.Frame()
	h.notShown("Choose task feed")
	h.click("Kaneo project URL or ID")
	h.tt.Type("project-1")
	h.tt.Frame()
	h.click("Connect Kaneo")
	h.tt.Frame()
	if ch := h.a.daily.sourceResult; ch != nil {
		select {
		case snapshot := <-ch:
			ch <- snapshot
		case <-time.After(5 * time.Second):
			t.Fatal("no connected task snapshot returned")
		}
	}
	h.tt.Advance(100 * time.Millisecond)
	id := importedID("kaneo:project-1:1")
	p, b := h.a.g.block(id)
	if b == nil || p.date() != todayDaily || !h.a.daily.ConnectedTasks[id] {
		t.Fatal("Kaneo snapshot did not reach the journal")
	}
	h.a.refreshDaily("2026-12-02")
	if len(h.a.daily.items) != 1 || h.a.daily.items[0].ID != id {
		t.Fatal("open assigned task should carry to the next day")
	}
	h.a.acceptTaskSource("2026-12-02", taskSourceResult{err: fmt.Errorf("temporarily unavailable")})
	if !h.a.daily.ConnectedTasks[id] {
		t.Fatal("failed refresh cleared the last successful snapshot")
	}
	h.a.acceptTaskSource("2026-12-02", taskSourceResult{})
	h.a.refreshDaily("2026-12-02")
	if len(h.a.daily.items) != 0 {
		t.Fatal("task still carried after Kaneo stopped returning it")
	}
	if _, err := os.Stat(p.st.path); err != nil {
		t.Fatalf("the original journal was removed: %v", err)
	}
	if _, b := h.a.g.block(id); b == nil {
		t.Fatal("the original task was removed")
	}
}
