package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"grove/core"
)

func TestAgentAccessModesAndSavedSettings(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/p.md": "- A note\n"})
	s := h.a.daily
	if s.builtInAgent().Access.level() != agentThisMac || addTestAgent(t, s, "builder", "").Access.level() != agentThisMac {
		t.Fatal("new Codex agents must default to This Mac")
	}
	p := s.builtInAgent()
	folder, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p.Access = agentAccess{Level: agentFolder, Folder: folder}
	if _, err := s.saveDefaultAgent(p); err != nil {
		t.Fatal(err)
	}
	reopenDaily(t, h.a, s.path)
	if got := h.a.daily.builtInAgent().Access; got != p.Access {
		t.Fatalf("restored access = %+v", got)
	}
	userHome := t.TempDir()
	userTemp := t.TempDir()
	userPath := filepath.Join(userHome, "custom-tools")
	t.Setenv("PATH", userPath)
	t.Setenv("TMPDIR", userTemp)
	t.Setenv(notesTokenEnv, "fake-private-run-token")
	t.Setenv(claudeKeyEnv, "fake-private-grove-key")
	t.Setenv("CODEX_HOME", "fake-caller-codex-home")
	for _, tc := range []struct {
		level, mode, approval, web, shell, cwd string
	}{
		{agentNotesOnly, "read-only", "never", "disabled", "false", "/scratch"},
		{agentFolder, "workspace-write", "on-request", "live", "true", folder},
		{agentThisMac, "danger-full-access", "never", "live", "true", userHome},
	} {
		t.Run(tc.level, func(t *testing.T) {
			b := codexBridge{work: "/scratch", home: "/codex", userHome: userHome, access: agentAccess{Level: tc.level}}
			if tc.level == agentFolder {
				b.access.Folder = folder
			}
			args := b.rpcArgs()
			for _, want := range []string{
				fmt.Sprintf("sandbox_mode=%q", tc.mode),
				fmt.Sprintf("approval_policy=%q", tc.approval),
				fmt.Sprintf("web_search=%q", tc.web),
				"features.shell_tool=" + tc.shell,
			} {
				if !slices.Contains(args, want) {
					t.Errorf("missing %s", want)
				}
			}
			if b.runDirectory() != tc.cwd {
				t.Errorf("cwd %q, want %q", b.runDirectory(), tc.cwd)
			}
			shellEnv := make(map[string]string)
			for _, arg := range args {
				if setting, ok := strings.CutPrefix(arg, "shell_environment_policy.set."); ok {
					name, value, _ := strings.Cut(setting, "=")
					shellEnv[name], _ = strconv.Unquote(value)
				}
			}
			if slices.ContainsFunc(args, func(arg string) bool { return strings.Contains(arg, "fake-private-") }) {
				t.Fatal("Grove-private values were exported to Codex commands")
			}
			switch tc.level {
			case agentNotesOnly:
				if len(shellEnv) != 0 || slices.Contains(args, `shell_environment_policy.inherit="none"`) {
					t.Fatalf("Notes only gained a shell environment: %v", shellEnv)
				}
			case agentFolder:
				for _, flag := range []string{
					`sandbox_workspace_write.network_access=true`, `shell_environment_policy.inherit="none"`,
					`allow_login_shell=false`, `approvals_reviewer="user"`, `sandbox_workspace_write.exclude_slash_tmp=true`,
					`sandbox_workspace_write.exclude_tmpdir_env_var=true`,
				} {
					if !slices.Contains(args, flag) {
						t.Errorf("One folder lost %s", flag)
					}
				}
				if len(shellEnv) != 4 || shellEnv["HOME"] != "/scratch" || shellEnv["TMPDIR"] != "/scratch" ||
					shellEnv["PATH"] != "/opt/homebrew/bin:/opt/zerobrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin" ||
					shellEnv["GIT_CONFIG_NOSYSTEM"] != "1" {
					t.Fatalf("One folder shell environment changed: %v", shellEnv)
				}
			case agentThisMac:
				if !slices.Contains(args, `shell_environment_policy.inherit="none"`) || !slices.Contains(args, `allow_login_shell=false`) {
					t.Fatal("This Mac must use the explicit command environment without a login shell")
				}
				path := filepath.SplitList(shellEnv["PATH"])
				if shellEnv["HOME"] != userHome || shellEnv["TMPDIR"] != userTemp || len(path) == 0 || path[0] != userPath ||
					!slices.Contains(path, "/opt/homebrew/bin") || !slices.Contains(path, filepath.Join(userHome, ".local/bin")) {
					t.Fatalf("This Mac shell environment: %v", shellEnv)
				}
				for _, name := range []string{"GIT_CONFIG_NOSYSTEM", "CODEX_HOME", notesTokenEnv, claudeKeyEnv} {
					if _, ok := shellEnv[name]; ok {
						t.Errorf("This Mac shell unexpectedly receives %s", name)
					}
				}
				appServer := b.command(context.Background()).Env
				if !slices.Contains(appServer, "HOME=/codex") || !slices.Contains(appServer, "CODEX_HOME=/codex") {
					t.Error("Codex app-server lost its isolated auth home")
				}
			}
		})
	}
	b := codexBridge{project: folder, work: "/scratch"}
	if b.runDirectory() != folder || !slices.Contains(b.rpcArgs(), `default_permissions="grove-project"`) {
		t.Fatal("linked Notes only page lost its existing project permissions")
	}
	b.access = agentAccess{Level: agentFolder, Folder: "/picked"}
	if b.runDirectory() != folder || !slices.Contains(b.rpcArgs(), `sandbox_workspace_write.writable_roots=["/scratch","/picked"]`) {
		t.Fatal("folder level narrowed a linked project's permissions")
	}
}

type authenticatedNotesTransport struct {
	token string
}

func (x authenticatedNotesTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+x.token)
	return http.DefaultTransport.RoundTrip(req)
}

func TestAgentNotesServerToolsAndReversibleAudit(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/p.md": "- Existing note\n  - Its child\n- Another block\n"})
	a := h.a
	r := &dailyRecord{Job: &dailyJob{ID: newUUID(), Child: "fixture", State: "Running"}}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	session := newAgentSession()
	server, err := openNotesMCP(ctx, session, true)
	if err != nil {
		t.Fatal(err)
	}
	defer server.server.Close()
	check := func(origin, token string, code int) {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.url, nil)
		if err != nil {
			t.Fatal(err)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != code {
			t.Fatalf("HTTP %d, want %d", res.StatusCode, code)
		}
	}
	check("", "wrong", http.StatusUnauthorized)
	check("https://example.invalid", server.token, http.StatusForbidden)
	client := mcp.NewClient(&mcp.Implementation{Name: "fixture", Version: "1"}, nil)
	link, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: server.url,
		HTTPClient: &http.Client{Transport: authenticatedNotesTransport{server.token}}, DisableStandaloneSSE: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer link.Close()
	tools, err := link.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 8 {
		t.Fatalf("tools: %+v (%v)", tools, err)
	}
	call := func(name string, args any, out any) {
		t.Helper()
		type response struct {
			result *mcp.CallToolResult
			err    error
		}
		reply := make(chan response, 1)
		go func() {
			result, err := link.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
			reply <- response{result, err}
		}()
		for {
			select {
			case apply := <-session.events:
				apply(a, r)
			case res := <-reply:
				if res.err != nil || res.result == nil || res.result.IsError {
					t.Fatalf("%s: %+v (%v)", name, res.result, res.err)
				}
				data, err := json.Marshal(res.result.StructuredContent)
				if err != nil || json.Unmarshal(data, out) != nil {
					t.Fatalf("%s returned %s (%v)", name, data, err)
				}
				return
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
		}
	}
	var found notesResult
	call("search_notes", noteQuery{Query: "Existing"}, &found)
	if len(found.Blocks) != 1 || found.Blocks[0].Ref == "" {
		t.Fatalf("search returned %+v", found)
	}
	ref := found.Blocks[0].Ref
	call("read_block", noteTarget{Block: ref}, &found)
	if len(found.Blocks) != 2 || found.Blocks[1].Depth != 1 || found.Blocks[1].Text != "Its child" {
		t.Fatalf("read returned %+v", found)
	}
	var added, edited, made, task noteResult
	call("add_block", noteAdd{Parent: ref, Text: "Child from agent"}, &added)
	call("edit_block", noteEdit{Block: ref, Previous: "Existing note", Text: "Agent revision"}, &edited)
	call("create_page", noteCreate{Page: "New page", Text: "New page body"}, &made)
	call("create_task", noteAdd{Page: "New page", Text: "Review fixture"}, &task)
	call("list_open_tasks", struct{}{}, &found)
	if len(found.Blocks) != 1 || found.Blocks[0].BlockID != task.BlockID || len(r.Job.NoteWrites) != 4 {
		t.Fatalf("tasks or audit missing: %+v, %+v", found, r.Job.NoteWrites)
	}
	var read notesResult
	call("read_page", notePage{Page: "New page"}, &read)
	if len(read.Blocks) != 2 || read.Blocks[0].BlockID != made.BlockID {
		t.Fatalf("page: %+v", read)
	}
	p, b := a.g.block(added.BlockID)
	if label, fresh := a.noteAuthorship(b); !fresh || !strings.Contains(label, "@agent") {
		t.Fatalf("authorship: %q %t", label, fresh)
	}
	if err := markAgentNoteHumanEdit(p, b, "Keep my specific revision"); err != nil {
		t.Fatal(err)
	}
	a.dailyEdit(p)
	a.undoAgentWrites(r.Job, false)
	if !r.Job.WritesUndone || !slices.Equal(r.Job.SkippedWrites, []string{added.BlockID}) {
		t.Fatalf("skip list: %+v", r.Job.SkippedWrites)
	}
	if _, err := os.Stat(filepath.Join(a.dir, "pages", "New page.md")); !os.IsNotExist(err) {
		t.Fatalf("agent page still exists: %v", err)
	}
	if _, b := a.g.block(edited.BlockID); b.Content != "Existing note" {
		t.Fatalf("edit not undone: %+v", b)
	}
	if _, b := a.g.block(added.BlockID); b.Content != "Keep my specific revision" {
		t.Fatalf("human revision was altered: %+v", b)
	}
	a.undoAgentWrites(r.Job, true)
	if _, b := a.g.block(task.BlockID); b == nil || !taskOpen(b) {
		t.Fatal("redo did not restore the task")
	}
	if _, b := a.g.block(edited.BlockID); b.Content != "Agent revision" {
		t.Fatalf("edit not redone: %+v", b)
	}
}

func fakePowerTurn(in *bufio.Scanner, out *json.Encoder, home, thread, historyPath string, m rpcMessage, input string, history []codexTurn) codexTurn {
	turn := codexTurn{ID: fmt.Sprintf("turn-%d", len(history)+1), Status: "interrupted"}
	_ = writeDailyJSON(historyPath, append([]codexTurn{turn}, history...))
	_ = out.Encode(map[string]any{"id": m.ID, "result": map[string]any{"turn": turn}})
	sendItem := func(method string, item codexItem) {
		_ = out.Encode(map[string]any{"method": method, "params": map[string]any{"turnId": turn.ID, "item": item}})
	}
	item := codexItem{ID: "fixture-command", Type: "commandExecution", Command: "fixture command", Status: "inProgress"}
	sendItem("item/started", item)
	if strings.Contains(input, "child") {
		exe, _ := os.Executable()
		cmd := exec.CommandContext(context.Background(), exe, "-test.run", "^TestAgentPowerIdleChild$", "--", "grove-idle-child")
		cmd.Dir = home
		isolateCodexProcess(cmd) // exercise children that make their own process group
		if cmd.Start() != nil || os.WriteFile(filepath.Join(home, "child-pid"), []byte(fmt.Sprint(cmd.Process.Pid)), 0o600) != nil {
			os.Exit(35)
		}
		for in.Scan() {
			// The fixture waits for Grove's forced cleanup after the grace period.
		}
		os.Exit(0)
	}
	method := "item/tool/requestUserInput"
	params := map[string]any{"threadId": thread, "turnId": turn.ID}
	if strings.Contains(input, "approval") {
		method = "item/commandExecution/requestApproval"
		params["command"] = "fixture command"
		params["reason"] = "Needs confirmation"
		params["availableDecisions"] = []string{"accept", "decline", "cancel"}
	} else {
		params["questions"] = []agentPrompt{{ID: "db", Question: "Which database?", Options: []agentOption{{Label: "SQLite"}, {Label: "Postgres"}}}}
	}
	_ = out.Encode(map[string]any{"id": 303, "method": method, "params": params})
	if !in.Scan() {
		os.Exit(31)
	}
	var answer rpcMessage
	_ = json.Unmarshal(in.Bytes(), &answer)
	var reply struct {
		Decision string
		Answers  map[string]struct{ Answers []string }
	}
	_ = json.Unmarshal(answer.Result, &reply)
	if string(answer.ID) != "303" ||
		(method == "item/tool/requestUserInput" && !slices.Equal(reply.Answers["db"].Answers, []string{"SQLite"})) ||
		(method == "item/commandExecution/requestApproval" && reply.Decision != "decline") {
		os.Exit(32)
	}
	code := 1
	item.ExitCode, item.Status, item.AggregatedOutput = &code, "failed", "line one\nline two\nline three\nline four\n"
	sendItem("item/completed", item)
	turn.Status = "completed"
	turn.Items = []codexItem{{Type: "agentMessage", Text: "READY: Resumed the fixture."}}
	_ = writeDailyJSON(historyPath, append([]codexTurn{turn}, history...))
	_ = out.Encode(map[string]any{"method": "turn/completed", "params": map[string]any{"threadId": thread, "turn": turn}})
	return turn
}

func TestAgentPowerIdleChild(t *testing.T) {
	if slices.Contains(os.Args, "grove-idle-child") {
		time.Sleep(time.Minute)
	}
}

func waitAgentState(t *testing.T, h *harness, j *dailyJob, state string) {
	t.Helper()
	for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline); {
		h.tt.Advance(100 * time.Millisecond)
		if j.State == state {
			return
		}
		if j.State == "Failed" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("run state %s (%s), want %s", j.State, j.Error, state)
}

func TestAgentPowerSameTurnQuestionAndApproval(t *testing.T) {
	for _, level := range []string{agentNotesOnly, agentFolder, agentThisMac} {
		t.Run(level, func(t *testing.T) {
			h := dailyHarness(t, map[string]string{"pages/p.md": "- Project note\n  id:: " + agentTestAnchor + "\n"})
			fakeCodex(t, h)
			p := h.a.daily.builtInAgent()
			p.Access = agentAccess{Level: level}
			if level == agentFolder {
				p.Access.Folder = t.TempDir()
			}
			if _, err := h.a.daily.saveDefaultAgent(p); err != nil {
				t.Fatal(err)
			}
			instruction := "@agent Grove power fixture ask"
			if level == agentFolder {
				instruction += " approval"
			}
			request := submitTestInstruction(t, h, agentTestAnchor, instruction)
			r := h.a.daily.poweredRunAt(request.ID)
			waitAgentState(t, h, r.Job, agentWaiting)
			q := r.Job.Question
			if q.Thread != r.Thread || q.Turn != "turn-1" || len(r.Job.Activity) == 0 {
				t.Fatalf("question/progress: %+v / %+v", q, r.Job.Activity)
			}
			if rows := h.a.buildCatchUp(h.a.daily.today); len(rows) == 0 || rows[0].lead != statusWaitingForYou || rows[0].block.ID != request.ID {
				t.Fatalf("question did not lead Today's catch-up: %+v", rows)
			}
			answer := agentAnswer{Values: map[string]string{"db": "SQLite"}}
			if level == agentFolder {
				answer = agentAnswer{Decision: "decline"}
			}
			h.a.answerAgent(r, q, answer)
			waitAgentState(t, h, r.Job, "Ready")
			if r.Job.Text != "Resumed the fixture." || len(r.Job.Commands) != 1 || r.Job.Commands[0].FailureTail != "line two\nline three\nline four" {
				t.Fatalf("run did not resume and audit the command: %+v", r.Job)
			}
			if _, note := h.a.g.block(q.NoteID); note == nil || len(note.Children) != 1 {
				t.Fatalf("conversation not saved under the mention: %+v", note)
			}
		})
	}
}

func TestAgentPowerQuestionSurvivesRestart(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/p.md": "- Project note\n  id:: " + agentTestAnchor + "\n"})
	fakeCodex(t, h)
	old := h.a.daily
	request := submitTestInstruction(t, h, agentTestAnchor, "@agent Grove power fixture ask")
	r := old.poweredRunAt(request.ID)
	waitAgentState(t, h, r.Job, agentWaiting)
	q := r.Job.Question
	old.cancel()
	select {
	case <-old.finished:
	case <-time.After(5 * time.Second):
		t.Fatal("old provider did not exit")
	}
	h.a.closeAll()
	a, err := newApp(h.a.dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.closeAll)
	a.clock = h.a.clock
	reopenDaily(t, a, old.path)
	a.daily.buildBridge = old.buildBridge
	reopened := &harness{t: t, a: a, tt: ui.NewTester(a.view, 1000, 700)}
	reopened.tt.Frame()
	recovered := a.daily.poweredRunAt(request.ID)
	if recovered == nil || recovered.Job.Question == nil || recovered.Job.Question.NoteID != q.NoteID {
		t.Fatal("waiting question did not survive reopening")
	}
	a.answerAgent(recovered, recovered.Job.Question, agentAnswer{Values: map[string]string{"db": "SQLite"}})
	waitAgentState(t, reopened, recovered.Job, "Ready")
	if recovered.Thread != q.Thread || !strings.Contains(recovered.Job.FollowUp, "Answer: SQLite") {
		t.Fatalf("answer did not use the old thread: %+v", recovered)
	}
}

func TestAgentNoteCreationUsesNormalOutlineUndo(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/p.md": "- An existing note\n"})
	a := h.a
	r := &dailyRecord{Job: &dailyJob{ID: newUUID(), Child: "fixture"}}
	notes := &agentNotesAccess{}
	made, err := notes.create(a, r, noteCreate{Page: "Undo me", Text: "Agent note"})
	if err != nil {
		t.Fatal(err)
	}
	a.undoStep()
	if _, b := a.g.block(made.BlockID); b != nil || a.g.find(made.Page).exists {
		t.Fatal("normal undo kept the created page")
	}
	a.redoStep()
	if p, b := a.g.block(made.BlockID); b == nil || property(b, agentAuthorProperty) == "" || a.dailySave(p) != nil {
		t.Fatal("normal redo failed to restore attributed page")
	}
	if _, err := os.Stat(filepath.Join(a.dir, core.PageFile(made.Page))); err != nil {
		t.Fatal(err)
	}
}
