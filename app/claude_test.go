package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"grove/core"

	"github.com/egoist/mygo/ui"
)

func TestClaudeChat(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("ANTHROPIC_API_KEY", "")
	bin := filepath.Join(os.Getenv("HOME"), ".local", "bin")
	installClaudeFixture(t, bin)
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
	h.click("Model")
	h.chooseMenu("Sonnet")
	h.click("Effort")
	h.chooseMenu("Low")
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
	installClaudeFixture(t, bin)
	if label, err := claudeStatus(t.Context()); err != nil || !strings.Contains(label, "Metered") {
		t.Fatal(label, err)
	}
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("GROVE_TEST_SIGNED_OUT", "1")
	if _, err := claudeStatus(t.Context()); err == nil || !strings.Contains(err.Error(), "auth login") {
		t.Fatal(err)
	}
}

func installClaudeFixture(t *testing.T, bin string) {
	t.Helper()
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(exe, filepath.Join(bin, "claude")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GROVE_TEST_CLAUDE", "1")
}

func TestMain(m *testing.M) {
	if os.Getenv("GROVE_TEST_CLAUDE") == "1" && filepath.Base(os.Args[0]) == "claude" {
		os.Exit(fakeClaude(os.Args[1:]))
	}
	os.Exit(m.Run())
}

func fakeClaude(args []string) int {
	flags := strings.Join(args, " ")
	out := json.NewEncoder(os.Stdout)
	if flags == "auth status --json" {
		if os.Getenv("GROVE_TEST_SIGNED_OUT") == "1" {
			out.Encode(map[string]bool{"loggedIn": false})
			return 1
		}
		out.Encode(map[string]any{"loggedIn": true, "authMethod": "claude.ai", "subscriptionType": "team", "email": "test@example.org"})
		return 0
	}
	if !strings.HasPrefix(flags, "-p --input-format stream-json --output-format stream-json --verbose --include-partial-messages --tools= --setting-sources= --strict-mcp-config --disable-slash-commands --permission-mode dontAsk") {
		return 3
	}
	var input struct{ Message struct{ Content string } }
	if json.NewDecoder(os.Stdin).Decode(&input) != nil {
		return 4
	}
	switch q := input.Message.Content; {
	case strings.Contains(q, "Organize this outline"):
		out.Encode(map[string]string{"type": "result", "subtype": "success", "session_id": "organizer", "result": os.Getenv("GROVE_TEST_FACTS")})
		return 0
	case strings.Contains(q, "never-sent"): // a private block reached Claude
		return 6
	case strings.HasPrefix(q, "first") && strings.Contains(q, "fixture"):
	case q == "next" && strings.Contains(flags, "--resume one --model sonnet --effort low"):
	case q == "fail":
		out.Encode(map[string]any{"type": "result", "is_error": true, "result": "offline"})
		return 1
	case q == "wait":
		time.Sleep(20 * time.Second)
		return 0
	default:
		return 5
	}
	out.Encode(map[string]any{"type": "stream_event", "event": map[string]any{"delta": map[string]string{"type": "text_delta", "text": "hello"}}})
	out.Encode(map[string]string{"type": "result", "subtype": "success", "session_id": "one", "result": "hello"})
	return 0
}

// Attaching a page sends it less its private blocks; a page marked
// private is not sent at all, and the question stays in the box.
func TestClaudeAttachNeverSendsPrivateNotes(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("ANTHROPIC_API_KEY", "")
	installClaudeFixture(t, filepath.Join(os.Getenv("HOME"), ".local", "bin"))
	h := openPage(t, "- fixture\n- never-sent\n  private:: true\n  - never-sent child\n")
	s := &h.a.chat
	wait := func() {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); s.events != nil && time.Now().Before(deadline); {
			time.Sleep(10 * time.Millisecond)
			h.tt.Frame()
		}
		h.tt.Frame()
	}
	h.click("Ask Claude")
	h.tt.Frame()
	wait()
	h.click("Attach page")
	s.draft = "first"
	h.click("Send")
	wait()
	if len(s.turns) != 1 || s.turns[0].answer != "hello" {
		t.Fatalf("private block sent or failed: %+v %q", s.turns, s.problem)
	}
	h.a.shown.doc = core.ParseBytes(append([]byte("private:: true\n\n"), core.Serialize(h.a.shown.doc)...))
	h.click("Attach page")
	s.draft = "first"
	h.click("Send")
	if len(s.turns) != 1 || s.events != nil || s.draft != "first" || !strings.Contains(s.problem, "private") {
		t.Fatalf("private page sent: %+v %q", s.turns, s.problem)
	}
}
