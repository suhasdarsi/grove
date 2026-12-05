package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
