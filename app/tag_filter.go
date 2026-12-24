package main

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// filterBlocks is how many of a result's blocks the filter reads.
const filterBlocks = 8

// tagFilterControl is the filter of a tag's results: a button that opens
// a field; what is typed keeps the results that hold it (filterResults). Esc clears and closes it.
func (a *app) tagFilterControl(c *ui.Context, tag string, sans bool) bool {
	th := a.th
	if a.tagFilterFor != strings.ToLower(tag) {
		a.tagFilterFor, a.tagFilter, a.tagFilterOn = strings.ToLower(tag), "", false
	}
	if !a.tagFilterOn {
		if b := a.toolButton(c, "filter", "search", "Filter", "Filter", false); b.Clicked() || b.Shortcut(0, ui.KeyEnter) {
			a.tagFilterOn = true
			a.tagFilterRef.Focus()
			c.Invalidate()
		}
		return false
	}
	before := a.tagFilter
	submit := false
	ui.Row(c.Key("filter field")).Height(28).Width(200).Shrink(1).MinWidth(120).PaddingX(8).Gap(6).AlignItems(ui.Center).
		Radius(6).Background(th.hover).Children(func() {
		iconEl(c, "search", th.text2)
		in := ui.TextInputBase(c.Key("filter"), &a.tagFilter).Bind(&a.tagFilterRef).Label("Filter #" + tag).Grow(1).MinWidth(0).
			Font(pick(sans, faceName(faceSans), uiFace)).FontSize(tsUI.size).LineHeight(tsUI.lh()).TextColor(th.text).CaretColor(th.accent).SelectionColor(th.textSel).
			Placeholder("Filter").PlaceholderColor(th.text3).
			OnTextKey(func(k ui.TextKey) bool {
				a.tagFilter = k.Text()
				if k.Key == ui.KeyEscape && k.Mods == 0 {
					k.SetText("")
					a.tagFilter, a.tagFilterOn = "", false
				}
				c.Invalidate()
				return k.Key == ui.KeyEscape
			})
		submit = in.Submitted()
		if a.tagFilter != "" {
			if a.iconButton(c, "clear filter", "x", "Clear filter", true).Clicked() {
				a.tagFilter = ""
				a.tagFilterRef.Focus()
				c.Invalidate()
			}
		}
	})
	if before != a.tagFilter {
		a.supertagNodes.ScrollTo(0, ui.Start)
		c.Invalidate()
	}
	return submit
}

// filterResults keeps the results whose title, text or property holds the
// filter's words, in their order; all of them while it is empty. Kept
// until the next edit or another filter.
func (a *app) filterResults(tag string, rows []taggedBlock) []taggedBlock {
	q := strings.ToLower(strings.TrimSpace(a.tagFilter))
	if q == "" || a.tagFilterFor != strings.ToLower(tag) {
		return rows
	}
	key := filterKey{tag: strings.ToLower(tag), q: q, edits: a.edits, gen: a.g.gen, n: len(rows)}
	if a.filteredAt == key {
		return a.filtered
	}
	fields := a.tagDefs(tag)
	matches := func(s string) bool { return strings.Contains(strings.ToLower(s), q) }
	var out []taggedBlock
	for _, e := range rows {
		if matches(a.resultTitle(tag, e)) || matches(a.filterText(tag, e)) || slices.ContainsFunc(fields, func(f core.Field) bool {
			value := a.fieldValue(e.b, f.Name)
			if matches(value) {
				return true
			}
			if f.TypeOf() == core.TypeRef {
				return matches(a.refName(value))
			}
			if f.TypeOf() == core.TypeDate {
				_, shown := a.displayField(f, value)
				return matches(shown)
			}
			return false
		}) {
			out = append(out, e)
		}
	}
	a.filteredAt, a.filtered = key, out
	return out
}

type filterKey struct {
	tag, q        string
	edits, gen, n int
}

// filterText is what a result says besides its title and fields, as plain
// text: a page's description, the prose before its first bullet and its
// first blocks; a block's further lines and its children. Field lines,
// queries and definitions are left out.
func (a *app) filterText(tag string, e taggedBlock) string {
	var out []string
	add := func(s string) {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, plainRuns(restRuns(s, a.th, a.g.resolve, a.g.supertagName)))
		}
	}
	var blocks []*core.Block
	if e.b.Pre {
		pre := e.p.doc.Pre()
		if desc, ok := core.PreField(pre, "description", a.tagDefs); ok {
			add(desc)
		}
		add(core.HeaderText(pre, core.PreHeader(pre, a.tagDefs)))
		blocks = e.p.doc.Blocks
	} else {
		_, more, _ := strings.Cut(e.b.Content, "\n")
		add(more)
		blocks = e.b.Children
	}
	tags := core.BlockTags(e.b)
	field := func(b *core.Block) bool { // one of the result's own field lines
		f, ok := core.ReadField(firstLine(b.Content))
		return ok && (a.tagDefines(tag, f.Name) || slices.ContainsFunc(tags, func(t string) bool { return a.tagDefines(t, f.Name) }))
	}
	read := 0
	var walk func([]*core.Block, bool)
	walk = func(bs []*core.Block, own bool) {
		for _, b := range bs {
			if read >= filterBlocks {
				return
			}
			if b.Pre || core.IsTemplate(b) || own && field(b) {
				continue
			}
			if _, query := parseSupertagQuery(b.Content); query {
				continue
			}
			read++
			add(b.Content)
			walk(b.Children, false)
		}
	}
	walk(blocks, !e.b.Pre)
	return strings.Join(out, "\n")
}
