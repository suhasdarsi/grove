package main

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// The search palette (DESIGN.md section 5): centered, 560 wide, at most
// 60% of the window's height, the elevated treatment; a 44px input row,
// one divider, then pages and blocks in the sidebar's row style, the
// characters that matched bold in accent.
const (
	palWidth    = 560
	palInput    = 44
	palRow      = 28
	palPages    = 8
	palBlocks   = 20
	palCommands = 5
	palHint     = "↑↓ to select, Enter to open" // DESIGN.md 0.9's footer
)

type palette struct {
	query  string
	gen    int
	reveal bool
	madeQ  string // the query the items were made for
	made   bool
	items  []palItem
	chosen int
	ref    ui.Ref
	done   int // 1 opens in the note, 2 beside it, -1 closes
}

const (
	palLabel = iota
	palPage
	palCreate
	palBlock
	palCommand // a command (commands.go): it runs
)

type palItem struct {
	kind  uint8
	name  string      // a page's name, a label, a block's first line
	p     *pageState  // a page, or a block's page
	b     *core.Block // a block
	match []int       // the runes of name that matched, in order
	cmd   string      // a command's id
}

func (a *app) openPalette() {
	a.dismissNavigation()
	if a.pal == nil {
		a.pal = &palette{}
	}
	a.pal.ref.Focus()
}

// search makes the palette's items for its query.
func (a *app) search() {
	pl := a.pal
	if pl.made && pl.madeQ == pl.query && pl.gen == a.g.gen {
		return
	}
	if pl.made && pl.madeQ == pl.query && pl.chosen >= 0 && pl.chosen < len(pl.items) {
		old := pl.items[pl.chosen]
		defer func() {
			for i, it := range pl.items {
				if it.kind == old.kind && it.p == old.p && it.b == old.b && it.name == old.name && it.cmd == old.cmd {
					pl.chosen = i
					return
				}
			}
			// A live update removed the selected result. Never open a different one.
			pl.done = 0
		}()
	}
	pl.gen, pl.reveal = a.g.gen, true
	pl.made, pl.madeQ = true, pl.query
	q := strings.ToLower(strings.Join(strings.Fields(pl.query), " ")) // spaced as names are, so "foo  bar" finds foo bar
	literal := strings.ToLower(strings.TrimSpace(pl.query))           // blocks are searched as typed
	pl.items = pl.items[:0]
	pl.chosen = 0
	if q == "" {
		for _, n := range a.recent {
			if p := a.g.find(n); p == nil || !p.exists && !p.dirty { // deleted, now or before a restart: only a file or a draft
				continue // deleted since: not a page to go back to
			}
			if len(pl.items) == 0 {
				pl.items = append(pl.items, palItem{kind: palLabel, name: "Recent"})
			}
			pl.items = append(pl.items, pageItem(n, a.g.find(n), nil, q))
		}
		pl.chosen = a.nextChoice(-1, 1)
		return
	}
	type hit struct {
		p     *pageState
		rank  int
		match []int
	}
	var hits []hit
	exact := false
	for lower, p := range a.g.byName {
		if !p.exists && !p.dirty && len(a.g.linked[lower]) == 0 {
			continue
		}
		rank, match := matchName(lower, q)
		if rank < 0 {
			continue
		}
		if rank == 0 {
			exact = true
		}
		hits = append(hits, hit{p, rank, match})
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].rank != hits[j].rank {
			return hits[i].rank < hits[j].rank
		}
		if len(hits[i].p.name) != len(hits[j].p.name) {
			return len(hits[i].p.name) < len(hits[j].p.name)
		}
		return strings.ToLower(hits[i].p.name) < strings.ToLower(hits[j].p.name)
	})
	if len(hits) > 0 {
		pl.items = append(pl.items, palItem{kind: palLabel, name: "Pages"})
	}
	for i, h := range hits {
		if i == palPages {
			break
		}
		pl.items = append(pl.items, pageItem(h.p.name, h.p, h.match, q))
	}
	// "Create page" is the last resort: it closes the list when anything real
	// matched, so Enter lands on the first real match.
	var create *palItem
	if typed := strings.Join(strings.Fields(pl.query), " "); !exact && !strings.Contains(typed, "[[") && !strings.Contains(typed, "]]") {
		create = &palItem{kind: palCreate, name: typed} // a name with [[ or ]] would break every link to it, as rename refuses
	}
	// The commands that apply now and match, as the menu bar names them.
	var cmds []palItem
	for _, c := range commands {
		if c.fixed || c.enabled != nil && !c.enabled(a) || len(cmds) >= palCommands {
			continue
		}
		if i := strings.Index(strings.ToLower(c.name), q); i >= 0 { // words, not scattered letters
			cmds = append(cmds, palItem{kind: palCommand, name: c.name, cmd: c.id, match: runeRange(strings.ToLower(c.name), i, len(q))})
		}
	}
	if len(cmds) > 0 {
		pl.items = append(pl.items, palItem{kind: palLabel, name: "Commands"})
		pl.items = append(pl.items, cmds...)
	}
	var blocks []palItem
	// A new journal can contain searchable text before its first autosave.
	files := a.fileList()
	var drafts []*pageState
	for p := range a.unsaved {
		if !p.exists && p.dirty && a.g.find(p.name) == p {
			drafts = append(drafts, p)
		}
	}
	if len(drafts) > 0 {
		sort.Slice(drafts, func(i, j int) bool { return drafts[i].rel < drafts[j].rel })
		files = append(drafts, files...)
	}
	for _, p := range files {
		walk(p.doc.Blocks, func(b *core.Block) {
			if len(blocks) >= palBlocks || b.Pre {
				return
			}
			if line, match := matchingLine(b.Content, literal); match != nil {
				blocks = append(blocks, palItem{kind: palBlock, name: line, p: p, b: b, match: match})
			}
		})
		if len(blocks) >= palBlocks {
			break
		}
	}
	if len(blocks) > 0 {
		pl.items = append(pl.items, palItem{kind: palLabel, name: "Blocks"})
		pl.items = append(pl.items, blocks...)
	}
	if create != nil { // under Pages: its own group when no page matched, not the blocks' or commands'
		switch {
		case len(hits) == 0:
			pl.items = append(pl.items, palItem{kind: palLabel, name: "Pages"})
		case len(cmds) > 0 || len(blocks) > 0: // the Pages group is above another one
			pl.items = append(pl.items, palItem{kind: palLabel, name: "New page"})
		}
		pl.items = append(pl.items, *create)
	}
	pl.chosen = a.nextChoice(-1, 1)
}

// Return the matching line, keeping the result anchored to its whole
// block. Compute offsets on the folded text so Unicode case changes
// that affect byte lengths still highlight the original runes.
func matchingLine(content, query string) (string, []int) {
	for line := range strings.SplitSeq(content, "\n") {
		lower := strings.ToLower(line)
		if i := strings.Index(lower, query); i >= 0 {
			return line, runeRange(lower, i, len(query))
		}
	}
	return "", nil
}

// pageItem is a page's row. A journal day reads as its title does (Dec 4,
// 2026), whatever the graph's date format, which still names the page; what
// matched is marked in the words shown.
func pageItem(name string, p *pageState, match []int, q string) palItem {
	if p != nil && p.journal() {
		name = p.shownName()
		match = nil
		if rank, shown := matchName(strings.ToLower(name), q); q != "" && rank >= 0 {
			match = shown
		}
	}
	return palItem{kind: palPage, name: name, p: p, match: match}
}

// matchName ranks how name (lower case) matches q: 0 the same, 1 a
// prefix, 2 inside it, 3 its characters in order (three or more); -1 no match. match is
// the runes that matched.
func matchName(name, q string) (rank int, match []int) {
	if i := strings.Index(name, q); i >= 0 {
		rank = 2
		switch {
		case name == q:
			rank = 0
		case i == 0:
			rank = 1
		}
		return rank, runeRange(name, i, len(q))
	}
	qr := []rune(q)
	k := 0
	for i, r := range []rune(name) {
		if k < len(qr) && r == qr[k] {
			match = append(match, i)
			k++
		}
	}
	if k < len(qr) || len(qr) < 3 { // two letters in order match too much
		return -1, nil
	}
	return 3, match
}

// runeRange is the runes of s from byte i for n bytes.
func runeRange(s string, i, n int) []int {
	start := utf8.RuneCountInString(s[:i])
	count := utf8.RuneCountInString(s[i : i+n])
	out := make([]int, count)
	for k := range out {
		out[k] = start + k
	}
	return out
}

// nextChoice is the next item from i in direction d that can be chosen.
func (a *app) nextChoice(i, d int) int {
	items := a.pal.items
	for j := i + d; j >= 0 && j < len(items); j += d {
		if items[j].kind != palLabel {
			return j
		}
	}
	if i >= 0 && i < len(items) {
		return i
	}
	return -1
}

// paletteCommit acts on a key the palette took, between frames.
func (a *app) paletteCommit() {
	if a.pal == nil || a.pal.done == 0 {
		return
	}
	done := a.pal.done
	if done < 0 {
		a.pal = nil
		return
	}
	a.search()
	if a.pal.done == 0 {
		return
	}
	a.pal.done = 0
	if i := a.pal.chosen; i >= 0 && i < len(a.pal.items) {
		it := a.pal.items[i]
		if done == 2 && it.kind == palCommand {
			return
		}
		a.openChoice(it, done == 2)
	}
}

// openItem opens what an item names and closes the palette: a page, a
// new page (written on its first edit), or a block's page zoomed on it.
func (a *app) openItem(it palItem) { a.openChoice(it, false) }

func (a *app) openChoice(it palItem, beside bool) {
	a.pal = nil
	open := func(p *pageState, path []int) {
		if beside {
			a.pushPane(paneEntry{p: p, path: path})
			a.outline.Focus()
		} else {
			a.navigate(place{p: p, zoom: path})
		}
	}
	switch it.kind {
	case palPage, palCreate:
		p := it.p
		if p == nil {
			p = a.g.page(it.name)
		}
		if beside {
			open(p, nil)
		} else {
			a.navigate(a.pagePlace(p))
		}
	case palBlock:
		if path := it.p.doc.PathOf(it.b); path != nil {
			open(it.p, path)
		}
	case palCommand: // next frame, as a menu's would
		a.menuRan = append(a.menuRan, it.cmd)
	}
}

func (a *app) paletteView(c *ui.Context) {
	pl := a.pal
	if pl == nil {
		return
	}
	th := a.th
	a.search()
	w, h := c.Size()
	ui.Overlay(c, func() {
		scrim := ui.Box(c.Key("scrim")).Absolute().Left(0).Top(0).Size(w, h)
		if scrim.Clicked() {
			pl.done = -1
			c.Invalidate()
		}
		maxH := h * 0.6
		top := max((h-maxH)/2-h*0.08, 24)
		safe, right, bottom, left := c.SafeArea()
		width := min(float32(palWidth), w-left-right-20)
		if a.phone || onIOS {
			top = safe + 10
			maxH = h - bottom - top - 10
		}
		panel := typed(ui.Column(c.Key("palette"))).Label("Search").Absolute().Left(left+(w-left-right-width)/2).Top(top).Width(width).MaxHeight(maxH).
			Background(th.raised).Radius(12).Shadow(0, 6, 20, 0, th.shadow).Transition(popMotion)
		panel.Children(func() {
			ui.Row(c).Height(palInput).PaddingX(16).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.TextInputBase(c.Key("query"), &pl.query).Bind(&pl.ref).Label("search").Grow(1).
					Font(uiFace).FontSize(listText().size).LineHeight(listText().lh()).TextColor(th.text).CaretColor(th.accent).SelectionColor(th.textSel).FocusRingColor(th.accent).
					Placeholder("Search pages and blocks").PlaceholderColor(th.text2).
					OnTextKey(func(k ui.TextKey) bool {
						pl.query = k.Text()
						a.search()
						switch {
						case k.Key == ui.KeyDown && k.Mods == 0:
							pl.chosen = a.nextChoice(pl.chosen, 1)
							pl.reveal = true
						case k.Key == ui.KeyUp && k.Mods == 0:
							pl.chosen = a.nextChoice(pl.chosen, -1)
							pl.reveal = true
						case k.Key == ui.KeyEnter && k.Mods == ui.Shift:
							pl.done = 2
						case k.Key == ui.KeyEnter && k.Mods == 0:
							pl.done = 1
						case k.Key == ui.KeyEscape && k.Mods == 0:
							pl.done = -1
						default:
							return false
						}
						return true
					})
			})
			ui.Box(c).Height(4).Shrink(0)
			if len(pl.items) == 0 {
				a.emptyResult(c, "search", pick(pl.query == "", "No recent pages", "No pages or blocks match"))
				return
			}
			ui.Scroll(c.Key("results")).Shrink(1).Children(func() {
				ui.Column(c).Padding(6, 12, 6, 6).Children(func() {
					for i, it := range pl.items {
						a.paletteRow(c.Key(i), i, it)
					}
				})
			})
			ui.Box(c).Height(4).Shrink(0)
			if a.phone {
				if a.button(c, "cancel search", "Cancel", false).AlignSelf(ui.End).Margin(4, 8).Clicked() {
					pl.done = -1
					c.Invalidate()
				}
				return
			}
			ui.Row(c).Padding(8, 16).Gap(10).AlignItems(ui.Center).Background(th.hover.Alpha(.35)).Shrink(0).Children(func() {
				tsCaption.on(ui.Text(c.Key("hint"), palHint)).TextColor(th.text2).Grow(1)
				if pl.chosen >= 0 && pl.items[pl.chosen].kind != palCommand {
					tsCaption.on(ui.Text(c, "⇧Enter in sidebar")).TextColor(th.text2)
				}
			})
		})
		if pl.done != 0 {
			c.Invalidate()
		}
	})
}

func (a *app) paletteRow(c *ui.Context, i int, it palItem) {
	th := a.th
	pl := a.pal
	if it.kind == palLabel {
		tsCaption.on(ui.Text(c, it.name)).
			TextColor(th.text2).Padding(pick(i == 0, float32(4), 12), 12, 4, 12)
		return
	}
	r := ui.Row(c).Height(a.controlHeight(palRow)).MinWidth(0).ClipX().PaddingX(12).AlignItems(ui.Center).Radius(8).Gap(10).Transition(hoverMotion)
	r.Cursor(ui.CursorPointer)
	if i == pl.chosen && pl.reveal {
		r.ScrollIntoView()
		pl.reveal = false
	}
	if i == pl.chosen {
		r.Background(th.text.Alpha(.10))
	} else if r.Hovered() {
		r.Background(th.hover)
	}
	r.Children(func() {
		name := "file-text"
		switch {
		case it.kind == palCreate:
			name = "plus"
		case it.kind == palBlock:
			name = "text"
		case it.kind == palCommand:
			name = "keyboard"
		case it.p != nil && it.p.journal():
			name = "calendar-days"
		}
		if it.p != nil && (name == "file-text" || name == "calendar-days") {
			a.pageIcon(c, it.p, th.text2)
		} else {
			iconEl(c, name, th.text2)
		}
		switch it.kind {
		case palCreate:
			ui.RichText(c, []ui.Span{
				{Text: "Create page ", Color: th.text2},
				{Text: it.name, Color: th.text, Weight: 500},
			}...).FontSize(listText().size).LineHeight(listText().lh()).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		case palBlock: // as the outline draws it: the task box, chips, colors
			lh := listText().line
			if m := marker(it.name); m != "" {
				ui.Box(c.Key("task")).Size(taskBox, lh).Shrink(0).Label(m).
					Draw(func(p *ui.Painter, rc ui.Rect) { drawTaskBox(p, rc, lh, m, th) })
			}
			runs := restRuns(it.name, th, a.g.resolve, a.g.supertagName)
			displayed, tiles := a.mentionRuns(runs, listText().size)
			result := ui.RichText(c, matchRuns(displayed, it.match, th)...)
			if len(tiles) > 0 {
				result.DrawObjects(tiles.paint).Label(plainRuns(runs))
			}
			result.FontSize(listText().size).LineHeight(listText().lh()).SingleLine().Grow(1).Shrink(1).MinWidth(0)
			tsCaption.on(ui.Text(c, it.p.shownName())).TextColor(th.text2).SingleLine().MaxWidth(pick[float32](a.phone, 80, 160)).Shrink(0)
		default:
			ui.RichText(c, matchSpans(it.name, it.match, th)...).FontSize(listText().size).LineHeight(listText().lh()).SingleLine().Grow(1).Shrink(1).MinWidth(0)
			if it.kind == palCommand {
				tsCaption.on(ui.Text(c, a.binding(it.cmd).label())).TextColor(th.text2).SingleLine().Shrink(0)
			}
		}
	})
	if r.Clicked() {
		pl.chosen = i
		pl.done = pick(r.ClickModifiers()&ui.Shift != 0, 2, 1)
		c.Invalidate()
	}
}

// matchRuns is a block's runs at rest with the source runes at match
// in accentText at 600, where a run shows its source as written.
func matchRuns(runs []run, match []int, th *theme) []ui.Span {
	at := map[int]bool{}
	for _, m := range match {
		at[m] = true
	}
	var out []ui.Span
	for _, r := range runs {
		text := []rune(r.span.Text)
		if len(match) == 0 || len(text) != r.src1-r.src0 {
			out = append(out, r.span)
			continue
		}
		from := 0
		for k := 1; k <= len(text); k++ {
			if k < len(text) && at[r.src0+k] == at[r.src0+from] {
				continue
			}
			sp := r.span
			sp.Text = string(text[from:k])
			if at[r.src0+from] {
				sp.Color, sp.Weight = th.accentText, 600
			}
			out = append(out, sp)
			from = k
		}
	}
	return out
}

// matchSpans draws s with the runes at match in accentText at 600.
func matchSpans(s string, match []int, th *theme) []ui.Span {
	var spans []ui.Span
	at := map[int]bool{}
	for _, m := range match {
		at[m] = true
	}
	var cur strings.Builder
	curOn := false
	flush := func() {
		if cur.Len() == 0 {
			return
		}
		sp := ui.Span{Text: cur.String(), Color: th.text}
		if curOn {
			sp.Color, sp.Weight = th.accentText, 600
		}
		spans = append(spans, sp)
		cur.Reset()
	}
	i := 0
	for _, r := range s {
		if at[i] != curOn {
			flush()
			curOn = at[i]
		}
		cur.WriteRune(r)
		i++
	}
	flush()
	return spans
}
