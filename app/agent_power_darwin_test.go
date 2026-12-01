package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestAgentPowerStopKillsNestedProcessGroup(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/p.md": "- Project note\n  id:: " + agentTestAnchor + "\n"})
	root := fakeCodex(t, h)
	request := submitTestInstruction(t, h, agentTestAnchor, "@agent Grove power fixture child")
	r := h.a.daily.poweredRunAt(request.ID)
	var pid int
	for deadline := time.Now().Add(5 * time.Second); pid == 0 && time.Now().Before(deadline); {
		raw, _ := os.ReadFile(filepath.Join(root, "child-pid"))
		pid, _ = strconv.Atoi(string(raw))
		time.Sleep(10 * time.Millisecond)
	}
	if pid <= 1 {
		t.Fatal("fixture did not launch a child")
	}
	t.Cleanup(func() {
		if err := unix.Kill(pid, 0); err == nil {
			_ = unix.Kill(pid, unix.SIGKILL)
		}
	})
	h.a.cancelAgent(r)
	waitAgentState(t, h, r.Job, "Canceled")
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
		if err := unix.Kill(pid, 0); err == unix.ESRCH {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("child in a separate process group survived Stop")
}
