//go:build unix

package main

import (
	"os"
	"os/exec"
	"sync"
	"syscall"
)

func isolateCodexProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var once sync.Once
	cmd.Cancel = func() error {
		err := os.ErrProcessDone
		once.Do(func() {
			stopCodexDescendants(cmd.Process.Pid)
			err = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			if err == syscall.ESRCH {
				err = os.ErrProcessDone
			}
		})
		return err
	}
}
