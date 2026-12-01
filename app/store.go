package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"grove/core"
)

// The graph folder: GROVE_GRAPH, else the one chosen in Settings, else
// ~/Documents/Grove. A folder with no
// pages yet gets pages/, journals/ and the Getting started page.
func graphDir(saved string) (string, error) {
	if d := os.Getenv("GROVE_GRAPH"); d != "" {
		return d, nil
	}
	if saved != "" {
		return saved, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Documents", "Grove"), nil
}

// gettingStartedPage is the page a new graph starts with (DESIGN.md
// 0.11): an ordinary page of blocks, headings and tasks, ticked off by
// doing them. %s is the graph folder.
const gettingStartedPage = `- Grove is an outliner. Every line is a block, and blocks nest under each other.
	- Your pages are plain Markdown files in ` + "`%s`" + `. Open them in any editor and sync them with any service. You can change the folder in Settings.
- ## Try it
	- TODO Click at the end of this line and press ` + "`Enter`" + ` to make a new block
	- TODO Press ` + "`Tab`" + ` to nest the new block under this one, and ` + "`⇧Tab`" + ` to bring it back out
	- TODO Type [[My first page]], then press ` + "`⌘O`" + ` to open it
	- TODO Type ` + "`/`" + ` on an empty block and pick TODO
	- TODO Press ` + "`⌘K`" + ` and search for "first"
	- TODO Click the box beside any task to tick it off. Try it on this one.
- ## Link your thinking
	- Type ` + "`[[`" + ` to link a page, or ` + "`#`" + ` for a supertag, like [[My first page]] #ideas
	- A linked page is made for you if it doesn't exist yet.
	- Every page lists the blocks that link to it at the bottom.
- ## Start with today
	- Grove opens on today's journal page. Jot things there and link them out.
	- ` + "`g p`" + ` and ` + "`g n`" + ` go to the day before and the day after.
- ## Good to know
	- Click a bullet to zoom into it; ` + "`⌥⌘,`" + ` goes back out.
	- ` + "`⌘↑`" + ` and ` + "`⌘↓`" + ` fold and unfold a block.
	- ` + "`⌘Enter`" + ` cycles a block through TODO, DOING and DONE.
	- Every shortcut is listed in the ··· menu under Keyboard shortcuts.
	- Delete this page when you're done.
`

// gettingStarted is the starter page's text for the graph folder dir,
// written as the user sees it: their home folder as ~.
func gettingStarted(dir string) string {
	shown := dir
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if rest, ok := strings.CutPrefix(dir, home+string(filepath.Separator)); ok {
			shown = "~/" + filepath.ToSlash(rest)
		}
	}
	return fmt.Sprintf(gettingStartedPage, shown)
}

// gettingStartedName is the starter page's name.
const gettingStartedName = "Getting started"

// ensureGraph makes dir a graph folder if it is not one yet: it creates
// pages/ and journals/ and, when it makes pages/ and there is no page at
// all, pages/Getting started.md, reporting whether it wrote it (the
// launch that did opens on it). A user's page is never overwritten, and
// a graph whose pages/ is already there never gets the page again, even
// once the user has deleted it.
func ensureGraph(dir string) (made bool, err error) {
	_, err = os.Stat(filepath.Join(dir, "pages"))
	fresh := os.IsNotExist(err)
	for _, sub := range []string{"pages", "journals"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return false, err
		}
	}
	if !fresh || len(listPages(dir, "")) > 0 {
		return false, nil
	}
	if err := writeAtomic(filepath.Join(dir, "pages", gettingStartedName+".md"), []byte(gettingStarted(dir))); err != nil {
		return false, err
	}
	return true, nil
}

// showGettingStarted opens the starter page in place of the journal, on
// the launch that wrote it: an empty journal gives no hint it exists.
func (a *app) showGettingStarted() {
	if p := a.g.page(gettingStartedName); p.exists {
		a.show(place{p: p})
	}
}

// pageFile is one page of the sidebar's list.
type pageFile struct {
	name string // as shown: the file name without .md, journals as dated
	rel  string // relative to the graph folder: pages/x.md, journals/y.md
}

// listPages lists the graph's pages, journals (newest first) before pages
// (by name).
func listPages(dir, format string) []pageFile {
	var journals, pages []pageFile
	for _, sub := range []string{"journals", "pages"} {
		entries, _ := os.ReadDir(filepath.Join(dir, sub))
		for _, e := range entries {
			n := e.Name()
			if e.IsDir() || !strings.HasSuffix(n, ".md") || strings.HasPrefix(n, ".") {
				continue
			}
			p := pageFile{name: displayName(sub, n, format), rel: sub + "/" + n}
			if sub == "journals" {
				journals = append(journals, p)
			} else {
				pages = append(pages, p)
			}
		}
	}
	sort.Slice(journals, func(i, j int) bool { return journals[i].rel > journals[j].rel })
	sort.Slice(pages, func(i, j int) bool { return strings.ToLower(pages[i].name) < strings.ToLower(pages[j].name) })
	return append(journals, pages...)
}

// displayName is a page's name from its file name, as Logseq's default
// :file/name-format :triple-lowbar writes it: "___" stands for "/", and
// %XX escapes are decoded. Journals are named by their date.
func displayName(sub, file, format string) string {
	base := strings.TrimSuffix(file, ".md")
	if sub == "journals" {
		if t, err := time.Parse("2006_01_02", base); err == nil {
			name, _ := core.FormatJournalName(t.Format("2006-01-02"), format)
			return name
		}
		return base
	}
	base = strings.ReplaceAll(base, "___", "/")
	var sb strings.Builder
	for i := 0; i < len(base); i++ {
		if base[i] == '%' && i+2 < len(base) {
			var b byte
			if _, err := fmt.Sscanf(base[i+1:i+3], "%02X", &b); err == nil {
				sb.WriteByte(b)
				i += 2
				continue
			}
		}
		sb.WriteByte(base[i])
	}
	return sb.String()
}

// writeAtomic writes data to a temporary file beside path, then renames it
// over path, so a crash leaves either the old file or the new one, never
// half of one.
func writeAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		if st, serr := os.Stat(path); serr == nil {
			_ = os.Chmod(tmp, st.Mode().Perm()) // keep the file's permissions
		} else {
			_ = os.Chmod(tmp, 0o644)
		}
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// stamp is what the disk check compares: a file's modification time and
// size, as last read or written.
type stamp struct {
	mod  time.Time
	size int64
}

func stampOf(path string) (stamp, error) {
	st, err := os.Stat(path)
	if err != nil {
		return stamp{}, err
	}
	return stamp{st.ModTime(), st.Size()}, nil
}

// store is the open page's file. Saving never blocks typing: the outline
// is serialized on the UI thread (a few hundred microseconds for thousands
// of blocks) and written by one writer goroutine, the latest bytes winning
// when it is behind. mu guards the fields the writer and the disk check
// share.
type store struct {
	path string // absolute

	mu       sync.Mutex
	disk     []byte // the file's bytes as last read or written by us
	stamp    stamp  // its stamp then
	writeErr error  // the last write's error, shown in the window
	// keep copies a version of the file someone else wrote, that a save
	// is about to replace, and says where (backup, for a page); kept is
	// what it said since takeKept.
	keep func([]byte) (string, error)
	kept []string

	queue   chan []byte
	pending sync.WaitGroup // writes queued and not done
}

func openStore(path string) (*store, []byte, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		data, err = nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	s := &store{path: path, disk: data, queue: make(chan []byte, 1)}
	s.stamp, _ = stampOf(path)
	go s.writer()
	return s, data, nil
}

func (s *store) writer() {
	for data := range s.queue {
		s.mu.Lock()
		if !bytes.Equal(data, s.disk) {
			err := s.keepTheirs(data)
			if err == nil {
				err = writeAtomic(s.path, data)
			}
			s.writeErr = err
			if err == nil {
				s.disk = data
				s.stamp, _ = stampOf(s.path)
			}
		}
		s.mu.Unlock()
		s.pending.Done()
	}
}

// keepTheirs backs up what the file holds when someone else changed it
// since we read or wrote it, and it is about to be written over: a change
// made between two disk checks is never lost. A failed backup stops the
// write. Called with mu held.
func (s *store) keepTheirs(data []byte) error {
	st, err := stampOf(s.path)
	if err != nil || st == s.stamp || s.keep == nil {
		return nil
	}
	theirs, err := os.ReadFile(s.path)
	if err != nil || bytes.Equal(theirs, s.disk) || bytes.Equal(theirs, data) {
		return nil
	}
	rel, err := s.keep(theirs)
	if err != nil {
		return fmt.Errorf("not saved: the file changed on disk and could not be backed up: %w", err)
	}
	s.kept = append(s.kept, rel)
	return nil
}

// takeKept returns the backups made since it was last called.
func (s *store) takeKept() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := s.kept
	s.kept = nil
	return k
}

// save queues data to be written, unless it is what the file holds:
// unchanged content is never written. A write still queued is replaced.
func (s *store) save(data []byte) {
	s.mu.Lock()
	same := bytes.Equal(data, s.disk)
	s.mu.Unlock()
	if same {
		select { // drop a queued write of other bytes: the file is right
		case <-s.queue:
			s.pending.Done()
		default:
		}
		return
	}
	select {
	case <-s.queue: // replaced: its count carries over to data
	default:
		s.pending.Add(1)
	}
	s.queue <- data
}

// flush waits until every queued write is on disk.
func (s *store) flush() { s.pending.Wait() }

// close flushes and stops the writer.
func (s *store) close() {
	s.flush()
	close(s.queue)
}

// changedOnDisk reports the file's new bytes when something other than
// Grove changed it since Grove last read or wrote it. It does not wait:
// while a write is under way it reports nothing, and the next check looks
// again.
func (s *store) changedOnDisk() ([]byte, bool) {
	if !s.mu.TryLock() {
		return nil, false
	}
	defer s.mu.Unlock()
	st, err := stampOf(s.path)
	if err != nil || st == s.stamp {
		return nil, false
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return nil, false
	}
	s.stamp = st
	if bytes.Equal(data, s.disk) {
		return nil, false
	}
	s.disk = data
	return data, true
}

func (s *store) lastWriteError() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeErr
}

// backup keeps a copy of data, a version of the page Grove is about to
// write over, where Logseq keeps such copies: logseq/bak/<page path>/<time>.md.
func backup(graph, rel string, data []byte, now time.Time) (string, error) {
	dir := filepath.Join(graph, "logseq", "bak", strings.TrimSuffix(rel, ".md"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := now.Format("2006-01-02T15_04_05.000") + ".md"
	if err := writeAtomic(filepath.Join(dir, name), data); err != nil {
		return "", err
	}
	return filepath.ToSlash(filepath.Join("logseq", "bak", strings.TrimSuffix(rel, ".md"), name)), nil
}
