package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

type mcpTaskSource struct {
	Server, Kind, Target, Arguments                   string
	Endpoint, Command, CommandArgs, TokenEnv, Purpose string
	AgentRead                                         bool `json:",omitempty"`
}

func (s mcpTaskSource) label() string { return s.Server }

func (s mcpTaskSource) recordKey() string {
	raw, _ := json.Marshal([]string{s.Server, s.Endpoint, s.Command, s.CommandArgs, s.TokenEnv, s.Kind, s.Target, s.Arguments})
	return importedID("mcp-source:" + string(raw))
}

func (s mcpTaskSource) key() string {
	return importedID(s.recordKey() + "\x00" + s.Purpose)
}

type sourceContextItem struct {
	ID      string `json:"id"`
	Excerpt string `json:"excerpt"`
	URL     string `json:"-"`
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

func withTaskMCP(ctx context.Context, source mcpTaskSource, workFn func(*codexRPC, string) error) error {
	return withScopedMCP(ctx, source, false, workFn)
}

func withScopedMCP(ctx context.Context, source mcpTaskSource, agent bool, workFn func(*codexRPC, string) error) error {
	if agent && source.Endpoint == "" && source.Command == "" {
		return errors.New("Enter the connection in Grove before using it from an agent.")
	}
	exe := codexExecutable()
	if exe == "" {
		return errors.New("Install Codex to use MCP connections.")
	}
	work, err := os.MkdirTemp("", "grove-mcp-")
	if err != nil {
		return errors.New("Could not open a temporary connection workspace.")
	}
	defer os.RemoveAll(work)
	args := []string{"app-server", "--stdio", "-c", `features.apps=false`, "-c", `features.plugins=false`,
		"-c", `approval_policy="never"`, "-c", `sandbox_mode="read-only"`}
	var home string
	if source.Endpoint != "" || source.Command != "" {
		config := settingsPath()
		if config == "" {
			return errors.New("Grove’s connection storage is unavailable.")
		}
		namespace := importedID("source-connection:" + source.Server + "\x00" + source.Endpoint + "\x00" + source.Command + "\x00" + source.CommandArgs + "\x00" + source.TokenEnv)
		home = filepath.Join(filepath.Dir(config), "connections", namespace)
		if err := os.MkdirAll(home, 0o700); err != nil {
			return errors.New("Could not open connection storage.")
		}
		prefix := "mcp_servers." + source.Server + "."
		if source.Endpoint != "" {
			args = append(args, "-c", prefix+"url="+tomlSourceString(source.Endpoint))
			if source.TokenEnv != "" {
				args = append(args, "-c", prefix+"bearer_token_env_var="+tomlSourceString(source.TokenEnv))
			}
		} else {
			args = append(args, "-c", prefix+"command="+tomlSourceString(source.Command), "-c", prefix+"args="+source.CommandArgs)
		}
	} else {
		configured, err := configuredTaskServers(ctx, exe, work)
		if err != nil {
			return err
		}
		enabled := false
		for _, connection := range configured {
			if connection.Name == source.Server {
				enabled = connection.Enabled
			} else if connection.Enabled {
				if !taskSourceID(connection.Name) {
					return errors.New("Could not isolate this connection from other Codex connections.")
				}
				args = append(args, "-c", "mcp_servers."+connection.Name+".enabled=false")
			}
		}
		if !enabled {
			return errors.New("Enable this MCP server in Codex or enter its connection details in Grove.")
		}
	}
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = work
	if agent {
		cmd.Env = []string{"HOME=" + home, "CODEX_HOME=" + home}
		for _, name := range []string{"PATH", "LANG", "TMPDIR", source.TokenEnv} {
			if name != "" {
				if value, ok := os.LookupEnv(name); ok {
					cmd.Env = append(cmd.Env, name+"="+value)
				}
			}
		}
	} else if home != "" {
		cmd.Env = append(os.Environ(), "CODEX_HOME="+home)
	}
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

func inspectTaskMCP(ctx context.Context, source mcpTaskSource) (options mcpTaskOptions, err error) {
	err = withTaskMCP(ctx, source, func(r *codexRPC, work string) error {
		thread, err := startMCPSourceThread(r, work)
		if err != nil {
			return err
		}
		options, err = readTaskMCPOptions(r, source.Server, thread)
		return err
	})
	return options, err
}

func readTaskMCPOptions(r *codexRPC, server, thread string) (mcpTaskOptions, error) {
	var response struct {
		Data []struct {
			Name, AuthStatus, RuntimeStatus string
			Tools                           map[string]struct {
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
		if entry.RuntimeStatus == "failed" && entry.AuthStatus != "notLoggedIn" {
			return options, errors.New("The MCP server could not start. Check its connection details and sign-in.")
		}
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

func listMCPContext(ctx context.Context, source mcpTaskSource) (items []sourceContextItem, err error) {
	err = withTaskMCP(ctx, source, func(r *codexRPC, work string) error {
		items, err = readMCPContext(r, work, source, false)
		return err
	})
	return items, err
}

func listAgentAppContext(ctx context.Context, source mcpTaskSource) (items []sourceContextItem, err error) {
	err = withScopedMCP(ctx, source, true, func(r *codexRPC, work string) error {
		items, err = readMCPContext(r, work, source, true)
		return err
	})
	return items, err
}

func readMCPContext(r *codexRPC, work string, source mcpTaskSource, agent bool) ([]sourceContextItem, error) {
	thread, err := startMCPSourceThread(r, work)
	if err != nil {
		return nil, err
	}
	if source.Kind == "Resource" {
		if agent {
			options, err := readTaskMCPOptions(r, source.Server, thread)
			if err != nil {
				return nil, err
			}
			if options.AuthStatus == "notLoggedIn" {
				return nil, errors.New("Sign in to this MCP server from Apps.")
			}
			if !slices.Contains(options.Resources, source.Target) {
				return nil, errors.New("The saved resource is unavailable on this MCP server.")
			}
		}
		var response struct{ Contents []struct{ Text string } }
		params := map[string]any{"server": source.Server, "uri": source.Target, "threadId": thread}
		if err := r.call("mcpServer/resource/read", params, &response); err != nil {
			return nil, errors.New("Could not read the MCP resource. Check its address and sign-in.")
		}
		var items []sourceContextItem
		for _, content := range response.Contents {
			items = append(items, decodeMCPContext(content.Text)...)
		}
		return boundedSourceContext(items), nil
	}
	options, err := readTaskMCPOptions(r, source.Server, thread)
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
	params := map[string]any{"threadId": thread, "server": source.Server, "tool": source.Target, "arguments": arguments}
	if r.call("mcpServer/tool/call", params, &result) != nil || result.IsError {
		return nil, errors.New("Could not read context from the MCP tool. Check its arguments and sign-in.")
	}
	if len(result.StructuredContent) > 0 && string(result.StructuredContent) != "null" {
		return boundedSourceContext(decodeMCPContext(string(result.StructuredContent))), nil
	}
	var items []sourceContextItem
	for _, content := range result.Content {
		if content.Type == "text" {
			items = append(items, decodeMCPContext(content.Text)...)
		}
	}
	return boundedSourceContext(items), nil
}

func startMCPSourceThread(r *codexRPC, work string) (string, error) {
	var thread struct{ Thread struct{ ID string } }
	params := map[string]any{"cwd": work, "ephemeral": true, "sandbox": "read-only", "approvalPolicy": "never"}
	if r.call("thread/start", params, &thread) != nil || thread.Thread.ID == "" {
		return "", errors.New("Could not open the MCP connection in Codex.")
	}
	return thread.Thread.ID, nil
}

func decodeMCPContext(raw string) []sourceContextItem {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return nil
	}
	var root any
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	if !json.Valid([]byte(raw)) || decoder.Decode(&root) != nil {
		return []sourceContextItem{makeSourceContext("", raw, "")}
	}
	rows, ok := contextRows(root)
	if !ok {
		rows = []any{root}
	}
	items := make([]sourceContextItem, 0, min(20, len(rows)))
	for _, row := range rows[:min(20, len(rows))] {
		if row == nil {
			continue
		}
		if text, ok := row.(string); ok {
			if strings.TrimSpace(text) != "" {
				items = append(items, makeSourceContext("", text, ""))
			}
			continue
		}
		fields, _ := row.(map[string]any)
		id := sourceString(fields, "id", "messageId", "threadId", "key", "identifier", "uri")
		link := sourceString(fields, "url", "webUrl", "html_url", "permalink")
		raw, _ := json.Marshal(row)
		var useful []string
		for _, key := range []string{"subject", "title", "from", "sender", "snippet", "body", "text", "description", "content", "summary"} {
			if value := sourceString(fields, key); value != "" {
				useful = append(useful, key+": "+trimRunes(value, 500))
			}
		}
		excerpt := string(raw)
		if len(useful) > 0 {
			excerpt = strings.Join(useful, "\n") + "\nRecord: " + trimRunes(excerpt, 500)
		}
		items = append(items, makeSourceContext(id, excerpt, link))
	}
	return items
}

func contextRows(root any) ([]any, bool) {
	if rows, ok := root.([]any); ok {
		return rows, true
	}
	fields, _ := root.(map[string]any)
	for _, key := range []string{"messages", "emails", "items", "issues", "records", "entries", "notifications", "tasks", "results", "data", "result", "content"} {
		if value, exists := fields[key]; exists {
			if rows, ok := contextRows(value); ok {
				return rows, true
			}
		}
	}
	return nil, false
}

func sourceString(fields map[string]any, keys ...string) string {
	for _, key := range keys {
		switch value := fields[key].(type) {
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

func makeSourceContext(id, excerpt, link string) sourceContextItem {
	if strings.TrimSpace(id) == "" {
		id = excerpt
	}
	if u, err := url.Parse(link); err != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		link = ""
	}
	return sourceContextItem{ID: fmt.Sprintf("%x", sha256.Sum256([]byte(id)))[:32], Excerpt: trimRunes(excerpt, 1300), URL: link}
}

func boundedSourceContext(items []sourceContextItem) []sourceContextItem {
	var result []sourceContextItem
	seen := map[string]bool{}
	for _, item := range items {
		if len(result) == 12 {
			break
		}
		if !seen[item.ID] {
			seen[item.ID] = true
			result = append(result, item)
		}
	}
	return result
}

func tomlSourceString(s string) string {
	raw, _ := json.Marshal(s)
	return string(raw)
}

func normalizeMCPConnection(source mcpTaskSource) (mcpTaskSource, error) {
	source.Server, source.Endpoint, source.Command = strings.TrimSpace(source.Server), strings.TrimSpace(source.Endpoint), strings.TrimSpace(source.Command)
	source.TokenEnv = strings.TrimSpace(source.TokenEnv)
	if !taskSourceID(source.Server) {
		return source, errors.New("Enter a connection name using letters, numbers, dashes or underscores.")
	}
	if source.Endpoint != "" && source.Command != "" {
		return source, errors.New("Enter a remote URL or a local command.")
	}
	if source.Endpoint != "" {
		u, err := url.Parse(source.Endpoint)
		if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
			return source, errors.New("Enter a valid HTTP or HTTPS MCP server URL without credentials.")
		}
	}
	if source.TokenEnv != "" && (source.Endpoint == "" || !taskSourceID(source.TokenEnv) || strings.Contains(source.TokenEnv, "-")) {
		return source, errors.New("Enter the name of the remote server’s token environment variable, rather than the token.")
	}
	if source.Command != "" {
		if strings.TrimSpace(source.CommandArgs) == "" {
			source.CommandArgs = "[]"
		}
		var args []string
		if json.Unmarshal([]byte(source.CommandArgs), &args) != nil || args == nil {
			return source, errors.New("Local command arguments must be a JSON array of strings.")
		}
		raw, _ := json.Marshal(args)
		source.CommandArgs = string(raw)
	} else {
		source.CommandArgs = ""
	}
	return source, nil
}

func normalizeTaskSource(source mcpTaskSource) (mcpTaskSource, error) {
	source, err := normalizeMCPConnection(source)
	if err != nil {
		return source, err
	}
	source.Target, source.Purpose = strings.TrimSpace(source.Target), strings.TrimSpace(source.Purpose)
	if source.Target == "" {
		return source, errors.New("Choose which resource or read-only tool will supply context.")
	}
	if source.AgentRead && source.Endpoint == "" && source.Command == "" {
		return source, errors.New("Enter the remote URL or local command before enabling agent reads.")
	}
	if (!source.AgentRead || source.Purpose != "") && (len(source.Purpose) < 8 || len(source.Purpose) > 500) {
		return source, errors.New("Describe what should become an action item in 8–500 characters.")
	}
	switch source.Kind {
	case "Resource":
		u, err := url.Parse(source.Target)
		if err != nil || u.Scheme == "" {
			return source, errors.New("Enter a valid MCP resource URI.")
		}
		source.Arguments = ""
	case "Tool":
		if strings.TrimSpace(source.Arguments) == "" {
			source.Arguments = "{}"
		}
		var fields map[string]json.RawMessage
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

type sourceOAuthEvent struct {
	URL string
	Err error
}

func signInSourceMCP(ctx context.Context, source mcpTaskSource, events chan<- sourceOAuthEvent) {
	err := withTaskMCP(ctx, source, func(r *codexRPC, _ string) error {
		var login struct{ AuthorizationURL, LoginID string }
		if r.call("mcpServer/oauth/login", map[string]any{"name": source.Server, "timeoutSecs": 240}, &login) != nil {
			return errors.New("Could not start OAuth for this MCP server.")
		}
		u, err := url.Parse(login.AuthorizationURL)
		if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
			return errors.New("The MCP server did not return a valid sign-in page.")
		}
		events <- sourceOAuthEvent{URL: login.AuthorizationURL}
		for {
			message, err := r.read()
			if err != nil {
				return errors.New("The MCP sign-in ended before completing.")
			}
			if message.Method != "mcpServer/oauthLogin/completed" {
				continue
			}
			var status struct {
				Name, LoginID string
				Success       bool
			}
			if json.Unmarshal(message.Params, &status) != nil || status.Name != source.Server ||
				(login.LoginID != "" && status.LoginID != "" && login.LoginID != status.LoginID) {
				continue
			}
			if !status.Success {
				return errors.New("The MCP sign-in did not finish.")
			}
			return nil
		}
	})
	events <- sourceOAuthEvent{Err: err}
}
