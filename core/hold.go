package core

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// What Grove does on a disk with no atomic swap or exclusive rename
// (exFAT, FAT32, network shares). Nothing here ever renames over a file
// it has not made itself: a name is claimed with O_EXCL, which every disk
// does in one step, and only then moved onto.

// renameExcl is the system's exclusive rename (swap_*.go); tests replace
// it to take the claiming path.
var renameExcl = renameExclOS

// renameNew moves from to to, never replacing what is there: an error
// that is fs.ErrExist, and from stays.
func renameNew(from, to string) error {
	err := renameExcl(from, to)
	if err == nil || !swapUnsupported(err) {
		return err
	}
	// No exclusive rename: an empty file claims the name, and from is
	// moved onto it while it is still that empty file.
	claim, err := claimName(to)
	if err != nil {
		return err
	}
	if afterClaim != nil {
		afterClaim(to)
	}
	if now, err := os.Lstat(to); err != nil || now.Size() != 0 || !os.SameFile(claim, now) {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: fs.ErrExist} // another program's now
	}
	if err := os.Rename(from, to); err != nil {
		if now, serr := os.Lstat(to); serr == nil && now.Size() == 0 && os.SameFile(claim, now) {
			os.Remove(to)
		}
		return err
	}
	return nil
}

// afterClaim, in tests, runs between a name's claim and the move onto it.
var afterClaim func(path string)

// claimName makes path as an empty file, only if nothing is there.
func claimName(path string) (os.FileInfo, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
		return nil, err
	}
	return info, nil
}

// holdSwap stands in for swapFiles: what is at path is moved to a name of
// its own, and from moved to path. held is where what was at path is now;
// for a page that is an entry of Trash, so a stop between the two moves
// leaves it where it can be restored. When another program makes a file
// at path between them, the error is fs.ErrExist and both stay.
func holdSwap(from, path string) (held string, err error) {
	held, err = holdName(path)
	if err != nil {
		return "", err
	}
	if err := os.Rename(path, held); err != nil {
		os.Remove(held) // the claim
		return "", err
	}
	if afterHold != nil {
		afterHold()
	}
	err = renameNew(from, path)
	switch {
	case err == nil:
		return held, nil
	case errors.Is(err, fs.ErrExist):
		return held, err
	}
	if back := renameNew(held, path); back != nil {
		return held, fmt.Errorf("%w; the file could not be put back and is now %s", err, held)
	}
	return "", err
}

// afterHold, in tests, runs while path's file is moved away.
var afterHold func()

// graphFile is path as a page of a graph: the graph's folder and the
// file in it (pages/x.md).
func graphFile(path string) (graph, rel string, ok bool) {
	sub := filepath.Base(filepath.Dir(path))
	graph = filepath.Dir(filepath.Dir(path))
	base := filepath.Base(path)
	isDir := func(name string) bool {
		st, err := os.Stat(filepath.Join(graph, name))
		return err == nil && st.IsDir()
	}
	ok = (sub == "pages" || sub == "journals") && IsPageFile(base) && (isDir(HomeDir) || isDir("pages") && isDir("journals"))
	return graph, sub + "/" + base, ok
}

// holdName claims a name to move path's file to: for a page a new entry
// of Trash, else (and when Trash can't be used) a file beside it.
func holdName(path string) (string, error) {
	if graph, rel, ok := graphFile(path); ok {
		if slot, err := claimRecycle(graph, rel); err == nil {
			return filepath.Join(graph, filepath.FromSlash(slot)), nil
		}
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".grove-held-*.tmp")
	if err != nil {
		return "", err
	}
	return f.Name(), f.Close()
}

// recycleName is the name in grove/.recycle of the file at rel.
func recycleName(rel string) string {
	name := strings.ReplaceAll(rel, "/", "_")
	if len(name) > 255 { // "pages_" would make it longer than a file's name can be: in a folder of its kind instead
		return rel
	}
	return name
}

// claimRecycle claims a new entry of Trash for the file at rel, as an
// empty file to move it onto, and returns it relative to the graph: the
// file's name, or that name in grove/.recycle/2/ (3/, …) when taken.
func claimRecycle(graph, rel string) (string, error) {
	name := recycleName(rel)
	for i := 1; ; i++ {
		at := RecycleDir + "/" + name
		if i > 1 {
			at = fmt.Sprintf("%s/%d/%s", RecycleDir, i, name)
		}
		if err := within(graph, path.Dir(at)); err != nil {
			return "", err
		}
		full := filepath.Join(graph, filepath.FromSlash(at))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return "", err
		}
		_, err := claimName(full)
		if err == nil {
			return at, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
}

// ReplacedDir holds, for a disk without an atomic swap, the version of
// each page before the last save, relative to the graph root. Trash does
// not list it.
const ReplacedDir = RecycleDir + "/replaced"

// keepReplaced keeps held, the version of the page at of that was just
// replaced, in ReplacedDir over the one kept before it. Anything else
// (grove/config.json) is removed, as a swap removes it.
func keepReplaced(held, of string) {
	graph, rel, ok := graphFile(of)
	if !ok {
		os.Remove(held)
		return
	}
	to := ReplacedDir + "/" + recycleName(rel)
	if within(graph, path.Dir(to)) != nil {
		return // left in Trash
	}
	full := filepath.Join(graph, filepath.FromSlash(to))
	if os.MkdirAll(filepath.Dir(full), 0o755) != nil || os.Rename(held, full) != nil {
		return // left in Trash
	}
	if dir := filepath.Dir(held); isNumber(filepath.Base(dir)) {
		os.Remove(dir) // only if empty
	}
}

func isNumber(s string) bool {
	_, err := strconv.Atoi(s)
	return err == nil
}
