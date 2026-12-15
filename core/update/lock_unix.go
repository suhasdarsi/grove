//go:build unix

package update

import (
	"os"
	"syscall"
)

// holdStage locks a stage folder while an update works in it: another
// Grove's Cleanup leaves a held one alone. It returns the release.
func holdStage(stage string) func() {
	f, err := os.OpenFile(stageLock(stage), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return func() {}
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		f.Close()
		return func() {}
	}
	return func() { f.Close() } // closing releases the lock
}

// stageHeld is whether another process holds stage's lock now.
func stageHeld(stage string) bool {
	f, err := os.OpenFile(stageLock(stage), os.O_RDWR, 0)
	if err != nil {
		return false // no lock file: an old stage, or one being made this instant (Cleanup's age check covers that)
	}
	defer f.Close()
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return true
	}
	syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false
}
