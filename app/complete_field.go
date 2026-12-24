package main

import (
	"strings"

	"grove/core"
)

// A > typed on an empty child of a block with a type lists the type's
// fields: choosing one makes the child that field's line. A new name is
// added to the type's definition too. A space after the > or Escape
// leaves a quote.

// tokField is the list a > opens.
const tokField tokKind = 102

// fieldQuery is the field name being typed after the >; false once the
// block is a quote, or no longer the > it was.
func fieldQuery(text string, caret int) (string, bool) {
	if !strings.HasPrefix(text, ">") || strings.ContainsRune(text, '\n') || caret < 1 || caret > runeLen(text) {
		return "", false
	}
	if rest := text[1:]; strings.HasPrefix(rest, " ") || strings.HasPrefix(rest, ">") {
		return "", false
	}
	return string([]rune(text)[1:caret]), true
}

// blockTypes are the types of b's parent: its tags that have a
// definition, as their pages spell them.
func (a *app) blockTypes(b *core.Block) []string {
	parent := a.parentOf(b)
	if parent == nil || parent.Pre || len(b.Children) > 0 || len(b.Properties) > 0 {
		return nil
	}
	var out []string
	for _, tag := range core.BlockTags(parent) {
		if templateBlock(a.g.find(tag)) != nil {
			out = append(out, a.g.supertagName(tag))
		}
	}
	return out
}

// writtenField is b's child line for the field name, nil when there is
// none.
func writtenField(b *core.Block, name string) *core.Block {
	for _, child := range b.Children {
		if f, ok := core.ReadField(firstLine(child.Content)); ok && strings.EqualFold(f.Name, name) {
			return child
		}
	}
	return nil
}

// findFields lists the fields of types that hold query, and "New field"
// when no field has the name and it can be one. An item's tag is the
// type that gives, or would take, the field.
func (a *app) findFields(query string, types []string) []acItem {
	query = strings.TrimSpace(query)
	seen := map[string]bool{}
	var out []acItem
	exact := false
	for _, t := range types {
		for _, f := range a.tagDefs(t) {
			key := strings.ToLower(f.Name)
			if seen[key] || !strings.Contains(key, strings.ToLower(query)) {
				continue
			}
			seen[key] = true
			exact = exact || strings.EqualFold(f.Name, query)
			out = append(out, acItem{name: f.Name, tag: t})
		}
	}
	if query != "" && !exact && len(types) > 0 && core.CheckNewFieldName(query) == nil {
		out = append(out, acItem{name: query, tag: types[0], create: true})
	}
	return out
}

// chooseField turns the > being typed into the chosen field's line, one
// step of undo, and returns what the editor now holds. A field the block
// has a line for takes the caret there instead.
func (a *app) chooseField(text string, it acItem) string {
	b := a.editing
	a.ac, a.fieldAt = nil, nil
	if b == nil {
		return text
	}
	a.syncText(text)
	parent := a.parentOf(b)
	if parent == nil {
		return text
	}
	if line := writtenField(parent, it.name); line != nil {
		if a.do(core.Op{Op: "delete", At: a.path(b)}) {
			a.editing = nil // deleted: the line is what is edited now
			a.edit(line, runeLen(line.Content))
		}
		return text
	}
	var def *pageState
	if it.create {
		def = a.g.page(it.tag)
		if err := a.openQuiet(def); err != nil { // the definition as it is on disk now
			a.notice = err.Error()
			return text
		}
		if templateBlock(def) == nil {
			a.notice = "The type #" + it.tag + " has no definition any more."
			return text
		}
	}
	s := it.name + ": "
	a.typing = false // the line is its own step
	a.syncText(s)
	if it.create {
		a.addToType(def, it.name)
	}
	a.typing = false
	a.putText(s, runeLen(s))
	return s
}

// addToType adds a field to def's definition as part of the undo step
// just made.
func (a *app) addToType(def *pageState, name string) {
	for _, f := range a.tagDefs(def.name) {
		if strings.EqualFold(f.Name, name) {
			return
		}
	}
	before := def.doc.Clone()
	if err := core.AppendField(def.doc, templateBlock(def), core.Field{Name: name}); err != nil {
		a.notice = "Could not add the field: " + err.Error()
		return
	}
	if def != a.cur && len(a.undo) > 0 {
		a.undo[len(a.undo)-1].also = &snapshot{s: a.sheet, p: def, doc: before, quiet: true}
	}
	a.forgetDefs()
	a.g.reindex(def)
	a.markDirty(def)
	a.version++
}
