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
	"sync/atomic"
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
	- Every shortcut is listed, and can be changed, in Settings › Shortcuts (` + "`⌘/`" + `).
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
// launchGraph is the notes folder to open at launch, made one if it is
// not one yet. A folder chosen in Settings that is gone or cannot be used
// (moved, on a disk not plugged in, refused by the system) is never made
// anew, which would look like the notes were gone: Grove opens the
// default folder instead and says why, keeping the setting, so the folder
// opens again once it is back.
func launchGraph(saved string) (dir string, made bool, notice string, err error) {
	dir, err = graphDir(saved)
	if err != nil {
		return dir, false, "", err
	}
	if saved == "" || os.Getenv("GROVE_GRAPH") != "" {
		made, err = ensureGraph(dir)
		return dir, made, "", err
	}
	st, err := os.Stat(dir)
	if err == nil && !st.IsDir() {
		err = errors.New("not a folder")
	}
	if err == nil {
		if made, err = ensureGraph(dir); err == nil {
			return dir, made, "", nil
		}
	}
	fallback, ferr := graphDir("")
	if ferr != nil {
		return dir, false, "", err
	}
	if fallback == dir { // the default folder, chosen: made anew as with no setting
		made, err = ensureGraph(dir)
		return dir, made, "", err
	}
	notice = fmt.Sprintf("Could not open the notes folder %s (%v). Opened %s instead; choose a folder in Settings.", dir, err, fallback)
	made, ferr = ensureGraph(fallback)
	return fallback, made, notice, ferr
}

// rescueGraph is the folder Grove opens when no notes folder can be made
// (Documents refused by the system, a read-only disk): one in its own
// settings folder, which the system lets it write. Grove still opens, and
// says so, rather than quitting before any window.
func rescueGraph(dir string, cause error) (string, bool, string, error) {
	cfg, err := os.UserConfigDir()
	if err != nil {
		return dir, false, "", cause
	}
	rescue := filepath.Join(cfg, "Grove", "Notes")
	made, err := ensureGraph(rescue)
	if err != nil {
		return dir, false, "", cause
	}
	return rescue, made, fmt.Sprintf("Could not use the notes folder %s (%v). Your notes are in %s for now; choose a folder in Settings.", dir, cause, rescue), nil
}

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
	if _, e := os.Stat(filepath.Join(dir, copyMarker)); e == nil {
		return false, errors.New("this folder contains an unfinished copy")
	}
	for _, sub := range []string{"pages", "journals"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return false, err
		}
	}
	if !fresh || len(listPages(dir, "")) > 0 {
		return false, nil
	}
	if err := core.WriteFileAtomic(filepath.Join(dir, "pages", gettingStartedName+".md"), []byte(gettingStarted(dir))); err != nil {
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
		listed := core.Listed(filepath.Join(dir, sub))
		for _, e := range entries {
			n := listed(e.Name())
			if e.IsDir() || !core.IsPageFile(n) || sub == "journals" && strings.HasPrefix(n, ".") { // a day's file never starts with "."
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
	return core.PageName(file)
}

// stamp identifies the version of the file last read or written.
type stamp struct {
	inode   uint64
	changed int64
	mod     time.Time
	size    int64
	sum     uint64 // of the bytes, where times are coarse (coarse.go)
}

func stampOf(path string) (stamp, error) {
	st, err := os.Stat(path)
	if err != nil {
		return stamp{}, err
	}
	return stampFile(path, st), nil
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
	exists   bool   // and whether there was a file then
	stamp    stamp  // its stamp then
	gen      uint64 // counts changes to disk and stamp: a read is stale once it moved
	want     []byte // the bytes the latest save queued
	writeErr error  // the last write's error, shown in the window
	// keep copies a version of the file someone else wrote, that a save
	// is about to replace, and says where (backup, for a page); kept is
	// what it said since takeKept.
	keep func([]byte) (string, error)
	kept []string

	queue   chan []byte
	pending sync.WaitGroup // writes queued and not done
	queued  atomic.Int32   // and their count, read without waiting
	failed  atomic.Bool    // the last write failed: the page has edits the file lacks
}

func openStore(path string) (*store, []byte, error) {
	if core.CloudPlaceholder(path) {
		return nil, nil, errors.New("download the note from iCloud Drive before opening it")
	}
	data, st, err := readStamped(path)
	exists := err == nil
	if !exists && !errors.Is(err, os.ErrNotExist) {
		return nil, nil, err
	}
	s := &store{path: path, disk: data, stamp: st, exists: exists, queue: make(chan []byte, 1)}
	go s.writer()
	return s, data, nil
}

// writerHook runs before each write: tests hold the writer there.
var writerHook func(*store)

func (s *store) writer() {
	for data := range s.queue {
		if writerHook != nil {
			writerHook(s)
		}
		s.mu.Lock()
		// Undo may have restored the on-disk version after this write
		// left the queue, before we acquired the lock.
		if bytes.Equal(data, s.want) && (!bytes.Equal(data, s.disk) || !s.exists) {
			err := s.replace(data)
			s.writeErr = err
			s.failed.Store(err != nil)
		}
		// Counted done after failed is set (settled reads this first),
		// and before mu is let go: under mu, a write is either pending
		// or on disk with its stamp (settle relies on it).
		s.queued.Add(-1)
		s.mu.Unlock()
		s.pending.Done()
	}
}

// replace writes data over the file only while it holds the bytes Grove
// last read or wrote (core.ReplaceFile: compared, then replaced). When
// it holds others, someone else wrote them: they are kept in grove/bak
// first, then the compare is against them, so a change landing while
// they are kept is kept too. A version that cannot be kept is never
// written over: the save fails, and so does every save until it is kept
// or read. Called with mu held.
func (s *store) replace(data []byte) error {
	for try := 0; try < 8; try++ {
		if core.CloudPlaceholder(s.path) {
			return errors.New("download the note from iCloud Drive before saving")
		}
		err := core.ReplaceFile(s.path, s.disk, s.exists, data)
		if err == nil {
			s.disk, s.exists = data, true
			s.stamp, _ = stampOf(s.path)
			s.gen++
			return nil
		}
		if !errors.Is(err, core.ErrChanged) {
			return err
		}
		theirs, rerr := os.ReadFile(s.path)
		switch {
		case errors.Is(rerr, os.ErrNotExist): // removed: nothing of theirs to keep
			s.disk, s.exists = nil, false
			continue
		case rerr != nil:
			return rerr
		case bytes.Equal(theirs, data):
			s.disk, s.exists = data, true
			s.stamp, _ = stampOf(s.path)
			s.gen++
			return nil
		}
		if s.keep == nil {
			return errors.New("not saved: the file changed on disk")
		}
		rel, kerr := s.keep(theirs)
		if kerr != nil {
			return fmt.Errorf("not saved: the file changed on disk and could not be backed up: %w", kerr)
		}
		s.kept = append(s.kept, rel)
		s.disk, s.exists = theirs, true
	}
	return errors.New("not saved: the file kept changing on disk")
}

// took records data as what the file holds, read and taken by the page
// (shown, or kept in grove/bak): the next save may write over it.
func (s *store) took(data []byte) {
	s.mu.Lock()
	s.disk, s.exists = data, true
	s.gen++
	s.mu.Unlock()
}

// takeKept returns the backups made since it was last called.
func (s *store) takeKept() []string {
	if !s.mu.TryLock() { // a write under way: the next disk check takes them
		return nil
	}
	defer s.mu.Unlock()
	k := s.kept
	s.kept = nil
	return k
}

// save queues data to be written, unless it is what the file holds:
// unchanged content is never written. A write still queued is replaced.
func (s *store) save(data []byte) {
	s.mu.Lock()
	s.want = data
	same := bytes.Equal(data, s.disk)
	if same { // the file holds these bytes: an earlier failed write no longer matters
		s.writeErr = nil
		s.failed.Store(false)
	}
	s.mu.Unlock()
	if same {
		select { // drop a queued write of other bytes: the file is right
		case <-s.queue:
			s.queued.Add(-1)
			s.pending.Done()
		default:
		}
		return
	}
	select {
	case <-s.queue: // replaced: its count carries over to data
	default:
		s.queued.Add(1)
		s.pending.Add(1)
	}
	s.queue <- data
}

// flush waits until every queued write is on disk.
func (s *store) flush() { s.pending.Wait() }

// writing is whether a write is queued or under way: the file may not
// be on disk yet.
func (s *store) writing() bool { return s.queued.Load() > 0 }

// close flushes and stops the writer.
func (s *store) close() {
	s.flush()
	close(s.queue)
}

// diskRead is what changedOnDisk read: the bytes, their stamp, and the
// store's generation then.
type diskRead struct {
	data  []byte
	stamp stamp
	gen   uint64
}

// changedOnDisk reports the file's new bytes when something other than
// Grove changed it since Grove last read or wrote it. It does not wait:
// while a write is under way it reports nothing, and the next check looks
// again. It decides nothing: settle does, with the store as it is then.
func (s *store) changedOnDisk() (diskRead, bool) {
	if !s.mu.TryLock() {
		return diskRead{}, false
	}
	defer s.mu.Unlock()
	st, err := stampOf(s.path)
	if err != nil || st == s.stamp {
		return diskRead{}, false
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return diskRead{}, false
	}
	if bytes.Equal(data, s.disk) {
		s.stamp = st
		return diskRead{}, false
	}
	return diskRead{data, st, s.gen}, true
}

// What settle did with a read.
const (
	settleStale = iota // the store or the file moved since: nothing taken, the next scan reads again
	settleSame         // the bytes are Grove's own (what is on disk, or what the pending save writes)
	settleKept         // the page keeps its edits; the bytes are in grove/bak (or could not be kept: err)
	settleTaken        // the bytes are the file's: the page reads them
)

// settle compares r with the disk, decides and accepts, in one step
// under mu, so a write cannot land between the decision and what it is
// about: a read the writer has overtaken (the generation moved, or the
// file's stamp is no longer the one read) is dropped. Bytes equal to the
// pending save are Grove's. mine is whether the page holds edits the
// file lacks (asked under mu, where a write is either pending or on
// disk); then the bytes are kept through keep, else taken.
func (s *store) settle(r diskRead, mine func() bool, keep func([]byte) (string, error)) (int, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, err := stampOf(s.path); err != nil || st != r.stamp || s.gen != r.gen {
		return settleStale, "", nil
	}
	if s.writing() && s.want != nil && bytes.Equal(r.data, s.want) {
		s.disk, s.exists, s.stamp = r.data, true, r.stamp // the queued write finds it there and writes nothing
		s.gen++
		return settleSame, "", nil
	}
	s.stamp = r.stamp
	if mine() {
		rel, err := keep(r.data)
		if err != nil { // not taken: the saves refuse until it is kept
			return settleKept, "", err
		}
		s.disk, s.exists = r.data, true
		s.gen++
		return settleKept, rel, nil
	}
	s.disk, s.exists = r.data, true
	s.gen++
	return settleTaken, "", nil
}

// writeFailed reports whether the last write failed. It does not wait for
// a write under way.
func (s *store) writeFailed() bool { return s.failed.Load() }

// unsaved is whether p holds edits its file lacks: not yet saved, or
// saved by a write that failed. Whatever would take the disk's version
// over p's asks this, not p.dirty alone.
//
// A write queued or under way counts: until it is on disk, bytes found
// there are someone else's, and are kept in grove/bak before Grove's are
// written over them (reload), never taken as the file's own. The queued
// count is read before the failure: the writer sets the failure first.
func (p *pageState) unsaved() bool {
	return p.dirty || p.st != nil && (p.st.writing() || p.st.writeFailed())
}

func (s *store) lastWriteError() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeErr
}

// backup keeps a copy of data, a version of the page Grove is about to
// write over, where Logseq keeps such copies (core.Backup), as the grove
// command does before it writes over a page.
func backup(graph, rel string, data []byte, now time.Time) (string, error) {
	return core.Backup(graph, rel, data, now)
}
