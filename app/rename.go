package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// renamePage renames p to name with core's rename, which renames the
// file and rewrites every link to it on disk; Grove then reads back the
// files that changed. A journal keeps its date, and a name another page
// has is refused (Logseq would offer to merge the two). The rename is
// one step of undo: undo has nothing older, as every page it touched is
// read anew, and the step renames the page back.
func (a *app) renamePage(p *pageState, name string) bool {
	name = strings.Join(strings.Fields(name), " ")
	old := p.name
	if name == old || name == "" {
		return false
	}
	stale := a.g.find(name) // a page by that name with no file: linked to, or opened from a link
	if q := stale; q != nil && q != p && (q.exists || q.dirty || len(q.doc.Blocks) > 1 || len(q.doc.Blocks) == 1 && q.doc.Blocks[0].Content != "") {
		a.notice = fmt.Sprintf("A page named %q exists already: %q keeps its name.", q.name, old)
		return false
	}
	switch _, isDay := core.ParseJournalName(name, a.g.dateFmt); {
	case p.journal():
		a.notice = "A journal page is named by its date and cannot be renamed."
		return false
	case isDay:
		a.notice = fmt.Sprintf("%q is a journal day's name.", name)
		return false
	case strings.Contains(name, "[[") || strings.Contains(name, "]]"):
		a.notice = "A page name cannot hold [[ or ]]."
		return false
	}

	if err := a.leaveForFiles(); err != nil { // the disk must hold everything first: core works on the files
		a.notice = "Could not rename: " + err.Error()
		return false
	}
	cg, err := core.LoadGraph(a.dir)
	if err == nil && cg.ByLower[strings.ToLower(old)] != nil {
		err = coreRename(cg, old, name)
	}
	var stands core.RenameStands // renamed, with something to tell of
	if err != nil && !errors.As(err, &stands) {
		a.readAfterFailedRename(name)
		a.notice = "Could not rename: " + err.Error()
		return false
	}

	a.dropStore(p)
	delete(a.g.byName, strings.ToLower(old))
	p.name, p.rel = name, core.PageFileFor(name, a.g.dateFmt)
	a.g.byName[strings.ToLower(name)] = p
	if stale != nil && stale != p { // Back, Forward and the sidebar go to the renamed page, never the empty one it replaced
		a.replacePage(stale, p)
	}
	pages := 0
	for _, q := range a.g.byName {
		if !q.exists {
			continue
		}
		path := filepath.Join(a.dir, filepath.FromSlash(q.rel))
		data, err := os.ReadFile(path)
		if err != nil || q != p && bytes.Equal(data, core.Serialize(q.doc)) {
			continue
		}
		a.dropStore(q)
		q.stamp, _ = stampOf(path)
		a.setDoc(q, core.ParseBytes(data))
		if q != p {
			pages++
		}
	}
	a.g.filesGen++
	a.moveTagView(old, name) // a tag's table keeps its sort and group
	a.undo, a.redo = nil, nil
	a.renamed = &[2]string{name, old}
	a.show(place{p: p})
	where := "no other page links to it"
	if pages > 0 {
		where = "its links on " + plural(pages, "page") + " follow"
	}
	a.notice = fmt.Sprintf("Renamed %q to %q: %s. %s renames it back.", old, name, where, "⌘Z")
	if stands.Err != nil {
		a.notice = stands.Error()
	}
	a.updateShortcuts(old, name)
	return true
}

// coreRename is core's page rename; tests leave it part way.
var coreRename = (*core.Graph).Rename

// readAfterFailedRename brings the open pages and the index to what a
// rename that failed left on disk. With everything undone it changes
// nothing; with a file left otherwise, undo's steps go, as they would
// write over it.
func (a *app) readAfterFailedRename(name string) {
	changed := false
	for _, q := range a.g.byName {
		if !q.exists {
			continue
		}
		path := filepath.Join(a.dir, filepath.FromSlash(q.rel))
		data, err := os.ReadFile(path)
		switch {
		case err != nil:
			changed = true // gone or unreadable: the scan below decides
		case bytes.Equal(data, core.Serialize(q.doc)):
			q.stamp, _ = stampOf(path) // rewritten and put back: not news
		default:
			a.dropStore(q)
			q.stamp, _ = stampOf(path)
			a.setDoc(q, core.ParseBytes(data))
			changed = true
		}
	}
	if q := a.g.find(name); q == nil || !q.exists { // the new page's file, kept
		_, err := os.Stat(filepath.Join(a.dir, filepath.FromSlash(core.PageFileFor(name, a.g.dateFmt))))
		changed = changed || err == nil
	}
	if changed {
		a.undo, a.redo, a.renamed = nil, nil, nil
		a.g.filesGen++
	}
	a.applyScan(scanGraph(a.dir, a.g.dateFmt), a.clock()) // files made or removed, and favorites
}

// undoRename is undo's step past the edits since a rename: the page is
// renamed back.
func (a *app) undoRename() bool {
	r := a.renamed
	if r == nil {
		return false
	}
	p := a.g.find(r[0])
	if p == nil {
		a.renamed = nil
		return false
	}
	if !a.renamePage(p, r[1]) { // with nothing changed, it can be tried again
		return false
	}
	a.renamed = nil
	a.notice = fmt.Sprintf("Renamed %q back to %q.", r[0], r[1])
	return true
}

// title is the page's title (DESIGN.md section 4); clicking it edits the
// name: Enter or leaving it renames the page, Escape keeps the name.
func (a *app) title(c *ui.Context) {
	th := a.th
	if !a.titleEdit || a.titleIn != a.sheet {
		t := tsTitle.on(ui.Text(c.Key("title"), a.shown.name)).TextColor(th.text)
		t.Cursor(ui.CursorText)
		if t.Clicked() {
			a.startRename()
		}
		return
	}
	in := ui.TextInputBase(c.Key("title edit"), &a.titleText).Bind(&a.titleRef).Label("title").
		Font(faceName(tsTitle.face)).FontSize(tsTitle.size).LineHeight(tsTitle.lh()).FontWeight(tsTitle.weight).LetterSpacing(tsTitle.track * tsTitle.size).
		TextColor(th.text).CaretColor(th.accent).SelectionColor(th.textSel).FocusRingColor(th.accent).
		OnTextKey(func(k ui.TextKey) bool {
			switch {
			case k.Key == ui.KeyEnter && k.Mods == 0:
				a.titleText = k.Text()
				a.titleDone = 1
			case k.Key == ui.KeyEscape && k.Mods == 0:
				a.titleDone = -1
			default:
				return false
			}
			return true
		})
	switch {
	case a.titleDone != 0:
	case in.Focused():
		a.titleHad = true
	case a.titleHad: // left: the name as it stands is the name
		a.titleDone = 1
	}
	if a.titleDone != 0 {
		c.Invalidate()
	}
}

// startRename puts the shown page's title in an input, as clicking it
// does; a zoomed block gives way to the page's title.
func (a *app) startRename() {
	if a.editing != nil {
		a.stopEditing()
	}
	if a.zoom != nil {
		a.zoom = nil
		a.version++
	}
	a.selAnchor, a.selHead = nil, nil
	a.titleEdit, a.titleText, a.titleHad, a.titleIn = true, a.shown.name, false, a.sheet
	a.titleRef.Focus()
}

// leaveForFiles is flushEditing, then edit mode ends: for work that
// rewrites notes on disk (delete tag, option rename, tag conversion, page
// rename). After it, nothing is being edited, so the reload re-attaches
// no editor and nothing is typed into a block the user did not click.
func (a *app) leaveForFiles() error {
	if err := a.commitEditors(); err != nil {
		return err
	}
	if err := a.flushEditing(); err != nil {
		return err
	}
	if a.editing != nil {
		a.selAnchor, a.selHead = nil, nil
		a.stopEditing()
	}
	a.typing = false
	return nil
}

// commitEditors commits every editor that holds a draft the outline
// does not have yet: a property's value, a field's (in a table,
// a page's header or a definition: supertagEdit). One its commit refuses
// (a number field holding text) stays open with its draft, and the error
// says why: the work on the files must not go ahead. The title is not
// committed (that is a rename of its own): while it is being edited, the
// work is refused.
func (a *app) commitEditors() error {
	if a.titleEdit {
		return errors.New("the page's title is being edited; press Enter or Escape first")
	}
	if a.propEdit >= 0 {
		if a.propDone == 0 { // Escape (-1) dropped its change already
			a.propDone = 1
		}
		a.propCommit()
	}
	if edit := a.supertagEdit; edit != nil {
		was := a.notice
		a.notice = "" // every refusal of a cell's value says why here
		a.finishSupertagEdit(true)
		if why := a.notice; why != "" {
			if edit.done >= 0 { // kept open, as typed
				edit.done = 0
				a.supertagEdit = edit
				edit.ref.Focus()
			}
			return errors.New(strings.TrimSuffix(strings.TrimSuffix(why, " Nothing was changed."), "."))
		}
		a.notice = was
	}
	return nil
}

// flushEditing writes what is being edited and every unsaved page to
// disk, for work on the files themselves. A page whose write failed
// stays unsaved (dirty, its save due again), and the error names it:
// work on the files must not go ahead, as the disk lacks its edits.
func (a *app) flushEditing() error { return a.flushPages(false) }

// flushPages is flushEditing; for leaving (quit, a folder switch), a page
// whose name no file can have blocks too, so its text goes to a recovery
// folder rather than nowhere.
func (a *app) flushPages(leaving bool) error {
	if a.editing != nil {
		a.syncText(a.text)
		a.finishOutlineSupertags()
	}
	for q := range a.unsaved {
		a.save(q)
	}
	var failed []string
	var first error
	for _, q := range a.g.byName {
		err := q.openErr
		if q.st != nil {
			q.st.flush()
			if err == nil {
				err = q.st.lastWriteError()
			}
		}
		if err != nil {
			a.failedPage = q
			a.markDirty(q)
			if !leaving && errors.Is(err, syscall.ENAMETOOLONG) {
				// No file can have that name, ever: it never blocks work on
				// the other files (renaming it shorter included); leaving
				// does, and keeps its text in a recovery folder.
				continue
			}
			failed = append(failed, fmt.Sprintf("%q", q.name))
			if first == nil {
				first = err
			}
		}
	}
	if len(failed) == 0 {
		return nil
	}
	sort.Strings(failed)
	return fmt.Errorf("%s could not be saved (%v); save it first", strings.Join(failed, ", "), first)
}

// deletePage deletes p with core's Trash: its file moves to
// grove/.recycle, where it can be fetched back, and links to it stay,
// as links to a page without a file. Undo's steps are dropped, as for
// a rename; the journal is shown.
func (a *app) deletePage(p *pageState) {
	if err := a.flushEditing(); err != nil {
		a.notice = "Could not delete: " + err.Error()
		return
	}
	cg, err := core.LoadGraph(a.dir)
	if err == nil {
		_, err = cg.Trash(p.name) // where the file went: Trash shows its folder, not the path
	}
	if err != nil {
		a.notice = "Could not delete: " + err.Error()
		return
	}
	a.removed(p)
	a.loadTrash()
	delete(a.unsaved, p)
	p.dirty, p.changed = false, false
	a.undo, a.redo, a.renamed = nil, nil, nil
	if a.note.shown == p && !a.offNote() { // the note leaves only a page that is gone, never another screen
		a.navigate(place{journal: true})
	}
	a.notice = fmt.Sprintf("Moved %q to Trash. Restore it from Settings › Trash.", p.name)
	a.updateShortcuts(p.name, "")
}

// replacePage has Back, Forward and every sheet that showed q, a page with
// nothing of its own, show p, which took its name.
func (a *app) replacePage(q, p *pageState) {
	a.dropStore(q)
	a.dropUndo(q)
	for _, ps := range []*[]place{&a.back, &a.fwd} {
		for i := range *ps {
			if (*ps)[i].p == q {
				(*ps)[i].p = p
			}
			if (*ps)[i].fp == q {
				(*ps)[i].fp = p
			}
		}
	}
	for i := range a.pane {
		if a.pane[i].p == q {
			a.pane[i].p, a.pane[i].path = p, nil
		}
	}
	for _, sh := range a.sheets() {
		if sh.shown == q {
			sh.shown, sh.zoom = p, nil
		}
	}
	if a.editing != nil && q.doc.PathOf(a.editing) != nil {
		a.stopEditing()
	}
	if a.cur == q {
		a.cur = p
	}
}

// titleCommit ends editing the title, renaming the page when asked;
// between frames, as it may show the page again.
func (a *app) titleCommit() {
	done := a.titleDone
	if done == 0 {
		return
	}
	a.titleDone, a.titleEdit = 0, false
	back := a.renameBack
	a.renameBack = nil
	if done > 0 {
		p, keep := a.note.shown, (*place)(nil)
		if a.titleIn != &a.note && a.live(a.titleIn) { // renamed in the right sidebar: the note stays
			p = a.titleIn.shown
			if a.note.shown != p || a.note.journal {
				h := a.here()
				keep = &h
			}
		}
		if keep == nil && back != nil && back.p == p { // renamed from its tag's row: back to the tag
			keep = back
		}
		if a.renamePage(p, a.titleText) && keep != nil {
			notice := a.notice
			a.show(*keep)
			a.notice = notice
		}
	} else if back != nil && a.live(a.titleIn) && a.note.shown == back.p {
		a.show(*back) // kept its name: back to the tag
	}
	if a.editing == nil {
		a.outline.Focus()
	}
}
