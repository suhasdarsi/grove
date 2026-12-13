package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestClaudeChat(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("ANTHROPIC_API_KEY", "")
	bin := filepath.Join(os.Getenv("HOME"), ".local", "bin")
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
if [ "$*" = "auth status --json" ]; then
 echo '{"loggedIn":true,"authMethod":"claude.ai","subscriptionType":"team","email":"test@example.org"}'
 exit
fi
case "$*" in
 "-p --input-format stream-json --output-format stream-json --verbose --include-partial-messages --tools= --setting-sources= --strict-mcp-config --disable-slash-commands --permission-mode dontAsk"*) ;;
 *) exit 3;;
esac
IFS= read -r line
case "$line" in
 *first*fixture*) ;;
 *next*) case "$*" in *"--resume one --model sonnet --effort low"*) ;; *) exit 4;; esac ;;
 *fail*) echo '{"type":"result","is_error":true,"result":"offline"}';exit 1;;
 *wait*) exec sleep 20;;
 *) exit 5;;
esac
echo '{"type":"stream_event","event":{"delta":{"type":"text_delta","text":"hello"}}}'
echo '{"type":"result","subtype":"success","session_id":"one","result":"hello"}'
`
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	h := openPage(t, "- fixture\n")
	s := &h.a.chat
	h.click("Ask Claude")
	h.tt.Frame()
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
	if !s.ready || !strings.Contains(s.account, "team") {
		t.Fatalf("status %q %q", s.account, s.problem)
	}
	h.click("Attach page")
	h.click("Message Claude")
	h.tt.Type("first")
	h.key(0, ui.KeyEnter)
	wait()
	if len(s.turns) != 1 || s.turns[0].answer != "hello" || s.session != "one" || s.attached != nil || s.draft != "" {
		t.Fatalf("first: %+v %q %q", s.turns, s.problem, s.draft)
	}
	h.click("Message Claude")
	h.tt.Type("next")
	h.click("Model · Default")
	h.click("Effort · Default")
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

func TestClaudeResult(t *testing.T) {
	var text string
	emit := func(e claudeEvent) { text += e.Text }
	session, err := readClaude(strings.NewReader(`{"type":"system"}{"type":"result","subtype":"success","session_id":"two","result":"fallback"}`), emit)
	if err != nil || session != "two" || text != "fallback" {
		t.Fatal(session, text, err)
	}
	if _, err := readClaude(strings.NewReader(`{"type":"assistant"}`), emit); err == nil {
		t.Fatal("accepted truncated output")
	}
}

func TestClaudeAccount(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("ANTHROPIC_API_KEY", "fixture")
	bin := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
if [ -n "$ANTHROPIC_API_KEY" ]; then
 echo '{"loggedIn":true,"authMethod":"claude.ai"}'
else
 echo '{"loggedIn":false}'
 exit 1
fi
`
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	if label, err := claudeStatus(t.Context()); err != nil || !strings.Contains(label, "Metered") {
		t.Fatal(label, err)
	}
	t.Setenv("ANTHROPIC_API_KEY", "")
	if _, err := claudeStatus(t.Context()); err == nil || !strings.Contains(err.Error(), "auth login") {
		t.Fatal(err)
	}
}
