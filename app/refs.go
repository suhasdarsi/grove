package main

import (
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// refGroup is one page's blocks in the shown page's references: each
// shows with what is under it.
type refGroup struct {
	p      *pageState
	blocks []*core.Block
}

// references lists page t's references as flatten builds them:
// the linked ones by page, then the unlinked ones, which are made only
// once opened. Blocks edited there since the page was shown stay, so
// an edit that takes the link out does not take the block away under
// the caret.
//
// On a day of the journal, skip holds the days loaded: a block is one row,
// so one from a day shown stays in its day; and there are no unlinked
// references.
func (a *app) references(t *pageState, skip map[*pageState]bool, add func(section int, g refGroup)) {
	name := strings.ToLower(t.name)
	a.refsGen = a.g.gen

	var pages []*pageState
	for p := range a.g.linked[name] {
		if !skip[p] {
			pages = append(pages, p)
		}
	}
	pages = a.withKept(pages)
	groups, n := a.refGroups(t, pages, func(b, parent *core.Block) bool {
		if parent != nil && agentNoteID(t) != "" {
			field, ok := readSupertagField(firstLine(b.Content))
			_, tags := agentTags(parent)
			if ok && tags == 1 && strings.EqualFold(field.name, agentField) && strings.EqualFold(agentItemTarget(parent), name) {
				return false // Listed on the agent note under its Supertag instead.
			}
		}
		return refersTo(b.PageRefs, name)
	})
	if n > 0 || len(groups) > 0 {
		a.items = append(a.items, item{kind: itemRefs, p: t, row: n})
		for _, g := range groups {
			add(0, g)
		}
	}

	if skip != nil {
		return
	}
	if !a.unlinkedOpen {
		a.items = append(a.items, item{kind: itemUnlinked, p: t, row: -1})
		return
	}
	groups, n = a.refGroups(t, a.withKept(a.mentioning(name)), func(b, _ *core.Block) bool {
		return !refersTo(b.PageRefs, name) && strings.Contains(strings.ToLower(b.Content), name)
	})
	a.items = append(a.items, item{kind: itemUnlinked, p: t, row: n})
	for _, g := range groups {
		add(1, g)
	}
}

// refGroups finds, on each page but the shown one, the blocks that match
// (and the kept ones), not looking under a block found: it shows with
// its children. n counts the matches.
func (a *app) refGroups(t *pageState, pages []*pageState, match func(*core.Block, *core.Block) bool) (groups []refGroup, n int) {
	sortPages(pages)
	for _, p := range pages {
		if p == t {
			continue
		}
		var bs []*core.Block
		var find func([]*core.Block, *core.Block)
		find = func(blocks []*core.Block, parent *core.Block) {
			for _, b := range blocks {
				if b.Pre {
					continue
				}
				m := match(b, parent)
				if m || a.kept[b] == p {
					if m {
						n++
					}
					bs = append(bs, b)
					continue
				}
				find(b.Children, b)
			}
		}
		find(p.doc.Blocks, nil)
		if len(bs) > 0 {
			groups = append(groups, refGroup{p, bs})
		}
	}
	return groups, n
}

// withKept adds the pages of kept blocks to pages.
func (a *app) withKept(pages []*pageState) []*pageState {
	have := map[*pageState]bool{}
	for _, p := range pages {
		have[p] = true
	}
	for _, p := range a.kept {
		if !have[p] {
			have[p] = true
			pages = append(pages, p)
		}
	}
	return pages
}

// mentioning lists the pages whose text holds name, for the unlinked
// references: the one scan of the graph, made again only when the index
// changes.
func (a *app) mentioning(name string) []*pageState {
	key := name + "|" + strconv.Itoa(a.g.gen)
	if key == a.mentionsKey {
		return append([]*pageState(nil), a.mentions...)
	}
	a.mentionsKey = key
	a.mentions = a.mentions[:0]
	for _, p := range a.g.byName {
		found := false
		walk(p.doc.Blocks, func(b *core.Block) {
			if !found && strings.Contains(strings.ToLower(b.Content), name) {
				found = true
			}
		})
		if found {
			a.mentions = append(a.mentions, p)
		}
	}
	return append([]*pageState(nil), a.mentions...)
}

// sortPages orders pages as the sidebar does: journals newest first,
// then pages by name.
func sortPages(ps []*pageState) {
	sort.Slice(ps, func(i, j int) bool {
		a, b := ps[i], ps[j]
		if a.journal() != b.journal() {
			return a.journal()
		}
		if a.journal() {
			return a.rel > b.rel
		}
		return strings.ToLower(a.name) < strings.ToLower(b.name)
	})
}

func refersTo(refs []string, lower string) bool {
	for _, r := range refs {
		if strings.ToLower(r) == lower {
			return true
		}
	}
	return false
}

// refsLabel is a references section's caption over a full-width divider. The
// unlinked one opens and closes its section.
func (a *app) refsLabel(c *ui.Context, it item) {
	th := a.th
	var label string
	switch {
	case it.kind == itemRefs:
		label = plural(it.row, "linked reference")
	case it.row < 0:
		label = "Unlinked references"
	default:
		label = plural(it.row, "unlinked reference")
	}
	top := float32(48)
	if it.kind == itemUnlinked || a.journal { // under a day, they stay with it
		top = 32
	}
	col := ui.Column(c).Padding(top, a.gut, 8, a.gut).Gap(8)
	col.Children(func() {
		t := tsCaption.on(ui.Text(c, label)).TextColor(th.text2)
		if it.kind == itemUnlinked {
			t.Cursor(ui.CursorPointer)
			if t.Hovered() {
				t.TextColor(th.text)
			}
			if t.Clicked() {
				a.unlinkedOpen = !a.unlinkedOpen
				a.version++
			}
		}
		ui.Box(c).Height(1).Background(th.divider)
	})
}

func plural(n int, s string) string {
	if n == 1 {
		return "1 " + s
	}
	return strconv.Itoa(n) + " " + s + "s"
}

// refPage names a page in the references, in link color; clicking it
// opens the page.
func (a *app) refPage(c *ui.Context, p *pageState) {
	t := tsUI.w(500).on(ui.Text(c, p.name)).TextColor(a.th.link).
		Padding(16, a.gut, 4, a.gut).Cursor(ui.CursorPointer).
		Label("From " + p.name)
	if t.Clicked() {
		a.goTo = &place{p: p}
		c.Invalidate()
	}
}
