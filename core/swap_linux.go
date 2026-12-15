package core

import "golang.org/x/sys/unix"

// swapFiles exchanges two paths in one step (renameat2 RENAME_EXCHANGE);
// a file system without it answers EINVAL, which swapUnsupported knows.
func swapFilesOS(a, b string) error {
	return unix.Renameat2(unix.AT_FDCWD, a, unix.AT_FDCWD, b, unix.RENAME_EXCHANGE)
}
