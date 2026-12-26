package core

import (
	"os"
	"path/filepath"

	"golang.org/x/text/unicode/norm"
)

// Listed is how to read the names a listing of dir returns. On FAT and
// exFAT macOS gives them decomposed (é as e and an accent), however they
// were written, and a [[link]] typed the usual way would not match them:
// they are composed again (NFC), where the composed name opens the file.
// The drive's own names can't be acted on: exFAT won't remove a file by
// its decomposed name, nor FAT32 move it away.
func Listed(dir string) func(name string) string {
	if !PlainDisk(dir) {
		return func(name string) string { return name }
	}
	return func(name string) string {
		composed := norm.NFC.String(name)
		if composed == name {
			return name
		}
		if _, err := os.Lstat(filepath.Join(dir, composed)); err != nil {
			return name
		}
		return composed
	}
}
