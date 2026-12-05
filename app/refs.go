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
	groups, n := a.refGroups(t, pages, a.g.linked[name], func(b *core.Block) bool {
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
	groups, n = a.refGroups(t, a.withKept(a.mentioning(name)), nil, func(b *core.Block) bool {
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
//
// want, when given, is how many references to the page the index holds
// for each page: every matching block holds one at least, so on a page
// saved since (its index is current) and with no kept blocks, the walk
// stops once it has found that many.
func (a *app) refGroups(t *pageState, pages []*pageState, want map[*pageState]int, match func(*core.Block) bool) (groups []refGroup, n int) {
	sortPages(pages)
	keptOn := map[*pageState]bool{}
	for _, p := range a.kept {
		keptOn[p] = true
	}
	for _, p := range pages {
		if p == t {
			continue
		}
		var bs []*core.Block
		left := -1 // matches still to find; -1, walk the whole page
		if w := want[p]; w > 0 && !p.unsaved() && !keptOn[p] {
			left = w
		}
		var find func([]*core.Block)
		find = func(blocks []*core.Block) {
			for _, b := range blocks {
				if left == 0 {
					return
				}
				if b.Pre {
					continue
				}
				m := match(b)
				if m || a.kept[b] == p {
					if m {
						n++
						if left > 0 {
							left--
						}
					}
					bs = append(bs, b)
					continue
				}
				find(b.Children)
			}
		}
		find(p.doc.Blocks)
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
		t := labelText(c, label).TextColor(th.text2)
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

// labelText is a section label: caption type, or in a theme with
// capsLabels small capitals, tracked.
func labelText(c *ui.Context, s string) ui.Element {
	if look.capsLabels {
		return tsCaption.on(ui.Text(c, strings.ToUpper(s))).LetterSpacing(0.08 * tsCaption.size)
	}
	return tsCaption.on(ui.Text(c, s))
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
