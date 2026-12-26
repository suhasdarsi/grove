package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// CloudPlaceholder reports whether a provider has left a file offline.
func CloudPlaceholder(path string) bool {
	_, err := os.Lstat(filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".icloud"))
	return err == nil || Dataless(path)
}

// Grove keeps its housekeeping in one folder of the graph, grove/:
//
//	grove/bak/<file without .md>/<time>.md  versions of pages it wrote over
//	grove/.recycle/                          deleted pages
//	grove/config.json                        {"journalTitleFormat": …, "favorites": […]}
//
// Older graphs kept these in logseq/ (bak, .recycle, config.edn);
// CarryLogseq moves them across once.
const (
	HomeDir    = "grove"
	ConfigFile = HomeDir + "/config.json"
)

// Config is the graph's own settings, in grove/config.json.
type Config struct {
	JournalTitleFormat string   `json:"journalTitleFormat,omitempty"`
	Favorites          []string `json:"favorites,omitempty"`
	// Carried is set once CarryLogseq has copied logseq/config.edn's
	// settings: they are never copied again, so a favorite removed later
	// stays removed.
	Carried bool `json:"carriedFromLogseq,omitempty"`
}

// Format is the journal title format, or the default.
func (c Config) Format() string {
	if c.JournalTitleFormat == "" {
		return DefaultJournalTitleFormat
	}
	return c.JournalTitleFormat
}

// ReadConfig reads grove/config.json. Missing, it is what an older
// graph's logseq/config.edn says, until CarryLogseq moves that across
// (so a command that only reads names journals as before), else the
// defaults. A file Grove can't read (not a JSON object, or a setting of
// another kind: it may be the user's own) gives what config.edn says,
// with the error. Reading config.edn through a link out of the graph
// changes nothing there, so it is allowed; only the move is refused.
func ReadConfig(dir string) (Config, error) {
	var c Config
	path := filepath.Join(dir, filepath.FromSlash(ConfigFile))
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) || err == nil && len(data) == 0 {
		// A save stopped between its two moves: the file is beside its name.
		if held, herr := os.ReadFile(path + heldSuffix); herr == nil && len(held) > 0 {
			data, err = held, nil
		}
	}
	if errors.Is(err, fs.ErrNotExist) {
		return ednConfig(dir), nil
	}
	if err == nil {
		err = json.Unmarshal(data, &c)
		if err == nil && bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
			err = errors.New("it is null")
		}
	}
	if err != nil {
		return ednConfig(dir), fmt.Errorf("%s is not a config Grove can read: %w", ConfigFile, err)
	}
	if !c.Carried { // not carried yet: what config.edn says fills what this lacks
		edn := ednConfig(dir)
		if c.JournalTitleFormat == "" {
			c.JournalTitleFormat = edn.JournalTitleFormat
		}
		if len(c.Favorites) == 0 {
			c.Favorites = edn.Favorites
		}
	}
	return c, nil
}

// ednConfig is the journal title format and favorites an older graph's
// logseq/config.edn holds; none when it has none.
func ednConfig(dir string) Config {
	var c Config
	edn, err := os.ReadFile(filepath.Join(dir, "logseq", "config.edn"))
	if err != nil {
		return c
	}
	c.Favorites = Favorites(string(edn))
	if _, _, ok := topString(string(edn), ":journal/page-title-format"); ok {
		c.JournalTitleFormat = JournalTitleFormat(string(edn))
	}
	return c
}

// RecoverConfig puts grove/config.json back where a save on FAT or exFAT
// stopped between its two moves, leaving it at config.json.held. Beside a
// whole file it is moved to config.json.<n>.old, so the next stop finds
// its name free: it may hold what an error named, so only an empty one
// (a claim never used) is removed.
func RecoverConfig(dir string) {
	if within(dir, HomeDir) != nil {
		return
	}
	path := filepath.Join(dir, filepath.FromSlash(ConfigFile))
	held := path + heldSuffix
	st, err := os.Lstat(held)
	if err != nil || !st.Mode().IsRegular() {
		return
	}
	now, err := os.Lstat(path)
	switch {
	case st.Size() > 0 && (errors.Is(err, fs.ErrNotExist) || err == nil && now.Mode().IsRegular() && now.Size() == 0):
		os.Rename(held, path)
	case err != nil || now.Size() == 0: // nothing to put there, or to keep it beside
	case st.Size() == 0:
		os.Remove(held)
	default:
		if old, err := os.CreateTemp(filepath.Dir(path), "config.json.*.old"); err == nil {
			old.Close()
			if os.Rename(held, old.Name()) != nil {
				removeClaim(old.Name())
			}
		}
	}
}

// UpdateConfig changes grove/config.json with edit, keeping every key it
// does not know, and writes it atomically. A file it can't read as a
// JSON object is left as it is, with the error.
func UpdateConfig(dir string, edit func(*Config)) error {
	_, _, err := updateConfig(dir, edit)
	return err
}

// updateConfig is UpdateConfig giving the bytes the file held and those
// written: after is nil when nothing was to be written.
func updateConfig(dir string, edit func(*Config)) (before, after []byte, err error) {
	if err := within(dir, HomeDir); err != nil {
		return nil, nil, err
	}
	path := filepath.Join(dir, filepath.FromSlash(ConfigFile))
	RecoverConfig(dir)
	if CloudPlaceholder(path) {
		return nil, nil, errors.New("download the graph settings in Files or Finder before changing them")
	}
	raw := map[string]json.RawMessage{}
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, nil, err
	default:
		if err := json.Unmarshal(data, &raw); err != nil || raw == nil {
			return nil, nil, fmt.Errorf("%s is not a config Grove can read; nothing changed", ConfigFile)
		}
	}
	var c Config
	if data != nil {
		if err := json.Unmarshal(data, &c); err != nil { // a setting of another kind: the user's
			return nil, nil, fmt.Errorf("%s holds a setting Grove can't read (%v); nothing changed", ConfigFile, err)
		}
	}
	edit(&c)
	set := func(key string, v any, empty bool) {
		if empty {
			delete(raw, key)
			return
		}
		b, _ := json.Marshal(v)
		raw[key] = b
	}
	set("journalTitleFormat", c.JournalTitleFormat, c.JournalTitleFormat == "")
	set("favorites", c.Favorites, len(c.Favorites) == 0)
	set("carriedFromLogseq", c.Carried, !c.Carried)
	out, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	out = append(out, '\n')
	if bytes.Equal(out, data) {
		return data, nil, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, nil, err
	}
	if CloudPlaceholder(path) {
		return nil, nil, errors.New("graph settings went offline while saving")
	}
	return data, out, ReplaceFile(path, data, data != nil, out)
}

// CarryLogseq moves an older graph's housekeeping from logseq/ to grove/:
// logseq/bak and logseq/.recycle become grove/bak and grove/.recycle,
// and logseq/config.edn's journal title format and favorites go into
// grove/config.json where it has none, once: the carry marks the file
// (carriedFromLogseq), so a favorite removed later stays removed. Nothing is overwritten: a
// file already at its new place stays; the old one is removed when it
// has the same bytes, else moved beside it as name.1.md (.2, …), as Trash
// names a clash. Every other file in logseq/ (config.edn among them)
// stays; logseq/ goes only if it is left empty, and never when it is a
// link. It does nothing the second time, finishes what a stopped run
// began, and follows no link out of the graph. It reports what it moved
// (relative paths) and, after doing all it could, what it could not.
func CarryLogseq(dir string) (moved []string, err error) {
	old := filepath.Join(dir, "logseq")
	if st, e := os.Lstat(old); e != nil || !st.IsDir() && st.Mode()&os.ModeSymlink == 0 {
		return nil, nil // no logseq/ folder: nothing to carry
	}
	if e := within(dir, "logseq"); e != nil {
		return nil, e
	}
	if e := within(dir, HomeDir); e != nil {
		return nil, e
	}
	var problems []string
	left := 0
	for _, sub := range []string{"bak", ".recycle"} {
		if e := within(dir, HomeDir+"/"+sub); e != nil {
			if _, err := os.Lstat(filepath.Join(old, sub)); err == nil {
				problems = append(problems, e.Error())
			}
			continue
		}
		m, p, l := carryTree(dir, "logseq/"+sub, HomeDir+"/"+sub)
		moved, problems, left = append(moved, m...), append(problems, p...), left+l
	}
	if data, e := os.ReadFile(filepath.Join(old, "config.edn")); e == nil {
		edn := string(data)
		format, favs := "", Favorites(edn)
		if _, _, ok := topString(edn, ":journal/page-title-format"); ok {
			format = JournalTitleFormat(edn)
		}
		changed := false
		e := UpdateConfig(dir, func(c *Config) {
			if c.Carried {
				return
			}
			c.Carried = true
			if c.JournalTitleFormat == "" && format != "" {
				c.JournalTitleFormat, changed = format, true
			}
			if len(c.Favorites) == 0 && len(favs) > 0 {
				c.Favorites, changed = favs, true
			}
		})
		if e != nil {
			if _, err := ReadConfig(dir); err == nil { // a file Grove reads but can't write: say so once a run
				problems = append(problems, e.Error())
			}
		} else if changed {
			moved = append(moved, "logseq/config.edn → "+ConfigFile)
		}
	}
	if st, e := os.Lstat(old); e == nil && st.IsDir() { // never a link, whatever it leads to
		os.Remove(old) // only if empty
	}
	var say []string
	if len(problems) > 0 {
		say = append(say, "Some of logseq/ could not move to grove/ and stays where it was: "+strings.Join(problems, "; ")+".")
	}
	if left > 0 { // said by the run that linked them only: later runs find them carried
		say = append(say, fmt.Sprintf("logseq/ can't be changed, so %s linked into grove/ and also left behind in logseq/.",
			plural(left, "file was", "files were")))
	}
	if len(say) > 0 {
		err = errors.New(strings.Join(say, " "))
	}
	return moved, err
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// carryLink is os.Link; tests have the disk refuse it.
var carryLink = os.Link

// carryHook runs before carryTree moves a tree and before each file:
// tests carry it there as another process would.
var carryHook func(path string)

// gone reports whether what was at src is gone, carried to dst by another
// run meanwhile: then an error on src is no problem.
func gone(src, dst string, err error) bool {
	if !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if _, e := os.Lstat(src); !errors.Is(e, fs.ErrNotExist) {
		return false
	}
	_, e := os.Lstat(dst)
	return e == nil
}

// carryTree moves the tree at from to to (both relative to dir): whole,
// by one rename, when to is not there; else file by file, never over a
// file that is there. A file it links into to but can't remove from from
// (a folder that can't be changed) is counted in left. What another run
// carried meanwhile is no problem: an error on a file gone from from, and
// at to, is not reported.
func carryTree(dir, from, to string) (moved, problems []string, left int) {
	src, dst := filepath.Join(dir, filepath.FromSlash(from)), filepath.Join(dir, filepath.FromSlash(to))
	if _, err := os.Lstat(src); err != nil {
		return nil, nil, 0
	}
	if carryHook != nil {
		carryHook(src)
	}
	if _, err := os.Lstat(dst); errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, []string{err.Error()}, 0
		}
		if err := os.Rename(src, dst); err == nil {
			return []string{from + " → " + to}, nil, 0
		}
	}
	var dirs []string
	filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if path != src {
			path = listedPath(path)
		}
		rel, _ := filepath.Rel(src, path)
		if err != nil {
			if !gone(path, filepath.Join(dst, rel), err) {
				problems = append(problems, err.Error())
			}
			return nil
		}
		if d.IsDir() {
			dirs = append(dirs, path)
			return nil
		}
		// macOS's "._x" beside x on such a disk goes where x goes.
		if strings.HasPrefix(d.Name(), "._") && PlainDisk(filepath.Dir(path)) {
			return nil
		}
		target := filepath.Join(dst, rel)
		name := from + "/" + filepath.ToSlash(rel)
		folder, _ := filepath.Rel(dir, filepath.Dir(target))
		if err := within(dir, filepath.ToSlash(folder)); err != nil { // a link below grove/bak: not followed
			problems = append(problems, name+": "+err.Error())
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			problems = append(problems, name+": "+err.Error())
			return nil
		}
		if carryHook != nil {
			carryHook(path)
		}
		ext := filepath.Ext(target)
		stem := strings.TrimSuffix(target, ext)
		for i := 0; ; i++ {
			at := target
			if i > 0 { // a different file has the name: beside it, as Trash names a clash
				at = fmt.Sprintf("%s.%d%s", stem, i, ext)
			}
			// A link fails if the target is there: nothing is ever replaced.
			// A disk without links (exFAT, FAT32) moves the file, the same way.
			err := carryLink(path, at)
			if err == nil {
				if os.Remove(path) != nil && !gone(path, at, fs.ErrNotExist) {
					left++
				}
				moved = append(moved, name)
				return nil
			}
			if swapUnsupported(err) {
				if err = renameNew(path, at); err == nil {
					moved = append(moved, name)
					return nil
				}
			}
			if !errors.Is(err, fs.ErrExist) {
				if !gone(path, target, err) {
					problems = append(problems, name+": "+err.Error())
				}
				return nil
			}
			a, errA := os.ReadFile(path)
			b, errB := os.ReadFile(at)
			if errA != nil {
				if !gone(path, target, errA) {
					problems = append(problems, name+": "+errA.Error())
				}
				return nil
			}
			if errB == nil && bytes.Equal(a, b) { // carried before, by a run that stopped
				os.Remove(path)
				return nil
			}
		}
	})
	sort.Sort(sort.Reverse(sort.StringSlice(dirs))) // deepest first
	for _, d := range dirs {
		os.Remove(d) // only if empty
	}
	return moved, problems, left
}

// listedPath is path, as a walk gave it, with its last name as Listed
// reads it: the one it can be removed or moved by.
func listedPath(path string) string {
	dir := filepath.Dir(path)
	return filepath.Join(dir, Listed(dir)(filepath.Base(path)))
}

// within refuses sub (relative to graph) when it leads outside the graph
// through a symbolic link.
func within(graph, sub string) error {
	graph, err := filepath.Abs(graph)
	if err != nil {
		return err
	}
	root, err := filepath.EvalSymlinks(graph)
	if err != nil {
		return err
	}
	real, err := resolved(filepath.Join(graph, filepath.FromSlash(sub)))
	if err != nil {
		return err
	}
	if real != root && !strings.HasPrefix(real, root+string(filepath.Separator)) {
		return fmt.Errorf("%s leads outside the graph through a symbolic link; grove leaves it alone", sub)
	}
	return nil
}
