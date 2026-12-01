package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"grove/core"
)

type objectiveWrite struct {
	Rel           string
	Before, After []byte
}

func (a *app) objectiveJournal() string {
	return filepath.Join(filepath.Dir(a.daily.path), "objective-archive.json")
}

// The work note is written first. The journal lets Grove finish both
// writes after a process exit without dropping the only copy of a block.
func (a *app) saveObjectiveArchive(work *pageState, workDoc *core.Document, source *pageState, sourceDoc *core.Document) error {
	journal := a.objectiveJournal()
	if _, err := os.Stat(journal); !os.IsNotExist(err) {
		return errors.New("A previous archive is pending. Reopen Grove to finish it.")
	}
	pages := []*pageState{work, source}
	docs := []*core.Document{workDoc, sourceDoc}
	writes := make([]objectiveWrite, 0, len(pages))
	for i, page := range pages {
		if page.st == nil {
			if err := a.open(page); err != nil {
				return err
			}
		}
		page.st.flush()
		before, err := readObjectiveFile(page.st.path)
		if err != nil {
			return err
		}
		if page.dirty || !bytes.Equal(page.st.disk, before) || page.exists && !bytes.Equal(core.Serialize(page.doc), before) {
			return errors.New("A note changed before archiving. Reopen it and try again.")
		}
		writes = append(writes, objectiveWrite{Rel: page.rel, Before: before, After: core.Serialize(docs[i])})
	}
	if err := writeDailyJSON(journal, writes); err != nil {
		return err
	}
	if err := applyObjectiveWrites(a.dir, writes); err != nil {
		return errors.New("The archive is saved for recovery. Reopen Grove to finish it: " + err.Error())
	}
	if a.editing != nil && slices.Contains(pages, a.pageOf(a.editing)) {
		a.stopEditing()
	}
	for i := len(pages) - 1; i >= 0; i-- {
		p := pages[i]
		p.st.close()
		p.st = nil
		if !p.exists {
			a.g.filesGen++
		}
		p.exists = true
		p.stamp, _ = stampOf(filepath.Join(a.dir, filepath.FromSlash(p.rel)))
		if a.shown == p {
			a.zoom = nil
			a.selAnchor, a.selHead = nil, nil
		}
		a.setDoc(p, docs[i])
	}
	// A page-level snapshot predating the move would duplicate transferred IDs.
	affected := func(s snapshot) bool { return slices.Contains(pages, s.p) }
	a.undo, a.redo = slices.DeleteFunc(a.undo, affected), slices.DeleteFunc(a.redo, affected)
	if err := os.Remove(journal); err != nil {
		return err
	}
	return nil
}

func readObjectiveFile(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	return data, err
}

func applyObjectiveWrites(dir string, writes []objectiveWrite) error {
	for _, w := range writes {
		rel := filepath.FromSlash(w.Rel)
		if !filepath.IsLocal(rel) || filepath.Clean(rel) != rel || !strings.HasSuffix(rel, ".md") {
			return errors.New("invalid archive path")
		}
	}
	for _, w := range writes {
		current, err := readObjectiveFile(filepath.Join(dir, filepath.FromSlash(w.Rel)))
		if err != nil {
			return err
		}
		if !bytes.Equal(current, w.Before) && !bytes.Equal(current, w.After) {
			return errors.New("an archived note was changed separately")
		}
	}
	for _, w := range writes {
		path := filepath.Join(dir, filepath.FromSlash(w.Rel))
		current, err := readObjectiveFile(path)
		if err != nil {
			return err
		}
		if bytes.Equal(current, w.After) {
			continue
		}
		if !bytes.Equal(current, w.Before) {
			return errors.New("an archived note was changed separately")
		}
		if err := writeAtomic(path, w.After); err != nil {
			return err
		}
	}
	return nil
}

func (a *app) recoverObjectiveArchive() {
	if a.daily.path == "" {
		return
	}
	journal := a.objectiveJournal()
	data, err := readObjectiveFile(journal)
	if err != nil {
		a.notice = "Could not read the pending objective archive."
		return
	}
	if data == nil {
		return
	}
	var writes []objectiveWrite
	if json.Unmarshal(data, &writes) != nil || len(writes) != 2 || applyObjectiveWrites(a.dir, writes) != nil {
		a.notice = "The pending objective archive needs review because a note changed. Both copies were kept."
		return
	}
	for _, w := range slices.Backward(writes) {
		name := displayName(filepath.ToSlash(filepath.Dir(w.Rel)), filepath.Base(w.Rel), a.g.dateFmt)
		for _, existing := range a.g.byName {
			if existing.rel == w.Rel {
				name = existing.name
				break
			}
		}
		p := a.g.page(name)
		if p.st != nil {
			p.st.close()
			p.st = nil
		}
		p.exists = true
		p.stamp, _ = stampOf(filepath.Join(a.dir, filepath.FromSlash(w.Rel)))
		a.setDoc(p, core.ParseBytes(w.After))
	}
	a.g.filesGen++
	_ = os.Remove(journal)
}
