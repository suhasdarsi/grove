package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strings"
)

type mcpTaskSource struct {
	Server, Kind, Target, Arguments, Path       string
	IDKey, TitleKey, StatusKey, DueKey, LinkKey string
}

func (s mcpTaskSource) label() string { return s.Server + " · " + s.Target }

func (s mcpTaskSource) key() string {
	// Targets and arguments identify independently refreshable views.
	raw, _ := json.Marshal(s)
	return importedID("mcp-source:" + string(raw))
}

type mcpTaskOptions struct {
	AuthStatus string
	Tools      []string
	Resources  []string
}

type mcpTaskServer struct {
	Name    string
	Enabled bool
}

func listTaskServers(ctx context.Context) ([]string, error) {
	exe := codexExecutable()
	if exe == "" {
		return nil, errors.New("Install Codex to use MCP connections.")
	}
	work, err := os.MkdirTemp("", "grove-mcp-list-")
	if err != nil {
		return nil, errors.New("Could not open a temporary connection workspace.")
	}
	defer os.RemoveAll(work)
	configured, err := configuredTaskServers(ctx, exe, work)
	var names []string
	for _, server := range configured {
		if server.Enabled {
			names = append(names, server.Name)
		}
	}
	slices.Sort(names)
	return names, err
}

func configuredTaskServers(ctx context.Context, exe, work string) ([]mcpTaskServer, error) {
	cmd := exec.CommandContext(ctx, exe, "mcp", "list", "--json")
	cmd.Dir = work
	raw, err := cmd.Output()
	var servers []mcpTaskServer
	if err != nil || json.Unmarshal(raw, &servers) != nil {
		return nil, errors.New("Could not read Codex’s configured MCP connections.")
	}
	return servers, nil
}

func withTaskMCP(ctx context.Context, server string, workFn func(*codexRPC, string) error) error {
	exe := codexExecutable()
	if exe == "" {
		return errors.New("Install Codex to use MCP connections.")
	}
	work, err := os.MkdirTemp("", "grove-mcp-")
	if err != nil {
		return errors.New("Could not open a temporary connection workspace.")
	}
	defer os.RemoveAll(work)
	configured, err := configuredTaskServers(ctx, exe, work)
	if err != nil {
		return err
	}
	args := []string{"app-server", "--stdio", "-c", `features.apps=false`, "-c", `features.plugins=false`,
		"-c", `approval_policy="never"`, "-c", `sandbox_mode="read-only"`}
	enabled := false
	for _, connection := range configured {
		if connection.Name == server {
			enabled = connection.Enabled
		} else if connection.Enabled {
			if !taskSourceID(connection.Name) {
				return errors.New("Could not isolate this connection from other Codex connections.")
			}
			args = append(args, "-c", "mcp_servers."+connection.Name+".enabled=false")
		}
	}
	if !enabled {
		return errors.New("Enable this MCP server in Codex before connecting it.")
	}
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = work
	in, err := cmd.StdinPipe()
	if err != nil {
		return errors.New("Could not start the MCP connection.")
	}
	defer in.Close()
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return errors.New("Could not start the MCP connection.")
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	r := codexRPC{in: in, out: bufio.NewScanner(out)}
	r.out.Buffer(make([]byte, 4096), 4<<20)
	var empty json.RawMessage
	if r.call("initialize", map[string]any{"clientInfo": map[string]string{"name": "grove", "version": "0.1.0"}}, &empty) != nil ||
		r.send(map[string]string{"method": "initialized"}) != nil {
		return errors.New("Could not initialize the MCP connection in Codex.")
	}
	err = workFn(&r, work)
	if ctx.Err() != nil {
		return errors.New("The MCP server timed out.")
	}
	return err
}

func inspectTaskMCP(ctx context.Context, server string) (options mcpTaskOptions, err error) {
	err = withTaskMCP(ctx, server, func(r *codexRPC, _ string) error {
		options, err = readTaskMCPOptions(r, server, "")
		return err
	})
	return options, err
}

func readTaskMCPOptions(r *codexRPC, server, thread string) (mcpTaskOptions, error) {
	var response struct {
		Data []struct {
			Name, AuthStatus string
			Tools            map[string]struct {
				Annotations struct{ ReadOnlyHint, DestructiveHint bool }
			}
			Resources []struct{ URI string }
		}
	}
	params := map[string]any{"serverName": server, "detail": "full"}
	if thread != "" {
		params["threadId"] = thread
	}
	if err := r.call("mcpServerStatus/list", params, &response); err != nil {
		return mcpTaskOptions{}, errors.New("Could not discover data on the MCP server.")
	}
	for _, entry := range response.Data {
		if entry.Name != server {
			continue
		}
		options := mcpTaskOptions{AuthStatus: entry.AuthStatus}
		for name, tool := range entry.Tools {
			if tool.Annotations.ReadOnlyHint && !tool.Annotations.DestructiveHint {
				options.Tools = append(options.Tools, name)
			}
		}
		for _, resource := range entry.Resources {
			if resource.URI != "" {
				options.Resources = append(options.Resources, resource.URI)
			}
		}
		slices.Sort(options.Tools)
		slices.Sort(options.Resources)
		return options, nil
	}
	return mcpTaskOptions{}, errors.New("The MCP server did not respond to discovery.")
}

func listMCPTasks(ctx context.Context, source mcpTaskSource, day string) (items []sourceTask, err error) {
	err = withTaskMCP(ctx, source.Server, func(r *codexRPC, work string) error {
		items, err = readMCPTasks(r, work, source, day)
		return err
	})
	return items, err
}

func readMCPTasks(r *codexRPC, work string, source mcpTaskSource, day string) ([]sourceTask, error) {
	if source.Kind == "Resource" {
		var response struct{ Contents []struct{ Text string } }
		params := map[string]any{"server": source.Server, "uri": source.Target}
		if err := r.call("mcpServer/resource/read", params, &response); err != nil {
			return nil, errors.New("Could not read the MCP resource. Check its URL and sign-in in Codex.")
		}
		var result []sourceTask
		for _, content := range response.Contents {
			items, err := decodeMCPTasks([]byte(content.Text), source, day)
			if err != nil {
				return nil, err
			}
			result = append(result, items...)
		}
		if len(response.Contents) == 0 {
			return nil, errors.New("The MCP resource returned no data.")
		}
		return result, nil
	}
	var thread struct{ Thread struct{ ID string } }
	params := map[string]any{"cwd": work, "ephemeral": true, "sandbox": "read-only", "approvalPolicy": "never"}
	if r.call("thread/start", params, &thread) != nil || thread.Thread.ID == "" {
		return nil, errors.New("Could not open the MCP connection in Codex.")
	}
	options, err := readTaskMCPOptions(r, source.Server, thread.Thread.ID)
	if err != nil {
		return nil, err
	}
	if options.AuthStatus == "notLoggedIn" && len(options.Tools) == 0 {
		return nil, errors.New("Sign in to this MCP server in Codex.")
	}
	if !slices.Contains(options.Tools, source.Target) {
		return nil, errors.New("Choose a tool that this MCP server advertises as read-only.")
	}
	var arguments map[string]json.RawMessage
	if err := json.Unmarshal([]byte(source.Arguments), &arguments); err != nil || arguments == nil {
		return nil, errors.New("Tool arguments must be a JSON object.")
	}
	var result struct {
		IsError           bool
		StructuredContent json.RawMessage
		Content           []struct{ Type, Text string }
	}
	params = map[string]any{"threadId": thread.Thread.ID, "server": source.Server, "tool": source.Target, "arguments": arguments}
	if r.call("mcpServer/tool/call", params, &result) != nil || result.IsError {
		return nil, errors.New("Could not read tasks from the MCP tool. Check its arguments and sign-in in Codex.")
	}
	if len(result.StructuredContent) > 0 && string(result.StructuredContent) != "null" {
		return decodeMCPTasks(result.StructuredContent, source, day)
	}
	var items []sourceTask
	found := false
	for _, content := range result.Content {
		if content.Type != "text" {
			continue
		}
		part, err := decodeMCPTasks([]byte(content.Text), source, day)
		if err != nil {
			return nil, err
		}
		found = true
		items = append(items, part...)
	}
	if !found {
		return nil, errors.New("The MCP tool returned no JSON task data.")
	}
	return items, nil
}

func decodeMCPTasks(raw []byte, source mcpTaskSource, day string) ([]sourceTask, error) {
	var root any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if decoder.Decode(&root) != nil || !json.Valid(raw) {
		return nil, errors.New("The MCP source did not return JSON. Choose a task source that returns structured data.")
	}
	rows, ok := mcpTaskRows(root, source.Path)
	if !ok {
		return nil, errors.New("The task list was not found. Check the task list path.")
	}
	var out []sourceTask
	for _, row := range rows {
		object, ok := row.(map[string]any)
		if !ok {
			return nil, errors.New("The task list must contain task objects.")
		}
		if closedMCPTask(object, source.StatusKey) {
			continue
		}
		id := taskString(object, source.IDKey, "id", "taskId", "key", "number", "identifier")
		title := taskString(object, source.TitleKey, "title", "summary", "name", "content")
		if id == "" || strings.TrimSpace(title) == "" {
			return nil, errors.New("A task is missing its ID or title. Check the field mapping.")
		}
		item := sourceTask{ID: "mcp:" + source.Server + ":" + source.Target + ":" + id, Title: title, Captured: day, Status: "open", Connected: true}
		due := taskString(object, source.DueKey, "due", "dueDate", "due_date", "dueAt", "due_on")
		if due = due[:min(len(due), len(dayLayout))]; validDate(due) {
			item.Due = due
		}
		link := taskString(object, source.LinkKey, "url", "webUrl", "html_url", "permalink")
		if u, err := url.Parse(link); err == nil && u.Host != "" && u.User == nil && (u.Scheme == "https" || u.Scheme == "http") {
			item.URL = link
		}
		out = append(out, item)
	}
	return out, nil
}

func mcpTaskRows(root any, path string) ([]any, bool) {
	if path == "" {
		if rows, ok := root.([]any); ok {
			return rows, true
		}
		object, _ := root.(map[string]any)
		for _, key := range []string{"tasks", "items", "issues", "results", "data"} {
			if data, ok := object[key]; ok {
				if rows, ok := mcpTaskRows(data, ""); ok {
					return rows, true
				}
			}
		}
		return nil, false
	}
	head, tail, _ := strings.Cut(path, ".")
	if head == "*" {
		array, ok := root.([]any)
		if !ok {
			return nil, false
		}
		var out []any
		var matched bool
		for _, branch := range array {
			if final, _ := taskValue(branch, "isFinal").(bool); final {
				matched = true
				continue
			}
			if rows, ok := mcpTaskRows(branch, tail); ok {
				out = append(out, rows...)
				matched = true
			}
		}
		return out, matched || len(array) == 0
	}
	object, _ := root.(map[string]any)
	next, ok := object[head]
	if !ok {
		return nil, false
	}
	return mcpTaskRows(next, tail)
}

func taskValue(v any, key string) any {
	for _, part := range strings.Split(key, ".") {
		object, _ := v.(map[string]any)
		v = object[part]
	}
	return v
}

func taskString(row map[string]any, key string, defaults ...string) string {
	if key != "" {
		defaults = []string{key}
	}
	for _, field := range defaults {
		switch value := taskValue(row, field).(type) {
		case string:
			if value != "" {
				return value
			}
		case json.Number:
			return value.String()
		}
	}
	return ""
}

func closedMCPTask(row map[string]any, statusKey string) bool {
	for _, key := range []string{"done", "completed", "isCompleted", "closed", "archived"} {
		if done, _ := row[key].(bool); done {
			return true
		}
	}
	if done, _ := taskValue(row, statusKey).(bool); done {
		return true
	}
	status := taskString(row, statusKey, "status", "state", "status.type", "status.name", "state.type", "state.name")
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "done", "completed", "closed", "resolved", "archived", "canceled", "cancelled":
		return true
	}
	return false
}

func normalizeTaskSource(source mcpTaskSource) (mcpTaskSource, error) {
	source.Server, source.Target, source.Path = strings.TrimSpace(source.Server), strings.TrimSpace(source.Target), strings.TrimSpace(source.Path)
	if source.Server == "" || source.Target == "" {
		return source, errors.New("Choose an MCP server and a resource or tool.")
	}
	switch source.Kind {
	case "Resource":
		u, err := url.Parse(source.Target)
		if err != nil || u.Scheme == "" {
			return source, errors.New("Enter a valid MCP resource URI.")
		}
		source.Arguments = ""
	case "Tool":
		var fields map[string]json.RawMessage
		if strings.TrimSpace(source.Arguments) == "" {
			source.Arguments = "{}"
		}
		if json.Unmarshal([]byte(source.Arguments), &fields) != nil || fields == nil {
			return source, errors.New("Tool arguments must be a JSON object.")
		}
		raw, _ := json.Marshal(fields)
		source.Arguments = string(raw)
	default:
		return source, errors.New("Choose Resource or Tool.")
	}
	return source, nil
}
