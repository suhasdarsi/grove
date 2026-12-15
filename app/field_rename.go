package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Renaming a field: a click on its name in the tag's definition. When
// notes have a line of it, or live queries name it, the definition asks
// first: Rename in notes (the default: every note's line and query, on
// disk through core, each file kept in grove/bak first) or Only here
// (the definition alone, one undoable edit: notes keep their lines of
// the old name, as text). Either way the tag's saved sort and group
// follow the field. What core refuses (a name the tag has, one another
// tag of a note defines, a tag that is two files) is said and nothing
// changes.

// fieldRename is a field renamed whose notes or queries use its name.
type fieldRename struct {
	p    *pageState
	plan core.FieldRenamePlan
}

// fieldName is a field's name in the definition: a click renames it.
func (a *app) fieldName(c *ui.Context, cell supertagCell) {
	if edit := a.supertagEdit; edit != nil && edit.supertagCell == cell {
		ui.Row(c.Key("name editor")).Grow(1).MinWidth(0).Children(func() { a.supertagInput(c, edit, "Rename "+cell.field) })
		return
	}
	th := a.th
	name := tsUI.on(ui.Text(c.Key("name"), cell.field)).TextColor(th.text).SingleLine().Shrink(1).MinWidth(0).
		Role(ui.RoleButton).Label("Rename field " + cell.field).Tooltip("Rename " + cell.field).Focusable().Cursor(ui.CursorText)
	if name.Clicked() || name.Shortcut(0, ui.KeyEnter) {
		a.startSupertagEdit(c, cell, cell.field)
	}
}

// askFieldRename counts what renaming tag p's field from to to would
// change, editors committed first (the count reads the files). Nothing
// to change in notes: the definition is renamed at once.
func (a *app) askFieldRename(p *pageState, from, to string) {
	a.fieldRename = nil
	if err := a.leaveForFiles(); err != nil {
		a.notice = "Could not rename the field: " + err.Error()
		return
	}
	plan, err := core.PlanFieldRename(a.dir, p.name, from, to)
	if err != nil {
		a.notice = "Could not rename the field: " + strings.TrimPrefix(err.Error(), core.ErrFieldRefused.Error()+": ") + ". Nothing was changed."
		return
	}
	if plan.Notes() == 0 && plan.Queries == 0 && len(plan.QueriesNotUpdated) == 0 {
		if plan.Rollups > 0 { // other tags' definitions: they follow, unasked
			a.renameFieldInNotes(&fieldRename{p: p, plan: plan})
			return
		}
		a.renameFieldHere(p, plan)
		return
	}
	a.fieldRename = &fieldRename{p: p, plan: plan}
}

// fieldRenameAsk is what the definition asks: the counts, and what each
// answer does.
func fieldRenameAsk(plan core.FieldRenamePlan) string {
	var have []string
	if plan.Pages > 0 {
		have = append(have, plural(plan.Pages, "page"))
	}
	if plan.Blocks > 0 {
		have = append(have, plural(plan.Blocks, "block"))
	}
	var sb strings.Builder
	if len(have) > 0 {
		fmt.Fprintf(&sb, "%s %s a %s line", strings.Join(have, " and "), pick(plan.Notes() == 1, "has", "have"), plan.From)
	}
	if plan.Queries > 0 {
		if sb.Len() > 0 {
			sb.WriteString(", and ")
		}
		fmt.Fprintf(&sb, "%s %s it", queries(plan.Queries), pick(plan.Queries == 1, "names", "name"))
	}
	if sb.Len() > 0 {
		fmt.Fprintf(&sb, ". Rename it to %s there too? Each file is kept in grove/bak first. Only here renames the definition alone: notes keep their %s lines, as text.", plan.To, plan.From)
	} else {
		fmt.Fprintf(&sb, "No note has a %s line. Rename it to %s?", plan.From, plan.To)
	}
	sb.WriteString(notUpdated(plan.QueriesNotUpdated, plan.From))
	return sb.String()
}

// notUpdated says which queries a rename leaves as written: they mention
// the old name but are not valid one-line queries.
func notUpdated(qs []core.QueryNote, from string) string {
	if len(qs) == 0 {
		return ""
	}
	var pages []string
	for _, q := range qs {
		if !slices.Contains(pages, q.Page) {
			pages = append(pages, q.Page)
		}
	}
	return fmt.Sprintf(" Not updated: %s mentioning %s that %s not a valid one-line query, on %s.",
		queries(len(qs)), from, pick(len(qs) == 1, "is", "are"), strings.Join(pages, ", "))
}

// fieldRenamePrompt asks whether the notes and queries follow a renamed
// field. Enter answers Rename in notes; Escape cancels.
func (a *app) fieldRenamePrompt(c *ui.Context, r *fieldRename) {
	th := a.th
	ui.Column(c.Key("field rename")).Padding(10).Gap(8).Background(th.hover).Radius(6).Label("Rename field").Children(func() {
		tsUI.on(ui.Text(c, fieldRenameAsk(r.plan))).TextColor(th.text)
		ui.Row(c).Gap(8).Wrap().Children(func() {
			switch {
			case a.tagButton(c, "rename field in notes", "Rename in notes", true):
				a.renameFieldInNotes(r)
			case a.tagButton(c, "rename field here", "Only here", false):
				a.fieldRename = nil
				a.renameFieldHere(r.p, r.plan)
			case a.tagButton(c, "rename field cancel", "Cancel", false):
				a.fieldRename = nil
			default:
				return
			}
			c.Invalidate()
		})
	})
	if a.editing != nil || a.supertagEdit != nil || a.pal != nil || a.fieldRename != r {
		return
	}
	switch {
	case c.Shortcut(0, ui.KeyEnter):
		a.renameFieldInNotes(r)
	case c.Shortcut(0, ui.KeyEscape):
		a.fieldRename = nil
	default:
		return
	}
	c.Invalidate()
}

// renameFieldInNotes renames the field in its definition, every note's
// line and every query, on disk through core, then reads the files back.
// A file changed since the count is not written, nor anything else.
func (a *app) renameFieldInNotes(r *fieldRename) {
	a.fieldRename = nil
	if err := a.leaveForFiles(); err != nil {
		a.notice = "Could not rename the field: " + err.Error()
		return
	}
	res, err := core.ApplyFieldRename(r.plan, time.Now())
	a.reloadFiles(res.Files())
	views := false
	if res.Definition {
		views = a.carryFieldView(r.plan.Tag, r.plan.From, r.plan.To)
	}
	a.notice = fieldRenameNotice(r.plan, res, err, views)
}

// renameFieldHere renames the field in the definition alone: one edit
// of the tag's page, undone as one, saved at once. Only from the bytes
// the count read: when the file on disk, or the page as the app holds
// it, is not what was counted, nothing is renamed (as a rename in the
// notes would refuse), rather than leaving the save to back up the disk's
// version and write over it.
//
// From there on it is an ordinary edit of the page: no backup is made
// (none is for any edit), and it is undone as any edit is. An outside write that lands
// while it saves meets the saver's one rule for every edit: the outside
// version goes to grove/bak and Grove's edit is written. (SPEC.md.)
func (a *app) renameFieldHere(p *pageState, plan core.FieldRenamePlan) {
	if err := a.leaveForFiles(); err != nil {
		a.notice = "Could not rename the field: " + err.Error()
		return
	}
	if err := a.open(p); err != nil {
		a.notice = err.Error()
		return
	}
	disk, err := os.ReadFile(filepath.Join(a.dir, filepath.FromSlash(plan.Definition)))
	if p.rel != plan.Definition || err != nil || !plan.Counted(plan.Definition, disk) || !plan.Counted(plan.Definition, core.Serialize(p.doc)) {
		res := core.FieldRename{NotWritten: []core.OptionFile{{File: plan.Definition, Error: "it changed since it was counted"}}}
		a.notice = fieldRenameNotice(plan, res, fmt.Errorf("%w: 1 file changed since it was counted; nothing was written, count again", core.ErrNotRenamed), false)
		return
	}
	defer a.use(&a.note)()
	a.cur = p
	if !a.change(func() error {
		return core.RenameDefinitionField(p.doc, templateBlock(p), plan.From, plan.To)
	}) {
		return
	}
	if err := a.flushEditing(); err != nil { // saved now: the bytes checked are the bytes written over
		a.notice = "Renamed the field in the definition, but it is not saved yet: " + err.Error()
		return
	}
	views := a.carryFieldView(plan.Tag, plan.From, plan.To)
	a.notice = fmt.Sprintf("Renamed the field %s to %s in #%s's definition.", plan.From, plan.To, plan.Tag)
	if n := plan.Notes(); n > 0 {
		a.notice += fmt.Sprintf(" %s keep their %s lines, as text.", plural(n, "note"), plan.From)
	}
	if plan.Queries > 0 {
		a.notice += fmt.Sprintf(" %s still %s %s.", queries(plan.Queries), pick(plan.Queries == 1, "names", "name"), plan.From)
	}
	if plan.Rollups > 0 {
		a.notice += fmt.Sprintf(" %s still %s %s; renaming it in the notes too updates them.", plural(plan.Rollups, "rollup"), pick(plan.Rollups == 1, "reads", "read"), plan.From)
	}
	if views {
		a.notice += " Its saved sort and group follow."
	}
	a.notice += notUpdated(plan.QueriesNotUpdated, plan.From)
}

// carryFieldView moves the tag's saved sort and group from a renamed
// field to its new name (else they would be dropped as a field the tag
// no longer has). It says whether it moved one.
func (a *app) carryFieldView(tag, from, to string) bool {
	v, ok := a.prefs.TagViews[tagViewKey(a.dir, tag)]
	if !ok {
		return false
	}
	if a.fieldRenames == nil {
		a.fieldRenames = map[string]map[string]string{}
	}
	key := tagViewKey(a.dir, tag)
	if a.fieldRenames[key] == nil {
		a.fieldRenames[key] = map[string]string{}
	}
	a.fieldRenames[key][strings.ToLower(from)], a.fieldRenames[key][strings.ToLower(to)] = to, from // either way: an undo takes it back
	moved := false
	if strings.EqualFold(v.Sort, from) {
		v.Sort, moved = to, true
	}
	if strings.EqualFold(v.Group, from) {
		v.Group, moved = to, true
	}
	if moved {
		a.setTagView(tag, v)
	}
	return moved
}

// fieldRenameNotice says what a rename in the notes wrote and what it
// did not.
func fieldRenameNotice(plan core.FieldRenamePlan, res core.FieldRename, err error, views bool) string {
	var sb strings.Builder
	switch {
	case err != nil && !errors.Is(err, core.ErrNotRenamed):
		sb.WriteString("Could not rename the field: " + strings.TrimPrefix(err.Error(), core.ErrFieldRefused.Error()+": ") + ". Nothing was changed.")
		return sb.String()
	case res.Definition:
		fmt.Fprintf(&sb, "Renamed the field %s to %s in #%s's definition, %s", plan.From, plan.To, plan.Tag, plural(res.Values, "note"))
		if res.Queries > 0 {
			fmt.Fprintf(&sb, " and %s", queries(res.Queries))
		}
		if plan.Rollups > 0 {
			fmt.Fprintf(&sb, ", and %s reading it", plural(plan.Rollups, "rollup"))
		}
		sb.WriteString(".")
		if views {
			sb.WriteString(" Its saved sort and group follow.")
		}
	default:
		fmt.Fprintf(&sb, "Not renamed: %s.", strings.TrimPrefix(err.Error(), core.ErrNotRenamed.Error()+": "))
	}
	for _, f := range res.NotWritten {
		fmt.Fprintf(&sb, " Not written: %s (%s).", f.File, f.Error)
	}
	if res.Definition {
		sb.WriteString(notUpdated(res.QueriesNotUpdated, plan.From))
	}
	if len(res.RolledBack) > 0 {
		var files []string
		for _, f := range res.RolledBack {
			files = append(files, f.File)
		}
		fmt.Fprintf(&sb, " Put back as they were: %s.", strings.Join(files, ", "))
	}
	for _, f := range res.Changed {
		fmt.Fprintf(&sb, " %s changed after it was written; left as it is now.", f.File)
	}
	return sb.String()
}

// queries counts live queries.
func queries(n int) string { return pick(n == 1, "1 live query", fmt.Sprintf("%d live queries", n)) }

// followRename is a saved view whose sort or group names a field the tag
// no longer has, but which this session renamed (or an undo renamed
// back): it names the field's name now. Else as it was.
func (a *app) followRename(tag string, v tableView) tableView {
	names := a.fieldRenames[tagViewKey(a.dir, tag)]
	follow := func(s string) string {
		if other, ok := names[strings.ToLower(s)]; ok && s != "" && !a.tagDefines(tag, s) && a.tagDefines(tag, other) {
			return other
		}
		return s
	}
	v.Sort, v.Group = follow(v.Sort), follow(v.Group)
	return v
}
