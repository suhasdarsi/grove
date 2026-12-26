package main

import (
	"hash/maphash"
	"os"
	"path/filepath"
	"sync"
	"time"

	"grove/core"
)

// FAT32 dates a file to 2 seconds and has no change time, so a save by
// another program within that tick, of the same length, leaves the stamp
// as it was. On a disk without APFS's (core.PlainDisk) a stamp therefore
// also sums the file's bytes: read again until the tick the file is dated
// in has passed, then remembered.

// tick is longer than the coarsest file time.
const tick = 3 * time.Second

// ahead is how far in the future a file's time is another clock's (FAT32
// keeps local time, so a drive moved between time zones has such files): a
// save made here now would not carry it, so its sum is kept too.
const ahead = 15 * time.Minute

type summed struct {
	base    stamp // without the sum
	sum     uint64
	settled bool // read after base's tick: no later save can carry that time
}

var (
	sumSeed = maphash.MakeSeed()
	sums    sync.Map // path → summed
	disks   sync.Map // folder → diskKind
)

type diskKind struct {
	plain bool
	at    time.Time
}

// plainFolder is core.PlainDisk, asked every few seconds: a scan stamps
// every file of a folder, and the question costs there what a stat does.
func plainFolder(dir string) bool {
	if v, ok := disks.Load(dir); ok && time.Since(v.(diskKind).at) < 5*time.Second {
		return v.(diskKind).plain
	}
	plain := core.PlainDisk(dir)
	disks.Store(dir, diskKind{plain, time.Now()})
	return plain
}

// stampRead is the stamp of a file whose bytes data were read at or
// after at.
func stampRead(path string, info os.FileInfo, data []byte, at time.Time) stamp {
	st := fileStamp(info)
	if plainFolder(filepath.Dir(path)) {
		st.sum = maphash.Bytes(sumSeed, data)
		age := at.Sub(st.mod)
		sums.Store(path, summed{fileStamp(info), st.sum, age > tick || age < -ahead})
	}
	return st
}

// stampFile is stampRead for a file not read: it reads it only when the
// sum remembered may be out of date.
func stampFile(path string, info os.FileInfo) stamp {
	st := fileStamp(info)
	if !info.Mode().IsRegular() || !plainFolder(filepath.Dir(path)) {
		return st
	}
	if v, ok := sums.Load(path); ok && v.(summed).settled && v.(summed).base == st {
		st.sum = v.(summed).sum
		return st
	}
	at := time.Now()
	data, err := os.ReadFile(path)
	if err != nil {
		return st
	}
	return stampRead(path, info, data, at)
}
