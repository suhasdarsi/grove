package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// A reference field takes what has one type (core/reference.go). Typing
// its value, in its editor or on its line in the outline, lists the
// tagged pages and blocks of the type, as @ does, and a new one of the
// type, made as New makes it. The list only guides: any text can stay.

// tokRefField is the list under a reference field's value.
const tokRefField tokKind = 103

// refType is the type def's values are offered from: "" when def is no
// reference, or its type has no definition (the field is text then).
func (a *app) refType(def core.Field) string {
	if def.TypeOf() != core.TypeRef || templateBlock(a.g.find(def.From)) == nil {
		return ""
	}
	return a.g.supertagName(def.From)
}

// refTyping is the reference field being typed in: the type it takes, ""
// for none, and the name looked for. ok is false where no list belongs:
// an outline line not typed in, or a value that is a whole link.
func (a *app) refTyping() (to, query string, ok bool) {
	if e := a.supertagEdit; a.editing == nil {
		if !a.fieldCompletes() {
			return "", "", false
		}
		to = a.refType(a.cellDef(e.supertagCell))
		if e.text == e.before { // as opened: everything of the type
			return to, "", true
		}
		value := strings.TrimSpace(e.text)
		if wholeLink(value) && a.caret == runeLen(e.text) {
			return to, "", false
		}
		return to, refQuery(value), true
	}
	b := a.editing
	parent := a.parentOf(b)
	f, isField := core.ReadField(a.text)
	if parent == nil || parent.Pre || !isField || strings.ContainsRune(a.text, '\n') {
		return "", "", false
	}
	for _, tag := range core.BlockTags(parent) {
		if to = a.refType(a.fieldDefOf(tag, f.Name)); to != "" {
			break
		}
	}
	colon := runeLen(a.text[:strings.IndexByte(a.text, ':')])
	value := strings.TrimSpace(f.Value)
	query = refQuery(value)
	// Only once something is typed: the arrows of a line passed through
	// stay the outline's.
	ok = a.anchor == a.caret && a.caret > colon && query != "" && !(wholeLink(value) && a.caret == runeLen(a.text))
	return to, query, ok
}

// wholeLink is whether value ends a [[link]] or ((reference)) it began.
func wholeLink(value string) bool {
	return strings.HasPrefix(value, "[[") && strings.HasSuffix(value, "]]") ||
		strings.HasPrefix(value, "((") && strings.HasSuffix(value, "))")
}

// refQuery is the name in a value being typed: without the brackets or @
// that another list is opened with.
func refQuery(value string) string {
	for _, open := range []string{"[[", "((", "@"} {
		if rest, ok := strings.CutPrefix(value, open); ok {
			value = rest
			break
		}
	}
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(value, "]]"), "))"))
}

// updateRefList opens or updates the list of things of type to that hold
// query, with a new one when nothing has the name. Nothing is chosen
// while nothing is typed: Enter then leaves the value as it is.
func (a *app) updateRefList(to, query string) {
	var all []acItem
	if ac := a.ac; ac != nil && ac.kind == tokRefField && ac.to == to {
		if ac.query == query {
			return
		}
		all = ac.blocks
	}
	if all == nil {
		all = a.refChoices(to)
	}
	items := rankChoices(query, all, acPages+2)
	exact := len(items) > 0 && strings.EqualFold(items[0].name, query)
	if query != "" && !exact && a.pickerType(to) && a.newPageName(query) {
		items = append(items, acItem{name: query, tag: to, create: true})
	}
	chosen := 0
	if query == "" || a.editing != nil && len(items) > 0 && items[0].create {
		chosen = -1 // a line of the outline takes Enter for a new block
	}
	a.ac = &completion{kind: tokRefField, to: to, query: query, items: items, blocks: all, chosen: chosen, reveal: true}
}

// refChoices are the pages and blocks of a type, each by its name, but
// for the one whose field is being typed.
func (a *app) refChoices(to string) []acItem {
	var self *core.Block
	if a.editing != nil {
		self = a.parentOf(a.editing)
	} else if a.supertagEdit != nil {
		self = a.supertagEdit.b
	}
	out := []acItem{}
	for _, e := range a.tagged(to) {
		switch {
		case e.b == self:
		case e.b.Pre:
			out = append(out, acItem{name: e.p.name, p: e.p})
		default:
			if title := a.resultTitle(to, e); title != "" {
				out = append(out, acItem{name: title, p: e.p, b: e.b, tag: to})
			}
		}
	}
	return out
}

// chooseRef puts the chosen thing in the field, made first when it is a
// new one: a page as [[its name]], a block as ((its id)). In the field's
// editor that ends the edit; on an outline line, editing goes on.
func (a *app) chooseRef(text string, it acItem) string {
	a.ac = nil
	var link string
	switch {
	case it.create:
		if err := a.createTypedPage(it.name, a.g.find(it.tag)); err != nil {
			a.notice = fmt.Sprintf("Could not create %q: %v", it.name, err)
			return text
		}
		link = "[[" + it.name + "]]"
	case it.b == nil:
		link = "[[" + it.name + "]]"
	default:
		id := a.blockID(it)
		if id == "" {
			return text
		}
		link = "((" + id + "))"
	}
	if e := a.supertagEdit; a.editing == nil {
		if e == nil {
			return text
		}
		a.putText(link, runeLen(link))
		e.done = 1
		return link
	}
	label, _, _ := strings.Cut(a.editing.Content, ":")
	s := label + ": " + link
	a.typing = false // the pick is its own step
	a.putText(s, runeLen(s))
	a.typing = false
	return s
}

// refName is what a reference value is known by, as shown: the linked
// page's name, the linked block's title, else the text.
func (a *app) refName(value string) string {
	if strings.TrimSpace(value) == "" {
		return ""
	}
	names := core.RefNames(value, a.blockByID)
	for i, n := range names {
		names[i] = plainRuns(restRuns(n, a.th, a.g.resolve, a.g.supertagName))
	}
	return strings.Join(names, ", ")
}

func (a *app) blockByID(id string) *core.Block {
	_, b := a.g.block(id)
	return b
}

// refTypeItems is the field type menu's submenu: which type a reference
// field takes.
func (a *app) refTypeItems(c *ui.Context, m *ui.Menu, p *pageState, def core.Field) {
	label := fieldTypeName(core.TypeRef)
	sub := m.Submenu(label, func(types *ui.Menu) {
		list := a.noteTypes()
		if len(list) == 0 {
			types.Item("No types yet").Disabled(true)
		}
		for _, t := range list {
			chosen := def.TypeOf() == core.TypeRef && strings.EqualFold(def.From, t.name)
			if types.Item(t.name).Checked(chosen).Chosen() && !chosen {
				a.finishSupertagEdit(true)
				a.setFieldType(p, def, core.TypeRef, nil, t.name)
				c.Invalidate()
			}
		}
	})
	sub.Content(propertyAction(label, core.TypeRef))
}
