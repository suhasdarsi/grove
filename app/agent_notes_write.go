package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"grove/core"
)

const agentAuthorProperty = "grove-agent-author"

type agentNoteWrite struct {
	Page, BlockID, ParentID, Kind, Before, After, BeforeAuthor, Author string
	At                                                                 time.Time
}

type agentNoteRef struct {
	page  *pageState
	block *core.Block
}

type agentNotesAccess struct {
	refs map[string]agentNoteRef
	keys map[agentNoteRef]string
}

func (*agentNotesAccess) readable(p *pageState) bool {
	// Agent notes are governed by the existing approved guidance and memory rules.
	return p != nil && p.exists && agentNoteID(p) == ""
}

func (n *agentNotesAccess) block(a *app, key string) (*pageState, *core.Block) {
	if ref, ok := n.refs[key]; ok && n.readable(ref.page) && a.g.find(ref.page.name) == ref.page && ref.page.doc.PathOf(ref.block) != nil {
		return ref.page, ref.block
	}
	p, b := a.g.block(key)
	if n.readable(p) && b != nil && !b.Pre {
		return p, b
	}
	return nil, nil
}

func (n *agentNotesAccess) result(p *pageState, b *core.Block) noteResult {
	out := noteResult{Page: p.name, BlockID: b.ID, Text: trimRunes(b.Content, 4000)}
	if b.ID == "" && !b.Pre {
		ref := agentNoteRef{p, b}
		key := n.keys[ref]
		if key == "" && len(n.refs) < 4096 {
			key = "ref-" + newUUID()
			n.refs[key], n.keys[ref] = ref, key
		}
		out.Ref = key
	}
	return out
}

func (n *agentNotesAccess) readBlock(p *pageState, b *core.Block) notesResult {
	return n.read(p, []*core.Block{b})
}

func (n *agentNotesAccess) read(p *pageState, blocks []*core.Block) notesResult {
	out := notesResult{Blocks: []noteResult{}}
	var children func([]*core.Block, int)
	children = func(blocks []*core.Block, depth int) {
		for _, block := range blocks {
			if len(out.Blocks) == 100 || depth == 12 {
				out.Truncated = true
				return
			}
			item := n.result(p, block)
			item.Depth = depth
			out.Blocks = append(out.Blocks, item)
			children(block.Children, depth+1)
		}
	}
	children(blocks, 0)
	return out
}

func (n *agentNotesAccess) search(a *app, query string, tasks bool) notesResult {
	out := notesResult{Blocks: []noteResult{}}
	query = strings.ToLower(query)
	for _, p := range a.g.files() {
		if !n.readable(p) {
			continue
		}
		walk(p.doc.Blocks, func(b *core.Block) {
			if b.Pre && tasks || tasks && !taskOpen(b) ||
				!tasks && !strings.Contains(strings.ToLower(b.Content), query) && !strings.Contains(strings.ToLower(p.name), query) {
				return
			}
			if len(out.Blocks) == 50 {
				out.Truncated = true
				return
			}
			result := n.result(p, b)
			result.Text = trimRunes(result.Text, 300)
			out.Blocks = append(out.Blocks, result)
		})
		if out.Truncated {
			break
		}
	}
	return out
}

func noteText(text string, optional bool) (string, error) {
	text = strings.TrimSpace(text)
	if !optional && text == "" || runeLen(text) > 4000 || strings.ContainsAny(text, "\r\n\x00") {
		return "", errors.New("Provide up to 4,000 characters on one line")
	}
	return text, nil
}

func (n *agentNotesAccess) add(a *app, r *dailyRecord, input noteAdd) (noteResult, error) {
	return n.append(a, r, input, "added")
}

func (n *agentNotesAccess) task(a *app, r *dailyRecord, input noteAdd) (noteResult, error) {
	return n.append(a, r, input, "task")
}

func (n *agentNotesAccess) append(a *app, r *dailyRecord, input noteAdd, kind string) (noteResult, error) {
	if (input.Page == "") == (input.Parent == "") {
		return noteResult{}, errors.New("Choose either a page or a parent block")
	}
	p := a.g.find(input.Page)
	var parent *core.Block
	if input.Parent != "" {
		p, parent = n.block(a, input.Parent)
	}
	if !n.readable(p) || parent != nil && !a.agentWritableBlock(p, parent) {
		return noteResult{}, errors.New("Target is unavailable for note writes")
	}
	text, err := noteText(input.Text, false)
	if err != nil {
		return noteResult{}, err
	}
	if kind == "task" {
		text = addActionSupertag("TODO " + text)
	} else if marker(text) != "" {
		return noteResult{}, errors.New("Use create_task to add a checkbox task")
	}
	return a.appendAgentNote(r, p, parent, kind, text)
}

func (n *agentNotesAccess) edit(a *app, r *dailyRecord, input noteEdit) (noteResult, error) {
	p, b := n.block(a, input.Block)
	if b == nil || !a.agentWritableBlock(p, b) || b.Content != input.Previous {
		return noteResult{}, errors.New("Block changed or is unavailable. Read the current block again.")
	}
	text, err := noteText(input.Text, false)
	if err != nil {
		return noteResult{}, err
	}
	if text == b.Content {
		return n.result(p, b), nil
	}
	if strings.ContainsAny(b.Content, "\r\n") || marker(b.Content) != marker(text) {
		return noteResult{}, errors.New("This tool edits single-line block text and preserves the task marker")
	}
	write := newAgentNoteWrite(r, p, "edited", text)
	write.Before, write.BeforeAuthor = b.Content, property(b, agentAuthorProperty)
	err = a.recordAgentNote(r, p, &write, func() error {
		at := p.doc.PathOf(b)
		id, err := core.EnsureID(p.doc, at, newUUID)
		if err != nil {
			return err
		}
		write.BlockID = id
		return setAgentNoteText(p, b, at, write.After, write.Author)
	})
	return noteResult{Page: p.name, BlockID: write.BlockID, Text: write.After}, err
}

func (n *agentNotesAccess) create(a *app, r *dailyRecord, input noteCreate) (noteResult, error) {
	name := strings.TrimSpace(input.Page)
	if name == "" || runeLen(name) > 120 || strings.ContainsAny(name, "\\:[]") ||
		strings.Contains(name, "___") || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return noteResult{}, errors.New("Choose a valid new page name")
	}
	for part := range strings.SplitSeq(name, "/") {
		if strings.TrimSpace(part) == "" || part == "." || part == ".." {
			return noteResult{}, errors.New("Choose a valid new page name")
		}
	}
	if _, journal := core.ParseJournalName(name, a.g.dateFmt); journal || a.g.find(name) != nil {
		return noteResult{}, errors.New("Use a unique name for a new non-journal page")
	}
	text, err := noteText(input.Text, true)
	if err != nil {
		return noteResult{}, err
	}
	if marker(text) != "" {
		return noteResult{}, errors.New("Use create_task to add a checkbox task")
	}
	rel := core.PageFileFor(name, a.g.dateFmt)
	for _, p := range a.g.byName {
		if strings.EqualFold(rel, p.rel) {
			return noteResult{}, errors.New("Another page uses that file name")
		}
	}
	if _, err := os.Lstat(filepath.Join(a.dir, filepath.FromSlash(rel))); !os.IsNotExist(err) {
		return noteResult{}, errors.New("Another file uses that page name")
	}
	p := a.g.page(name)
	p.doc = core.ParseBytes(nil)
	out, err := a.appendAgentNote(r, p, nil, "page", text)
	if err != nil && !p.exists {
		delete(a.g.byName, strings.ToLower(name))
	}
	return out, err
}

func newAgentNoteWrite(r *dailyRecord, p *pageState, kind, text string) agentNoteWrite {
	author := authorOfReply(r, r.Job)
	at := time.Now()
	return agentNoteWrite{Page: p.name, Kind: kind, After: text, At: at,
		Author: strings.Join([]string{author.ProfileID, author.Handle, r.Job.ID, at.Format(time.RFC3339Nano), kind, instructionFingerprint("", text)}, " ")}
}

func (a *app) appendAgentNote(r *dailyRecord, p *pageState, parent *core.Block, kind, text string) (noteResult, error) {
	write := newAgentNoteWrite(r, p, kind, strings.Join(strings.Fields(text), " "))
	write.BlockID = newUUID()
	err := a.recordAgentNote(r, p, &write, func() error {
		if parent != nil {
			id, err := core.EnsureID(p.doc, p.doc.PathOf(parent), newUUID)
			if err != nil {
				return err
			}
			write.ParentID = id
		}
		core.AppendBlock(p.doc, parent, write.After, [2]string{"id", write.BlockID}, [2]string{agentAuthorProperty, write.Author})
		return nil
	})
	return noteResult{Page: p.name, BlockID: write.BlockID, Text: write.After}, err
}

func (a *app) agentWritableBlock(p *pageState, b *core.Block) bool {
	for path := p.doc.PathOf(b); len(path) > 0; path = path[:len(path)-1] {
		block := p.doc.At(path)
		if block == nil || block.Pre || a.editing == block || a.isAssignedAgentItem(block) ||
			isSupertagQuerySource(block.Content) || a.requestHandle(block.Content) != "" ||
			strings.HasPrefix(block.Content, "Grove status: ") {
			return false
		}
	}
	return true
}

func (a *app) openAgentWritePage(p *pageState) error {
	root, err := filepath.EvalSymlinks(a.dir)
	if err != nil {
		return errors.New("The notes folder is unavailable")
	}
	path := filepath.Join(root, filepath.FromSlash(p.rel))
	parent, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil && !os.IsNotExist(err) || err == nil && !pathContains(root, parent) {
		return errors.New("The page is outside the notes folder")
	}
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return errors.New("The notes path is not a regular file")
	} else if err != nil && !os.IsNotExist(err) {
		return errors.New("The notes path is unavailable")
	}
	previous := p.doc
	if a.open(p) != nil {
		return errors.New("The note could not be opened")
	}
	if data, changed := p.st.changedOnDisk(); changed {
		a.reload(p, data, a.now)
		return errors.New("The note changed on disk. Read it again before writing.")
	}
	if p.doc != previous {
		return errors.New("The note changed. Read it again before writing.")
	}
	return nil
}

func (a *app) recordAgentNote(r *dailyRecord, p *pageState, write *agentNoteWrite, apply func() error) error {
	if err := a.openAgentWritePage(p); err != nil {
		return err
	}
	existed := p.exists
	if write.Kind == "page" && existed {
		return errors.New("A note with that name already exists")
	}
	redo := a.redo
	if !a.changeAgentPage(p, apply) {
		a.redo = redo
		return errors.New("The note edit could not be applied")
	}
	i := len(a.undo) - 1
	a.undo[i].missing = !existed
	r.Job.NoteWrites = append(r.Job.NoteWrites, *write)
	err := a.daily.persist()
	if err == nil {
		err = a.dailySave(p)
	}
	if err != nil {
		r.Job.NoteWrites = r.Job.NoteWrites[:len(r.Job.NoteWrites)-1]
		a.replaceDoc(p, a.undo[i].doc)
		if existed {
			a.markDirty(p)
		} else {
			delete(a.unsaved, p)
			p.exists, p.dirty, p.changed = false, false, false
		}
		a.undo, a.redo = a.undo[:i], redo
		_ = a.daily.persist()
		return errors.New("The note write could not be saved")
	}
	return nil
}

func setAgentNoteText(p *pageState, b *core.Block, at []int, text, author string) error {
	ops := []core.Op{{Op: "set_content", At: at, Content: text}}
	pos := slices.IndexFunc(b.Properties, func(kv [2]string) bool { return kv[0] == agentAuthorProperty })
	if pos >= 0 || author != "" {
		prop := ""
		if author != "" {
			prop = agentAuthorProperty + ":: " + author
		}
		if pos < 0 {
			pos = len(b.Properties)
		}
		ops = append(ops, core.Op{Op: "set_property", At: at, Offset: pos, Content: prop})
	}
	return core.ApplyOps(p.doc, ops)
}
