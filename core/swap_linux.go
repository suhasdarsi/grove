package core

import (
	"errors"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// PlainDisk reports a folder on FAT or exFAT: no atomic swap, and file
// times too coarse to tell two saves apart.
var PlainDisk = plainDisk // a var so tests can stand in for such a disk

func plainDisk(dir string) bool {
	var st unix.Statfs_t
	if unix.Statfs(dir, &st) != nil {
		return false
	}
	return int64(st.Type) == unix.MSDOS_SUPER_MAGIC || int64(st.Type) == unix.EXFAT_SUPER_MAGIC
}

// swapFilesOS exchanges two paths in one step (renameat2 RENAME_EXCHANGE);
// a file system without it answers EINVAL, which swapUnsupported knows.
func swapFilesOS(a, b string) error {
	if PlainDisk(filepath.Dir(b)) {
		return errors.ErrUnsupported
	}
	return unix.Renameat2(unix.AT_FDCWD, a, unix.AT_FDCWD, b, unix.RENAME_EXCHANGE)
}

// renameExclOS moves from to to in one step, refusing when to is there.
func renameExclOS(from, to string) error {
	if PlainDisk(filepath.Dir(to)) {
		return errors.ErrUnsupported
	}
	return unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE)
}
