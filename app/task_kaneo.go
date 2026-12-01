package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"strings"
)

const kaneoServer = "kaneo"

// listKaneoTasks reuses Codex's existing connection in a short-lived
// process. It makes direct read calls without submitting a model turn.
func listKaneoTasks(ctx context.Context, project, day string) ([]sourceTask, error) {
	projectID, projectURL, err := kaneoProject(project)
	if err != nil {
		return nil, err
	}
	exe := codexExecutable()
	if exe == "" {
		return nil, errors.New("Install Codex to use the Kaneo connection.")
	}
	work, err := os.MkdirTemp("", "grove-kaneo-")
	if err != nil {
		return nil, errors.New("Could not open a temporary task workspace.")
	}
	defer os.RemoveAll(work)
	list := exec.CommandContext(ctx, exe, "mcp", "list", "--json")
	list.Dir = work
	data, err := list.Output()
	var configured []struct {
		Name    string
		Enabled bool
	}
	if err != nil || json.Unmarshal(data, &configured) != nil {
		return nil, errors.New("Could not read Codex’s configured connections.")
	}
	args := []string{"app-server", "--stdio", "-c", `features.apps=false`, "-c", `features.plugins=false`,
		"-c", `approval_policy="never"`, "-c", `sandbox_mode="read-only"`}
	kaneoEnabled := false
	for _, server := range configured {
		if server.Name == kaneoServer {
			kaneoEnabled = server.Enabled
		} else if server.Enabled {
			if !taskSourceID(server.Name) {
				return nil, errors.New("Could not isolate the Kaneo connection from other Codex connections.")
			}
			args = append(args, "-c", "mcp_servers."+server.Name+".enabled=false")
		}
	}
	if !kaneoEnabled {
		return nil, errors.New("Connect Kaneo in Codex to import its tasks.")
	}
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = work
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, errors.New("Could not start the Kaneo connection.")
	}
	defer in.Close()
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil, errors.New("Could not start the Kaneo connection.")
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	r := codexRPC{in: in, out: bufio.NewScanner(out)}
	r.out.Buffer(make([]byte, 4096), 4<<20)
	items, err := readKaneoTasks(&r, work, projectID, projectURL, day)
	if ctx.Err() != nil {
		return nil, errors.New("Kaneo timed out. Use Refresh tasks to try again.")
	}
	return items, err
}

func readKaneoTasks(r *codexRPC, work, projectID, projectURL, day string) ([]sourceTask, error) {
	var result json.RawMessage
	if r.call("initialize", map[string]any{"clientInfo": map[string]string{"name": "grove", "version": "0.1.0"}}, &result) != nil ||
		r.send(map[string]string{"method": "initialized"}) != nil {
		return nil, errors.New("Could not initialize the Kaneo connection in Codex.")
	}
	var thread struct{ Thread struct{ ID string } }
	params := map[string]any{"cwd": work, "ephemeral": true, "sandbox": "read-only", "approvalPolicy": "never"}
	if r.call("thread/start", params, &thread) != nil || thread.Thread.ID == "" {
		return nil, errors.New("Could not open the Kaneo connection in Codex.")
	}
	var user struct{ ID string }
	if callKaneo(r, thread.Thread.ID, "whoami", map[string]any{}, &user) != nil || user.ID == "" {
		return nil, errors.New("Kaneo could not identify you. Check its connection and sign-in in Codex.")
	}
	var items []sourceTask
	seen := map[string]bool{}
	for page := 1; ; page++ {
		var response struct {
			Data *struct {
				Columns []struct {
					IsFinal bool
					Tasks   []struct{ ID, Title, Status, DueDate, AssigneeID string }
				}
			}
			Pagination struct{ TotalPages int }
		}
		query := map[string]any{"projectId": projectID, "assigneeId": user.ID, "page": page, "limit": 100}
		if callKaneo(r, thread.Thread.ID, "list_tasks", query, &response) != nil || response.Data == nil {
			return nil, errors.New("Could not read assigned Kaneo tasks. Check the project URL and your access.")
		}
		for _, column := range response.Data.Columns {
			if column.IsFinal {
				continue
			}
			for _, task := range column.Tasks {
				if task.ID == "" || strings.TrimSpace(task.Title) == "" || task.AssigneeID != user.ID || seen[task.ID] {
					continue
				}
				switch strings.ToLower(task.Status) {
				case "done", "completed", "archived", "canceled", "cancelled":
					continue
				}
				seen[task.ID] = true
				item := sourceTask{ID: "kaneo:" + projectID + ":" + task.ID, Title: task.Title, Captured: day, Status: "open", Connected: true}
				if due := task.DueDate[:min(len(task.DueDate), len(dayLayout))]; validDate(due) {
					item.Due = due
				}
				if projectURL != "" {
					item.URL, _ = url.JoinPath(projectURL, "task", url.PathEscape(task.ID))
				}
				items = append(items, item)
			}
		}
		if page >= response.Pagination.TotalPages {
			return items, nil
		}
	}
}

func callKaneo(r *codexRPC, thread, tool string, args map[string]any, dest any) error {
	var result struct {
		IsError           bool
		StructuredContent json.RawMessage
		Content           []struct{ Type, Text string }
	}
	if err := r.call("mcpServer/tool/call", map[string]any{"threadId": thread, "server": kaneoServer, "tool": tool, "arguments": args}, &result); err != nil {
		return err
	}
	if !result.IsError {
		if len(result.StructuredContent) > 0 && string(result.StructuredContent) != "null" {
			return json.Unmarshal(result.StructuredContent, dest)
		}
		if len(result.Content) == 1 && result.Content[0].Type == "text" {
			return json.Unmarshal([]byte(result.Content[0].Text), dest)
		}
	}
	return errors.New("Kaneo did not return task data")
}
