//go:build unix

package update

import (
	"errors"
	"os"
	"syscall"
)

// tryLock takes an exclusive lock on the file at path without waiting,
// making the file when create is set. It returns the release, or false
// when another process holds the lock or there is no file.
func tryLock(path string, create bool) (func(), bool) {
	flags := os.O_RDWR
	if create {
		flags |= os.O_CREATE
	}
	f, err := os.OpenFile(path, flags, 0o600)
	if err != nil {
		return nil, false
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		f.Close()
		return nil, false
	}
	// Locked, but perhaps a file removed meanwhile (a cleanup took its
	// folder): the lock is only good on the file still at path.
	at, err1 := os.Stat(path)
	held, err2 := f.Stat()
	if err1 != nil || err2 != nil || !os.SameFile(at, held) {
		f.Close()
		return nil, false
	}
	return func() { f.Close() }, true // closing releases the lock
}
