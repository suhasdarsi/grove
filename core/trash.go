package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// RecycleDir is where Trash moves a deleted page's file, relative to the
// graph root: grove/.recycle.
//
// That folder is Grove's Trash: any regular .md file (or link) in it,
// or in one numbered folder of it, named as a page's file would be
// (pages_x.md, 2/journals_2026_12_01.md), is a deleted page, listed and
// restorable, and can be deleted for good, whoever put it there.
const RecycleDir = HomeDir + "/.recycle"

// recycleIndex is the file in grove/.recycle that says when each entry
// was deleted, by its name there: {"pages_x.md": "2026-12-05T10:00:00Z"}.
// A file's own times are never touched (they are its last edit, which a
// restored page keeps); an entry without a record (from older Grove)
// goes by its file's time.
const recycleIndex = "deleted.json"

// Trash deletes a page: its file moves to grove/.recycle, named after
// its path with "/" as "_" (pages/x.md is pages_x.md); when that name is
// taken, into grove/.recycle/2/ (3/, …) under the same name, so a name
// always says the file it was (pages_x.2.md is pages/x.2.md). A page
// that is a symbolic link moves as the link itself. References to the
// page are left as they are: the page lives on as a page linked to
// without a file. It returns where the file went, relative to the root.
// A page without a file is an error.
func (g *Graph) Trash(name string) (string, error) {
	if err := g.Unambiguous(name); err != nil {
		return "", err
	}
	p, ok := g.ByLower[strings.ToLower(name)]
	if !ok {
		return "", fmt.Errorf("no such page %q", name)
	}
	return g.TrashPage(p)
}

// TrashPage is Trash of p itself: a journal day found by its date, when
// its name is another day's too.
func (g *Graph) TrashPage(p *Page) (string, error) {
	name := p.Name
	if !p.HasFile {
		return "", fmt.Errorf("page %q has no file", name)
	}
	if err := within(g.Dir, RecycleDir); err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Join(g.Dir, filepath.FromSlash(RecycleDir)), 0o755); err != nil {
		return "", err
	}
	base := strings.ReplaceAll(p.File, "/", "_")
	rel := RecycleDir + "/" + base
	for i := 2; ; i++ {
		if _, err := os.Lstat(filepath.Join(g.Dir, filepath.FromSlash(rel))); os.IsNotExist(err) {
			break
		} else if err != nil {
			return "", err
		}
		rel = fmt.Sprintf("%s/%d/%s", RecycleDir, i, base)
		if err := within(g.Dir, path.Dir(rel)); err != nil {
			return "", err
		}
		if err := os.MkdirAll(filepath.Join(g.Dir, filepath.FromSlash(path.Dir(rel))), 0o755); err != nil {
			return "", err
		}
	}
	if err := os.Rename(filepath.Join(g.Dir, filepath.FromSlash(p.File)), filepath.Join(g.Dir, filepath.FromSlash(rel))); err != nil {
		return "", err
	}
	p.HasFile, p.File, p.Top = false, "", nil
	if root, err := openRecycle(g.Dir); err == nil { // the page is in Trash: when, is a record beside it
		recordDeleted(root, strings.TrimPrefix(rel, RecycleDir+"/"), time.Now())
		root.Close()
	}
	return rel, nil
}

// Recycled is a page file in grove/.recycle: where it is, the file it
// was (and goes back to), the page it held, and when it was deleted.
// Two deletions of one page differ in File (the second is in 2/) and
// Moved. Link says it is a symbolic link, deleted as itself.
type Recycled struct {
	File  string    `json:"file"`
	From  string    `json:"from"`
	Page  string    `json:"page"`
	Moved time.Time `json:"moved"`
	Link  bool      `json:"link,omitempty"`
	size  int64     // the entry as listed: a confirmation acts on it only
	mod   time.Time // while it is still this
}

// Same is whether r and o are one entry as listed: the same file, the
// same record, the same size and time.
func (r Recycled) Same(o Recycled) bool {
	return r.File == o.File && r.Moved.Equal(o.Moved) && r.size == o.size && r.mod.Equal(o.mod) && r.Link == o.Link
}

// openRecycle opens grove/.recycle as a root: everything Trash reads or
// removes is reached through it, so nothing it does can land outside the
// folder, whatever changes on disk meanwhile. Refused when grove/.recycle
// (or grove/) is itself a link elsewhere.
func openRecycle(dir string) (*os.Root, error) {
	root, err := recycleRoot(dir)
	if err != nil {
		return nil, err
	}
	return os.OpenRoot(root)
}

// ListRecycled lists grove/.recycle (and its numbered folders, where a
// second deletion of the same file went), newest deletion first.
func ListRecycled(dir string) ([]Recycled, error) {
	root, err := openRecycle(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []Recycled{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return listRoot(root, dir)
}

func listRoot(root *os.Root, dir string) ([]Recycled, error) {
	entries, err := readDir(root, ".")
	if err != nil {
		return nil, err
	}
	index := readIndex(root)
	cfg, _ := ReadConfig(dir)
	out := []Recycled{}
	add := func(rel string) {
		from, ok := recycledFrom(rel)
		if !ok {
			return
		}
		info, err := root.Lstat(rel)
		if err != nil || !info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0 {
			return
		}
		moved, ok := index[rel]
		if !ok {
			moved = info.ModTime()
		}
		out = append(out, Recycled{File: RecycleDir + "/" + rel, From: from, Page: recycledPage(from, cfg.Format()), Moved: moved,
			Link: info.Mode()&os.ModeSymlink != 0, size: info.Size(), mod: info.ModTime()})
	}
	for _, e := range entries {
		if !e.IsDir() {
			add(e.Name())
			continue
		}
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		sub, err := readDir(root, e.Name())
		if err != nil {
			continue
		}
		for _, f := range sub {
			if !f.IsDir() {
				add(e.Name() + "/" + f.Name())
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Moved.Equal(out[j].Moved) {
			return out[i].Moved.After(out[j].Moved)
		}
		return out[i].File < out[j].File
	})
	return out, nil
}

// readDir lists a folder of root, through root.
func readDir(root *os.Root, name string) ([]os.DirEntry, error) {
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.ReadDir(-1)
}

// readIndex reads the deletion records; one that can't be read is none
// (each entry then goes by its file's time).
func readIndex(root *os.Root) map[string]time.Time {
	out := map[string]time.Time{}
	data, err := root.ReadFile(recycleIndex)
	if err != nil {
		return out
	}
	var raw map[string]time.Time
	if json.Unmarshal(data, &raw) == nil {
		for k, v := range raw {
			out[k] = v
		}
	}
	return out
}

// recordDeleted and forgetDeleted keep the records: set for an entry
// just deleted, dropped for one restored or purged, and dropped for any
// entry no longer there. Written whole, through a temporary file.
func recordDeleted(root *os.Root, rel string, when time.Time) {
	updateIndex(root, func(m map[string]time.Time) { m[rel] = when.UTC() })
}

func forgetDeleted(root *os.Root, rels ...string) {
	updateIndex(root, func(m map[string]time.Time) {
		for _, rel := range rels {
			delete(m, rel)
		}
	})
}

func updateIndex(root *os.Root, change func(map[string]time.Time)) {
	m := readIndex(root)
	change(m)
	for rel := range m {
		if _, err := root.Lstat(rel); err != nil {
			delete(m, rel)
		}
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return
	}
	tmp := recycleIndex + ".tmp"
	if root.WriteFile(tmp, append(data, '\n'), 0o644) == nil {
		root.Rename(tmp, recycleIndex)
	}
}

// recycledPage is the name of the page the file from held: a day's
// journal by its title in format, a page by its file's name.
func recycledPage(from, format string) string {
	sub, base, _ := strings.Cut(from, "/")
	if sub == "journals" {
		if _, name, err := journalFromFilename(base, format); err == nil {
			return name
		}
		return strings.TrimSuffix(base, ".md")
	}
	return PageName(base)
}

// Purge deletes recycled files for good, each as ListRecycled names it
// (grove/.recycle/pages_x.md or 2/pages_x.md, with or without
// grove/.recycle/), or every one with all. A name that is not an entry of
// Trash is refused, and nothing is removed when any is. dry removes
// nothing and says what would go. It returns the files removed (or that
// would be).
func Purge(dir string, files []string, all, dry bool) ([]string, error) {
	list, err := ListRecycled(dir)
	if err != nil {
		return nil, err
	}
	var entries []Recycled
	if all {
		entries = list
	}
	for _, f := range files {
		file := filepath.ToSlash(strings.TrimSpace(f))
		if !strings.HasPrefix(file, RecycleDir+"/") {
			file = RecycleDir + "/" + file
		}
		at := slices.IndexFunc(list, func(r Recycled) bool { return r.File == file })
		if at < 0 || path.Clean(file) != file {
			return nil, fmt.Errorf("%s is not a deleted page in %s (grove recycled lists them); nothing purged", file, RecycleDir)
		}
		if !slices.ContainsFunc(entries, func(r Recycled) bool { return r.File == file }) {
			entries = append(entries, list[at])
		}
	}
	gone, left, err := PurgeEntries(dir, entries, dry)
	if err == nil && len(left) > 0 {
		err = fmt.Errorf("%s changed or went while it was being purged; left as it is", left[0].File)
	}
	return gone, err
}

// PurgeEntries deletes for good exactly the entries given, as a listing
// gave them: an entry no longer there, or no longer the same (another
// file at its name, its size or time changed), is left and returned in
// left. Everything goes through one root on grove/.recycle (os.Root), so
// a folder changed into a link between the check and the removal can't
// make it remove anything elsewhere; a link in Trash is removed itself,
// never what it points to. An emptied numbered folder goes too.
func PurgeEntries(dir string, entries []Recycled, dry bool) (gone []string, left []Recycled, err error) {
	gone = []string{}
	root, err := openRecycle(dir)
	if err != nil {
		return gone, nil, err
	}
	defer root.Close()
	now, err := listRoot(root, dir)
	if err != nil {
		return gone, nil, err
	}
	var rels []string
	for _, e := range entries {
		rel := strings.TrimPrefix(e.File, RecycleDir+"/")
		if _, ok := recycledFrom(rel); !ok || path.Clean(rel) != rel {
			return gone, nil, fmt.Errorf("%s is not a deleted page in %s; nothing purged", e.File, RecycleDir)
		}
		at := slices.IndexFunc(now, func(r Recycled) bool { return r.File == e.File })
		if at < 0 || !now[at].Same(e) {
			left = append(left, e)
			continue
		}
		if dry {
			gone = append(gone, e.File)
			continue
		}
		if beforePurgeRemove != nil {
			beforePurgeRemove()
		}
		if err := root.Remove(rel); err != nil {
			forgetDeleted(root, rels...)
			return gone, left, err
		}
		rels = append(rels, rel)
		gone = append(gone, e.File)
		if d := path.Dir(rel); d != "." {
			root.Remove(d) // a numbered folder, when it is empty now; else it stays
		}
	}
	if len(rels) > 0 {
		forgetDeleted(root, rels...)
	}
	return gone, left, nil
}

// beforePurgeRemove runs between an entry's check and its removal:
// tests change the folder there.
var beforePurgeRemove func()

// recycleRoot is grove/.recycle's real path: refused when it, or grove/,
// is a symbolic link, so nothing purged can be elsewhere.
func recycleRoot(dir string) (string, error) {
	graph, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(graph)
	if err != nil {
		return "", err
	}
	root := filepath.Join(real, filepath.FromSlash(RecycleDir))
	if got, err := filepath.EvalSymlinks(root); err != nil {
		return "", err
	} else if got != root {
		return "", fmt.Errorf("%s leads elsewhere through a symbolic link; nothing purged", RecycleDir)
	}
	return root, nil
}

// recycledFrom is the file a recycled one was, from its name exactly:
// pages_x.md was pages/x.md, as is 2/pages_x.md, and pages_x.1.md was
// pages/x.1.md (whatever older Grove meant by the count: no guessing).
func recycledFrom(rel string) (string, bool) {
	name := rel
	if d, n, sub := strings.Cut(rel, "/"); sub {
		if _, err := strconv.Atoi(d); err != nil || strings.Contains(n, "/") {
			return "", false
		}
		name = n
	}
	for _, sub := range []string{"pages", "journals"} {
		if rest, ok := strings.CutPrefix(name, sub+"_"); ok && strings.HasSuffix(rest, ".md") && rest != ".md" {
			return sub + "/" + rest, true
		}
	}
	return "", false
}

// Restore puts a recycled file (as ListRecycled names it) back as the
// file its name says it was, or, as given, as the file of the page named
// as. It is read through grove/.recycle's root and written new: a file
// there now is never overwritten, and a page name any existing file
// already reads as (another spelling of it) is taken too: both refused.
// The file keeps its times; a link goes back as the link. When the copy
// in Trash can't be removed after, the page put back is taken away
// again, so nothing changed; if even that fails, the error names both
// files, which then exist.
func Restore(dir, file, as string) (string, error) {
	file = filepath.ToSlash(file)
	if !strings.HasPrefix(file, RecycleDir+"/") {
		file = RecycleDir + "/" + file
	}
	rel := strings.TrimPrefix(file, RecycleDir+"/")
	from, ok := recycledFrom(rel)
	if !ok || path.Clean(rel) != rel {
		return "", fmt.Errorf("%s is not a recycled page", file)
	}
	cfg, _ := ReadConfig(dir)
	name := recycledPage(from, cfg.Format())
	if as = strings.TrimSpace(as); as != "" {
		if strings.ContainsAny(as, "[]") {
			return "", fmt.Errorf("a page name cannot hold [[ or ]]")
		}
		from, name = PageFileFor(as, cfg.Format()), as
	}
	if err := LoadsAs(from, cfg.Format()); err != nil { // as the loader reads it, or it would be lost to Grove
		return "", fmt.Errorf("%v; nothing restored. Restore it under a page name with --as <page name>", err)
	}
	if err := within(dir, from); err != nil {
		return "", err
	}
	dst := filepath.Join(dir, filepath.FromSlash(from))
	if _, err := os.Lstat(dst); err == nil {
		return "", fmt.Errorf("%s exists; nothing restored. Restore it under another page name with --as <page name>", from)
	}
	if g, err := LoadGraph(dir); err == nil {
		if p := g.ByLower[strings.ToLower(name)]; p != nil && p.HasFile {
			return "", fmt.Errorf("a page %q exists (%s); nothing restored. Restore it under another page name with --as <page name>", name, p.File)
		}
	}
	root, err := openRecycle(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	info, err := root.Lstat(rel)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	if err := putBack(root, rel, info, dst); err != nil {
		return "", err
	}
	if beforeRestoreRemove != nil {
		beforeRestoreRemove()
	}
	if err := root.Remove(rel); err != nil {
		if uerr := os.Remove(dst); uerr != nil {
			return from, fmt.Errorf("restored to %s, but %s could not be removed from Trash (%v), nor the restored page taken back (%v): both files exist now", from, file, err, uerr)
		}
		return "", fmt.Errorf("%s could not be removed from Trash: %v; nothing restored", file, err)
	}
	if d := path.Dir(rel); d != "." {
		root.Remove(d)
	}
	forgetDeleted(root, rel)
	return from, nil
}

// beforeRestoreRemove runs between putting a page back and removing it
// from Trash: tests make the removal fail there.
var beforeRestoreRemove func()

// putBack writes rel, read through root, as dst: a new file (never over
// one) with its mode and times, or the same link.
func putBack(root *os.Root, rel string, info os.FileInfo, dst string) error {
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := root.Readlink(rel)
		if err != nil {
			return err
		}
		return os.Symlink(target, dst)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a plain file", rel)
	}
	src, err := root.Open(rel)
	if err != nil {
		return err
	}
	defer src.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	_, err = io.Copy(out, src)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chtimes(dst, info.ModTime(), info.ModTime())
	}
	if err != nil {
		os.Remove(dst)
		return err
	}
	return nil
}
