package main

import (
	"os"
	"syscall"
)

// A provider can preserve both size and mtime. Track replacements by inode
// and in-place changes by the filesystem's own change timestamp.
func fileStamp(info os.FileInfo) stamp {
	st := info.Sys().(*syscall.Stat_t)
	return stamp{mod: info.ModTime(), size: info.Size(), inode: st.Ino, changed: st.Ctimespec.Nano()}
}
