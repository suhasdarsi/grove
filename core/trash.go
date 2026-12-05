package core

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// RecycleDir is where Trash moves a deleted page's file, relative to the
// graph root: grove/.recycle.
const RecycleDir = HomeDir + "/.recycle"

// Trash deletes a page: its file moves to grove/.recycle, named after
// its path with "/" as "_" (pages/x.md is pages_x.md), with ".1", ".2"…
// before ".md" when that name is taken. References to the page are left
// as they are: the page lives on as a page linked to without a file. It
// returns where the file went, relative to the root. A page without a
// file is an error.
func (g *Graph) Trash(name string) (string, error) {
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
	base := strings.TrimSuffix(strings.ReplaceAll(p.File, "/", "_"), ".md")
	rel := RecycleDir + "/" + base + ".md"
	for i := 1; ; i++ {
		if _, err := os.Lstat(filepath.Join(g.Dir, filepath.FromSlash(rel))); os.IsNotExist(err) {
			break
		} else if err != nil {
			return "", err
		}
		rel = fmt.Sprintf("%s/%s.%d.md", RecycleDir, base, i)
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

// ListRecycled lists grove/.recycle, newest first.
func ListRecycled(dir string) ([]Recycled, error) {
	entries, err := os.ReadDir(filepath.Join(dir, filepath.FromSlash(RecycleDir)))
	if os.IsNotExist(err) {
		return []Recycled{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Recycled{}
	for _, e := range entries {
		from, ok := recycledFrom(e.Name())
		if e.IsDir() || !ok {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, Recycled{File: RecycleDir + "/" + e.Name(), From: from, Moved: info.ModTime()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Moved.After(out[j].Moved) })
	return out, nil
}

var recycledCount = regexp.MustCompile(`\.[0-9]+\.md$`)

// recycledFrom is the file a recycled one was, from its name as Trash
// made it: pages_x.md was pages/x.md (and pages_x.1.md too).
func recycledFrom(name string) (string, bool) {
	name = recycledCount.ReplaceAllString(name, ".md")
	for _, sub := range []string{"pages", "journals"} {
		if rest, ok := strings.CutPrefix(name, sub+"_"); ok && strings.HasSuffix(rest, ".md") && rest != ".md" {
			return sub + "/" + rest, true
		}
	}
	return "", false
}

// Restore moves a recycled file (as ListRecycled names it) back to the
// file it was. A file there now is never overwritten: it is refused.
func Restore(dir, file string) (string, error) {
	file = filepath.ToSlash(file)
	if !strings.HasPrefix(file, RecycleDir+"/") {
		file = RecycleDir + "/" + file
	}
	from, ok := recycledFrom(strings.TrimPrefix(file, RecycleDir+"/"))
	if !ok || strings.Contains(strings.TrimPrefix(file, RecycleDir+"/"), "/") {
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
