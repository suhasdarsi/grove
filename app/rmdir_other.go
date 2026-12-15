//go:build !unix

package main

import "os"

// rmdirIn removes the empty folder rel inside root.
func rmdirIn(root *os.Root, rel string) error {
	if info, err := root.Lstat(rel); err != nil || !info.IsDir() {
		return os.ErrInvalid
	}
	return root.Remove(rel)
}
