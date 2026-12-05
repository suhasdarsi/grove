package core

import (
	"fmt"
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
const RecycleDir = HomeDir + "/.recycle"

// Trash deletes a page: its file moves to grove/.recycle, named after
// its path with "/" as "_" (pages/x.md is pages_x.md); when that name is
// taken, into grove/.recycle/2/ (3/, …) under the same name, so a name
// always says the file it was (pages_x.2.md is pages/x.2.md). References to the page are left
// as they are: the page lives on as a page linked to without a file. It
// returns where the file went, relative to the root. A page without a
// file is an error.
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
	dst := filepath.Join(g.Dir, filepath.FromSlash(rel))
	if err := os.Rename(filepath.Join(g.Dir, filepath.FromSlash(p.File)), dst); err != nil {
		return "", err
	}
	// Stamped with when it was deleted: a move keeps the file's last edit,
	// and Trash lists by (and shows) the deletion. The bytes are untouched.
	now := time.Now()
	_ = os.Chtimes(dst, now, now)
	p.HasFile, p.File, p.Top = false, "", nil
	return rel, nil
}

// Recycled is a page file in grove/.recycle: where it is, the file it
// was (and goes back to), the page it held, and when it was moved there.
// Two deletions of one page differ in File (the second is in 2/) and
// Moved.
type Recycled struct {
	File  string    `json:"file"`
	From  string    `json:"from"`
	Page  string    `json:"page"`
	Moved time.Time `json:"moved"`
}

// ListRecycled lists grove/.recycle (and its numbered folders, where a
// second deletion of the same file went), newest first.
func ListRecycled(dir string) ([]Recycled, error) {
	root := filepath.Join(dir, filepath.FromSlash(RecycleDir))
	entries, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return []Recycled{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Recycled{}
	cfg, _ := ReadConfig(dir)
	add := func(rel string, e os.DirEntry) {
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() {
			return
		}
		if from, ok := recycledFrom(rel); ok {
			out = append(out, Recycled{File: RecycleDir + "/" + rel, From: from, Page: recycledPage(from, cfg.Format()), Moved: info.ModTime()})
		}
	}
	for _, e := range entries {
		if !e.IsDir() {
			add(e.Name(), e)
			continue
		}
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		sub, err := os.ReadDir(filepath.Join(root, e.Name()))
		if err != nil {
			continue
		}
		for _, f := range sub {
			if !f.IsDir() {
				add(e.Name()+"/"+f.Name(), f)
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

// Purge deletes recycled files for good: each as ListRecycled names it
// (grove/.recycle/pages_x.md, grove/.recycle/2/pages_x.md), or every one
// with all. It is the only way Grove removes a page's file, so it touches
// nothing outside grove/.recycle: a name that is not a recycled page's,
// that is not a plain file, or whose folder is, or leads through, a
// symbolic link out of grove/.recycle is refused, and nothing is removed
// when any is. dry removes nothing and says what would go. It returns the
// files removed (or that would be); an emptied numbered folder goes too.
func Purge(dir string, files []string, all, dry bool) ([]string, error) {
	if all {
		list, err := ListRecycled(dir)
		if err != nil {
			return nil, err
		}
		files = files[:0]
		for _, r := range list {
			files = append(files, r.File)
		}
	}
	root, err := recycleRoot(dir)
	if err != nil {
		return nil, err
	}
	out := []string{}
	var paths []string
	for _, f := range files {
		rel, p, err := purgeable(root, f)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(out, rel) {
			out, paths = append(out, rel), append(paths, p)
		}
	}
	if dry {
		return out, nil
	}
	for i, p := range paths {
		if err := os.Remove(p); err != nil {
			return out[:i], err
		}
		if d := filepath.Dir(p); d != root {
			os.Remove(d) // a numbered folder, when it is empty now; else it stays
		}
	}
	return out, nil
}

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

// purgeable checks one file for Purge: its name as ListRecycled gives it
// and its path, inside root itself or one numbered folder of it, never
// through a link.
func purgeable(root, file string) (string, string, error) {
	file = filepath.ToSlash(strings.TrimSpace(file))
	if !strings.HasPrefix(file, RecycleDir+"/") {
		file = RecycleDir + "/" + file
	}
	sub := strings.TrimPrefix(file, RecycleDir+"/")
	if _, ok := recycledFrom(sub); !ok || path.Clean(file) != file {
		return "", "", fmt.Errorf("%s is not a deleted page in %s (grove recycled lists them); nothing purged", file, RecycleDir)
	}
	p := filepath.Join(root, filepath.FromSlash(sub))
	parent := filepath.Dir(p)
	if real, err := filepath.EvalSymlinks(parent); err != nil {
		return "", "", fmt.Errorf("%s: %w; nothing purged", file, err)
	} else if real != parent {
		return "", "", fmt.Errorf("%s leads outside %s through a symbolic link; nothing purged", file, RecycleDir)
	}
	info, err := os.Lstat(p)
	if err != nil {
		return "", "", fmt.Errorf("%s: %w; nothing purged", file, err)
	}
	if !info.Mode().IsRegular() {
		return "", "", fmt.Errorf("%s is not a plain file; nothing purged", file)
	}
	return file, p, nil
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

// Restore moves a recycled file (as ListRecycled names it) back to the
// file its name says it was, or, as given, to the file of the page named
// as. A file there now is never overwritten: it is refused.
func Restore(dir, file, as string) (string, error) {
	file = filepath.ToSlash(file)
	if !strings.HasPrefix(file, RecycleDir+"/") {
		file = RecycleDir + "/" + file
	}
	from, ok := recycledFrom(strings.TrimPrefix(file, RecycleDir+"/"))
	if !ok {
		return "", fmt.Errorf("%s is not a recycled page", file)
	}
	cfg, _ := ReadConfig(dir)
	if as = strings.TrimSpace(as); as != "" {
		if strings.ContainsAny(as, "[]") {
			return "", fmt.Errorf("a page name cannot hold [[ or ]]")
		}
		from = PageFileFor(as, cfg.Format())
	}
	if err := LoadsAs(from, cfg.Format()); err != nil { // as the loader reads it, or it would be lost to Grove
		return "", fmt.Errorf("%v; nothing restored. Restore it under a page name with --as <page name>", err)
	}
	for _, rel := range []string{file, from} {
		if err := within(dir, rel); err != nil {
			return "", err
		}
	}
	src := filepath.Join(dir, filepath.FromSlash(file))
	if _, err := os.Lstat(src); err != nil {
		return "", err
	}
	dst := filepath.Join(dir, filepath.FromSlash(from))
	if _, err := os.Lstat(dst); err == nil {
		return "", fmt.Errorf("%s exists; nothing restored. Restore it under another page name with --as <page name>", from)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	if err := os.Link(src, dst); err != nil { // never over a file made since the check
		return "", err
	}
	return from, os.Remove(src)
}
