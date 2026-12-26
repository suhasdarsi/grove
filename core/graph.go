package core

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

// Page is one page of a graph: either backed by a real file (journal or
// pages/*.md) or "virtual" — named by a reference but never written.
type Page struct {
	Name    string
	Journal bool
	Date    string // "" unless Journal
	File    string // relative to the graph root; "" if HasFile is false
	HasFile bool
	Top     []*Block // the pre-block (if any) followed by the top-level blocks
}

// Graph is a loaded Logseq file graph.
type Graph struct {
	Dir     string
	Pages   []*Page
	ByLower map[string]*Page
	Format  string // journal titles' format: the folder's (ReadConfig), as the app names them
	// Clashes are names more than one file has (journal days under a
	// format without the day, month and year): lower name → its files.
	Clashes map[string][]*Page
}

// Warn says something the reader should know but that does not stop the
// work: on standard error, unless a test or the app sets it.
var Warn = func(msg string) { fmt.Fprintln(os.Stderr, "grove:", msg) }

// LoadsAs is whether the loader takes the file at rel (relative to the
// graph) as a page: any .md in pages/; in journals/, only a day's
// YYYY_MM_DD.md. format names the day.
func LoadsAs(rel, format string) error {
	sub, base, _ := strings.Cut(rel, "/")
	switch {
	case !IsPageFile(base) || strings.Contains(base, "/"):
		return fmt.Errorf("%s is not a page file Grove reads", rel)
	case sub == "journals":
		if _, _, err := journalFromFilename(base, format); err != nil {
			return fmt.Errorf("%s is not a journal file Grove reads (a day's file is named YYYY_MM_DD.md)", rel)
		}
	case sub != "pages":
		return fmt.Errorf("%s is not in pages/ or journals/", rel)
	}
	return nil
}

// Unambiguous is nil when name names at most one file; otherwise an
// error listing them (days by their dates), so nothing is done to the
// wrong one.
func (g *Graph) Unambiguous(name string) error {
	ps := g.Clashes[strings.ToLower(strings.TrimSpace(name))]
	if len(ps) < 2 {
		return nil
	}
	var each []string
	days := true
	for _, p := range ps {
		each = append(each, cmp.Or(p.Date, p.File))
		days = days && p.Journal
	}
	if !days { // two spellings of one page's file ("A B.md", "A%20B.md")
		return fmt.Errorf("%q is %d files: %s; merge them into one, or rename one, first; nothing changed", name, len(ps), strings.Join(each, ", "))
	}
	return fmt.Errorf("%q names %d pages: %s; name the one you mean by its date (YYYY-MM-DD)", name, len(ps), strings.Join(each, ", "))
}

type loadedFile struct {
	sub     string
	name    string
	journal bool
	doc     *Document
	err     error
}

// IsPageFile is whether a file named name (no folder) can hold a page: a
// .md file, but not the "._x.md" copies of metadata macOS leaves on other
// disks. A name starting with "." loads: older versions wrote ".NET" so.
func IsPageFile(name string) bool {
	return strings.HasSuffix(name, ".md") && name != ".md" && !strings.HasPrefix(name, "._")
}

// LoadGraph reads every page under dir/journals and dir/pages.
func LoadGraph(dir string) (*Graph, error) {
	var jobs []loadedFile
	for _, sub := range []string{"journals", "pages"} {
		entries, err := os.ReadDir(filepath.Join(dir, sub))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		listed := Listed(filepath.Join(dir, sub))
		for _, e := range entries {
			if e.IsDir() || !IsPageFile(e.Name()) {
				continue
			}
			jobs = append(jobs, loadedFile{sub: sub, name: listed(e.Name()), journal: sub == "journals"})
		}
	}
	sort.Slice(jobs, func(i, j int) bool {
		if jobs[i].sub != jobs[j].sub {
			return jobs[i].sub < jobs[j].sub
		}
		return jobs[i].name < jobs[j].name
	})

	workers := runtime.NumCPU()
	if workers < 1 {
		workers = 1
	}
	if workers > len(jobs) {
		workers = len(jobs)
	}
	if workers > 0 {
		idx := make(chan int)
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range idx {
					raw, err := os.ReadFile(filepath.Join(dir, jobs[i].sub, jobs[i].name))
					if err != nil {
						jobs[i].err = err
						continue
					}
					jobs[i].doc = ParseBytes(raw)
				}
			}()
		}
		for i := range jobs {
			idx <- i
		}
		close(idx)
		wg.Wait()
	}

	cfg, _ := ReadConfig(dir) // one Grove can't read: config.edn's, as the app reads it
	g := &Graph{Dir: dir, ByLower: map[string]*Page{}, Format: cfg.Format()}
	for _, j := range jobs {
		var top []*Block
		if j.err != nil {
			// One file that cannot be read (a broken link, no permission, a
			// cloud file not downloaded) is not the graph's failure: its page
			// is there, with a file and nothing read, so no other file takes
			// its name, and said.
			Warn(fmt.Sprintf("%s/%s could not be read: %v", j.sub, j.name, j.err))
		} else {
			top = j.doc.Blocks
		}

		p := &Page{File: j.sub + "/" + j.name, HasFile: true, Top: top}
		if j.journal {
			date, name, err := journalFromFilename(j.name, g.Format)
			if err != nil { // one oddly named file is not the graph's failure: left out, and said
				Warn(fmt.Sprintf("%s/%s is left out: %v (a journal's file is named YYYY_MM_DD.md)", j.sub, j.name, err))
				continue
			}
			p.Journal = true
			p.Date = date
			p.Name = name
		} else {
			p.Name = pageNameFromFilename(j.name)
		}
		g.Pages = append(g.Pages, p)
		key := strings.ToLower(p.Name)
		if q, ok := g.ByLower[key]; ok {
			if g.Clashes == nil {
				g.Clashes = map[string][]*Page{}
			}
			if len(g.Clashes[key]) == 0 {
				g.Clashes[key] = []*Page{q}
			}
			g.Clashes[key] = append(g.Clashes[key], p)
		}
		g.ByLower[key] = p
	}
	for _, ps := range g.Clashes { // said once, on every read: never one of them picked in silence
		if !ps[0].Journal {
			Warn(g.Unambiguous(ps[0].Name).Error())
		}
	}

	// A name no page has, but a file's name as Grove 0.16 read it
	// (LegacyName: a literal %), is that file's page: an old link,
	// favourite or argument finds it, never a second file.
	for _, p := range g.Pages {
		if p.Journal || !p.HasFile {
			continue
		}
		key := strings.ToLower(LegacyName(p.File[strings.LastIndexByte(p.File, '/')+1:]))
		if _, ok := g.ByLower[key]; !ok {
			g.ByLower[key] = p
		}
	}

	real := append([]*Page{}, g.Pages...)
	for _, p := range real {
		walkBlocks(p.Top, nil, func(_ []int, b *Block) {
			for _, ref := range b.PageRefs {
				key := strings.ToLower(ref)
				if _, ok := g.ByLower[key]; !ok {
					vp := &Page{Name: ref}
					g.ByLower[key] = vp
					g.Pages = append(g.Pages, vp)
				}
			}
		})
	}
	return g, nil
}

// walkBlocks visits every block of blocks in document order (the pre-block
// first, if present), passing each its path of indexes from the top.
func walkBlocks(blocks []*Block, prefix []int, visit func(path []int, b *Block)) {
	for i, b := range blocks {
		path := make([]int, len(prefix)+1)
		copy(path, prefix)
		path[len(prefix)] = i
		visit(path, b)
		walkBlocks(b.Children, path, visit)
	}
}

func countBlocks(blocks []*Block) int {
	n := len(blocks)
	for _, b := range blocks {
		n += countBlocks(b.Children)
	}
	return n
}

func refersTo(refs []string, name string) bool {
	lower := strings.ToLower(name)
	for _, r := range refs {
		if strings.ToLower(r) == lower {
			return true
		}
	}
	return false
}

// Ref is one block's hit for backlinks, unlinked, and search.
type Ref struct {
	Page    string `json:"page"`
	Path    []int  `json:"path"`
	Content string `json:"content"`
}

// Backlinks finds every block that names page as a page reference.
func (g *Graph) Backlinks(page string) []Ref {
	var out []Ref
	for _, p := range g.Pages {
		walkBlocks(p.Top, nil, func(path []int, b *Block) {
			if refersTo(b.PageRefs, page) {
				out = append(out, Ref{Page: p.Name, Path: path, Content: b.Content})
			}
		})
	}
	if out == nil {
		out = []Ref{}
	}
	return out
}

// Unlinked finds every block that names page in plain text without it being
// a page reference there.
func (g *Graph) Unlinked(page string) []Ref {
	var out []Ref
	lower := strings.ToLower(page)
	for _, p := range g.Pages {
		walkBlocks(p.Top, nil, func(path []int, b *Block) {
			if refersTo(b.PageRefs, page) {
				return
			}
			if strings.Contains(strings.ToLower(b.Content), lower) {
				out = append(out, Ref{Page: p.Name, Path: path, Content: b.Content})
			}
		})
	}
	if out == nil {
		out = []Ref{}
	}
	return out
}

// Resolve finds the block with the given id.
func (g *Graph) Resolve(id string) (*Ref, error) {
	var found *Ref
	for _, p := range g.Pages {
		if found != nil {
			break
		}
		walkBlocks(p.Top, nil, func(path []int, b *Block) {
			if found != nil || b.ID != id {
				return
			}
			found = &Ref{Page: p.Name, Path: path, Content: b.Content}
		})
	}
	if found == nil {
		return nil, fmt.Errorf("no block with id %q", id)
	}
	return found, nil
}

// SearchResult is grove search's output.
type SearchResult struct {
	Pages  []string `json:"pages"`
	Blocks []Ref    `json:"blocks"`
}

// Search finds pages whose name contains query, and blocks whose content
// contains it, case-insensitively.
func (g *Graph) Search(query string) SearchResult {
	lower := strings.ToLower(query)
	res := SearchResult{Pages: []string{}, Blocks: []Ref{}}
	for _, p := range g.Pages {
		if strings.Contains(strings.ToLower(p.Name), lower) {
			res.Pages = append(res.Pages, p.Name)
		}
	}
	for _, p := range g.Pages {
		walkBlocks(p.Top, nil, func(path []int, b *Block) {
			if strings.Contains(strings.ToLower(b.Content), lower) {
				res.Blocks = append(res.Blocks, Ref{Page: p.Name, Path: path, Content: b.Content})
			}
		})
	}
	return res
}

// Stats counts pages, blocks, and references across the whole graph.
func (g *Graph) Stats() (pages, blocks, links int) {
	pages = len(g.Pages)
	for _, p := range g.Pages {
		blocks += countBlocks(p.Top)
		walkBlocks(p.Top, nil, func(_ []int, b *Block) {
			links += len(b.PageRefs) + len(b.BlockRefs)
		})
	}
	return pages, blocks, links
}

// Rename renames a page: its file (if any) and every reference to it, across
// the whole graph, in place.
func (g *Graph) Rename(oldName, newName string) error {
	return g.RenameKeeping(oldName, newName, nil)
}

// RenameKeeping is Rename that first gives keep, when not nil, each file's
// bytes before Rename changes them (rel is the file's path before the
// rename); an error from keep stops the rename before that file changes.
//
// A rename that fails part way undoes itself (renameUndo): the error says
// whether every file is back, and which are not.
func (g *Graph) RenameKeeping(oldName, newName string, keep func(rel string, old []byte) error) error {
	if err := g.Unambiguous(oldName); err != nil {
		return err
	}
	p, ok := g.ByLower[strings.ToLower(oldName)]
	if !ok {
		return fmt.Errorf("no such page %q", oldName)
	}

	if q, ok := g.ByLower[strings.ToLower(newName)]; ok && q != p && q.HasFile {
		return fmt.Errorf("a page named %q exists already", q.Name)
	}
	if p.HasFile { // its own file unreadable stops the rename before any other file is written
		if _, err := os.ReadFile(filepath.Join(g.Dir, p.File)); err != nil {
			return err
		}
	}

	var oldAbs, newAbs, newRel string
	if p.HasFile {
		oldAbs = filepath.Join(g.Dir, p.File)
		if p.Journal {
			newRel = p.File // a journal's filename is its date, not its name
		} else {
			newRel = "pages/" + pageFilenameFromName(newName)
		}
		newAbs = filepath.Join(g.Dir, newRel)
	}

	u := &renameUndo{g: g, oldName: oldName, newName: newName, oldRel: p.File, newRel: newRel}
	var srcRaw []byte // the renamed page's bytes, once written under its new name
	for _, other := range g.Pages {
		if !other.HasFile {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(g.Dir, other.File))
		if err != nil {
			if other == p {
				return u.stop(err)
			}
			Warn(fmt.Sprintf("%s could not be read, so its links to %q were left as they are: %v", other.File, oldName, err))
			continue
		}
		rewritten := []byte(rewriteText(string(raw), oldName, newName))
		changed := !bytes.Equal(rewritten, raw)
		isRenamed := other == p
		if !changed && !isRenamed {
			continue
		}
		if keep != nil && changed {
			if err := keep(other.File, raw); err != nil {
				return u.stop(err)
			}
		}
		src := filepath.Join(g.Dir, other.File)
		if isRenamed && !sameFileName(oldAbs, newAbs) && newAbs != oldAbs {
			// The page under its new name: made only if no file is there.
			// The old file goes last, once every other file is written.
			if err := ReplaceFile(newAbs, nil, false, rewritten); err != nil {
				if err == ErrChanged {
					return u.stop(fmt.Errorf("%w: a file is there already", changedDuring(newRel)))
				}
				return u.stop(fmt.Errorf("%s: %w", newRel, err))
			}
			srcRaw, u.made = raw, rewritten
			continue
		}
		err = ReplaceFile(src, raw, true, rewritten)
		if err == nil && changed || errors.Is(err, errLeftInPlace) {
			u.files = append(u.files, renamedFile{other.File, src, raw, rewritten})
		}
		if err != nil {
			return u.stop(fileError(other.File, err))
		}
	}
	if !p.Journal { // a day keeps its name, and so its favorite
		if err := u.renameFavorite(); err != nil {
			return u.stop(err)
		}
	}
	if srcRaw != nil { // only if nothing changed it meanwhile
		if _, err := os.Stat(newAbs); err != nil { // the new file gone: the old one is the page's only file
			u.made = nil
			return u.stop(fmt.Errorf("%s was removed during the rename: %w", newRel, err))
		}
		kept := g.renamedDir()
		if kept != "" {
			pruneKept(kept, time.Now())
		}
		if err := removeIfHolds(oldAbs, srcRaw, kept); err != nil {
			if _, gone := os.Lstat(oldAbs); errors.Is(gone, fs.ErrNotExist) {
				if err == ErrChanged || errors.Is(err, fs.ErrNotExist) {
					return nil // another program took it: the rename is complete
				}
				// Its save was moved aside and could not be put back. With no
				// old page to go back to, the rename stands.
				return RenameStands{fmt.Errorf("%s %w. The page is renamed to %q all the same", p.File, err, newName)}
			}
			return u.stop(fileError(p.File, err))
		}
		dropReplaced(g.Dir, p.File)
	}
	if p.HasFile && sameFileName(oldAbs, newAbs) {
		// Only the case changes: on a disk that ignores case both names are
		// one file, so it is renamed, never written anew and the old removed.
		if err := renameCase(oldAbs, newAbs); err != nil {
			return u.stop(err)
		}
	}
	return nil
}

// RenameStands is what went wrong in a rename that went through all the
// same: the page has its new name.
type RenameStands struct{ Err error }

func (s RenameStands) Error() string { return s.Err.Error() }
func (s RenameStands) Unwrap() error { return s.Err }

// renameCase renames a file whose name changes only in case; tests have it
// fail.
var renameCase = os.Rename

// sameFileName reports whether two paths differ only in case.
func sameFileName(a, b string) bool {
	return a != b && strings.EqualFold(a, b)
}

// RenamedDir holds a renamed page's old file, relative to the graph root.
// It is not a numbered folder, so Trash does not list what is in it.
const RenamedDir = RecycleDir + "/renamed"

// keepFor is how long a rename's kept copies stay; keptStamp dates them
// in their names, since a moved file keeps its old modification time.
const (
	keepFor   = 7 * 24 * time.Hour
	keptStamp = "20060102T150405"
)

var keptPattern = regexp.MustCompile(`\.(\d{8}T\d{6})\.\d+\.md$`)

// pruneKept removes kept copies older than keepFor. Files not named by
// keepAside as routine copies are left alone.
func pruneKept(keep string, now time.Time) {
	entries, err := os.ReadDir(keep)
	if err != nil {
		return
	}
	listed := Listed(keep)
	for _, e := range entries {
		m := keptPattern.FindStringSubmatch(e.Name())
		if m == nil || e.IsDir() {
			continue
		}
		if t, err := time.Parse(keptStamp, m[1]); err == nil && now.Sub(t) > keepFor {
			os.Remove(filepath.Join(keep, listed(e.Name())))
		}
	}
}

// keepAside moves src into keep under a reserved name after page's, cut
// short so a long page name still fits the file-name limit. A routine
// copy is dated, for pruneKept; another program's version is not.
func keepAside(src, page, keep string, routine bool) (string, error) {
	if err := os.MkdirAll(keep, 0o755); err != nil {
		return "", err
	}
	base := strings.TrimSuffix(filepath.Base(page), ".md")
	if len(base) > 100 {
		cut := 100
		for cut > 0 && !utf8.RuneStart(base[cut]) {
			cut--
		}
		base = base[:cut]
	}
	pattern := base + ".rescued.*.md"
	if routine {
		pattern = base + "." + time.Now().UTC().Format(keptStamp) + ".*.md"
	}
	f, err := os.CreateTemp(keep, pattern)
	if err != nil {
		return "", err
	}
	kept := f.Name()
	f.Close()
	if err := os.Rename(src, kept); err != nil {
		os.Remove(kept)
		return "", err
	}
	return kept, nil
}

// setAside is ErrChanged for a changed file that was moved away and could
// not be put back: it names where the other program's version is.
type setAside string

func (kept setAside) Error() string {
	return "changed on disk and could not be put back; their version is in " + string(kept)
}
func (setAside) Is(target error) bool { return target == ErrChanged }

// publishBack puts a changed file back; tests have the disk refuse it.
var publishBack = renameNew

// removeIfHolds takes path away only if it still holds want, moving it
// in one step into keep rather than deleting it: an editor writing
// through a file it already has open cannot be seen by any check, and
// its write then lands in the kept file, not nowhere. A file that
// changed is put back, never over one made there since. A symbolic link
// is checked through and removed itself: the file it points to stays.
func removeIfHolds(path string, want []byte, keep string) error {
	if st, err := os.Lstat(path); err != nil {
		return err
	} else if st.Mode()&os.ModeSymlink != 0 {
		if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, want) {
			return ErrChanged
		}
		return os.Remove(path)
	}
	kept := ""
	var err error
	if keep != "" {
		kept, err = keepAside(path, path, keep, true)
	}
	if keep == "" || errors.Is(err, syscall.EXDEV) {
		// Nowhere on this disk to keep it (a folder on another volume):
		// check, then remove, as before.
		if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, want) {
			return ErrChanged
		}
		return os.Remove(path)
	}
	if err != nil {
		return err
	}
	if got, err := os.ReadFile(kept); err == nil && bytes.Equal(got, want) {
		return nil
	}
	if err := publishBack(kept, path); err != nil { // exclusive: never over a file made there since
		if again, kerr := keepAside(kept, path, keep, false); kerr == nil {
			kept = again
		}
		return setAside(kept)
	}
	return ErrChanged
}
