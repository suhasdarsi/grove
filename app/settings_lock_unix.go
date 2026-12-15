//go:build unix

package main

import (
	"os"
	"syscall"
)

// lockFile holds an exclusive lock on path (made if need be) until the
// returned func is called; without one (it cannot be made) it goes on
// unlocked.
func lockFile(path string) func() {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return func() {}
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX) != nil {
		f.Close()
		return func() {}
	}
	return func() {
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	}
}
