package core

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// A page rename writes several files. Each step but the last (the old
// file going, or the change of case) is one a failure can take back, so a
// rename that stops leaves the notes as they were and can be tried again.
// Nothing here survives a crash or a power cut: those leave some files
// with the new name, some with the old, and both pages' files.

// changedDuring is ErrChanged for a file another program wrote while a
// rename ran.
type changedDuring string

func (rel changedDuring) Error() string    { return string(rel) + " changed on disk during the rename" }
func (changedDuring) Is(target error) bool { return target == ErrChanged }

// fileError names the file a step of a rename failed on.
func fileError(rel string, err error) error {
	if err == ErrChanged {
		return changedDuring(rel)
	}
	return fmt.Errorf("%s: %w", rel, err) // where another program's version is, when it was not put back
}

// renamedFile is a file a rename rewrote: what it held, and what the
// rename wrote.
type renamedFile struct {
	rel, path     string
	before, after []byte
}

// putBack restores a rewritten file, only if it still holds what the
// rename wrote; else it says why the file is left.
func (f renamedFile) putBack(newName string) string {
	cur, err := os.ReadFile(f.path)
	made := f.before == nil // the rename made the file: putting it back removes it
	if made && errors.Is(err, fs.ErrNotExist) || !made && err == nil && bytes.Equal(cur, f.before) {
		return ""
	}
	if err == nil {
		switch {
		case !bytes.Equal(cur, f.after):
			err = ErrChanged
		case made:
			err = removeIfHolds(f.path, f.after, "")
		default:
			err = ReplaceFile(f.path, f.after, true, f.before)
		}
	}
	switch {
	case err == nil:
		return ""
	case errors.Is(err, fs.ErrNotExist):
		return f.rel + " was removed after the rename wrote it, and was not made again"
	case err == ErrChanged:
		return f.rel + " changed after the rename wrote it, so it is left as it is now"
	}
	return fmt.Sprintf("%s could not be put back, so it still says %q (%v)", f.rel, newName, err)
}

// renameUndo is what a rename has done so far.
type renameUndo struct {
	g                *Graph
	oldName, newName string
	files            []renamedFile
	// The renamed page's file under its new name, once made.
	newRel, oldRel string
	made           []byte
}

// stop undoes what the rename did and returns cause, saying whether
// everything is back. The new file goes only when every other file is
// back (one that is not may link to it), the old file is there, and it
// still holds what the rename wrote.
func (u *renameUndo) stop(cause error) error {
	if len(u.files) == 0 && u.made == nil {
		return fmt.Errorf("%w; nothing was renamed", cause)
	}
	var left []string
	for _, f := range slices.Backward(u.files) {
		if why := f.putBack(u.newName); why != "" {
			left = append(left, why)
		}
	}
	both := false
	if u.made != nil {
		newAbs := filepath.Join(u.g.Dir, filepath.FromSlash(u.newRel))
		_, oldErr := os.Lstat(filepath.Join(u.g.Dir, filepath.FromSlash(u.oldRel)))
		switch {
		case oldErr != nil:
			left = append(left, fmt.Sprintf("%s could not be found, so %s is kept", u.oldRel, u.newRel))
		case len(left) > 0:
			both = true
		default:
			keep := u.g.renamedDir()
			err := removeIfHolds(newAbs, u.made, keep)
			if err != nil && !errors.Is(err, ErrChanged) && keep != "" {
				err = removeIfHolds(newAbs, u.made, "") // nowhere to keep it: check, then remove
			}
			_, gone := os.Lstat(newAbs)
			switch {
			case err == nil || errors.Is(err, fs.ErrNotExist):
			case errors.Is(gone, fs.ErrNotExist): // another program's: removed, or moved aside
				if err != ErrChanged {
					left = append(left, u.newRel+" "+err.Error())
				}
			case err == ErrChanged:
				both = true
				left = append(left, u.newRel+" changed after the rename made it, so it is kept")
			default:
				both = true
				left = append(left, fmt.Sprintf("%s could not be removed (%v)", u.newRel, err))
			}
		}
	}
	if len(left) == 0 {
		return fmt.Errorf("%w; the rename was undone, so nothing was renamed", cause)
	}
	slices.Reverse(left)
	msg := strings.Join(left, "; ")
	if both {
		msg += fmt.Sprintf(". Both %s and %s are kept, so no link is broken: check them and remove one before renaming again", u.oldRel, u.newRel)
	}
	return fmt.Errorf("%w; the rename could only partly be undone: %s. Every other file is as it was", cause, msg)
}

// renamedDir is where a rename's removed files are kept, pruned of old
// ones; "" when grove/.recycle leads out of the graph: nothing is kept there.
func (g *Graph) renamedDir() string {
	if within(g.Dir, RecycleDir) != nil {
		return ""
	}
	return filepath.Join(g.Dir, filepath.FromSlash(RenamedDir))
}

// renameFavorite has the graph's favorites follow a rename. A favorite
// is one of the files a rename rewrites; a config Grove can't read is the
// user's own, left as it is.
func (u *renameUndo) renameFavorite() error {
	if err := within(u.g.Dir, HomeDir); err != nil { // grove/ leads out of the graph: nothing there is written
		Warn(fmt.Sprintf("the favorites were left as they are: %v", err))
		return nil
	}
	c, err := ReadConfig(u.g.Dir)
	is := func(n string) bool { return strings.EqualFold(n, u.oldName) }
	if !slices.ContainsFunc(c.Favorites, is) {
		return nil
	}
	if err != nil {
		Warn(fmt.Sprintf("the favorites were left as they are: %v", err))
		return nil
	}
	before, after, err := updateConfig(u.g.Dir, func(now *Config) {
		if len(now.Favorites) == 0 && !now.Carried {
			now.Favorites = c.Favorites // still in logseq/config.edn
		}
		var next []string
		added := false
		for _, n := range now.Favorites {
			if is(n) {
				n = u.newName
			}
			if strings.EqualFold(n, u.newName) {
				if added {
					continue
				}
				added = true
			}
			next = append(next, n)
		}
		now.Favorites = next
	})
	f := renamedFile{ConfigFile, filepath.Join(u.g.Dir, filepath.FromSlash(ConfigFile)), before, after}
	if err == nil && after != nil || errors.Is(err, errLeftInPlace) {
		u.files = append(u.files, f)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", ConfigFile, err)
	}
	return nil
}
