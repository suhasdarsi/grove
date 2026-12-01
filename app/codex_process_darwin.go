package main

import "golang.org/x/sys/unix"

func stopCodexDescendants(root int) {
	// Codex shells can have their own process group. Freeze the provider and
	// walk parent IDs too, so those processes get the same cancellation.
	_ = unix.Kill(root, unix.SIGSTOP)
	processes, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return
	}
	children := make(map[int][]int)
	for _, p := range processes {
		parent, child := int(p.Eproc.Ppid), int(p.Proc.P_pid)
		if child > 1 && parent != child {
			children[parent] = append(children[parent], child)
		}
	}
	var kill func(int)
	kill = func(parent int) {
		for _, child := range children[parent] {
			_ = unix.Kill(child, unix.SIGSTOP)
			kill(child)
			_ = unix.Kill(child, unix.SIGKILL)
		}
	}
	kill(root)
}
