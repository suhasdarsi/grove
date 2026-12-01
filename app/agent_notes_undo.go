package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"grove/core"
)

// Each receipt carries the agent's exact text and authorship. Reverse order
// restores multiple edits to one block and removes children before parents.
func (a *app) undoAgentWrites(j *dailyJob, redo bool) {
	if a.daily.active != "" || a.groveBusy() || len(j.NoteWrites) == 0 || redo != j.WritesUndone {
		return
	}
	var applied []int
	var skipped []string
	for i := range j.NoteWrites {
		index := len(j.NoteWrites) - 1 - i
		if redo {
			index = i
			if !slices.Contains(j.UndoneWrites, index) {
				continue
			}
		}
		write := j.NoteWrites[index]
		if a.applyAgentWriteReceipt(write, redo) {
			applied = append(applied, index)
		} else if !slices.Contains(skipped, write.BlockID) {
			skipped = append(skipped, write.BlockID)
		}
	}
	j.WritesUndone, j.UndoneWrites, j.SkippedWrites = !redo, applied, skipped
	if err := a.daily.persist(); err != nil {
		a.notice = err.Error()
	}
	a.version++
}

func (a *app) applyAgentWriteReceipt(w agentNoteWrite, redo bool) bool {
	p := a.g.find(w.Page)
	if p == nil && redo && w.Kind == "page" {
		p = a.g.page(w.Page)
	}
	if p == nil || agentNoteID(p) != "" || a.openAgentWritePage(p) != nil {
		return false
	}
	page, block := a.g.block(w.BlockID)
	if w.Kind == "edited" {
		from, to, oldAuthor, newAuthor := w.After, w.Before, w.Author, w.BeforeAuthor
		if redo {
			from, to, oldAuthor, newAuthor = to, from, newAuthor, oldAuthor
		}
		if page != p || block == nil || block == a.editing || block.Content != from || property(block, agentAuthorProperty) != oldAuthor {
			return false
		}
		return a.saveAgentReceiptChange(p, func() error {
			return setAgentNoteText(p, block, p.doc.PathOf(block), to, newAuthor)
		})
	}
	if !redo {
		if page != p || block == nil || block == a.editing || block.Content != w.After || property(block, agentAuthorProperty) != w.Author ||
			len(block.Children) != 0 || len(block.Properties) != 2 || block.Collapsed {
			return false
		}
		path := p.doc.PathOf(block)
		if w.ParentID == "" && len(path) != 1 || w.ParentID != "" &&
			(len(path) < 2 || p.doc.At(path[:len(path)-1]).ID != w.ParentID) {
			return false
		}
		if w.Kind == "page" {
			if len(p.doc.Blocks) != 1 || a.removeAgentPage(p) != nil {
				return false
			}
			a.replaceDoc(p, core.ParseBytes(nil))
			return true
		}
		return a.saveAgentReceiptChange(p, func() error {
			return core.ApplyOps(p.doc, []core.Op{{Op: "delete", At: path}})
		})
	}
	if block != nil || p.exists == (w.Kind == "page") {
		return false
	}
	var parent *core.Block
	if w.ParentID != "" {
		owner, b := a.g.block(w.ParentID)
		if owner != p || b == nil || !a.agentWritableBlock(p, b) {
			return false
		}
		parent = b
	}
	return a.saveAgentReceiptChange(p, func() error {
		if w.Kind == "page" {
			p.doc = core.ParseBytes(nil)
		}
		core.AppendBlock(p.doc, parent, w.After, [2]string{"id", w.BlockID}, [2]string{agentAuthorProperty, w.Author})
		return nil
	})
}

func (a *app) saveAgentReceiptChange(p *pageState, edit func() error) bool {
	before := p.doc.Clone()
	if edit() != nil {
		return false
	}
	a.dailyEdit(p)
	if a.dailySave(p) != nil {
		a.replaceDoc(p, before)
		a.markDirty(p)
		return false
	}
	return true
}

func (a *app) removeAgentPage(p *pageState) error {
	if err := a.openAgentWritePage(p); err != nil {
		return err
	}
	if p.dirty {
		if err := a.dailySave(p); err != nil {
			return err
		}
	}
	path := filepath.Join(a.dir, filepath.FromSlash(p.rel))
	if err := os.Remove(path); err != nil {
		return err
	}
	p.st.close()
	p.st = nil
	p.exists, p.dirty, p.changed = false, false, false
	delete(a.unsaved, p)
	a.g.filesGen++
	return nil
}

func markAgentNoteHumanEdit(p *pageState, b *core.Block, text string) error {
	author := property(b, agentAuthorProperty)
	if author == "" || strings.HasSuffix(author, " human") {
		return core.ApplyOps(p.doc, []core.Op{{Op: "set_content", At: p.doc.PathOf(b), Content: text}})
	}
	return setAgentNoteText(p, b, p.doc.PathOf(b), text, author+" human")
}

func (a *app) noteAuthorship(b *core.Block) (label string, current bool) {
	if a.daily == nil || b.ID == "" {
		return "", false
	}
	fields := strings.Fields(property(b, agentAuthorProperty))
	if len(fields) < 5 || !agentHandle.MatchString(fields[1]) {
		return "", false
	}
	handle := a.daily.currentHandle(replyAuthor{ProfileID: fields[0], Handle: fields[1]})
	verb := map[string]string{"added": "Added", "edited": "Edited", "task": "Added", "page": "Made"}[fields[4]]
	if verb == "" {
		return "", false
	}
	label = verb + " by @" + handle + " · " + strings.SplitN(fields[3], "T", 2)[0]
	current = len(fields) == 6 && fields[5] == instructionFingerprint("", b.Content)
	if !current {
		label += " · edited by you"
	}
	return label, current
}

func (a *app) undoAgentPage(s snapshot) error {
	if !s.p.exists {
		return errors.New("The page is already absent")
	}
	if err := a.removeAgentPage(s.p); err != nil {
		return err
	}
	a.replaceDoc(s.p, s.doc)
	return nil
}
