package core

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// WriteFileAtomic writes data to a temporary file beside path, then renames it
// over path, so a crash leaves either the old file or the new one, never
// half of one. A path that is a symbolic link is written through: the
// file it points at gets the new bytes, and the link stays.
func WriteFileAtomic(path string, data []byte) error {
	path = throughLinks(path)
	tmp, err := writeTemp(path, data)
	if err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// throughLinks is the file path names, following symbolic links; path
// itself when it is not a link (or names nothing yet).
func throughLinks(path string) string {
	if st, err := os.Lstat(path); err == nil && st.Mode()&os.ModeSymlink != 0 {
		if real, err := filepath.EvalSymlinks(path); err == nil {
			return real
		}
	}
	return path
}

// writeTemp writes data, synced, to a new file beside path with path's
// permissions (0644 for a new file), and returns its name.
func writeTemp(path string, data []byte) (string, error) {
	f, err := os.CreateTemp(filepath.Dir(path), ".grove-*.tmp") // short: a long page name still fits
	if err != nil {
		return "", err
	}
	tmp := f.Name()
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		if st, serr := os.Stat(path); serr == nil {
			err = os.Chmod(tmp, st.Mode().Perm()) // keep the file's permissions
		} else {
			err = os.Chmod(tmp, 0o644)
		}
	}
	if err != nil {
		os.Remove(tmp)
		return "", err
	}
	return tmp, nil
}

// ErrChanged is ReplaceFile's refusal: the file is no longer what the
// caller read, so writing would lose what changed it.
var ErrChanged = errors.New("the file changed on disk after it was read; nothing was written")

// ReplaceFile writes data at path in place of old, the bytes the caller
// read and made data from; old nil with existed false means the file
// must not exist yet. It checks the file still holds old before writing
// anything, and again once data is on disk beside it; either check
// failing writes nothing and returns ErrChanged, and what is on disk
// stays.
//
// Where the disk can swap two files in one step (APFS, HFS+, Linux's
// renameat2), the new file is swapped in and what it displaced compared
// with old; anything else is swapped straight back, so no save another
// program makes is lost. On FAT and exFAT (PlainDisk) the swap is two
// moves (holdSwap), neither over another's file: the same check follows,
// but the page has no file for that instant, and the version replaced is
// kept in grove/.recycle/replaced. Elsewhere without a swap (some network
// shares) a write landing between the last check and the rename, a window
// of one system call, is lost.
func ReplaceFile(path string, old []byte, existed bool, data []byte) (result error) {
	named := path
	path = throughLinks(path)
	same := func() bool {
		cur, err := os.ReadFile(path)
		if !existed {
			return os.IsNotExist(err)
		}
		return err == nil && bytes.Equal(cur, old)
	}
	if !same() {
		return ErrChanged
	}
	tmp, err := writeTemp(path, data)
	if err != nil {
		return err
	}
	if afterTemp != nil {
		afterTemp()
	}
	if !existed {
		err = renameNew(tmp, path)
		if err != nil {
			os.Remove(tmp)
		}
		if os.IsExist(err) {
			return ErrChanged
		}
		return err
	}
	if throughLinks(named) != path { // a link now points elsewhere
		os.Remove(tmp)
		return ErrChanged
	}
	// exchange puts from at path and says where what was there went.
	held, plain := false, PlainDisk(filepath.Dir(path))
	var spares []string // Trash's copies, where Trash is on another volume
	defer func() {
		if result == nil || result == ErrChanged { // nothing left to recover
			for _, s := range spares {
				dropEntry(s)
			}
		}
	}()
	exchange := func(from string) (string, error) {
		err := swapFiles(from, path)
		if err == nil {
			return from, nil
		}
		if !swapUnsupported(err) || !plain {
			return "", err
		}
		if !held && !same() { // nothing is moved for a change already there
			return "", ErrChanged
		}
		held = true
		moved, spare, err := holdSwap(from, path, named)
		if spare != "" {
			spares = append(spares, spare)
		}
		return moved, err
	}
	was, serr := exchange(tmp)
	if serr != nil && !plain && swapUnsupported(serr) {
		if !same() { // no swap on this disk: check, then rename
			os.Remove(tmp)
			return ErrChanged
		}
		if err := os.Rename(tmp, path); err != nil {
			os.Remove(tmp)
			return err
		}
		return nil
	}
	if serr != nil {
		os.Remove(tmp)
		switch {
		case was != "" && errors.Is(serr, fs.ErrExist): // a file arrived while ours had none
			if got, err := os.ReadFile(was); err == nil && bytes.Equal(got, old) {
				keepReplaced(was, named)
				return ErrChanged
			}
			return fmt.Errorf("%w; the version before is in %s", ErrChanged, was)
		case was == "" && errors.Is(serr, fs.ErrNotExist):
			return ErrChanged // deleted meanwhile
		}
		return serr
	}
	got, rerr := os.ReadFile(was) // what was there
	if rerr == nil && bytes.Equal(got, old) {
		if held {
			keepReplaced(was, named)
		} else {
			os.Remove(was)
		}
		return nil
	}
	// Another program's save: put back at once.
	ours, err := exchange(was)
	if err != nil {
		if errors.Is(err, fs.ErrExist) { // a third version is in place
			return fmt.Errorf("%w; another version is in %s", ErrChanged, was)
		}
		return fmt.Errorf("%w; %w, and their version is in %s", ErrChanged, errLeftInPlace, was)
	}
	back, rerr := os.ReadFile(ours)
	if rerr != nil {
		return fmt.Errorf("%w; a version is in %s", ErrChanged, ours) // unread: nothing is dropped
	}
	if !bytes.Equal(back, data) {
		// It saved again meanwhile, over ours: that save is the newest,
		// so it goes back in place, and the one it replaced is dropped
		// once it is seen to be that one.
		last, err := exchange(ours)
		if err != nil {
			return fmt.Errorf("%w; a later version is in %s", ErrChanged, ours)
		}
		if dropped, err := os.ReadFile(last); err != nil || !bytes.Equal(dropped, got) {
			return fmt.Errorf("%w; another version is in %s", ErrChanged, last)
		}
		ours = last
	}
	os.Remove(ours)
	return ErrChanged
}

// swapFiles exchanges two paths in one step where the system can
// (swap_*.go); tests replace it to take the fallback path.
var swapFiles = swapFilesOS

// swapUnsupported reports a swap the disk cannot do (exFAT, network
// shares, overlay file systems, other systems), as against a failure.
// EXDEV and EPERM count too: the fallback still checks what is there,
// and its own rename fails on a real permission problem.
func swapUnsupported(err error) bool {
	for _, e := range []error{errors.ErrUnsupported, syscall.ENOTSUP, syscall.EINVAL, syscall.ENOSYS, syscall.EXDEV, syscall.EPERM} {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

// errLeftInPlace marks ReplaceFile's error when another program's save
// could not be swapped back: the new bytes are the ones at the path.
var errLeftInPlace = errors.New("the new text is in place")

// afterTemp, in tests, runs once ReplaceFile's new bytes are on disk
// beside the file: where another writer could race it.
var afterTemp func()

// WriteBacked is how the grove command and the conversions write a page:
// old, the bytes read, goes to grove/bak first (when the file existed),
// then ReplaceFile puts data in its place. It returns the backup's path.
// When the file changed since it was read, nothing is written and the
// error is ErrChanged; the backup, if made, holds the bytes read.
func WriteBacked(graph, rel string, old []byte, existed bool, data []byte, now time.Time) (string, error) {
	if err := Inside(graph, rel); err != nil {
		return "", err
	}
	path := filepath.Join(graph, filepath.FromSlash(rel))
	folder, err := resolved(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	backup := ""
	if existed {
		cur, err := os.ReadFile(throughLinks(path))
		if err != nil || !bytes.Equal(cur, old) {
			return "", ErrChanged
		}
		if backup, err = Backup(graph, rel, old, now); err != nil {
			return "", err
		}
	} else if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if afterBackup != nil {
		afterBackup()
	}
	// The page's folder is still the one checked: a folder swapped for a
	// link during the backup would take the write elsewhere.
	if now, err := resolved(filepath.Dir(path)); err != nil || now != folder || Inside(graph, rel) != nil {
		return backup, fmt.Errorf("the folder of %s moved while it was written; nothing was written", rel)
	}
	if err := ReplaceFile(path, old, existed, data); err != nil {
		return backup, err
	}
	return backup, nil
}

// afterBackup, in tests, runs between WriteBacked's backup and its write.
var afterBackup func()

// Inside refuses a page at rel whose file, or whose backup folder, is
// outside the graph at graph through a symbolic link: grove writes only
// inside the folder it was given.
func Inside(graph, rel string) error {
	bak := BackupDir + "/" + strings.TrimSuffix(filepath.ToSlash(rel), ".md")
	for _, sub := range []string{rel, bak} {
		if err := within(graph, sub); err != nil {
			return err
		}
	}
	return nil
}

// resolved is path with every symbolic link in it followed, for the part
// of it that exists.
func resolved(path string) (string, error) {
	rest := ""
	for {
		if _, err := os.Lstat(path); err == nil {
			real, err := filepath.EvalSymlinks(path)
			if err != nil {
				return "", err
			}
			return filepath.Join(real, rest), nil
		}
		parent := filepath.Dir(path)
		if parent == path {
			return filepath.Join(path, rest), nil
		}
		rest = filepath.Join(filepath.Base(path), rest)
		path = parent
	}
}
