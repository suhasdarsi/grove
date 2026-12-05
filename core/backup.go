package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// BackupDir is where a page's earlier versions are kept, relative to the
// graph root: grove/bak/<page path>/<time>.md.
const BackupDir = HomeDir + "/bak"

// Backup keeps data, a version of the page at rel that is about to be
// written over, in grove/bak/<rel without .md>/<time>.md, and returns
// that path relative to the graph. A second backup in the same
// millisecond gets ".1", ".2"… before ".md". Nothing is pruned: the copies
// stay until the user removes them.
func Backup(graph, rel string, data []byte, now time.Time) (string, error) {
	sub := BackupDir + "/" + strings.TrimSuffix(filepath.ToSlash(rel), ".md")
	if err := within(graph, sub); err != nil { // a grove/ linked out of the graph is not followed
		return "", err
	}
	dir := filepath.Join(graph, filepath.FromSlash(sub))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	stem := now.Format("2006-01-02T15_04_05.000")
	name := stem + ".md"
	for i := 1; ; i++ {
		if _, err := os.Lstat(filepath.Join(dir, name)); os.IsNotExist(err) {
			break
		} else if err != nil {
			return "", err
		}
		name = fmt.Sprintf("%s.%d.md", stem, i)
	}
	if err := WriteFileAtomic(filepath.Join(dir, name), data); err != nil {
		return "", err
	}
	return sub + "/" + name, nil
}
