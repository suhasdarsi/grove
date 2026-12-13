package main

import (
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Pin edits only in the section where they began until the page is reopened.
type keptReference struct {
	p        *pageState
	unlinked bool
}

// refGroup is one page's blocks in the shown page's references: each
// shows with what is under it.
type refGroup struct {
	p      *pageState
	blocks []*core.Block
}

// references lists page t's references as flatten builds them:
// the linked ones by page, then the unlinked ones: counted always, listed
// once opened, and left out when there are none. Blocks edited there since the page was shown stay, so
// an edit that takes the link out does not take the block away under
// the caret.
func (a *app) references(t *pageState, add func(section int, g refGroup)) {
	name := strings.ToLower(t.name)
	a.refsGen = a.g.gen

	var pages []*pageState
	for p := range a.g.linked[name] {
		pages = append(pages, p)
	}
	pages = a.withKept(pages)
	groups, n := a.refGroups(t, false, pages, a.g.linked[name], func(b *core.Block) bool {
		return refersTo(b.PageRefs, name)
	})
	if n > 0 || len(groups) > 0 {
		a.items = append(a.items, item{kind: itemRefs, p: t, row: n})
		if !a.linkedClosed[t] {
			for _, g := range groups {
				add(0, g)
			}
		}
	}

	groups, n = a.refGroups(t, true, a.withKept(a.mentioning(name)), nil, func(b *core.Block) bool {
		return containsLower(b.Content, name) && !refersTo(b.PageRefs, name) // the cheap test first
	})
	if n == 0 && len(groups) == 0 {
		return // nothing mentions it unlinked: no empty section
	}
	a.items = append(a.items, item{kind: itemUnlinked, p: t, row: n})
	if !a.unlinkedOpen { // shut: its caption and count
		return
	}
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
func (a *app) refGroups(t *pageState, unlinked bool, pages []*pageState, want map[*pageState]int, match func(*core.Block) bool) (groups []refGroup, n int) {
	sortPages(pages)
	keptOn := map[*pageState]bool{}
	for _, k := range a.kept {
		keptOn[k.p] = true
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
				k := a.kept[b]
				if k.p == p && k.unlinked != unlinked {
					continue
				}
				if m || k.p == p {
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
	for _, k := range a.kept {
		p := k.p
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
	// A page is read again only when it was indexed since, or for another
	// name: a save reads its own page, not the graph's every block.
	was := a.mentionOf
	a.mentionOf = make(map[*pageState]mention, len(a.g.byName))
	for _, p := range a.g.byName {
		m, ok := was[p]
		if !ok || m.name != name || m.indexed != p.indexed {
			m = mention{name: name, indexed: p.indexed}
			walk(p.doc.Blocks, func(b *core.Block) {
				if !m.found && containsLower(b.Content, name) {
					m.found = true
				}
			})
		}
		a.mentionOf[p] = m
		if m.found {
			a.mentions = append(a.mentions, p)
		}
	}
	return append([]*pageState(nil), a.mentions...)
}

// mention is whether a page's text held a name, when it was last indexed.
type mention struct {
	name    string
	indexed int
	found   bool
}

// sortPages orders pages as the sidebar does: journals newest first,
// then pages by name. Each page's key is read once, not at each
// comparison; the comparisons answer as they would on the pages, so ties
// keep their order too.
func sortPages(ps []*pageState) {
	type keyed struct {
		p       *pageState
		journal bool
		key     string // a journal's rel, else the name in lower case
	}
	ks := make([]keyed, len(ps))
	for i, p := range ps {
		k := keyed{p: p, journal: p.journal(), key: p.rel}
		if !k.journal {
			k.key = strings.ToLower(p.name)
		}
		ks[i] = k
	}
	sort.Slice(ks, func(i, j int) bool {
		a, b := ks[i], ks[j]
		if a.journal != b.journal {
			return a.journal
		}
		if a.journal {
			return a.key > b.key
		}
		return a.key < b.key
	})
	for i, k := range ks {
		ps[i] = k.p
	}
}

func refersTo(refs []string, lower string) bool {
	for _, r := range refs {
		if lowerIs(r, lower) {
			return true
		}
	}
	return false
}

// lowerIs is strings.ToLower(s) == lower, comparing an ASCII s in place
// rather than lowering a copy.
func lowerIs(s, lower string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return strings.ToLower(s) == lower
		}
	}
	return len(s) == len(lower) && equalLowerASCII(s, lower)
}

func (a *app) refsLabel(c *ui.Context, it item) {
	th := a.th
	linked := it.kind == itemRefs
	label := plural(it.row, "linked reference")
	open := !a.linkedClosed[it.p]
	if !linked {
		label = plural(it.row, "unlinked reference")
		if it.row < 0 {
			label = "Unlinked references"
		}
		open = a.unlinkedOpen
	}
	top := float32(30)
	if !linked {
		top = 18
	}
	ui.Column(c).Padding(top, a.gut, 0, a.gut).Children(func() {
		bar := ui.Row(c).Height(a.controlHeight(38)).AlignItems(ui.Center).Gap(10).
			Role(ui.RoleButton).Focusable().Expanded(open).Label(label).Cursor(ui.CursorPointer)
		ink := th.text2
		bar.Transition(hoverMotion)
		if bar.Hovered() || bar.Focused() {
			ink = th.text
		}
		bar.Children(func() {
			a.tile(icon(pick(linked, "link", "search")), ink).element(c, 21)
			st := listText().w(600)
			st.size++
			st.line += 2
			st.on(ui.Text(c, label)).TextColor(th.text).SingleLine().Shrink(1).MinWidth(0)
			ui.Box(c).Grow(1)
			iconEl(c, pick(open, "chevron-down", "chevron-right"), ink)
		})
		if bar.Clicked() || bar.Shortcut(0, ui.KeyEnter) || bar.Shortcut(0, ui.KeySpace) {
			if open && a.editIn == a.sheet && a.editing != nil {
				if i, ok := a.rowOf[a.editing]; ok && a.rows[i].ref && a.rows[i].unlinked != linked {
					a.syncText(a.text)
					a.stopEditing()
				}
			}
			if linked {
				if a.linkedClosed == nil {
					a.linkedClosed = make(map[*pageState]bool)
				}
				a.linkedClosed[it.p] = open
			} else {
				a.unlinkedOpen = !open
			}
			a.version++
			c.Invalidate()
		}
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

// The source remains a link. Shift-click opens it alongside the note.
func (a *app) refPage(c *ui.Context, p *pageState) {
	th := a.th
	ui.Column(c).Padding(9, a.gut, 3, a.gut).Children(func() {
		t := ui.Row(c).AlignItems(ui.Center).AlignSelf(ui.Start).MaxWidthPercent(100).Gap(6).
			Padding(5, 8).Radius(6).Cursor(ui.CursorPointer).Background(th.hover.Alpha(0.55)).
			Label("From " + p.shownName()).Role(ui.RoleButton).Focusable().Tooltip(p.shownName() + " · Shift-click to open beside")
		if t.Hovered() || t.Focused() {
			t.Background(th.sideChosen)
		}
		t.Children(func() {
			a.pageIcon(c, p, th.link)
			listText().w(500).on(ui.Text(c, p.shownName())).SingleLine().MinWidth(0).Shrink(1).TextColor(th.link)
		})
		a.sourceLink(c, t, p, nil)
	})
}

// containsLower is strings.Contains(strings.ToLower(s), sub) for a sub
// already in lower case, without making the lower-case copy: references
// and mentions read every block of the graph. For an ASCII sub it jumps
// between the places its first letter appears, in either case
// (IndexByte), and compares the rest ignoring ASCII case; a sub past
// ASCII takes the copying path.
func containsLower(s, sub string) bool {
	if sub == "" {
		return true
	}
	for i := 0; i < len(sub); i++ {
		if sub[i] >= 0x80 {
			return strings.Contains(strings.ToLower(s), sub)
		}
	}
	lo, up := sub[0], sub[0]
	if 'a' <= lo && lo <= 'z' {
		up = lo - ('a' - 'A')
	}
	for len(s) >= len(sub) {
		i := strings.IndexByte(s, lo)
		if up != lo {
			if j := strings.IndexByte(s, up); j >= 0 && (i < 0 || j < i) {
				i = j
			}
		}
		if i < 0 || len(s)-i < len(sub) {
			return false
		}
		if equalLowerASCII(s[i+1:i+len(sub)], sub[1:]) {
			return true
		}
		s = s[i+1:]
	}
	return false
}

// equalLowerASCII is whether s, in ASCII lower case, is sub.
func equalLowerASCII(s, sub string) bool {
	for k := 0; k < len(sub); k++ {
		c := s[k]
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != sub[k] {
			return false
		}
	}
	return true
}
