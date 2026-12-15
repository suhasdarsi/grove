//go:build unix

package main

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// rmdirIn removes the empty folder rel inside root, and only a folder:
// its parent opened through root (never out of it), then rmdir there.
func rmdirIn(root *os.Root, rel string) error {
	parent, err := root.Open(filepath.Dir(rel))
	if err != nil {
		return err
	}
	defer parent.Close()
	return unix.Unlinkat(int(parent.Fd()), filepath.Base(rel), unix.AT_REMOVEDIR)
}
