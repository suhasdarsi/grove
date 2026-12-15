package update

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// ErrReadOnly is a Grove that cannot replace itself where it is: in the
// disk image, a translocated copy, or a folder it cannot write to. The
// release page is the way then.
var ErrReadOnly = errors.New("Grove can't update itself where it is")

// stagePrefix names the copies beside the app while an update is
// installed: the new app before the swap, the old one after.
const stagePrefix = ".Grove-update-"

// Bundle is the .app the running executable is in (…/Grove.app for
// …/Grove.app/Contents/MacOS/grove), or an error when it is in none.
func Bundle() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	return BundleOf(exe)
}

// BundleOf is the .app an executable path is in.
func BundleOf(exe string) (string, error) {
	app := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if !strings.HasSuffix(app, ".app") || filepath.Base(filepath.Dir(exe)) != "MacOS" {
		return "", fmt.Errorf("%w: not in an app bundle", ErrReadOnly)
	}
	return app, nil
}

// Writable reports, as ErrReadOnly with its reason, a bundle that cannot
// be replaced in place: translocated, on a read-only volume, or in a
// folder (or itself) this user cannot write to. It never asks for more.
func Writable(bundle string) error {
	if strings.Contains(bundle, "/AppTranslocation/") {
		return fmt.Errorf("%w: it runs from a translocated copy", ErrReadOnly)
	}
	if DiskImage(bundle) {
		return fmt.Errorf("%w: it runs from a disk image", ErrReadOnly)
	}
	dir := filepath.Dir(bundle)
	f, err := os.CreateTemp(dir, stagePrefix+"probe-")
	if err != nil {
		return fmt.Errorf("%w: %s is not writable", ErrReadOnly, dir)
	}
	f.Close()
	os.Remove(f.Name())
	// renaming a folder rewrites its ".." entry: the bundle must be writable too
	if err := syscall.Access(bundle, 2 /* W_OK */); err != nil {
		return fmt.Errorf("%w: %s is not writable", ErrReadOnly, bundle)
	}
	return nil
}

// DiskImage is whether bundle runs from a mounted disk image (or another
// read-only volume): under /Volumes, where its folder can't be written.
// An app installed on an external disk that can be written is not one.
func DiskImage(bundle string) bool {
	return strings.HasPrefix(bundle, "/Volumes/") && syscall.Access(filepath.Dir(bundle), 2 /* W_OK */) != nil
}

// Install puts the Grove.app in the disk image dmg at bundle: mounted
// read-only, copied beside bundle on its volume, and swapped in. It
// returns the old app's path, to remove once the new one runs (Cleanup
// removes it at the next launch otherwise).
func Install(dmg, bundle string) (old string, err error) {
	if err := Writable(bundle); err != nil {
		return "", err
	}
	mnt, detach, err := mount(dmg)
	if err != nil {
		return "", err
	}
	defer detach()
	src := filepath.Join(mnt, "Grove.app")
	if _, err := os.Stat(src); err != nil {
		return "", errors.New("the disk image has no Grove.app")
	}
	return Swap(src, bundle)
}

// hook, in tests, fails a step of Swap ("copied", "swapped") to show what
// an interruption there leaves.
var hook func(step string) error

func step(name string) error {
	if hook != nil {
		return hook(name)
	}
	return nil
}

// Swap copies the app at src beside bundle, on the same volume, and swaps
// the two: on macOS in one rename (RENAME_SWAP), so that a whole app is
// at bundle at every moment. Any failure leaves bundle as it was and
// removes the copy. It returns where the old app now is.
func Swap(src, bundle string) (old string, err error) {
	if err := whole(src); err != nil {
		return "", fmt.Errorf("the new Grove.app is incomplete: %v", err)
	}
	if err := whole(bundle); err != nil {
		return "", fmt.Errorf("the installed Grove.app is not an app: %v", err)
	}
	stage, err := os.MkdirTemp(filepath.Dir(bundle), stagePrefix)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrReadOnly, err)
	}
	release, ok := tryLock(stageLock(stage), true)
	if !ok { // another Grove's cleanup took it this instant
		os.RemoveAll(stage)
		return "", errors.New("another Grove was cleaning up beside the app; try again")
	}
	staged := filepath.Join(stage, filepath.Base(bundle))
	defer func() {
		if err != nil {
			os.RemoveAll(stage)
		}
		release()
	}()
	if err = copyTree(src, staged); err != nil {
		return "", fmt.Errorf("copying the new Grove.app: %v", err)
	}
	if err = step("copied"); err != nil {
		return "", err
	}
	if err = exchange(staged, bundle); err != nil {
		return "", fmt.Errorf("swapping in the new Grove.app: %v", err)
	}
	if err = step("swapped"); err != nil {
		if xerr := exchange(staged, bundle); xerr != nil { // the new app stays, whole
			return staged, nil
		}
		return "", err
	}
	return staged, nil
}

// Cleanup removes what an update left beside bundle: the old app, or a
// copy an interrupted update made. A stage another Grove is working in
// (its lock held, or made in the last minute, before its lock) stays;
// one it removes it holds the lock of while it does.
func Cleanup(bundle string) {
	ms, _ := filepath.Glob(filepath.Join(filepath.Dir(bundle), stagePrefix+"*"))
	for _, m := range ms {
		info, err := os.Lstat(m)
		if err != nil {
			continue
		}
		if !info.IsDir() { // a probe file Writable left
			os.Remove(m)
			continue
		}
		if _, err := os.Lstat(stageLock(m)); os.IsNotExist(err) {
			if time.Since(info.ModTime()) > time.Minute { // an older Grove's, or one interrupted before its lock
				os.RemoveAll(m)
			}
			continue
		}
		release, ok := tryLock(stageLock(m), false)
		if !ok {
			continue
		}
		os.RemoveAll(m)
		release()
	}
}

// stageLock is the file a stage folder's lock is held on.
func stageLock(stage string) string { return filepath.Join(stage, ".lock") }

// whole reports an app bundle missing its Info.plist or its executable.
func whole(app string) error {
	if _, err := os.Stat(filepath.Join(app, "Contents", "Info.plist")); err != nil {
		return err
	}
	es, err := os.ReadDir(filepath.Join(app, "Contents", "MacOS"))
	if err != nil {
		return err
	}
	if len(es) == 0 {
		return errors.New("no executable")
	}
	return nil
}

// exchangeTwoRenames swaps a and b by two renames, putting b back if the
// second fails: for file systems without an atomic swap.
func exchangeTwoRenames(a, b string) error {
	tmp := b + ".swap"
	if err := os.Rename(b, tmp); err != nil {
		return err
	}
	if err := os.Rename(a, b); err != nil {
		if rerr := os.Rename(tmp, b); rerr != nil {
			return fmt.Errorf("%v; and restoring: %v", err, rerr)
		}
		return err
	}
	return os.Rename(tmp, a)
}

// copyTree copies the folder src to dst, which must not exist: files with
// their modes, symlinks as symlinks (a framework's), and nothing else.
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		to := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			l, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(l, to)
		case d.IsDir():
			return os.Mkdir(to, info.Mode().Perm()|0o700)
		case d.Type().IsRegular():
			return copyFile(p, to, info.Mode().Perm())
		}
		return nil
	})
}

func copyFile(from, to string, mode fs.FileMode) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
