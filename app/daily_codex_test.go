package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

func fakeCodex(t *testing.T, h *harness) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	sh := filepath.Join(root, "fake-codex")
	script := "#!/bin/sh\nexec '" + strings.ReplaceAll(exe, "'", "'\\''") + "' -test.run '^TestGroveFakeCodexProcess$' -- grove-codex-fake \"$@\"\n"
	if err := os.WriteFile(sh, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	h.a.daily.buildBridge = func() (*codexBridge, error) {
		work, err := os.MkdirTemp(root, "work-")
		if err != nil {
			return nil, err
		}
		return &codexBridge{exe: sh, home: root, work: work}, nil
	}
	return root
}

func TestGroveFakeCodexProcess(t *testing.T) {
	if !slices.Contains(os.Args, "grove-codex-fake") {
		return
	}
	home := os.Getenv("CODEX_HOME")
	var threadID, historyPath string
	history := []codexTurn{}
	in := bufio.NewScanner(os.Stdin)
	out := json.NewEncoder(os.Stdout)
	var instructions, cwd string
	for in.Scan() {
		var m rpcMessage
		if json.Unmarshal(in.Bytes(), &m) != nil {
			os.Exit(2)
		}
		respond := func(result any) { _ = out.Encode(map[string]any{"id": m.ID, "result": result}) }
		switch m.Method {
		case "initialize":
			respond(map[string]any{})
		case "initialized":
		case "account/read":
			respond(map[string]any{"account": map[string]string{"type": "chatgpt"}})
		case "model/list":
			respond(map[string]any{"data": []map[string]any{
				{"id": "fixture-default", "model": "fixture-default", "displayName": "Default model", "isDefault": true},
				{"id": "fixture-other", "model": "fixture-other", "displayName": "Other model",
					"supportedReasoningEfforts": []map[string]string{{"reasoningEffort": "low"}, {"reasoningEffort": "medium"}, {"reasoningEffort": "high"}},
					"defaultReasoningEffort":    "medium"},
			}})
		case "thread/start", "thread/resume":
			var p struct{ ThreadID, Sandbox, ApprovalPolicy, DeveloperInstructions, Cwd string }
			_ = json.Unmarshal(m.Params, &p)
			code := slices.Contains(os.Args, `default_permissions="grove-project"`)
			powered := slices.Contains(os.Args, `web_search="live"`)
			expectedSandbox, expectedApproval, sandboxType := "read-only", "never", "readOnly"
			if code {
				expectedSandbox, sandboxType = "", "workspaceWrite"
			}
			if powered {
				switch {
				case slices.Contains(os.Args, `sandbox_mode="danger-full-access"`):
					expectedSandbox, sandboxType = "danger-full-access", "dangerFullAccess"
				case slices.Contains(os.Args, `sandbox_mode="workspace-write"`) && slices.Contains(os.Args, `sandbox_workspace_write.network_access=true`):
					expectedSandbox, expectedApproval, sandboxType = "workspace-write", "on-request", "workspaceWrite"
				default:
					os.Exit(3)
				}
			}
			if p.Sandbox != expectedSandbox || p.ApprovalPolicy != expectedApproval {
				os.Exit(3)
			}
			threadID = p.ThreadID
			if m.Method == "thread/start" {
				for i := 1; ; i++ {
					threadID = fmt.Sprintf("thread-%d", i)
					_, err := os.Stat(filepath.Join(home, threadID+".json"))
					if os.IsNotExist(err) {
						break
					}
					if err != nil {
						os.Exit(3)
					}
				}
			}
			historyPath = filepath.Join(home, threadID+".json")
			if m.Method == "thread/start" {
				if writeDailyJSON(historyPath, history) != nil {
					os.Exit(3)
				}
			} else if raw, err := os.ReadFile(historyPath); err != nil || json.Unmarshal(raw, &history) != nil {
				os.Exit(3)
			}
			instructions, cwd = p.DeveloperInstructions, p.Cwd
			respond(map[string]any{"thread": map[string]string{"id": threadID}, "cwd": p.Cwd,
				"sandbox": map[string]any{"type": sandboxType, "networkAccess": expectedApproval == "on-request"}})
		case "thread/turns/list":
			respond(map[string]any{"data": history})
		case "turn/start":
			var p struct {
				ThreadID, Model, Effort string
				Input                   []struct{ Type, Text, Path string }
			}
			_ = json.Unmarshal(m.Params, &p)
			var raw map[string]json.RawMessage
			_ = json.Unmarshal(m.Params, &raw)
			if record, err := os.OpenFile(filepath.Join(home, "fake-turn-params"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
				_, sent := raw["effort"]
				_, _ = fmt.Fprintf(record, "model=%s effort=%s sent=%t\n", p.Model, p.Effort, sent)
				_ = record.Close()
			}
			if p.ThreadID != threadID || len(p.Input) == 0 || p.Input[0].Type != "text" {
				os.Exit(4)
			}
			expectedImage := strings.Contains(p.Input[0].Text, "Describe the fixture image")
			if expectedImage != (len(p.Input) == 2) || len(p.Input) > 2 {
				os.Exit(15)
			}
			if expectedImage {
				input := p.Input[1]
				raw, err := os.ReadFile(input.Path)
				if input.Type != "localImage" || err != nil || !strings.HasPrefix(string(raw), "\x89PNG\r\n\x1a\n") {
					os.Exit(16)
				}
			}
			f, err := os.OpenFile(filepath.Join(home, "fake-starts"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
			if err != nil {
				os.Exit(5)
			}
			_, _ = fmt.Fprintln(f, "start")
			_ = f.Close()
			if strings.Contains(p.Input[0].Text, "Grove power fixture") {
				if question := strings.Contains(p.Input[0].Text, "ask"); question || strings.Contains(p.Input[0].Text, "child") {
					turn := fakePowerTurn(in, out, home, threadID, historyPath, m, p.Input[0].Text, history)
					history = append([]codexTurn{turn}, history...)
					continue
				}
			}
			_ = out.Encode(map[string]any{"id": "tool-1", "method": "item/commandExecution/requestApproval", "params": map[string]any{}})
			if !in.Scan() {
				os.Exit(7)
			}
			var denied rpcMessage
			if json.Unmarshal(in.Bytes(), &denied) != nil || string(denied.ID) != "\"tool-1\"" || len(denied.Error) == 0 {
				os.Exit(8)
			}
			turn := codexTurn{ID: fmt.Sprintf("turn-%d", len(history)+1), Status: "completed"}
			user := codexItem{Type: "userMessage", Content: []struct{ Text string }{{Text: p.Input[0].Text}}}
			answer := "READY: Draft agenda\nReview the action owners."
			if _, input, planning := strings.Cut(p.Input[0].Text, planningPrefix); planning {
				var candidates []planCandidate
				if json.Unmarshal([]byte(input), &candidates) != nil || len(candidates) == 0 || len(candidates) > 3 {
					os.Exit(12)
				}
				var plans []dailyPlan
				for _, c := range candidates {
					plan := dailyPlan{ID: c.ID, Group: "agent", Action: "Draft a three-point agenda covering service rollout.", Expected: "An agenda with owners and discussion slots."}
					if strings.Contains(c.Excerpt, "security approval") {
						plan.Action = "Draft an agenda item about the security approval decision."
					}
					if strings.Contains(c.Excerpt, "partner update") {
						plan.Action = "Draft a partner update with the next milestone and owner."
						plan.Expected = "A short partner update for review."
					}
					if strings.Contains(c.Excerpt, "launch notes") {
						plan.Group = "review"
						plan.Action = "Prepare release copy for the customer site."
						plan.Expected = "A launch announcement draft."
						plan.Question = "Who should approve the copy before it goes live?"
					}
					plans = append(plans, plan)
				}
				if err := writeDailyJSON(filepath.Join(home, "fake-plan-input.json"), candidates); err != nil {
					os.Exit(13)
				}
				data, _ := json.Marshal(map[string]any{"plans": plans})
				answer = string(data)
			} else if !strings.Contains(instructions, "READY:") || !strings.Contains(instructions, "REVIEW:") {
				os.Exit(14)
			}
			if strings.Contains(p.Input[0].Text, "User instruction: Make it shorter") {
				answer = "REVIEW: Which day should the draft mention?"
			}
			if strings.Contains(instructions, "full replacement text") {
				answer = `READY: {"replacement":"Revised project note"}`
			} else if strings.Contains(instructions, "one reusable preference") {
				answer = `READY: {"memory":"Release summaries are concise."}`
			} else if strings.Contains(p.Input[0].Text, "Agent profile instructions") {
				answer = fmt.Sprintf("READY: %s, turn %d, model %s", threadID, len(history)+1, p.Model)
			}
			if strings.Contains(p.Input[0].Text, "Change Grove’s table rendering.") {
				if strings.Contains(instructions, "own local source checkout") {
					if err := os.WriteFile(filepath.Join(cwd, "table-change.txt"), []byte("edited"), 0o600); err != nil {
						os.Exit(17)
					}
					answer = "READY: Changed the table renderer."
				} else {
					if !strings.Contains(instructions, "READY: "+groveChangeMarker) {
						os.Exit(17)
					}
					answer = "READY: " + groveChangeMarker
				}
			}
			if strings.Contains(p.Input[0].Text, "Retry Grove fixture") && strings.Contains(instructions, "own local source checkout") {
				change := filepath.Join(cwd, "retry-change.txt")
				input := p.Input[0].Text
				if strings.Contains(input, "Previous Grove attempt") {
					want := pick(strings.Contains(input, "partial"), "Agent could not finish the first edit", "fixture check tail")
					if want == "fixture check tail" && !strings.Contains(input, "go vet") {
						os.Exit(23)
					}
					if existing, err := os.ReadFile(change); err != nil || string(existing) != "first edit" || !strings.Contains(input, want) {
						os.Exit(20)
					}
					if err := os.WriteFile(change, []byte("fixed edit"), 0o600); err != nil {
						os.Exit(21)
					}
					answer = "READY: Finished the original Grove edit."
				} else {
					if err := os.WriteFile(change, []byte("first edit"), 0o600); err != nil {
						os.Exit(22)
					}
					answer = pick(strings.Contains(input, "partial"), "REVIEW: Agent could not finish the first edit.", "READY: Changed Grove.")
				}
			}
			turn.Items = []codexItem{user, {Type: "agentMessage", Text: answer}}
			history = append([]codexTurn{turn}, history...)
			if err := writeDailyJSON(historyPath, history); err != nil {
				os.Exit(6)
			}
			// Simulate a completed server turn whose start acknowledgement
			// never made it to the client.
			if strings.Contains(p.Input[0].Text, "disconnect") && len(history) == 1 {
				os.Exit(0)
			}
			respond(map[string]any{"turn": map[string]string{"id": turn.ID, "status": "inProgress"}})
			if (strings.Contains(p.Input[0].Text, "hold") || strings.Contains(p.Input[0].Text, "wait-for-cancel")) && len(history) == 1 {
				if !in.Scan() {
					os.Exit(9)
				}
				var interrupt rpcMessage
				if json.Unmarshal(in.Bytes(), &interrupt) != nil || interrupt.Method != "turn/interrupt" {
					os.Exit(10)
				}
				if err := os.WriteFile(filepath.Join(home, "fake-interrupt"), []byte(turn.ID), 0o600); err != nil {
					os.Exit(11)
				}
				// The final reply was already recorded by the provider,
				// but the client loses the completion notification.
				os.Exit(0)
			}
			_ = out.Encode(map[string]any{"method": "turn/completed", "params": map[string]any{"threadId": threadID, "turn": turn}})
		}
	}
	os.Exit(0)
}

func finishFakeDaily(t *testing.T, h *harness) {
	t.Helper()
	ch := h.a.daily.finished
	if ch == nil {
		t.Fatal("no running Codex turn")
	}
	select {
	case r := <-ch:
		h.a.finishDaily(r)
	case <-time.After(8 * time.Second):
		t.Fatal("fake server did not finish")
	}
	h.tt.Frame()
}

func TestDailyCodexRetriesWithoutRepeatingCompletedTurnAndNestsReply(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/p.md": "- TODO Draft the agenda disconnect\n  due:: 2026-12-01\n- Another block\n"})
	root := fakeCodex(t, h)
	h.tt.Frame()
	s := h.a.daily
	id := s.items[0].ID
	submitTestInstruction(t, h, id, "@agent")
	finishFakeDaily(t, h)
	record := s.Records[id]
	if j := record.Job; j.State != "Failed" {
		t.Fatalf("wanted disconnected failure, got %+v", j)
	}
	reopenDaily(t, h.a, s.path)
	h.a.daily.buildBridge = s.buildBridge
	s = h.a.daily
	record = s.Records[id]
	if err := h.a.launchDaily(record); err != nil {
		t.Fatal(err)
	}
	p, b := h.a.g.block(id)
	if err := core.ApplyOps(p.doc, []core.Op{{Op: "move_down", At: p.doc.PathOf(b)}}); err != nil {
		t.Fatal(err)
	}
	a := h.a
	a.dailyEdit(p)
	finishFakeDaily(t, h)
	if j := record.Job; j.State != "Ready" || !j.Delivered {
		t.Fatalf("saved result: %+v", j)
	}
	if starts, _ := os.ReadFile(filepath.Join(root, "fake-starts")); string(starts) != "start\n" {
		t.Fatalf("completed turn was repeated: %q", starts)
	}
	_, reply := a.g.block(importedID("reply:" + record.Job.ID))
	if reply == nil || !withinBlock(p, b, reply) || !taskOpen(b) {
		t.Fatal("reply did not reach the moved, still-open task")
	}
	first := record.Job
	first.Delivered = false // crash after the note write, before acknowledgement
	a.recoverDailyReplies()
	if !first.Delivered || strings.Count(string(core.Serialize(p.doc)), "@agent: Draft agenda") != 1 {
		t.Fatal("duplicate draft")
	}
	comment := submitTestInstruction(t, h, id, "@agent Make it shorter")
	finishFakeDaily(t, h)
	job := record.Job
	if job.State != "Needs your review" || record.Thread != "thread-1" {
		t.Fatalf("nested review: %+v", job)
	}
	if _, reply = a.g.block(importedID("reply:" + job.ID)); reply == nil || !withinBlock(p, comment, reply) {
		t.Fatal("reply was not a child of the instruction")
	}
	if _, status := a.g.block(importedID("status:" + job.ID)); status == nil || !withinBlock(p, comment, status) || !strings.Contains(status.Content, "Needs your review") {
		t.Fatal("the review status was not nested under the submitted instruction")
	}
	if a.zoom != b {
		t.Fatal("task zoom did not survive the reply")
	}
	reopenDaily(t, a, s.path)
	a.daily.buildBridge = s.buildBridge
	a.edit(comment, runeLen(comment.Content))
	h.tt.Frame()
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Advance(time.Second)
	if raw, _ := os.ReadFile(filepath.Join(root, "fake-starts")); string(raw) != "start\nstart\n" || a.daily.active != "" {
		t.Fatal("the same instruction started another turn after reopen")
	}
}

func TestDailyCancelAndDeletedParentRecovery(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/p.md": "- TODO Draft the agenda hold\n  due:: 2026-12-01\n"})
	root := fakeCodex(t, h)
	h.tt.Frame()
	s := h.a.daily
	id := s.items[0].ID
	submitTestInstruction(t, h, id, "@agent")
	r := s.Records[id]
	deadline := time.Now().Add(7 * time.Second)
	for {
		raw, _ := os.ReadFile(s.checkpoint(r.Job.ID))
		var cp codexCheckpoint
		if json.Unmarshal(raw, &cp) == nil && cp.Turn != "" {
			break
		}
		if !time.Now().Before(deadline) {
			t.Fatal("fake turn did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	s.cancel()
	finishFakeDaily(t, h)
	if mark, err := os.ReadFile(filepath.Join(root, "fake-interrupt")); err != nil || string(mark) != "turn-1" || r.Job.State != "Failed" {
		t.Fatalf("cancel did not interrupt the active turn: mark=%q status=%s", mark, r.Job.State)
	}
	if err := h.a.launchDaily(r); err != nil {
		t.Fatal(err)
	}
	p, b := h.a.g.block(id)
	if err := core.ApplyOps(p.doc, []core.Op{{Op: "delete", At: p.doc.PathOf(b)}}); err != nil {
		t.Fatal(err)
	}
	h.a.dailyEdit(p)
	finishFakeDaily(t, h)
	if r.Job.Delivered || !strings.Contains(r.Job.Error, "deleted") || r.Job.Text == "" {
		t.Fatalf("deleted result: %+v", r.Job)
	}
	h.a.recoverDeletedDaily(r)
	h.a.recoverDeletedDaily(r)
	day := h.a.g.page(h.a.g.dayName(todayDaily))
	if !r.Job.Delivered || strings.Count(string(core.Serialize(day.doc)), "Recovered draft from @agent: Draft agenda") != 1 {
		t.Fatal("recovery was not idempotent")
	}
	if raw, _ := os.ReadFile(filepath.Join(root, "fake-starts")); string(raw) != "start\n" {
		t.Fatal("retried completed turn")
	}
}
