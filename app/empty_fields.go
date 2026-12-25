package main

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// What would only read "Empty" is kept out of the way: a page's empty
// fields fold into one row under its filled ones, and a tag's table leaves
// out a column empty in every row, with a button in its toolbar to show them.
// A checkbox draws its box unset, so it is neither. Both are views: nothing is
// read from or written to the file differently.

// emptyFields is what has been opened and shown while the note stays on the
// same place (show forgets it).
type emptyFields struct {
	open    map[*pageState]bool // pages whose empty fields are asked for
	columns map[string]bool     // and tags, by their view key
	shown   map[pageFieldKey]bool
}

// pageFieldKey names a field of a page's header, in lower case.
type pageFieldKey struct {
	p    *pageState
	name string
}

// foldFields are the header fields of p to draw, and how many are empty
// and fold: with the fold open, all are drawn. A field that has shown a
// value stays drawn, so clearing one does not take the row from under the
// person.
func (a *app) foldFields(p *pageState, pre *core.Block, fields []pageField) (drawn []pageField, empty int) {
	open := a.fold.open[p]
	for _, f := range fields {
		key := pageFieldKey{p, strings.ToLower(f.name)}
		filled := strings.TrimSpace(f.value) != "" ||
			a.cellDef(supertagCell{p: p, b: pre, field: f.name, in: a.sheet}).TypeOf() == core.TypeCheckbox
		if filled {
			if a.fold.shown == nil {
				a.fold.shown = map[pageFieldKey]bool{}
			}
			a.fold.shown[key] = true
		}
		kept := a.fold.shown[key]
		if !kept {
			empty++
		}
		if kept || open {
			drawn = append(drawn, f)
		}
	}
	return drawn, empty
}

// showEmptyFields opens or folds p's empty fields. Folding also forgets the
// fields kept for having had a value: those now empty fold with the rest.
func (a *app) showEmptyFields(p *pageState, open bool) {
	if a.fold.open == nil {
		a.fold.open = map[*pageState]bool{}
	}
	a.fold.open[p] = open
	if !open {
		for key := range a.fold.shown {
			if key.p == p {
				delete(a.fold.shown, key)
			}
		}
	}
}

// emptyFieldsRow is the one row a page's empty fields fold into: a button,
// reached by Tab and pressed by Enter or Space.
func (a *app) emptyFieldsRow(c *ui.Context, p *pageState, empty int) {
	th := a.th
	open := a.fold.open[p]
	label := pick(open, "Hide empty fields", plural(empty, "empty field"))
	row := a.headingFieldRow(c.Key("empty fields")).AlignSelf(ui.Start).Gap(8).PaddingX(0).Radius(4).
		Role(ui.RoleButton).Focusable().Expanded(open).Label(label).Cursor(ui.CursorPointer)
	ink := th.text2
	if row.Hovered() || row.Focused() {
		ink = th.text
	}
	row.Children(func() {
		ui.Box(c.Key("chevron")).Size(20, 20).Shrink(0).Center().Children(func() {
			iconEl(c, pick(open, "chevron-down", "chevron-right"), ink).Size(14, 14)
		})
		listText().on(ui.Text(c, label)).TextColor(ink).SingleLine()
	})
	if row.Clicked() || row.Shortcut(0, ui.KeyEnter) || row.Shortcut(0, ui.KeySpace) {
		a.showEmptyFields(p, !open)
		c.Invalidate()
	}
}

// filledColumns is the last answer of which fields a tag's rows have a
// value in: kept until an edit, so that a frame reads no lines.
type filledColumns struct {
	tag        string
	edits, gen int
	in         []taggedBlock
	names      map[string]bool // lower case
}

func (a *app) filledFields(tag string, all []taggedBlock, fields []core.Field) map[string]bool {
	f := &a.filled
	if f.names != nil && f.tag == tag && f.edits == a.edits && f.gen == a.g.gen && slices.Equal(f.in, all) {
		return f.names
	}
	names := map[string]bool{}
	for _, field := range fields {
		if slices.ContainsFunc(all, func(row taggedBlock) bool {
			return strings.TrimSpace(a.fieldValue(row.b, field.Name)) != ""
		}) {
			names[strings.ToLower(field.Name)] = true
		}
	}
	*f = filledColumns{tag: tag, edits: a.edits, gen: a.g.gen, in: slices.Clone(all), names: names}
	return names
}

// columnKey names a tag's column among those shown.
func (a *app) columnKey(tag, field string) string {
	return tagViewKey(a.dir, tag) + "\x00" + strings.ToLower(field)
}

// keepColumn has the tag's table draw the field's column, empty or not.
func (a *app) keepColumn(tag, field string) {
	if a.columns == nil {
		a.columns = map[string]bool{}
	}
	a.columns[a.columnKey(tag, field)] = true
}

// tableColumns are the fields a tag's table has a column for: those some
// row has a value in, checkboxes, the one sorted or grouped by, and any
// shown or added before, so that clearing a column's last value does not
// take it away. With no rows, or with the empty ones asked for, every field.
// hidden counts the empty ones, shown or not.
func (a *app) tableColumns(tag string, all []taggedBlock, fields []core.Field, view tableView) (cols []core.Field, hidden int) {
	if len(all) == 0 {
		return fields, 0
	}
	filled := a.filledFields(tag, all, fields)
	open := a.fold.columns[tagViewKey(a.dir, tag)]
	for _, field := range fields {
		if filled[strings.ToLower(field.Name)] || field.TypeOf() == core.TypeCheckbox ||
			strings.EqualFold(view.Sort, field.Name) || strings.EqualFold(view.Group, field.Name) {
			a.keepColumn(tag, field.Name)
		}
		kept := a.columns[a.columnKey(tag, field.Name)]
		if !kept {
			hidden++
		}
		if kept || open {
			cols = append(cols, field)
		}
	}
	return cols, hidden
}

// emptyColumnsButton shows and hides the table's empty columns.
func (a *app) emptyColumnsButton(c *ui.Context, tag string, hidden int) {
	th := a.th
	key := tagViewKey(a.dir, tag)
	open := a.fold.columns[key]
	label := pick(open, "Hide empty fields", plural(hidden, "empty field"))
	b := ui.Row(c.Key("empty columns")).Height(24).PaddingX(8).AlignItems(ui.Center).Radius(5).Shrink(0).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable().Expanded(open).Label(label).Transition(hoverMotion)
	if b.Hovered() || b.Focused() {
		b.Background(th.hover)
	}
	b.Children(func() {
		controlSt(true).on(ui.Text(c, label)).TextColor(th.text2).SingleLine()
	})
	if b.Clicked() || b.Shortcut(0, ui.KeyEnter) || b.Shortcut(0, ui.KeySpace) {
		if a.fold.columns == nil {
			a.fold.columns = map[string]bool{}
		}
		a.fold.columns[key] = !open
		c.Invalidate()
	}
}
