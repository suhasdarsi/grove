//go:build !darwin && !linux

package main

import "os"

func fileStamp(info os.FileInfo) stamp {
	return stamp{mod: info.ModTime(), size: info.Size()}
}
