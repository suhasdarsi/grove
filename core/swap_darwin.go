package core

import "golang.org/x/sys/unix"

// swapFiles exchanges two files' contents atomically (APFS and HFS+):
// each name then holds what the other did.
func swapFilesOS(a, b string) error { return unix.RenamexNp(a, b, unix.RENAME_SWAP) }
