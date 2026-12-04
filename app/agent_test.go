package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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
