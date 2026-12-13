package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestClaudeChat(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("requires Node")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir, err := claudeDir()
	if err != nil {
		t.Fatal(err)
	}
	write := func(p, data string) {
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(os.Getenv("HOME"), ".local/bin/claude"), "#!/bin/sh\nexit 1\n")
	write(filepath.Join(dir, "ready"), "")
	sdk := filepath.Join(dir, "node_modules/@anthropic-ai/claude-agent-sdk")
	write(filepath.Join(sdk, "package.json"), `{"type":"module","main":"index.js"}`)
	write(filepath.Join(sdk, "index.js"), `
 export async function* query({prompt,options:o}){
 if(o.tools.length || !o.strictMcpConfig || o.settingSources.length) throw Error("unsafe")
 if(prompt==="wait"){await new Promise(r=>setTimeout(r,20000));return}
 if(prompt==="fail") throw Error("offline")
 if(o.resume ? o.resume!=="one" || prompt!=="next" : !prompt.startsWith("first") || !prompt.includes("fixture")) throw Error("context")
 yield {type:"stream_event",event:{delta:{type:"text_delta",text:"hello"}}}
 yield {type:"result",subtype:"success",session_id:"one",result:"hello"}
 }`)
	h := openPage(t, "- fixture\n")
	s := &h.a.chat
	h.click("Ask Claude")
	h.tt.Frame()
	h.click("Attach page")
	h.click("Message Claude")
	h.tt.Type("first")
	h.key(0, ui.KeyEnter)
	wait := func() {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for s.events != nil && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
			h.tt.Frame()
		}
		h.tt.Frame()
		if s.events != nil {
			t.Fatal("timeout")
		}
	}
	wait()
	if len(s.turns) != 1 || s.turns[0].answer != "hello" || s.session != "one" || s.attached != nil || s.draft != "" {
		t.Fatalf("first: %+v %q %q", s.turns, s.problem, s.draft)
	}
	h.click("Message Claude")
	h.tt.Type("next")
	h.click("Send")
	wait()
	if len(s.turns) != 2 || s.turns[1].answer != "hello" {
		t.Fatalf("followup: %+v %q", s.turns, s.problem)
	}
	s.draft = "fail"
	h.click("Send")
	wait()
	if s.problem != "offline" {
		t.Fatal(s.problem)
	}
	s.draft = "wait"
	h.click("Send")
	h.tt.Frame()
	h.click("Stop")
	if s.events != nil {
		t.Fatal("still running")
	}
	h.click("New chat")
	if s.session != "" || len(s.turns) != 0 {
		t.Fatal("history retained")
	}
	h.click("Close")
	if s.open {
		t.Fatal("still open")
	}
}
