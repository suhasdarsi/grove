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
	script := "#!/bin/sh\nexec '" + strings.ReplaceAll(exe, "'", "'\\''") + "' -test.run '^TestGroveFakeCodexProcess$' -- grove-codex-fake\n"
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
	historyPath := filepath.Join(home, "fake-history.json")
	raw, _ := os.ReadFile(historyPath)
	history := []codexTurn{}
	_ = json.Unmarshal(raw, &history)
	in := bufio.NewScanner(os.Stdin)
	out := json.NewEncoder(os.Stdout)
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
		case "thread/start", "thread/resume":
			var p struct{ ThreadID, Sandbox, ApprovalPolicy string }
			_ = json.Unmarshal(m.Params, &p)
			if p.Sandbox != "read-only" || p.ApprovalPolicy != "never" || m.Method == "thread/resume" && p.ThreadID != "thread-1" {
				os.Exit(3)
			}
			respond(map[string]any{"thread": map[string]string{"id": "thread-1"}})
		case "thread/turns/list":
			respond(map[string]any{"data": history})
		case "turn/start":
			var p struct {
				ThreadID string
				Input    []struct{ Text string }
			}
			_ = json.Unmarshal(m.Params, &p)
			if p.ThreadID != "thread-1" || len(p.Input) != 1 {
				os.Exit(4)
			}
			f, err := os.OpenFile(filepath.Join(home, "fake-starts"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
			if err != nil {
				os.Exit(5)
			}
			_, _ = fmt.Fprintln(f, "start")
			_ = f.Close()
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
			if strings.Contains(p.Input[0].Text, "User instruction:") {
				answer = "REVIEW: Which day should the draft mention?"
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
			if strings.Contains(p.Input[0].Text, "hold") && len(history) == 1 {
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
			_ = out.Encode(map[string]any{"method": "turn/completed", "params": map[string]any{"threadId": "thread-1", "turn": turn}})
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
	h.a.startDaily(id, "", "")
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
	if !first.Delivered || strings.Count(string(core.Serialize(p.doc)), "Codex: Draft agenda") != 1 {
		t.Fatal("duplicate draft")
	}
	comment := core.AppendBlock(p.doc, b, "Make it shorter", [2]string{"id", newUUID()})
	a.dailyEdit(p)
	a.focusDaily(id)
	h.tt.Frame()
	a.choose(comment, comment)
	h.tt.Frame()
	if err := h.tt.Click("Send instruction to Codex"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	finishFakeDaily(t, h)
	job := record.Job
	if job.State != "Needs your review" || record.Thread != "thread-1" {
		t.Fatalf("nested review: %+v", job)
	}
	if _, reply = a.g.block(importedID("reply:" + job.ID)); reply == nil || !withinBlock(p, comment, reply) {
		t.Fatal("reply was not a child of the instruction")
	}
	if a.zoom != b {
		t.Fatal("task zoom did not survive the reply")
	}
	a.startDaily(id, "Make it shorter", comment.ID)
	if s.active != "" {
		t.Fatal("the same instruction started another turn")
	}
}

func TestDailyCancelAndDeletedParentRecovery(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/p.md": "- TODO Draft the agenda hold\n  due:: 2026-12-01\n"})
	root := fakeCodex(t, h)
	h.tt.Frame()
	s := h.a.daily
	id := s.items[0].ID
	h.a.startDaily(id, "", "")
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
	h.a.recoverDeletedDaily(r.Job)
	h.a.recoverDeletedDaily(r.Job)
	day := h.a.g.page(h.a.g.dayName(todayDaily))
	if !r.Job.Delivered || strings.Count(string(core.Serialize(day.doc)), "Recovered Codex draft: Draft agenda") != 1 {
		t.Fatal("recovery was not idempotent")
	}
	if raw, _ := os.ReadFile(filepath.Join(root, "fake-starts")); string(raw) != "start\n" {
		t.Fatal("retried completed turn")
	}
}
