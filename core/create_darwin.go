package core

import "golang.org/x/sys/unix"

// A File Provider folder may not accept hard links. Publish the sibling temp
// file in one step and refuse to replace a file that arrived during the save.
func publishNew(tmp, path string) error {
	return unix.RenamexNp(tmp, path, unix.RENAME_EXCL)
}
