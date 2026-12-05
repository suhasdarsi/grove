package main

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Sorting and grouping a tag's results: its own table, kept in Grove's
// settings (never in the notes), and a live query's, kept in the query's
// own text: "#Tag | Status = Draft | sort Published desc | group Status".

// tableView is how results are sorted and grouped.
type tableView struct {
	Sort  string `json:"sort,omitempty"`  // a column: a field's name, or "Title" or "Page" in the table; "" none
	Desc  bool   `json:"desc,omitempty"`  // descending; empty values stay last
	Group string `json:"group,omitempty"` // a field's name; "" none
}

// Title and Page are the table's own columns, sortable as text.
const (
	columnTitle = "Title"
	columnPage  = "Page"
)

// nextSort is the view after a click on a column's heading: ascending,
// then descending, then not sorted.
func (v tableView) nextSort(col string) tableView {
	switch {
	case !strings.EqualFold(v.Sort, col):
		v.Sort, v.Desc = col, false
	case !v.Desc:
		v.Desc = true
	default:
		v.Sort, v.Desc = "", false
	}
	return v
}

// resultGroup is one group of arranged results: its label (the value, or
// "No <field>"), how many it has, and where its results start.
type resultGroup struct {
	label        string
	count, start int
}

// fieldDefOf is tag's definition of field; text when it has none.
func (a *app) fieldDefOf(tag, field string) core.Field {
	for _, f := range a.tagDefs(tag) {
		if strings.EqualFold(f.Name, field) {
			return f
		}
	}
	return core.Field{Name: field, Type: core.TypeText}
}

// resultTitle is a result's title as the table shows it: a page's name,
// a block's first line without the tag.
func (a *app) resultTitle(tag string, e taggedBlock) string {
	if e.b.Pre {
		return e.p.name
	}
	return strings.TrimSpace(plainRuns(queryRuns(firstLine(e.b.Content), tag, a.th, a.g.resolve, a.g.supertagName)))
}

// arrange sorts results by v's column, by its field's type (dates by
// day, numbers by number, choices in their options' order, text by text;
// empty values last, descending or not), then groups them by v's field:
// one group a value, in the same order, "No <field>" last. Results keep
// their order where they tie. Nothing is written.
func (a *app) arrange(tag string, rows []taggedBlock, v tableView) ([]taggedBlock, []resultGroup) {
	if v.Sort == "" && v.Group == "" || len(rows) == 0 {
		return rows, nil
	}
	// Kept from the last frame while nothing was edited and the same
	// results came in: a frame then sorts nothing.
	key := arrangeKey{tag: strings.ToLower(tag), v: v, edits: a.edits, gen: a.g.gen, format: a.g.dateFmt}
	if c := a.arranged[key]; c != nil && slices.Equal(c.in, rows) {
		return c.out, c.groups
	}
	out, groups := a.arrangeNow(tag, rows, v)
	if len(a.arranged) > 8 || a.arranged == nil {
		a.arranged = map[arrangeKey]*arrangement{}
	}
	a.arranged[key] = &arrangement{in: slices.Clone(rows), out: out, groups: groups}
	return out, groups
}

// arrangeKey and arrangement are results arranged, kept for the frames
// after (arrange).
type arrangeKey struct {
	tag        string
	v          tableView
	edits, gen int
	format     string
}

type arrangement struct {
	in, out []taggedBlock
	groups  []resultGroup
}

func (a *app) arrangeNow(tag string, rows []taggedBlock, v tableView) ([]taggedBlock, []resultGroup) {
	format := a.g.dateFmt
	out := slices.Clone(rows)
	if v.Sort != "" {
		def := a.fieldDefOf(tag, v.Sort)
		keys := make(map[*core.Block]core.SortKey, len(out))
		for _, e := range out {
			var value string
			switch {
			case strings.EqualFold(v.Sort, columnTitle) && !a.tagDefines(tag, v.Sort):
				value, def = a.resultTitle(tag, e), core.Field{Type: core.TypeText}
			case strings.EqualFold(v.Sort, columnPage) && !a.tagDefines(tag, v.Sort):
				value, def = e.p.name, core.Field{Type: core.TypeText}
			default:
				value = a.fieldValue(e.b, def.Name)
			}
			keys[e.b] = def.Key(value, format)
		}
		slices.SortStableFunc(out, func(x, y taggedBlock) int {
			kx, ky := keys[x.b], keys[y.b]
			return core.CompareKeysDir(kx, ky, v.Desc)
		})
	}
	if v.Group == "" {
		return out, nil
	}
	def := a.fieldDefOf(tag, v.Group)
	type group struct {
		resultGroup
		key  core.SortKey
		rows []taggedBlock
	}
	var groups []*group
	byID := map[string]*group{}
	for _, e := range out {
		value := strings.TrimSpace(a.fieldValue(e.b, def.Name))
		id, label := strings.ToLower(value), value
		if fit, ok := def.Fit(value, format); ok && value != "" {
			label = fit // a choice as its option is spelled, a box as Yes or No
			id = strings.ToLower(fit)
			if day, ok := core.DateOf(value, format); ok && def.TypeOf() == core.TypeDate {
				id = day
			}
		}
		if value == "" {
			label = "No " + def.Name
		}
		g := byID[id]
		if g == nil {
			g = &group{resultGroup: resultGroup{label: label}, key: def.Key(value, format)}
			byID[id] = g
			groups = append(groups, g)
		}
		g.rows = append(g.rows, e)
	}
	slices.SortStableFunc(groups, func(x, y *group) int { return core.CompareKeys(x.key, y.key) })
	out = out[:0]
	var res []resultGroup
	for _, g := range groups {
		g.start, g.count = len(out), len(g.rows)
		res = append(res, g.resultGroup)
		out = append(out, g.rows...)
	}
	return out, res
}

func (a *app) tagDefines(tag, field string) bool {
	for _, f := range a.tagDefs(tag) {
		if strings.EqualFold(f.Name, field) {
			return true
		}
	}
	return false
}

// tagView is the tag's own table's view, from the settings.
func (a *app) tagView(tag string) tableView {
	return a.prefs.TagViews[strings.ToLower(tag)]
}

// setTagView keeps the tag's own table's view in the settings.
func (a *app) setTagView(tag string, v tableView) {
	key := strings.ToLower(tag)
	if v == (tableView{}) {
		delete(a.prefs.TagViews, key)
	} else {
		if a.prefs.TagViews == nil {
			a.prefs.TagViews = map[string]tableView{}
		}
		a.prefs.TagViews[key] = v
	}
	a.version++
	a.saveSettings()
}

// sortArrow marks the column results are sorted by.
func sortArrow(v tableView, col string) string {
	if !strings.EqualFold(v.Sort, col) {
		return ""
	}
	return pick(v.Desc, " ↓", " ↑")
}

// sortHeading is a column's heading, which a click (or Enter) sorts by:
// ascending, descending, then not.
func (a *app) sortHeading(c *ui.Context, label string, v tableView, set func(tableView)) ui.Element {
	th := a.th
	state := "not sorted"
	if strings.EqualFold(v.Sort, label) {
		state = pick(v.Desc, "sorted descending", "sorted ascending")
	}
	h := ui.Row(c.Key("sort " + label)).Grow(1).MinWidth(0).Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable().
		Label("Sort by " + label).Description(state)
	h.Children(func() {
		tsCaption.on(ui.Text(c, label+sortArrow(v, label))).SingleLine().TextColor(pick(v.Sort != "" && strings.EqualFold(v.Sort, label), th.text, th.text2)).
			Shrink(1).MinWidth(0)
	})
	if h.Clicked() || h.Shortcut(0, ui.KeyEnter) {
		set(v.nextSort(label))
		c.Invalidate()
	}
	return h
}

// groupControl is a button whose menu groups results by one of fields,
// or not at all; compact, it is no taller than a caption's line.
func (a *app) groupControl(c *ui.Context, fields []string, v tableView, set func(tableView), compact bool) {
	th := a.th
	b := ui.Row(c.Key("group by")).Height(pick(compact, tsCaption.lh()*tsCaption.size, 24)).PaddingX(pick(compact, float32(4), 8)).Gap(4).AlignItems(ui.Center).Radius(5).Shrink(0).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable().Label("Group by").Tooltip("Group by a field")
	if b.Hovered() || b.Focused() {
		b.Background(th.hover)
	}
	b.Children(func() {
		tsCaption.on(ui.Text(c, pick(v.Group == "", "Group", "Group: "+v.Group))).TextColor(pick(v.Group == "", th.text2, th.text)).SingleLine()
		iconEl(c, "chevron-down", th.text3)
	})
	b.Menu(func(m *ui.Menu) {
		if m.Item("No grouping").Chosen() {
			v.Group = ""
			set(v)
			c.Invalidate()
		}
		for _, f := range fields {
			if m.Item(f).Chosen() {
				v.Group = f
				set(v)
				c.Invalidate()
			}
		}
	})
}

// groupHeading is a group's line: its value and how many it has.
func (a *app) groupHeading(c *ui.Context, g resultGroup) {
	th := a.th
	ui.Row(c.Key("group")).AlignItems(ui.Center).Gap(8).Label(g.label + ", " + strconv.Itoa(g.count)).Children(func() {
		tsUI.w(600).on(ui.Text(c, g.label)).TextColor(th.text).SingleLine().Shrink(1).MinWidth(0)
		tsCaption.on(ui.Text(c, strconv.Itoa(g.count))).TextColor(th.text3).SingleLine()
	})
}

// queryView is a query's sort and group.
func (q supertagQuery) view() tableView {
	return tableView{Sort: q.sort, Desc: q.desc, Group: q.group}
}

// queryLine is the query block's first line with view as its sort and
// group: the tag and condition as written, then "| sort Field [desc]"
// and "| group Field" when set.
func queryLine(content string, v tableView) string {
	line := strings.TrimSpace(firstLine(content))
	parts := strings.Split(line, "|")
	out := []string{strings.TrimSpace(parts[0])}
	if len(parts) > 1 {
		out = append(out, strings.TrimSpace(parts[1]))
	}
	if v.Sort != "" {
		out = append(out, "sort "+v.Sort+pick(v.Desc, " desc", ""))
	}
	if v.Group != "" {
		out = append(out, "group "+v.Group)
	}
	return strings.Join(out, " | ")
}

// setQueryView writes a query's sort and group into its own text, the
// one write sorting or grouping does: one step of undo.
func (a *app) setQueryView(p *pageState, query *core.Block, v tableView) {
	if p == nil || p.doc.PathOf(query) == nil {
		return
	}
	line := queryLine(query.Content, v)
	if line == firstLine(query.Content) {
		return
	}
	if a.editing == query {
		a.syncText(a.text)
		a.stopEditing()
	}
	a.cur = p
	a.change(func() error {
		return core.ApplyOps(p.doc, []core.Op{{Op: "set_content", At: p.doc.PathOf(query), Content: line}})
	})
}

// cellRuns is a value as a cell shows it at rest: a date as its day's
// journal title, in the link colour, however the note writes it
// (2026-02-01, [[2026-01-01]], [[Dec 5th, 2026]]); anything else with
// its links' brackets left out, whatever the brackets setting. The note
// keeps its text; the editor shows it as written.
func (a *app) cellRuns(def core.Field, value string) []run {
	th := a.th
	if def.TypeOf() == core.TypeDate {
		if day, ok := core.DateOf(value, a.g.dateFmt); ok {
			return []run{{span: ui.Span{Text: a.g.dayName(day), Color: th.link}}}
		}
	}
	return propRuns(value, th, a.g.resolve, a.g.supertagName)
}

// dateColumnW is how wide a date field's column must be for its longest
// day in the graph's journal title format, beside its cell's padding
// and the mark of a value that doesn't fit.
func (a *app) dateColumnW() float32 {
	key := a.g.dateFmt + "\x00" + uiFace + "\x00" + strconv.FormatFloat(float64(tsUI.size), 'f', 2, 64)
	if w, ok := a.dateWs[key]; ok {
		return w
	}
	widest := float32(0)
	for _, day := range []string{"2026-09-30", "2026-12-31", "2026-05-27"} { // the longest month, weekday and day names
		l := ui.ShapeRichText([]ui.Span{{Text: a.g.dayName(day)}}, fontIn(uiFace, tsUI.size, wt(tsUI.weight)), 0)
		w, _ := l.Size()
		widest = max(widest, w)
	}
	w := float32(math.Ceil(float64(widest))) + 2*supertagCellPad + 16
	if a.dateWs == nil {
		a.dateWs = map[string]float32{}
	}
	a.dateWs[key] = w
	return w
}
