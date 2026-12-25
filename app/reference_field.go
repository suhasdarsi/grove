package main

import (
	"fmt"
	"strings"
	"unicode"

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

// refTyped is what is being typed in a reference field.
type refTyped struct {
	to      string // the type it takes; "" when no reference field is edited
	query   string // the name looked for
	start   int    // a pick replaces the text from start
	tail    int    // to this many runes before its end
	list    bool   // the type's list belongs here
	linking bool   // [[, (( or @ is open at the caret
}

// refTyping reads the reference field being typed in, in its editor or on
// its line in the outline.
func (a *app) refTyping() (t refTyped) {
	from, untouched := 0, false // where the value starts; an editor as opened
	if e := a.supertagEdit; a.editing == nil {
		if !a.fieldCompletes() {
			return t
		}
		t.to = a.refType(a.cellDef(e.supertagCell))
		untouched = e.text == e.before
	} else {
		parent := a.parentOf(a.editing)
		f, isField := core.ReadField(a.text)
		if parent == nil || parent.Pre || !isField || strings.ContainsRune(a.text, '\n') {
			return t
		}
		for _, tag := range core.BlockTags(parent) {
			if t.to = a.refType(a.fieldDefOf(tag, f.Name)); t.to != "" {
				break
			}
		}
		from = runeLen(a.text[:strings.IndexByte(a.text, ':')]) + 1
	}
	if t.to == "" {
		return t
	}
	if !untouched {
		kind, _, ok := completionAt(a.text, a.caret)
		t.linking = ok && (kind == tokLink || kind == tokBlockRef || kind == tokAt)
	}
	r := []rune(a.text)
	start, end, ok := refSlot(r[from:], a.anchor-from, a.caret-from)
	if !ok {
		return t
	}
	start, end = start+from, end+from
	slot := string(r[start:end])
	t.start, t.tail = start, len(r)-end
	if !untouched { // as opened: everything of the type
		t.query = refQuery(slot)
	}
	done := wholeLink(slot) && a.caret == end
	if a.editing == nil {
		t.list = untouched || !done
		return t
	}
	// Only once something is typed: the arrows of a line passed through
	// stay the outline's.
	t.list = a.anchor == a.caret && a.caret >= from && (t.query != "" || t.linking) && !done
	return t
}

// refSlot is what a pick replaces in a reference field's value, with the
// selection from anchor to caret: the whole value when it holds one thing;
// among several, the link the caret is in, or the text between two commas
// that has no link. ok is false anywhere else: no one link is being edited.
func refSlot(v []rune, anchor, caret int) (start, end int, ok bool) {
	var links [][2]int
	commas := []int{-1} // those outside links, and the value's start
	for i := 0; i < len(v); i++ {
		if v[i] == ',' {
			commas = append(commas, i)
		}
		if i+1 >= len(v) {
			break
		}
		closer := map[string]string{"[[": "]]", "((": "))"}[string(v[i:i+2])]
		if closer == "" {
			continue
		}
		if inside, _, closed := strings.Cut(string(v[i+2:]), closer); closed {
			links = append(links, [2]int{i, i + 2 + runeLen(inside) + 2})
			i = links[len(links)-1][1] - 1
		}
	}
	trim := func(s, e int) (int, int) {
		for s < e && unicode.IsSpace(v[s]) {
			s++
		}
		for e > s && unicode.IsSpace(v[e-1]) {
			e--
		}
		return s, e
	}
	s, e := trim(0, len(v))
	if len(links) == 0 || len(links) == 1 && links[0] == [2]int{s, e} {
		return s, e, true // a name may hold commas
	}
	lo, hi := min(anchor, caret), max(anchor, caret)
	for _, l := range links {
		if lo > l[0] && hi < l[1] {
			return l[0], l[1], true
		}
	}
	commas = append(commas, len(v))
	for i := 1; i < len(commas); i++ {
		s, e := commas[i-1]+1, commas[i]
		if lo < s || hi > e {
			continue
		}
		for _, l := range links {
			if l[0] >= s && l[0] < e {
				return 0, 0, false
			}
		}
		if ts, te := trim(s, e); ts < te {
			return ts, te, true
		}
		return hi, hi, true // nothing there yet
	}
	return 0, 0, false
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

// updateRefList opens or updates the list of things of t's type that hold
// what is typed, with a new one when nothing has the name. It reports false,
// opening nothing, when [[, (( or @ is open and nothing of the type matches:
// the usual list is wanted then.
//
// A new one is never chosen for the person. Nor is any when nothing is
// typed, or when plain text is being edited in the field's editor: Enter
// then saves what is written.
func (a *app) updateRefList(t refTyped) bool {
	var all []acItem
	if ac := a.ac; ac != nil && ac.kind == tokRefField && ac.to == t.to {
		if ac.query == t.query && ac.linking == t.linking {
			ac.start, ac.tail = t.start, t.tail
			return true
		}
		all = ac.blocks
	}
	if all == nil {
		all = a.refChoices(t.to)
	}
	items := rankChoices(t.query, all, acPages+2)
	if len(items) == 0 && t.linking {
		return false
	}
	exact := len(items) > 0 && strings.EqualFold(items[0].name, t.query)
	if t.query != "" && !exact && a.pickerType(t.to) && a.newPageName(t.query) {
		items = append(items, acItem{name: t.query, tag: t.to, create: true})
	}
	chosen := 0
	if len(items) > 0 && items[0].create || !t.linking && (t.query == "" || a.editsPlainText()) {
		chosen = -1
	}
	a.ac = &completion{kind: tokRefField, to: t.to, query: t.query, start: t.start, tail: t.tail, linking: t.linking, items: items, blocks: all, chosen: chosen, reveal: true}
	return true
}

// editsPlainText is whether the field's editor opened on text with no link.
func (a *app) editsPlainText() bool {
	if a.editing != nil || a.supertagEdit == nil {
		return false
	}
	before := a.supertagEdit.before
	return strings.TrimSpace(before) != "" && !strings.Contains(before, "[[") && !strings.Contains(before, "((")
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
	placeTwins(out)
	return out
}

// chooseRef puts the chosen thing in place of what was typed, made first
// when it is a new one: a page as [[its name]], a block as ((its id)). In
// the field's editor that ends the edit; on an outline line, editing goes
// on.
func (a *app) chooseRef(text string, it acItem) string {
	ac := a.ac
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
	// Only what was being typed changes: other links stay.
	r := []rune(text)
	start := min(ac.start, len(r))
	end := max(start, len(r)-ac.tail)
	if start > 0 && (r[start-1] == ':' || r[start-1] == ',') {
		link = " " + link
	}
	out, at := string(r[:start])+link+string(r[end:]), start+runeLen(link)
	if e := a.supertagEdit; a.editing == nil {
		if e == nil {
			return text
		}
		a.putText(out, at)
		e.done = 1
		return out
	}
	a.typing = false // the pick is its own step
	a.putText(out, at)
	a.typing = false
	return out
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
