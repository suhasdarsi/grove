package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/cli"
)

// clickNth clicks the nth (from the top) control named s.
func (h *harness) clickNth(s string, n int) {
	h.t.Helper()
	var ys []float32
	var at []struct{ x, y float32 }
	for _, info := range h.tt.AccessAll() {
		if info.Name == s {
			ys = append(ys, info.Bounds.Y)
			at = append(at, struct{ x, y float32 }{info.Bounds.X + info.Bounds.W/2, info.Bounds.Y + info.Bounds.H/2})
		}
	}
	if len(at) <= n {
		h.t.Fatalf("%d %q, want %d; texts %q", len(at), s, n+1, h.tt.Texts())
	}
	slices.SortFunc(at, func(a, b struct{ x, y float32 }) int { return int(a.y - b.y) })
	h.tt.ClickAt(at[n].x, at[n].y)
	h.tt.Frame()
}

// Settings › Agent installs the grove command, a script running the app's
// binary, and Claude Code's skill, the command's guide; it says when they
// are there, and never writes over a file that is not its own.
func TestTheAgentPageInstallsTheCommandAndTheSkill(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	// The app's binary stands in as echo, in a folder whose name needs quoting.
	bin := filepath.Join(t.TempDir(), "Grove's app", "echo")
	os.MkdirAll(filepath.Dir(bin), 0o755)
	os.WriteFile(bin, []byte("#!/bin/sh\necho \"$@\"\n"), 0o755) // a copied system binary is killed by macOS

	h := openPage(t, "- x\n")
	h.a.agentExe = func() (string, error) { return bin, nil }
	h.a.openSettingsAt("Agent")
	h.tt.Frame()
	h.shown("The grove command", "Grove skill", "Run `grove help` and follow it to read and change my Grove notes.")

	h.clickNth("Install", 0) // the command
	skill, cmd := agentPaths(home)
	out, err := exec.Command(cmd, "where", "it's").Output()
	if err != nil || string(out) != "cli where it's\n" {
		t.Fatalf("the command ran %q, %v", out, err)
	}
	h.shown("Installed")

	h.clickNth("Install", 0) // the skill, the one Install left
	got, err := os.ReadFile(skill)
	if err != nil || !strings.HasPrefix(string(got), "---\nname: grove\n") || !strings.HasSuffix(string(got), cli.Guide) {
		t.Fatalf("skill %q, %v", got, err)
	}
	if n := strings.Count(strings.Join(h.tt.Texts(), "|"), "Installed"); n < 2 {
		t.Fatalf("%d Installed; texts %q", n, h.tt.Texts())
	}

	// Another program's grove is left alone.
	os.WriteFile(cmd, []byte("#!/bin/sh\necho mine\n"), 0o755)
	h.tt.Frame()
	h.shown("Another file is there")
	if err := install(cmd, shimText(bin), shimMark, 0o755); err != errNotOurs {
		t.Fatalf("install over another file: %v", err)
	}
	if data, _ := os.ReadFile(cmd); string(data) != "#!/bin/sh\necho mine\n" {
		t.Fatal("written over")
	}
}

// A development build has no command to install.
func TestTheCommandNeedsTheInstalledApp(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	h := openPage(t, "- x\n")
	h.a.openSettingsAt("Agent")
	h.tt.Frame()
	h.shown("Available in the installed app, not a development build.")
}

// groveWrite runs `grove write` on the page shown, as an agent would.
func (h *harness) groveWrite(content string) {
	h.t.Helper()
	var out strings.Builder
	if err := cli.Run([]string{"write", h.a.dir, h.a.shown.name}, &out, strings.NewReader(content)); err != nil {
		h.t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"backup":"logseq/bak/pages/p/`) {
		h.t.Fatalf("no backup said: %s", out.String())
	}
}

func (h *harness) baks() map[string]bool {
	files, _ := filepath.Glob(filepath.Join(h.a.dir, "logseq", "bak", "pages", "p", "*.md"))
	out := map[string]bool{}
	for _, f := range files {
		data, _ := os.ReadFile(f)
		out[string(data)] = true
	}
	return out
}

// `grove write` while Grove has the page open. With nothing unsaved the
// page reloads with the agent's text and ⌘Z goes back. With the owner's
// typing unsaved, whether Grove looks at the disk or saves first, the
// typing wins and the agent's text is kept in logseq/bak: nothing is lost
// either way, and the command kept the page as it was before it wrote.
func TestGroveWriteWhileTheAppHasThePageOpen(t *testing.T) {
	h := openPage(t, "- one\n")
	h.shown("one")
	h.groveWrite("- from the agent\n")
	h.tt.Advance(2 * pollEvery)
	h.shown("from the agent")
	if !h.baks()["- one\n"] {
		t.Fatalf("the page before the write is not kept: %v", h.baks())
	}
	h.key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	h.shown("one")

	for _, checkFirst := range []bool{true, false} {
		h := openPage(t, "- one\n")
		h.click("one")
		h.tt.Type(" mine")
		h.groveWrite("- from the agent\n")
		if checkFirst {
			h.a.nextPoll = time.Time{}
			h.tt.Frame()
		} else {
			h.a.nextPoll = time.Now().Add(time.Hour)
			h.tt.Advance(2 * saveDelay)
		}
		h.wantFile("- one mine\n")
		if b := h.baks(); !b["- one\n"] || !b["- from the agent\n"] {
			t.Fatalf("check first %v: backups %v", checkFirst, b)
		}
	}
}

// A skill installed by an older Grove, which taught type:: properties, is
// offered as an update; Update writes this version's, which teaches
// supertags.
func TestTheAgentPageUpdatesAnOlderSkill(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	skill, _ := agentPaths(home)
	os.MkdirAll(filepath.Dir(skill), 0o755)
	older := "---\nname: grove\ndescription: older\n---\n\n- A page may start with properties, one per line: `type:: [[Project]]`.\n"
	os.WriteFile(skill, []byte(older), 0o644)

	h := openPage(t, "- x\n")
	h.a.agentExe = func() (string, error) { return "", os.ErrNotExist }
	h.a.openSettingsAt("Agent")
	h.tt.Frame()
	h.shown("Update available", "Update")
	h.click("Update")
	got, err := os.ReadFile(skill)
	if err != nil || string(got) != skillText() {
		t.Fatalf("skill not updated: %v", err)
	}
	if strings.Contains(string(got), "type::") && !strings.Contains(string(got), "never with\n`type::`") {
		t.Fatal("the skill still teaches type::")
	}
	if !strings.Contains(string(got), "grove tag $G") {
		t.Fatal("the skill does not teach the supertag commands")
	}
	h.tt.Frame()
	h.shown("Installed")
	h.notShown("Update available")
}
