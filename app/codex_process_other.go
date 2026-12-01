//go:build !unix

package main

import "os/exec"

func isolateCodexProcess(_ *exec.Cmd) {}
