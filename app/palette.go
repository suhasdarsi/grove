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
	madeQ  string // the query the items were made for
	made   bool
	items  []palItem
	chosen int
	ref    ui.Ref
	done   int // from a key: 1 opens the chosen item, -1 closes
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
	if a.pal == nil {
		a.pal = &palette{}
	}
	a.pal.ref.Focus()
}

// search makes the palette's items for its query.
func (a *app) search() {
	pl := a.pal
	if pl.made && pl.madeQ == pl.query {
		return
	}
	pl.made, pl.madeQ = true, pl.query
	q := strings.ToLower(strings.TrimSpace(pl.query))
	pl.items = pl.items[:0]
	pl.chosen = 0
	if q == "" {
		for _, n := range a.recent {
			if len(pl.items) == 0 {
				pl.items = append(pl.items, palItem{kind: palLabel, name: "Recent"})
			}
			pl.items = append(pl.items, palItem{kind: palPage, name: n, p: a.g.find(n)})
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
		if !p.exists && len(a.g.linked[lower]) == 0 {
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
		pl.items = append(pl.items, palItem{kind: palPage, name: h.p.name, p: h.p, match: h.match})
	}
	// "Create page" is the last resort: it closes the list when anything real
	// matched, so Enter lands on the first real match.
	var create *palItem
	if !exact {
		typed := strings.Join(strings.Fields(pl.query), " ")
		create = &palItem{kind: palCreate, name: typed}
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
	for _, p := range a.fileList() {
		walk(p.doc.Blocks, func(b *core.Block) {
			if len(blocks) >= palBlocks || b.Pre {
				return
			}
			first, _, _ := strings.Cut(b.Content, "\n")
			lower := strings.ToLower(first)
			i := strings.Index(lower, q)
			if i < 0 {
				return
			}
			blocks = append(blocks, palItem{kind: palBlock, name: first, p: p, b: b, match: runeRange(lower, i, len(q))})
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
	a.pal.done = 0
	if done < 0 {
		a.pal = nil
		return
	}
	a.search()
	if i := a.pal.chosen; i >= 0 && i < len(a.pal.items) {
		a.openItem(a.pal.items[i])
	}
}

// openItem opens what an item names and closes the palette: a page, a
// new page (written on its first edit), or a block's page zoomed on it.
func (a *app) openItem(it palItem) {
	a.pal = nil
	switch it.kind {
	case palPage, palCreate:
		p := it.p
		if p == nil {
			p = a.g.page(it.name)
		}
		a.navigate(place{p: p})
	case palBlock:
		if path := it.p.doc.PathOf(it.b); path != nil {
			a.navigate(place{p: it.p, zoom: path})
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
		panel := typed(ui.Column(c.Key("palette"))).Label("Search").Absolute().Left((w-palWidth)/2).Top(top).Width(palWidth).MaxHeight(maxH).
			Background(th.raised).Radius(12).Border(0.5, th.border).Shadow(0, 6, 20, 0, th.shadow).Transition(popMotion)
		panel.Children(func() {
			ui.Row(c).Height(palInput).PaddingX(16).AlignItems(ui.Center).Shrink(0).Children(func() {
				in := ui.TextInputBase(c.Key("query"), &pl.query).Bind(&pl.ref).Label("search").Grow(1).
					Font(uiFace).FontSize(tsBody.size).LineHeight(tsBody.lh()).TextColor(th.text).CaretColor(th.accent).SelectionColor(th.textSel).FocusRingColor(th.accent).
					Placeholder("Search pages and blocks").PlaceholderColor(th.text2).
					OnTextKey(func(k ui.TextKey) bool {
						pl.query = k.Text()
						a.search()
						switch {
						case k.Key == ui.KeyDown && k.Mods == 0:
							pl.chosen = a.nextChoice(pl.chosen, 1)
						case k.Key == ui.KeyUp && k.Mods == 0:
							pl.chosen = a.nextChoice(pl.chosen, -1)
						case k.Key == ui.KeyEnter && k.Mods == 0:
							pl.done = 1
						case k.Key == ui.KeyEscape && k.Mods == 0:
							pl.done = -1
						default:
							return false
						}
						return true
					})
				_ = in
			})
			ui.Box(c).Height(1).Shrink(0).Background(th.divider)
			if len(pl.items) == 0 {
				tsUI.on(ui.Text(c.Key("none"), pick(pl.query == "", "No recent pages", "No pages or blocks match"))).
					TextColor(th.text2).Padding(14, 16)
				return
			}
			ui.Scroll(c.Key("results")).Shrink(1).Children(func() {
				ui.Column(c).Padding(6).Children(func() {
					for i, it := range pl.items {
						a.paletteRow(c.Key(i), i, it)
					}
				})
			})
			ui.Box(c).Height(1).Shrink(0).Background(th.divider)
			tsCaption.on(ui.Text(c.Key("hint"), palHint)).TextColor(th.text2).Padding(8, 16).Shrink(0)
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
	r := ui.Row(c).Height(palRow).MinWidth(0).ClipX().PaddingX(12).AlignItems(ui.Center).Radius(8).Gap(10).Transition(hoverMotion)
	if i == pl.chosen || r.Hovered() {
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
		iconEl(c, name, th.text2)
		switch it.kind {
		case palCreate:
			ui.RichText(c, atWeight([]ui.Span{
				{Text: "Create page ", Color: th.text2},
				{Text: it.name, Color: th.text, Weight: 500},
			})...).FontSize(tsUI.size).LineHeight(tsUI.lh()).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		case palBlock: // as the outline draws it: the task box, chips, colors
			lh := tsUI.line
			if m := marker(it.name); m != "" {
				ui.Box(c.Key("task")).Size(taskBox, lh).Shrink(0).Label(m).
					Draw(func(p *ui.Painter, rc ui.Rect) { drawTaskBox(p, rc, lh, m, th) })
			}
			runs := restRuns(it.name, th, a.g.resolve, a.g.supertagName)
			ui.RichText(c, atWeight(matchRuns(runs, it.match, th))...).FontSize(tsUI.size).LineHeight(tsUI.lh()).SingleLine().Grow(1).Shrink(1).MinWidth(0)
			tsCaption.on(ui.Text(c, it.p.name)).TextColor(th.text2).SingleLine().MaxWidth(160).Shrink(0)
		default:
			ui.RichText(c, atWeight(matchSpans(it.name, it.match, th))...).FontSize(tsUI.size).LineHeight(tsUI.lh()).SingleLine().Grow(1).Shrink(1).MinWidth(0)
			if it.kind == palCommand {
				tsCaption.on(ui.Text(c, a.binding(it.cmd).label())).TextColor(th.text2).SingleLine().Shrink(0)
			}
		}
	})
	if r.Clicked() {
		pl.chosen = i
		pl.done = 1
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
