package main

import (
	"hash/maphash"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"grove/core"
)

// pageState is one page of the graph as Grove holds it: every page is
// parsed at launch and kept, so links, references and search never read
// the disk. A page named by a link but never written has no file: its
// rel is where its file will go, written only when something is.
type pageState struct {
	listedMod time.Time // the file's time All pages last read from its store (kept while a write holds it)
	name      string
	rel       string // relative to the graph: pages/x.md, journals/y.md
	doc       *core.Document
	st        *store // the file, once the page is shown or edited
	exists    bool   // its file is on disk
	gone      bool   // its file was deleted (in Grove or on disk) while Grove was open
	stamp     stamp  // the file's stamp as read at launch, before st

	openErr error // a save failed before a writer could be opened
	dirty   bool  // changed since the last save
	changed bool  // changed since the last frame: restarts the save delay
	saveAt  time.Time
	saveBy  time.Time // the save timer's deadline, on the wall clock

	// What the index holds for the page, as of its last save: the names
	// it refers to (lower case) and its blocks' ids.
	refs      []string
	ids       []string
	supertags map[string]string // lower name -> authored spelling
	tagBlocks map[string]int    // lower name -> how many of its blocks (and its header) have it
	template  bool              // it has a definition block, as last indexed
	// The supertag names in each text with a # an index walk read: the
	// next one tokenizes only text it has not seen (walkTags).
	tags    map[string]*textTags
	tagWalk uint32
	// indexed is the graph's gen as of the page's last reindex: a reader
	// that memoizes per page reads it again only when this moves.
	indexed int
}

type textTags struct {
	names []string
	walk  uint32 // the last walk that read the text
}

// walkTags visits the page's supertag names as walkTagged does, reading
// a text's from an earlier walk when it had it. Texts no longer on the
// page are dropped once they outnumber the ones that are, so p.tags
// never grows past twice the page.
func (p *pageState) walkTags(visit func(*core.Block, string)) {
	if p.tags == nil {
		p.tags = map[string]*textTags{}
	}
	p.tagWalk++
	live := 0
	names := func(s string, visit func(string)) {
		if !strings.ContainsRune(s, '#') {
			return
		}
		t := p.tags[s]
		if t == nil {
			t = &textTags{}
			supertagNames(s, func(name string) { t.names = append(t.names, name) })
			p.tags[s] = t
		}
		if t.walk != p.tagWalk {
			t.walk = p.tagWalk
			live++
		}
		for _, name := range t.names {
			visit(name)
		}
	}
	walkTaggedWith(p.doc.Blocks, names, visit)
	if len(p.tags) > 2*live+64 {
		for s, t := range p.tags {
			if t.walk != p.tagWalk {
				delete(p.tags, s)
			}
		}
	}
}

func (p *pageState) journal() bool { return strings.HasPrefix(p.rel, "journals/") }

// date is a journal's day, "2006-01-02"; "" for other pages.
func (p *pageState) date() string {
	if !p.journal() {
		return ""
	}
	t, err := time.Parse("2006_01_02.md", strings.TrimPrefix(p.rel, "journals/"))
	if err != nil {
		return ""
	}
	return t.Format("2006-01-02")
}

// graph is every page, and the index the views ask: pages by name (no
// case), which pages refer to a name, and which page holds a block id.
// The index is kept per page and updated when a page is saved or read,
// so typing never waits on it.
type graph struct {
	templates map[*pageState]bool // pages with a tag definition
	clashes   [][2]string         // two files read as one page's name at load: the first is hidden
	dir       string
	byName    map[string]*pageState
	linked    map[string]map[*pageState]int    // lower name -> pages referring to it, with counts
	blocks    map[string]*pageState            // block id -> page
	supertags map[string]map[*pageState]string // lower name -> authored spelling per page
	tagBlocks map[string]int                   // lower name -> blocks (and pages) that have it: the sidebar's counts
	tagsGen   int                              // bumped when a page's tags (or its having a definition) change: the sidebar's tags
	spelling  map[string]string                // lower name -> the least of its spellings: supertagName's, kept until reindex changes it
	gen       int                              // bumped whenever the index changes
	filesGen  int                              // bumped whenever a page gets or loses its file
	dateFmt   string                           // journal titles' format: grove/config.json's
	legacy    map[string]*pageState            // a file's name as Grove 0.16 read it (core.LegacyName), lowercased
}

// addLegacy notes p's file under the name Grove 0.16 gave it, when that
// differs (a literal %): find falls back to it.
func (g *graph) addLegacy(p *pageState) {
	file, ok := strings.CutPrefix(p.rel, "pages/")
	if !ok {
		return
	}
	if key := strings.ToLower(core.LegacyName(file)); key != strings.ToLower(p.name) {
		if g.legacy == nil {
			g.legacy = map[string]*pageState{}
		}
		g.legacy[key] = p
	}
}

// readDateFormat is the graph's journal title format (grove/config.json).
func readDateFormat(dir string) string {
	c, _ := core.ReadConfig(dir)
	return c.Format()
}

// dayName is the journal title of a "2006-01-02" date.
func (g *graph) dayName(date string) string {
	n, _ := core.FormatJournalName(date, g.dateFmt)
	return n
}

// shownDay is a "2006-01-02" date as every view but a journal's own title
// shows it: Dec 4, 2026, whatever the journal title format (that names
// pages and files, and is not changed). A date that is not one is as given.
func shownDay(date string) string {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return t.Format("Jan 2, 2006")
}

// shownName is a page's name as views show it: a journal day as shownDay
// writes it (Dec 4, 2026), whatever the graph's date format; any other
// page by its name.
func (p *pageState) shownName() string {
	if d := p.date(); d != "" {
		return shownDay(d)
	}
	return p.name
}

// shownTime is a moment as views show it: Dec 7, 2026, 15:52.
func shownTime(t time.Time) string { return t.Format("Jan 2, 2006, 15:04") }

// dayClash is a page with a file, not a journal, whose name a journal day
// would take in format: "" when there is none.
func (g *graph) dayClash(format string) string {
	was := g.dateFmt
	g.dateFmt = format
	defer func() { g.dateFmt = was }()
	for _, p := range g.byName {
		if d := p.date(); d != "" {
			if q := g.byName[strings.ToLower(g.dayName(d))]; q != nil && q != p && q.exists && q.date() == "" {
				return q.name
			}
		}
	}
	return ""
}

// setDateFormat names the journals in format. It returns each renamed
// day's old name and new (nil when the format is the one in use), and the
// pages never written whose name a day took, each with that day. A day
// whose new name is a written page's keeps its old one.
func (g *graph) setDateFormat(format string) (renamed map[string]string, displaced map[*pageState]*pageState) {
	if format == g.dateFmt {
		return nil, nil
	}
	g.dateFmt = format
	renamed, displaced = map[string]string{}, map[*pageState]*pageState{}
	var days []*pageState
	for k, p := range g.byName {
		if d := p.date(); d != "" {
			name := g.dayName(d)
			if q := g.byName[strings.ToLower(name)]; q != nil && q != p && q.date() == "" {
				if q.exists || q.unsaved() {
					continue
				}
				displaced[q] = p
			}
			delete(g.byName, k)
			if name != p.name {
				renamed[p.name], p.name = name, name
			}
			days = append(days, p)
		}
	}
	for _, p := range days {
		g.byName[strings.ToLower(p.name)] = p
	}
	g.gen++
	g.filesGen++
	return renamed, displaced
}

// readStamped reads the file at path and its stamp, from the one open
// file rather than a second lookup of the path. The stamp is taken before
// the read: a change made meanwhile is seen by the next disk check.
func readStamped(path string) ([]byte, stamp, error) {
	at := time.Now()
	f, err := os.Open(path)
	if err != nil {
		return nil, stamp{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, stamp{}, err
	}
	data := make([]byte, 0, info.Size()+1) // +1: the read that finds the end
	for {
		n, err := f.Read(data[len(data):cap(data)])
		data = data[:len(data)+n]
		if err == io.EOF {
			return data, stampRead(path, info, data, at), nil
		}
		if err != nil {
			return nil, stamp{}, err
		}
		if len(data) == cap(data) {
			data = append(data, 0)[:len(data)] // it grew while read
		}
	}
}

// loadGraph reads and parses every page under dir in parallel.
func loadGraph(dir string) *graph {
	format := readDateFormat(dir)
	files := listPages(dir, format)
	pages := make([]*pageState, len(files))
	var wg sync.WaitGroup
	next := make(chan int)
	for w := 0; w < runtime.NumCPU(); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				f := files[i]
				path := filepath.Join(dir, filepath.FromSlash(f.rel))
				data, st, err := readStamped(path)
				if err != nil {
					st = stamp{} // none if unread: opening it later reads it again
				}
				p := &pageState{name: f.name, rel: f.rel, doc: core.ParseBytes(data), exists: true, stamp: st}
				p.readIndex() // the costly part of indexing, here in parallel
				pages[i] = p
			}
		}()
	}
	for i := range files {
		next <- i
	}
	close(next)
	wg.Wait()
	g := &graph{dir: dir, dateFmt: format, byName: map[string]*pageState{}, linked: map[string]map[*pageState]int{}, blocks: map[string]*pageState{}, supertags: map[string]map[*pageState]string{}, tagBlocks: map[string]int{}}
	g.addNamesAll(pages)
	for _, p := range pages {
		if q := g.byName[strings.ToLower(p.name)]; q != nil {
			if q.journal() && p.journal() {
				// Days a partial title format names alike (listed newest
				// first): the newest is the one shown, as today's is.
				g.clashes = append(g.clashes, [2]string{p.rel, q.rel})
				g.addOwn(p, nil)
				continue
			}
			g.clashes = append(g.clashes, [2]string{q.rel, p.rel})
		}
		g.byName[strings.ToLower(p.name)] = p
		g.addLegacy(p)
		g.addOwn(p, nil)
	}
	return g
}

// addNamesAll is addNames for every page of a graph being loaded, in
// parallel: the maps keyed by a name are split among workers by the
// name's hash, each building the entries of its names from every page;
// the graph's maps then take the finished entries, one a name. Counts
// add up in any order, so the maps are as addNames, page by page, makes
// them.
func (g *graph) addNamesAll(pages []*pageState) {
	type part struct {
		linked    map[string]map[*pageState]int
		supertags map[string]map[*pageState]string
		tagBlocks map[string]int
	}
	n := runtime.NumCPU()
	seed := maphash.MakeSeed()
	parts := make([]part, n)
	var wg sync.WaitGroup
	for k := range parts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			mine := func(name string) bool { return maphash.String(seed, name)%uint64(n) == uint64(k) }
			pt := part{map[string]map[*pageState]int{}, map[string]map[*pageState]string{}, map[string]int{}}
			for _, p := range pages {
				for key, c := range p.tagBlocks {
					if mine(key) {
						pt.tagBlocks[key] += c // keys copied as the graph takes them
					}
				}
				for key, name := range p.supertags {
					if mine(key) {
						m := pt.supertags[key]
						if m == nil {
							m = make(map[*pageState]string)
							pt.supertags[strings.Clone(key)] = m
						}
						m[p] = name
					}
				}
				for _, name := range p.refs {
					if mine(name) {
						m := pt.linked[name]
						if m == nil {
							m = map[*pageState]int{}
							pt.linked[strings.Clone(name)] = m
						}
						m[p]++
					}
				}
			}
			parts[k] = pt
		}()
	}
	wg.Wait()
	for _, pt := range parts {
		maps.Copy(g.linked, pt.linked)
		maps.Copy(g.supertags, pt.supertags)
		for key, n := range pt.tagBlocks { // a part's keys were written again: copies
			g.tagBlocks[strings.Clone(key)] = n
		}
	}
}

// find returns the page named name, without regard to case, or nil.
//
// A name no page has, but a file's name as Grove 0.16 read it (a literal
// %, core.LegacyName), is that file's page: an old link, favourite or
// argument finds it, never a second file.
func (g *graph) find(name string) *pageState {
	key := strings.ToLower(strings.TrimSpace(name))
	p := g.byName[key]
	if p == nil || !p.exists && !p.dirty && p.st == nil {
		if q := g.legacy[key]; q != nil && q.exists {
			return q
		}
	}
	return p
}

// page returns the page named name, making it when there is none: an
// empty page with one empty block and no file.
func (g *graph) page(name string) *pageState {
	name = strings.TrimSpace(name)
	if p := g.find(name); p != nil {
		return p
	}
	rel := core.PageFileFor(name, g.dateFmt)
	if date, ok := core.ParseJournalName(name, g.dateFmt); ok {
		name = g.dayName(date)
	}
	doc := core.ParseBytes(nil)
	_ = core.ApplyOps(doc, []core.Op{{Op: "paste", Content: "- "}})
	p := &pageState{name: name, rel: rel, doc: doc}
	g.byName[strings.ToLower(name)] = p
	return p
}

// files lists the pages that have files, as the sidebar lists them:
// journals newest first, then pages by name.
func (g *graph) files() []*pageState {
	var journals, pages []*pageState
	for _, p := range g.byName {
		switch {
		case !p.exists:
		case p.journal():
			journals = append(journals, p)
		default:
			pages = append(pages, p)
		}
	}
	sort.Slice(journals, func(i, j int) bool { return journals[i].rel > journals[j].rel })
	sort.Slice(pages, func(i, j int) bool { return strings.ToLower(pages[i].name) < strings.ToLower(pages[j].name) })
	return append(journals, pages...)
}

// reindex brings the index up to date with p's document: the cost is the
// page's size, whatever the graph's.
func (g *graph) reindex(p *pageState) {
	before := g.unindex(p)
	p.readIndex()
	g.addIndex(p, before)
}

// unindex takes what the index holds for p out of the graph's maps, and
// returns p's supertags as they were.
func (g *graph) unindex(p *pageState) map[string]string {
	for _, name := range p.refs {
		if m := g.linked[name]; m != nil {
			if m[p]--; m[p] <= 0 {
				delete(m, p)
			}
		}
	}
	for _, id := range p.ids {
		if g.blocks[id] == p {
			delete(g.blocks, id)
		}
	}
	for name, n := range p.tagBlocks {
		if left := g.tagBlocks[name] - n; left > 0 {
			g.tagBlocks[strings.Clone(name)] = left // a write stores its key: its own copy (keyCopy)
		} else {
			delete(g.tagBlocks, name)
		}
	}
	clear(p.tagBlocks)
	before := maps.Clone(p.supertags)
	for name := range p.supertags {
		delete(g.supertags[name], p)
		delete(g.spelling, name)
		if len(g.supertags[name]) == 0 {
			delete(g.supertags, name)
		}
	}
	return before
}

// readIndex reads what the index holds for p from its document alone:
// the names it refers to, its block ids, its supertags and how many
// blocks have each. It touches nothing but p, so pages are read in
// parallel (loadGraph).
func (p *pageState) readIndex() {
	clear(p.refs) // reused: what they held must not stay past their new length
	clear(p.ids)
	p.refs, p.ids = p.refs[:0], p.ids[:0]
	clear(p.supertags)
	clear(p.tagBlocks)
	n := 0 // the page's references: p.refs is made that size, not grown by doubling, as a graph keeps every page's
	walk(p.doc.Blocks, func(b *core.Block) { n += len(b.PageRefs) })
	if cap(p.refs) < n {
		p.refs = make([]string, 0, n)
	}
	walk(p.doc.Blocks, func(b *core.Block) {
		for _, r := range b.PageRefs {
			p.refs = append(p.refs, strings.ToLower(r))
		}
		if b.ID != "" {
			p.ids = append(p.ids, b.ID)
		}
	})
	// A block's names come together: count each block once a name. The
	// names counted for the block: the first few searched in a list, a
	// map past those (a block with many tags stays linear).
	const listed = 16
	var cur *core.Block
	var counted []string
	var countedSet map[string]bool
	p.walkTags(func(b *core.Block, name string) {
		key := strings.ToLower(name)
		if p.supertags == nil {
			p.supertags = make(map[string]string)
			p.tagBlocks = make(map[string]int)
		}
		if b != cur {
			cur, counted = b, counted[:0]
			if len(countedSet) > 0 {
				countedSet = nil // a fresh one if another block needs it
			}
		}
		fresh := false
		switch {
		case len(counted) < listed:
			if fresh = !slices.Contains(counted, key); fresh {
				counted = append(counted, key)
			}
		default:
			if len(countedSet) == 0 {
				countedSet = make(map[string]bool, 2*listed)
				for _, k := range counted {
					countedSet[k] = true
				}
			}
			if fresh = !countedSet[key]; fresh {
				countedSet[key] = true
			}
		}
		if fresh {
			p.tagBlocks[key]++
		}
		if prev := p.supertags[key]; prev == "" || name < prev {
			p.supertags[key] = name
		}
	})
}

// addIndex puts what the index holds for p, as readIndex read it, into
// the graph's maps; before is p's supertags before (unindex).
func (g *graph) addIndex(p *pageState, before map[string]string) {
	g.addNames(p)
	g.addOwn(p, before)
}

// addNames puts p's entries in the graph's maps keyed by a name: its tag
// counts, its tags' spellings and the names it refers to.
//
// keyCopy: a name read from a page is a slice of the page's text, and a
// key outlives it (linked keeps its names), so every key the graph's maps
// store is its own copy. A write to an existing string key stores the
// key written, so a map written again (tagBlocks) copies on every write;
// linked and supertags are written only when a key is new.
func (g *graph) addNames(p *pageState) {
	for key, n := range p.tagBlocks {
		g.tagBlocks[strings.Clone(key)] += n // a write stores its key, new or not: its own copy
	}
	for key, name := range p.supertags {
		if g.supertags[key] == nil {
			g.supertags[strings.Clone(key)] = make(map[*pageState]string)
		}
		g.supertags[key][p] = name
		delete(g.spelling, key)
	}
	for _, name := range p.refs {
		m := g.linked[name]
		if m == nil {
			m = map[*pageState]int{}
			g.linked[strings.Clone(name)] = m
		}
		m[p]++
	}
}

// addOwn puts the rest of what the index holds for p in the graph: its
// block ids and whether it defines a tag; and moves the index's gen.
func (g *graph) addOwn(p *pageState, before map[string]string) {
	for _, id := range p.ids {
		g.blocks[id] = p
	}
	tpl := templateBlock(p) != nil
	if !tpl {
		delete(g.templates, p)
	} else {
		if g.templates == nil {
			g.templates = map[*pageState]bool{}
		}
		g.templates[p] = true
	}
	if tpl != p.template || !maps.Equal(before, p.supertags) {
		p.template = tpl
		g.tagsGen++
	}
	g.gen++
	p.indexed = g.gen
}

// block finds the block with id, and its page.
func (g *graph) block(id string) (*pageState, *core.Block) {
	p := g.blocks[id]
	if p == nil {
		return nil, nil
	}
	var found *core.Block
	walk(p.doc.Blocks, func(b *core.Block) {
		if found == nil && b.ID == id {
			found = b
		}
	})
	return p, found
}

// resolve is the first line of the block with id, for ((references)).
func (g *graph) resolve(id string) string {
	_, b := g.block(id)
	if b == nil {
		return ""
	}
	first, _, _ := strings.Cut(b.Content, "\n")
	return first
}

func walk(bs []*core.Block, fn func(*core.Block)) {
	for _, b := range bs {
		fn(b)
		walk(b.Children, fn)
	}
}
