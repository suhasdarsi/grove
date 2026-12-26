//go:build !darwin && !linux

package core

import (
	"errors"
	"os"
)

// PlainDisk reports a folder on FAT or exFAT; this system can't ask.
var PlainDisk = func(string) bool { return false }

func swapFilesOS(a, b string) error { return errors.ErrUnsupported }

// renameExclOS moves from to to, refusing when to is there: by a hard link.
func renameExclOS(from, to string) error {
	if err := os.Link(from, to); err != nil {
		return err
	}
	os.Remove(from)
	return nil
}
