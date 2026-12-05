package core

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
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
	return rel, nil
}

// Recycled is a page file in grove/.recycle: where it is, the file it
// was (and goes back to), and when it was moved there.
type Recycled struct {
	File  string    `json:"file"`
	From  string    `json:"from"`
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
	add := func(rel string, e os.DirEntry) {
		info, err := e.Info()
		if err != nil {
			return
		}
		if from, ok := restoreTo(dir, rel); ok {
			out = append(out, Recycled{File: RecycleDir + "/" + rel, From: from, Moved: info.ModTime()})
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
	sort.Slice(out, func(i, j int) bool { return out[i].Moved.After(out[j].Moved) })
	return out, nil
}

// recycledFrom is the file a recycled one was, from its name: pages_x.md
// was pages/x.md, as is 2/pages_x.md. Grove before 0.16 put a second
// deletion beside the first as pages_x.1.md: legacy is that name without
// its count, for a name that has one.
func recycledFrom(rel string) (exact, legacy string, ok bool) {
	name := rel
	if d, n, sub := strings.Cut(rel, "/"); sub {
		if _, err := strconv.Atoi(d); err != nil || strings.Contains(n, "/") {
			return "", "", false
		}
		name = n
	}
	from := func(name string) string {
		for _, sub := range []string{"pages", "journals"} {
			if rest, ok := strings.CutPrefix(name, sub+"_"); ok && strings.HasSuffix(rest, ".md") && rest != ".md" {
				return sub + "/" + rest
			}
		}
		return ""
	}
	exact = from(name)
	if name == rel && recycledCount.MatchString(name) {
		legacy = from(recycledCount.ReplaceAllString(name, ".md"))
	}
	return exact, legacy, exact != ""
}

// restoreTo is where a recycled file goes back to: the file its name
// says; for an older count-named one whose exact name is taken, the name
// without its count, if that is free.
func restoreTo(dir, rel string) (string, bool) {
	exact, legacy, ok := recycledFrom(rel)
	if !ok {
		return "", false
	}
	if legacy != "" {
		if _, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(exact))); err == nil {
			if _, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(legacy))); os.IsNotExist(err) {
				return legacy, true
			}
		}
	}
	return exact, true
}

var recycledCount = regexp.MustCompile(`\.[0-9]+\.md$`)

// Restore moves a recycled file (as ListRecycled names it) back to the
// file it was. A file there now is never overwritten: it is refused.
func Restore(dir, file string) (string, error) {
	file = filepath.ToSlash(file)
	if !strings.HasPrefix(file, RecycleDir+"/") {
		file = RecycleDir + "/" + file
	}
	from, ok := restoreTo(dir, strings.TrimPrefix(file, RecycleDir+"/"))
	if !ok {
		return "", fmt.Errorf("%s is not a recycled page", file)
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
		return "", fmt.Errorf("%s exists; rename or delete it first, then restore", from)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	if err := os.Link(src, dst); err != nil { // never over a file made since the check
		return "", err
	}
	return from, os.Remove(src)
}
