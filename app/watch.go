package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"grove/core"
)

// The whole graph is watched: once a second the journals and pages
// folders are listed and every file's stamp compared with what Grove last
// read or wrote, so pages added, removed or changed by another program
// show without a restart. Listing 2,000 files takes a few milliseconds;
// the window runs it off the UI thread (scanAsync) and applies the result
// on the next check. Tests scan in place.

type scanResult struct {
	issue       error
	unavailable map[string]bool
	files       []pageFile
	stamps      map[string]stamp // rel -> stamp
	config      stamp
	trash       []core.Recycled
	gone        map[string]bool // "pages" or "journals" when that whole folder could not be read
}

// scanGraph lists the graph in dir, naming journals in format. It takes
// copies, not the app: the window runs it off the UI thread.
func scanGraph(dir, format string) scanResult {
	r := scanResult{files: listPages(dir, format), stamps: map[string]stamp{}, gone: map[string]bool{}}
	for _, sub := range []string{"pages", "journals"} {
		if _, err := os.ReadDir(filepath.Join(dir, sub)); err != nil {
			r.gone[sub] = true
		}
	}
	for _, f := range r.files {
		if st, err := stampOf(filepath.Join(dir, filepath.FromSlash(f.rel))); err == nil {
			r.stamps[f.rel] = st
		}
	}
	r.config, _ = stampOf(configPath(dir))
	r.trash, _ = core.ListRecycled(dir)
	return r
}

// poll checks the graph's folders for outside changes, and tries again
// any write that failed.
func (a *app) poll(now time.Time) {
	for _, p := range a.g.byName {
		if p.openErr != nil || p.st != nil && p.st.writeFailed() {
			if a.failedPage == nil {
				a.failedPage = p
			}
			if !a.unsaved[p] {
				a.markDirty(p)
			}
		}
	}
	dir, format, shared := a.dir, a.g.dateFmt, a.prefs.Shared
	scan := func() scanResult {
		var unavailable map[string]bool
		if shared {
			unavailable = make(map[string]bool)
			if err := inspectShared(dir, unavailable); err != nil {
				return scanResult{issue: err}
			}
		}
		r := scanGraph(dir, format)
		r.unavailable = unavailable
		return r
	}
	if !a.scanAsync {
		a.applyScan(scan(), now)
		return
	}
	if a.scanning == nil {
		ch := make(chan scanResult, 1)
		a.scanning = ch
		go func() { ch <- scan() }()
		return
	}
	select {
	case r := <-a.scanning:
		a.scanning = nil
		a.applyScan(r, now)
	default:
	}
}

func (a *app) applyScan(r scanResult, now time.Time) {
	if r.issue != nil {
		a.drive.issue = "Shared folder unavailable. " + r.issue.Error()
		return
	}
	a.drive.issue = ""
	if r.gone["pages"] && !a.pagesGone && a.hasFiles("pages/") { // said once, when it goes
		a.notice = "The pages folder can't be read, so its pages are kept as they were. Put it back, or choose the folder again in Settings."
	}
	a.pagesGone = r.gone["pages"]
	if len(r.unavailable) > 0 {
		a.drive.issue = "Some files are offline. Download them in Files or Finder to refresh them."
	}
	byRel := make(map[string]*pageState, len(a.g.byName))
	for _, p := range a.g.byName {
		byRel[p.rel] = p
	}
	seen := make(map[*pageState]bool, len(r.files))
	for _, f := range r.files {
		st, ok := r.stamps[f.rel]
		if !ok || r.unavailable[f.rel] {
			continue
		}
		p := byRel[f.rel]
		if p == nil {
			p = a.g.byName[strings.ToLower(f.name)] // by its own name: never another file's legacy one
		}
		if p == nil || p.rel != f.rel {
			newerDay := p != nil && p.journal() && strings.HasPrefix(f.rel, "journals/") && f.rel > p.rel && byRel[f.rel] == nil && !p.unsaved()
			if p != nil && (p.exists || p.dirty) && !newerDay { // another file for that name: the first one stays, but for a newer day of a partial title format
				continue
			}
			a.added(f, st)
			continue
		}
		seen[p] = true
		switch {
		case p.st != nil:
			a.noteKept(p, p.st.takeKept())
			if r, changed := p.st.changedOnDisk(); changed {
				a.reloadRead(p, r, now)
			}
		case !p.exists:
			a.added(f, st)
		case st != p.stamp:
			data, err := os.ReadFile(filepath.Join(a.dir, filepath.FromSlash(p.rel)))
			if err != nil {
				continue
			}
			p.stamp = st
			a.reload(p, data, now)
		}
	}
	for _, p := range a.g.byName {
		a.syncTyped(p) // text typed this frame counts as an edit: the page is kept, to be written again
		// A whole folder gone (renamed, unmounted, not synced yet) is not
		// every page in it deleted: they stay as they are.
		folder, _, _ := strings.Cut(p.rel, "/")
		if p.exists && !seen[p] && !r.unavailable[p.rel] && !r.gone[folder] && a.settled(p) {
			path := filepath.Join(a.dir, filepath.FromSlash(p.rel))
			if _, err := os.Stat(path); !os.IsNotExist(err) || core.CloudPlaceholder(path) {
				continue // written since the scan began
			}
			if _, err := os.Lstat(path); err == nil {
				continue // a link to a disk that is away: the page is not deleted
			}
			// Gone from the screen: a step of undo, which writes back what
			// the file held. Gone unseen: older steps must not write it back.
			if a.visible(p) {
				a.stepBeforeDisk(p)
				a.undo[len(a.undo)-1].removal = true
			} else {
				a.dropUndo(p)
			}
			a.removed(p)
		}
	}
	if r.trash != nil {
		a.setTrash(r.trash)
	}
	if !r.unavailable[core.ConfigFile] && r.config != a.configStamp {
		a.configStamp = r.config
		a.loadFavorites()
		a.journalsRenamed(a.g.setDateFormat(readDateFormat(a.dir)))
	}
}

// hasFiles is whether a page Grove holds has a file under prefix.
func (a *app) hasFiles(prefix string) bool {
	for _, p := range a.g.byName {
		if p.exists && strings.HasPrefix(p.rel, prefix) {
			return true
		}
	}
	return false
}

// syncTyped syncs text typed into p's edited block and not yet synced,
// so that it counts as an edit before the disk's version is taken in.
func (a *app) syncTyped(p *pageState) {
	if a.editing != nil && p.doc != nil && a.text != a.editing.Content && p.doc.PathOf(a.editing) != nil {
		a.syncText(a.text)
	}
}

// settled is whether p's content is all on disk: no write queued or
// under way, none failed, no edit unsaved. Only such a page is let go of
// when its file is gone; any other keeps its document (and a failed write
// is tried again by poll). One observation, in an order the writer cannot
// slip between: the queued count first (the writer publishes a failure
// before it counts the write done), then the unsaved state.
func (a *app) settled(p *pageState) bool {
	if p.st != nil && p.st.writing() {
		return false // a write queued: a new page's first save, or an edit's
	}
	if settledHook != nil {
		settledHook(p)
	}
	return !p.unsaved() // reads the queued count again, then the failure
}

// settledHook runs between settled's two reads: tests let a write finish
// there.
var settledHook func(*pageState)

// added takes in a page whose file appeared.
func (a *app) added(f pageFile, st stamp) {
	data, err := os.ReadFile(filepath.Join(a.dir, filepath.FromSlash(f.rel)))
	if err != nil {
		return
	}
	p := a.g.byName[strings.ToLower(f.name)]
	if p != nil {
		a.syncTyped(p) // typed this frame: an edit, kept like one
	}
	if p != nil && p.unsaved() { // written here too: the next save keeps ours, the disk's is backed up
		return
	}
	if p == nil {
		p = &pageState{name: f.name, rel: f.rel}
		a.g.byName[strings.ToLower(f.name)] = p
	}
	// Undo steps made before this file was read would write their text
	// over it, with no backup.
	a.dropUndo(p)
	if p.rel != f.rel {
		// The page is another file from now on (a day of one title, newer
		// or older).
		a.switchedFile = p // and no editor carries across (replaceDoc)
	}
	defer a.g.addLegacy(p)
	p.name, p.rel, p.exists, p.gone, p.stamp = f.name, f.rel, true, false, st
	a.dropStore(p)
	a.replaceDoc(p, core.ParseBytes(data))
	a.g.filesGen++
}

// removed lets go of a page whose file went away. Its name stays, as any
// page linked to without a file does.
func (a *app) removed(p *pageState) {
	a.dropStore(p)
	p.exists, p.gone = false, true
	doc := core.ParseBytes(nil)
	_ = core.ApplyOps(doc, []core.Op{{Op: "paste", Content: "- "}})
	shown := a.visible(p)
	for _, e := range a.pane { // a sidebar entry of it closes, rather than offering to write it again
		if e.p == p {
			if a.paneGone == nil {
				a.paneGone = map[*pageState]bool{}
			}
			a.paneGone[p], shown = true, true
		}
	}
	a.replaceDoc(p, doc)
	a.g.filesGen++
	if shown {
		a.notice = p.name + " was removed on disk."
	}
}

// replaceDoc gives p a new document read from disk, keeping the place
// in it when p is what is being edited.
func (a *app) replaceDoc(p *pageState, doc *core.Document) {
	mine := a.editing != nil && p.doc != nil && p.doc.PathOf(a.editing) != nil // a page just found has none
	focus, caret, zoom := a.pathIn(p, a.editing), a.caret, a.pathIn(p, a.zoom)
	var was, id string
	ahead := -1
	if mine {
		was, id, ahead = a.editing.Content, property(a.editing, "id"), blocksBefore(p.doc, a.editing)
	}
	inZoom := a.zoom != nil && zoom != nil
	edited, keys, anchor := a.editing != nil, a.heldKeys(), a.anchor
	// The edited block's key in the list is kept, so its input is the same
	// one: an overlay opened from it still gives it the keys back.
	editID := a.ids[a.editing]
	if mine {
		a.selAnchor, a.selHead, a.editing = nil, nil, nil
	}
	prop := a.propEdit >= 0 && a.propPage == p && a.propBlock != nil && p.doc != nil // a property being edited on this page
	var propMark blockMark
	var propPre bool
	if prop {
		propPre = a.propBlock == p.doc.Pre()
		propMark = markOf(p.doc, a.propBlock)
		if propPre {
			propMark.prop = propsKey(a.propBlock)
		}
	}
	switched := a.switchedFile == p // the page became another file (a day of one title): no editor carries over
	a.switchedFile = nil
	a.setDoc(p, doc)
	if prop && a.propDone == 0 { // its editor follows the same block and property, unchanged on disk; else ends, saying so
		var nb *core.Block
		switch {
		case switched:
		case propPre:
			if pre := p.doc.Pre(); pre != nil && propsKey(pre) == propMark.prop {
				nb = pre
			}
		default:
			if b := propMark.in(p.doc); b != nil && b.Content == propMark.content && propsKey(b) == propMark.prop {
				nb = b // by id too, only unchanged: a value changed on disk is never written over
			}
		}
		if nb != nil && a.propEdit < len(nb.Properties) && nb.Properties[a.propEdit][0] == a.propKey {
			a.propBlock = nb
		} else {
			a.propDone = -1
			a.propLost = fmt.Sprintf("%s changed on disk while %s:: was edited, so %q was not saved.", p.name, a.propKey, strings.TrimSpace(a.propText))
		}
	}
	if switched && mine {
		mine = false
		a.stopEditing()
		a.notice = p.name + " is now another day's file, so the block being edited was closed."
	}
	if inZoom {
		a.zoom = p.doc.At(zoom)
	}
	switch {
	case mine: // the same block, or none: never another in its place
		if b := sameBlock(p.doc, focus, was, id, ahead); b != nil {
			if a.live(a.editIn) { // in the sheet it was edited in: the sidebar's stays there
				defer a.use(a.editIn)()
			}
			a.cur = p
			if editID > 0 {
				a.ids[b] = editID
			}
			a.edit(b, caret)
			a.wantAnchor = min(anchor, runeLen(b.Content)) // and what was selected
		} else {
			a.stopEditing()
		}
	case a.editing != nil: // on another page: the same block, its input given the keys again
		if editID > 0 {
			a.ids[a.editing] = editID
		}
		a.refocusEditor()
	}
	// A block left open while the palette, Find or a menu has the keys is
	// not given them, nor is the outline when it goes.
	if edited && !keys {
		if a.editing != nil {
			a.ref(a.editing).CancelFocus()
		} else {
			a.outline.CancelFocus()
		}
		a.blockKeys, a.blockAsked = false, nil
	}
	// A field's or property's editor of another page too: forget keyed every
	// row anew, and an input that loses the keys keeps what it has so far.
	// Only one that had them: a title left open while keys act elsewhere
	// is not given them.
	if e := a.supertagEdit; e != nil && e.p != p && e.keys && e.done == 0 {
		e.waiting = true
		e.ref.Focus()
	}
	if a.propEdit >= 0 && a.propPage != p && a.propHad && a.propDone == 0 {
		a.propWait = true
		a.propRef.Focus()
	}
}

// blockMark is what tells a block again in a document read anew, for an
// editor that must never land on another: its id, else its text and
// properties at its place with as many blocks before it, and no other
// block reading the same.
type blockMark struct {
	path              []int
	content, id, prop string
	ahead             int
	alike             bool // another block read the same when marked: never told again by place
	pre               bool // the page's header block: never an ordinary block, nor one the header
}

func propsKey(b *core.Block) string {
	var sb strings.Builder
	for _, kv := range b.Properties {
		sb.WriteString(kv[0] + "\x00" + kv[1] + "\x00")
	}
	return sb.String()
}

func markOf(doc *core.Document, b *core.Block) blockMark {
	m := blockMark{doc.PathOf(b), b.Content, property(b, "id"), propsKey(b), blocksBefore(doc, b), false, b.Pre}
	m.alike = m.count(doc) > 1
	return m
}

// count is how many blocks of doc read as the mark does (id, else text
// and properties).
func (m blockMark) count(doc *core.Document) int {
	n := 0
	walkDoc(doc.Blocks, func(o *core.Block) {
		if m.id != "" && property(o, "id") == m.id || m.id == "" && o.Content == m.content && propsKey(o) == m.prop {
			n++
		}
	})
	return n
}

// in is the marked block in doc, or nil when none is surely it.
func (m blockMark) in(doc *core.Document) *core.Block {
	if m.count(doc) > 1 || m.alike { // two read the same (now or when marked, id or not): which one it is can't be told
		return nil
	}
	b := sameBlock(doc, m.path, m.content, m.id, m.ahead)
	if b == nil || b.Pre != m.pre || m.id == "" && propsKey(b) != m.prop {
		return nil
	}
	return b
}

// sameBlock is the block of the new doc that is the one edited: by its
// id:: when it has one; else the block at its path, reading as it did,
// with as many blocks before it in the page as it had (so an equal
// sibling moved into its place is not it). nil when none is surely it.
func sameBlock(doc *core.Document, path []int, content, id string, ahead int) *core.Block {
	if id != "" {
		var found *core.Block
		walkDoc(doc.Blocks, func(b *core.Block) {
			if found == nil && property(b, "id") == id {
				found = b
			}
		})
		return found
	}
	b := doc.At(path)
	if b == nil || b.Content != content || blocksBefore(doc, b) != ahead {
		return nil
	}
	return b
}

// blocksBefore counts the blocks before b in the page, in reading order.
func blocksBefore(doc *core.Document, b *core.Block) int {
	n, at := 0, -1
	walkDoc(doc.Blocks, func(x *core.Block) {
		if x == b {
			at = n
		}
		n++
	})
	return at
}

func walkDoc(bs []*core.Block, visit func(*core.Block)) {
	for _, b := range bs {
		visit(b)
		walkDoc(b.Children, visit)
	}
}

// refocusEditor gives the block being edited the keys again, its caret
// and selection where they were: after setDoc let go of every block's
// ref.
func (a *app) refocusEditor() {
	a.ref(a.editing).Focus()
	a.blockAsked = a.editing
	a.wantAnchor, a.wantCaret = a.anchor, a.caret
}

// reloadRead takes in bytes a page's store read from disk, deciding in
// one step with the store (settle): a read a write has overtaken is
// dropped, the page's own pending bytes are no change, and the page
// shows what is on disk unless it holds edits the file lacks.
func (a *app) reloadRead(p *pageState, r diskRead, now time.Time) {
	what, rel, err := p.st.settle(r, func() bool { return p.unsaved() || a.typing && p.changed },
		func(data []byte) (string, error) { return backup(a.dir, p.rel, data, now) })
	switch what {
	case settleKept:
		if err != nil {
			a.notice = fmt.Sprintf("%s changed on disk while you had unsaved edits. Kept your edits, not saved: could not back up the disk version: %v", p.name, err)
		} else {
			a.notice = fmt.Sprintf("%s changed on disk while you had unsaved edits. Kept your edits; the disk version is in %s.", p.name, rel)
		}
		a.markDirty(p)
	case settleTaken:
		a.showDisk(p, r.data)
	}
}

// reload takes in a page's new bytes from disk. Unsaved edits win: the
// disk's version goes to grove/bak and a notice says where.
func (a *app) reload(p *pageState, data []byte, now time.Time) {
	if p.unsaved() || a.typing && p.changed {
		rel, err := backup(a.dir, p.rel, data, now)
		if err != nil { // not taken: the saves refuse until it is kept
			a.notice = fmt.Sprintf("%s changed on disk while you had unsaved edits. Kept your edits, not saved: could not back up the disk version: %v", p.name, err)
		} else {
			a.notice = fmt.Sprintf("%s changed on disk while you had unsaved edits. Kept your edits; the disk version is in %s.", p.name, rel)
			if p.st != nil {
				p.st.took(data)
			}
		}
		a.markDirty(p)
		return
	}
	a.showDisk(p, data)
	if p.st != nil {
		p.st.took(data)
	}
}

// showDisk replaces p's document with data, read from its file.
func (a *app) showDisk(p *pageState, data []byte) {
	shown := a.visible(p)
	if shown && p.exists {
		a.stepBeforeDisk(p)
	} else {
		// Undo steps made on the version before, or before there was a file:
		// undone now, they would put it back over what was just read, with
		// no backup and nothing on screen to say so.
		a.dropUndo(p)
	}
	p.exists, p.gone = true, false
	a.replaceDoc(p, core.ParseBytes(data))
	if shown || slices.ContainsFunc(a.pane, func(e paneEntry) bool { return e.p == p }) {
		a.notice = p.name + " changed on disk and was reloaded."
	}
}

// stepBeforeDisk makes p's document, which the disk is about to replace, a
// step of undo. The current page stays: the blocks edited or chosen are on
// it, and p may only be listed under the references.
func (a *app) stepBeforeDisk(p *pageState) {
	cur := a.cur
	a.cur = p
	a.pushUndo()
	a.cur, a.typing = cur, false
}

// dropUndo lets go of the undo and redo steps that would write p, and
// of p's part in a step of another page.
func (a *app) dropUndo(p *pageState) {
	a.undo, a.redo = dropSteps(a.undo, p), dropSteps(a.redo, p)
}

// dropSteps is steps without those of p, nor p's part in the rest.
func dropSteps(steps []snapshot, p *pageState) []snapshot {
	steps = slices.DeleteFunc(steps, func(s snapshot) bool { return s.p == p })
	for i := range steps {
		if w := steps[i].also; w != nil && w.p == p {
			steps[i].also = nil
		}
	}
	return steps
}

// noteKept says where the latest disk version a save replaced was kept.
func (a *app) noteKept(p *pageState, k []string) {
	if len(k) == 0 {
		return
	}
	// Collected for this action or disk check, so a second page's never
	// hides the first's; flushKept makes sure a later notice keeps them.
	a.keptLater = append(a.keptLater, keptBackup{p.name, k})
	a.notice = keptMessage(a.keptLater)
}

// dropStore saves and lets go of p's file. A backup its last saves made is
// still named: the watcher, which would have, no longer sees this store.
func (a *app) dropStore(p *pageState) {
	if p.st == nil {
		return
	}
	st := p.st
	p.st = nil
	st.close()
	a.noteKept(p, st.takeKept())
}

// keptBackup is where a save kept the disk versions of a page it wrote over.
type keptBackup struct {
	page  string
	paths []string
}

// keptMessage names every backup: a version kept is never left unsaid.
func keptMessage(ks []keptBackup) string {
	var pages, paths []string
	for _, k := range ks {
		pages = append(pages, k.page)
		paths = append(paths, k.paths...)
	}
	return fmt.Sprintf("%s changed on disk while you had unsaved edits. Kept your edits; the disk %s in %s.",
		andList(pages), pick(len(paths) == 1, "version is", "versions are"), andList(paths))
}

// andList is "A", "A and B" or "A, B and C".
func andList(xs []string) string {
	if len(xs) < 2 {
		return strings.Join(xs, "")
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " and " + xs[len(xs)-1]
}

// flushKept ends an action: the backups its pages kept stay named in
// whatever notice it set last (a rename's, a field rename's, a tag
// deletion's), for every caller, without each having to say them.
func (a *app) flushKept() {
	if len(a.keptLater) == 0 {
		return
	}
	if m := keptMessage(a.keptLater); !strings.Contains(a.notice, m) {
		a.notice = strings.TrimSpace(a.notice + " " + m)
	}
	a.keptLater = nil
}
