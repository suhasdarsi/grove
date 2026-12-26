package core

import (
	"errors"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// PlainDisk reports a folder on FAT or exFAT: no atomic swap, exclusive
// rename or hard link, and file times too coarse to tell two saves apart.
// The calls' own answers are not enough: macOS's FAT32 driver reports a
// swap as done and only renames, over the file. A folder it can't ask
// about counts too: the careful way works on any disk.
var PlainDisk = plainDisk // a var so tests can stand in for such a disk

func plainDisk(dir string) bool {
	var st unix.Statfs_t
	if unix.Statfs(dir, &st) != nil {
		return true
	}
	switch unix.ByteSliceToString(st.Fstypename[:]) {
	case "msdos", "exfat":
		return true
	}
	return false
}

// swapFilesOS exchanges two files' contents atomically: each name then
// holds what the other did.
func swapFilesOS(a, b string) error {
	if PlainDisk(filepath.Dir(b)) {
		return errors.ErrUnsupported
	}
	return unix.RenamexNp(a, b, unix.RENAME_SWAP)
}

// renameExclOS moves from to to in one step, refusing when to is there.
// A File Provider folder may not accept hard links; this it does.
func renameExclOS(from, to string) error {
	if PlainDisk(filepath.Dir(to)) {
		return errors.ErrUnsupported
	}
	return unix.RenamexNp(from, to, unix.RENAME_EXCL)
}
