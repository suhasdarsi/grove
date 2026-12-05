package main

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

func linkEndingAt(text string, caret int) string {
	for _, t := range tokenize(text) {
		if t.kind == tokLink && t.end+2 == caret {
			return strings.TrimSpace(t.target)
		}
	}
	return ""
}

// closeTypedLink accepts typed closers as well as the ones Grove paired
// for the user. Typing over an automatic bracket advances the caret.
func (a *app) closeTypedLink(c *ui.Context, prev, text string, caret int) bool {
	before := []rune(prev)
	if at := caret - 1; at < len(before) && before[at] == ']' {
		if name := linkEndingAt(prev, caret); name != "" {
			a.putText(prev, caret)
			a.offerLinkType(name, prev, caret)
			c.Invalidate()
			return true
		}
		if name := linkEndingAt(prev, caret+1); name != "" {
			a.putText(prev, caret)
			c.Invalidate()
			return true
		}
	}
	if name := linkEndingAt(text, caret); name != "" {
		a.offerLinkType(name, text, caret)
	}
	return false
}

func (a *app) newLinkTarget(name string) bool {
	if name == "" || strings.ContainsAny(name, "[]\r\n") || strings.HasPrefix(core.PageFileFor(name, a.g.dateFmt), "journals/") {
		return false
	}
	p := a.g.find(name)
	return p == nil || p != a.cur && !p.exists && !p.unsaved()
}

// A link alone can be saved before the user leaves its closing brackets.
// Ignore that occurrence when checking whether the target is new.
func (a *app) linkPreviouslyUsed(name, text string) bool {
	for p, n := range a.g.linked[strings.ToLower(name)] {
		if p != a.cur || n > 1 {
			return true
		}
		found := false
		walk(p.doc.Blocks, func(b *core.Block) {
			if b != a.editing {
				for _, ref := range b.PageRefs {
					found = found || strings.EqualFold(ref, name)
				}
			}
		})
		if found {
			return true
		}
	}
	n := 0
	for _, t := range tokenize(text) {
		if t.kind == tokLink && strings.EqualFold(strings.TrimSpace(t.target), name) {
			n++
		}
	}
	return n > 1
}

func (a *app) offerLinkType(name, text string, caret int) {
	if !a.newLinkTarget(name) || a.linkPreviouslyUsed(name, text) {
		return
	}
	var types []acItem
	for _, p := range a.g.byName {
		if p.template {
			types = append(types, acItem{name: p.name, p: p})
		}
	}
	if len(types) == 0 {
		return
	}
	sort.Slice(types, func(i, j int) bool {
		return strings.ToLower(types[i].name) < strings.ToLower(types[j].name)
	})
	a.acShut = text
	a.ac = &completion{kind: tokLinkType, start: caret, target: name, chosen: len(types),
		items: append(types, acItem{name: "Just link"})}
}

func (ac *completion) revealType() {
	if ac.kind == tokLinkType && ac.chosen < len(ac.items)-1 {
		ac.list.ScrollIntoView(ac.chosen)
	}
}

func (a *app) linkTypeChoices(c *ui.Context, ac *completion) {
	tsCaption.on(ui.Text(c.Key("type title"), "Choose type for "+ac.target)).
		TextColor(a.th.text2).Height(acHeadH).Padding(6, 8, 0, 8).SingleLine().Shrink(0)
	row := func(i int) {
		it := ac.items[i]
		r := ui.Row(c.Key(i)).Height(acRowH).PaddingX(8).Gap(8).AlignItems(ui.Center).Radius(6).
			Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(it.name)
		if i == ac.chosen || r.Hovered() {
			r.Background(a.th.hover)
		}
		r.Children(func() {
			if it.p == nil {
				iconEl(c, "link", a.th.text2)
			} else {
				a.tagIcon(c, it.name, 16, a.th.text2)
			}
			tsUI.on(ui.Text(c, it.name)).TextColor(a.th.text).SingleLine().Grow(1)
		})
		if r.Clicked() {
			a.selectCompletion(a.text, a.caret, it)
			if a.editing != nil {
				a.ref(a.editing).Focus()
			}
			c.Invalidate()
		}
	}
	last := len(ac.items) - 1
	ui.List(c.Key("link types"), &ac.list, last, row).Height(float32(min(acTypeRows, last) * acRowH))
	row(last)
}

// Create a header with the chosen tag. The regular page view exposes
// its fields on demand, even before their lines are written.
func (a *app) createTypedLinkPage(name string, definition *pageState) {
	if !a.newLinkTarget(name) {
		a.notice = fmt.Sprintf("Could not set the link's type: %q already exists.", name)
		return
	}
	if templateBlock(definition) == nil {
		a.notice = fmt.Sprintf("Could not set the link's type: %s has no template.", definition.name)
		return
	}
	rel, err := a.tagPageFile(name, a.g.find(name))
	if err != nil {
		a.notice = "Could not set the link's type: " + err.Error()
		return
	}
	doc := core.ParseBytes(nil)
	if _, err := core.AddPageTag(doc, definition.name, func(string) []core.Field { return nil }); err != nil {
		a.notice = "Could not set the link's type: " + err.Error()
		return
	}
	if _, err := core.WriteBacked(a.dir, rel, nil, false, core.Serialize(doc), a.clock()); err != nil {
		a.notice = "Could not create the linked note: " + err.Error()
		return
	}
	f := pageFile{name: name, rel: rel}
	st, err := stampOf(filepath.Join(a.dir, filepath.FromSlash(rel)))
	if err != nil {
		a.notice = "Could not read the new linked note: " + err.Error()
		return
	}
	a.added(f, st)
	a.notice = fmt.Sprintf("Created %q as %s.", name, definition.name)
}
