package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"grove/core"
)

const (
	objectiveProperty  = "grove-objective"
	workOriginProperty = "grove-work-origin"
	objectiveDoing     = "doing"
	objectiveDone      = "done"
)

func workRecordID(id string) string  { return importedID("work-record:" + id) }
func workSummaryID(id string) string { return importedID("work-summary:" + id) }

func (a *app) workOrigin(p *pageState) (*pageState, *core.Block) {
	if p == nil {
		return nil, nil
	}
	for _, root := range p.doc.Blocks {
		if id := property(root, workOriginProperty); id != "" && root.ID == workRecordID(id) {
			page, b := a.g.block(id)
			if b != nil && property(b, objectiveProperty) != "" {
				for _, child := range b.Children {
					if child.ID == workSummaryID(id) && slices.ContainsFunc(child.PageRefs, func(name string) bool {
						return strings.EqualFold(name, p.name)
					}) {
						return page, b
					}
				}
			}
		}
	}
	return nil, nil
}

// isWorkNote is workOrigin for the sidebar, which asks it of every page:
// archiving writes the work-origin block as a work note's first block, so
// any page whose first block lacks the property is answered without a
// lookup. A page only named like a work note is not one.
func (a *app) isWorkNote(p *pageState) bool {
	if p == nil || len(p.doc.Blocks) == 0 || property(p.doc.Blocks[0], workOriginProperty) == "" {
		return false
	}
	origin, _ := a.workOrigin(p)
	return origin != nil
}

func (a *app) enclosingObjective(p *pageState, b *core.Block) (*pageState, *core.Block) {
	path := p.doc.PathOf(b)
	for n := len(path); n > 0; n-- {
		if parent := p.doc.At(path[:n]); property(parent, objectiveProperty) != "" {
			return p, parent
		}
	}
	return a.workOrigin(p)
}

func (a *app) checkoutForPage(p *pageState) string {
	if origin, _ := a.workOrigin(p); origin != nil {
		p = origin
	}
	return a.daily.ProjectFolders[p.rel]
}

func (a *app) beginObjective(p *pageState, parent *core.Block) string {
	if agentNoteID(p) != "" {
		return ""
	}
	if page, b := a.enclosingObjective(p, parent); b != nil {
		if property(b, objectiveProperty) == objectiveDone && !a.reopenObjective(page, b) {
			return ""
		}
		return b.ID
	}
	if a.blockID(acItem{p: p, b: parent}) == "" {
		return ""
	}
	if err := setObjectiveProperty(p.doc, parent, objectiveProperty, objectiveDoing); err != nil {
		a.notice = err.Error()
		return ""
	}
	reorderObjective(p.doc, parent, false)
	a.dailyEdit(p)
	return parent.ID
}

func setObjectiveProperty(doc *core.Document, b *core.Block, key, value string) error {
	at := len(b.Properties)
	for i, kv := range b.Properties {
		if kv[0] == key {
			at = i
			break
		}
	}
	return core.ApplyOps(doc, []core.Op{{Op: "set_property", At: doc.PathOf(b), Offset: at, Content: key + ":: " + value}})
}

func objectiveTitle(b *core.Block) string {
	return strings.TrimSpace(strings.TrimPrefix(firstLine(b.Content), marker(b.Content)))
}

// Reorder within the containing outline. Other active and completed items
// retain their relative order, along with their original block identities.
func reorderObjective(doc *core.Document, b *core.Block, done bool) {
	path := doc.PathOf(b)
	if len(path) == 0 {
		return
	}
	siblings := &doc.Blocks
	if len(path) > 1 {
		siblings = &doc.At(path[:len(path)-1]).Children
	}
	i := path[len(path)-1]
	j := len(*siblings) - 1
	if !done {
		for k, sibling := range *siblings {
			if property(sibling, objectiveProperty) == objectiveDone {
				if k < i {
					copy((*siblings)[k+1:i+1], (*siblings)[k:i])
					(*siblings)[k] = b
				}
				return
			}
		}
		return
	}
	copy((*siblings)[i:j], (*siblings)[i+1:])
	(*siblings)[j] = b
}

func (a *app) reopenObjective(p *pageState, b *core.Block) bool {
	before := p.doc.Clone()
	if err := setObjectiveProperty(p.doc, b, objectiveProperty, objectiveDoing); err != nil {
		a.notice = err.Error()
		return false
	}
	reorderObjective(p.doc, b, false)
	a.dailyEdit(p)
	if err := a.dailySave(p); err != nil {
		a.replaceDoc(p, before)
		a.dailyEdit(p)
		a.notice = "Could not save the reopened objective."
		return false
	}
	return true
}

func (a *app) objectiveBusy(id string) bool {
	sourcePage, source := a.g.block(id)
	workPage, work := a.g.block(workRecordID(id))
	within := func(child string) bool {
		p, b := a.g.block(child)
		return b != nil && (p == sourcePage && source != nil && withinBlock(p, source, b) ||
			p == workPage && work != nil && withinBlock(p, work, b))
	}
	for _, entry := range a.daily.queue {
		if within(entry.Child) {
			return true
		}
	}
	for _, record := range a.daily.Records {
		if j := record.Job; j != nil && within(j.Child) &&
			(slices.Contains([]string{"Queued", "Running", "Canceling", agentWaiting}, j.State) || j.Text != "" && !j.Delivered) {
			return true
		}
	}
	return false
}

func (a *app) toggleObjective(p *pageState, b *core.Block) {
	if a.daily == nil || a.daily.path == "" {
		return
	}
	a.flushEditing()
	if id := property(b, workOriginProperty); id != "" {
		p, b = a.g.block(id)
		if b == nil {
			a.notice = "This work note's source objective is unavailable."
			return
		}
		if property(b, objectiveProperty) == objectiveDone {
			a.reopenObjective(p, b)
			return
		}
	} else if property(b, objectiveProperty) == objectiveDone {
		if work, _ := a.g.block(workRecordID(b.ID)); work != nil {
			a.navigate(place{p: work})
		} else {
			a.notice = "This objective's work note is unavailable."
		}
		return
	}
	if err := a.completeObjective(p, b); err != nil {
		a.notice = err.Error()
	}
}

func (a *app) objectiveSummary(p *pageState, b *core.Block) string {
	var latest *dailyJob
	for _, record := range a.daily.Records {
		j := record.Job
		if j == nil || !j.Delivered || j.Text == "" {
			continue
		}
		page, block := a.g.block(j.Child)
		if block == nil {
			continue
		}
		owner, objective := a.enclosingObjective(page, block)
		if owner == p && objective == b && (latest == nil || objectiveJobLater(j, latest)) {
			latest = j
		}
	}
	if latest != nil && latest.State == "Ready" {
		return trimRunes(strings.Join(strings.Fields(latest.Text), " "), 260)
	}
	if work, _ := a.g.block(workRecordID(b.ID)); work != nil {
		for _, child := range b.Children {
			if child.ID == workSummaryID(b.ID) {
				return strings.TrimSpace(strings.TrimSuffix(child.Content, "[["+work.name+"]]"))
			}
		}
	}
	return "Completed."
}

func objectiveJobLater(a, b *dailyJob) bool {
	if a.Agent == nil || b.Agent == nil {
		return a.Agent != nil
	}
	return a.Agent.QueuedAt.After(b.Agent.QueuedAt)
}

func (a *app) completeObjective(source *pageState, b *core.Block) error {
	if b.ID == "" || property(b, objectiveProperty) != objectiveDoing {
		return errors.New("This objective is no longer active.")
	}
	if reason := a.boardTaskGate(b); reason != "" {
		return errors.New(reason)
	}
	if a.objectiveBusy(b.ID) {
		return errors.New("Wait for the objective's agent work to finish before checking it off.")
	}
	id := b.ID
	record, root := a.g.block(workRecordID(id))
	if record == nil {
		title := strings.NewReplacer("[", "", "]", "", "/", " ", "\\", " ").Replace(objectiveTitle(b))
		title = strings.TrimSpace(trimRunes(title, 95))
		if title == "" {
			title = "Objective"
		}
		name := title + " — Work"
		for n := 2; a.g.find(name) != nil; n++ {
			name = fmt.Sprintf("%s — Work %d", title, n)
		}
		record = a.g.page(name)
	}
	if record == source {
		return errors.New("The work note must be separate from the objective's source page.")
	}
	if err := a.open(source); err != nil {
		return err
	}
	if err := a.open(record); err != nil {
		return err
	}
	if source.doc.PathOf(b) == nil || root != nil && record.doc.PathOf(root) == nil ||
		root == nil && record.exists {
		return errors.New("A note changed before archiving. Reopen it and try again.")
	}
	summary := a.objectiveSummary(source, b)
	from := source.doc.Clone()
	task := from.At(source.doc.PathOf(b))
	to := record.doc.Clone()
	var work *core.Block
	if root == nil {
		to = core.ParseBytes(nil)
		work = core.AppendBlock(to, nil, "Objective: (("+id+"))", [2]string{"id", workRecordID(id)}, [2]string{workOriginProperty, id})
	} else {
		work = to.At(record.doc.PathOf(root))
	}
	for _, child := range task.Children {
		if child.ID != workSummaryID(id) {
			work.Children = append(work.Children, child)
		}
	}
	task.Children = nil
	core.AppendBlock(from, task, summary+" [["+record.name+"]]", [2]string{"id", workSummaryID(id)})
	if err := setObjectiveProperty(from, task, objectiveProperty, objectiveDone); err != nil {
		return err
	}
	reorderObjective(from, task, true)
	return a.saveObjectiveArchive(record, to, source, from)
}
