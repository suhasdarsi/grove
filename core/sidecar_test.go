package core

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// sidecar is macOS's "._x" beside x on exFAT and FAT32, which tests run
// on such a disk (disk_test.go) do not count.
func sidecar(name string) bool { return strings.HasPrefix(name, "._") }

func noSidecars(entries []os.DirEntry) []os.DirEntry {
	return slices.DeleteFunc(slices.Clone(entries), func(e os.DirEntry) bool { return sidecar(e.Name()) })
}

func glob(pattern string) []string {
	all, _ := filepath.Glob(pattern)
	return slices.DeleteFunc(all, func(p string) bool { return sidecar(filepath.Base(p)) })
}
