package main

import (
	"cmp"
	"encoding/json"
	"math"
	"path/filepath"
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
	Sort  string `json:"sort,omitempty"`  // a column: a field's name, or columnTitle or columnPage in the table; "" none
	Desc  bool   `json:"desc,omitempty"`  // descending; empty values stay last
	Group string `json:"group,omitempty"` // a field's name; "" none
	Cards bool   `json:"-"`               // shown as cards, not as the list (a tag's own view only)
}

// tableViewJSON is a tag's view as the settings keep it. Layout says
// "cards" or "list"; settings from before it have cards: true for the
// cards, and nothing for a view kept as the list.
type tableViewJSON struct {
	Sort   string `json:"sort,omitempty"`
	Desc   bool   `json:"desc,omitempty"`
	Group  string `json:"group,omitempty"`
	Cards  bool   `json:"cards,omitempty"`
	Layout string `json:"layout,omitempty"`
}

func (v tableView) MarshalJSON() ([]byte, error) {
	return json.Marshal(tableViewJSON{Sort: v.Sort, Desc: v.Desc, Group: v.Group, Layout: pick(v.Cards, "cards", "list")})
}

func (v *tableView) UnmarshalJSON(data []byte) error {
	var j tableViewJSON
	if err := json.Unmarshal(data, &j); err != nil {
		return err
	}
	*v = tableView{Sort: j.Sort, Desc: j.Desc, Group: j.Group, Cards: j.Layout == "cards" || j.Layout == "" && j.Cards}
	return nil
}

// defaultTagView is a tag's view until it is changed: table.
var defaultTagView tableView

// The table's own columns, Title and Page, sortable as text: named so no
// field is (a field's name holds no colon), whatever fields are called.
const (
	columnTitle = ":title"
	columnPage  = ":page"
)

// checkView is v without a sort or group naming a field tag does not
// define (the table's own columns aside), and the first such name.
func (a *app) checkView(tag string, v tableView, columns bool) (tableView, string) {
	unknown := ""
	if v.Sort != "" && !(columns && (v.Sort == columnTitle || v.Sort == columnPage)) && !a.tagDefines(tag, v.Sort) {
		unknown, v.Sort, v.Desc = v.Sort, "", false
	}
	if v.Group != "" && !a.tagDefines(tag, v.Group) {
		unknown = cmp.Or(unknown, v.Group)
		v.Group = ""
	}
	return v, unknown
}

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

// resultGroup is one group of arranged results: what it is known by (the
// value as its type reads it, core.SortKey.ID), its label (the value, or
// "No <field>"), how many it has, and where its results start.
type resultGroup struct {
	id, label    string
	count, start int
}

// fieldDefOf is tag's definition of field; text when it has none.
func (a *app) fieldDefOf(tag, field string) core.Field {
	for _, f := range a.viewFields(tag) {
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
	arr := a.arrangement(tag, rows, v)
	return arr.out, arr.groups
}

// arrangement is arrange's results with the list's lines: kept from the
// last frame while nothing was edited and the same results came in, so a
// frame then sorts and groups nothing.
func (a *app) arrangement(tag string, rows []taggedBlock, v tableView) *arrangement {
	v.Cards = false // how they show is not how they are arranged
	if len(rows) == 0 {
		return &arrangement{}
	}
	key := arrangeKey{tag: strings.ToLower(tag), v: v, edits: a.edits, gen: a.g.gen, format: a.g.dateFmt}
	if c := a.arranged[key]; c != nil && slices.Equal(c.in, rows) {
		return c // the same one as last frame: what is kept by it (the cards' lines) is kept too
	}
	var out []taggedBlock
	var groups []resultGroup
	if v.Sort == "" && v.Group == "" {
		out = slices.Clone(rows)
	} else {
		out, groups = a.arrangeNow(tag, rows, v)
	}
	if len(a.arranged) > 8 || a.arranged == nil {
		a.arranged = map[arrangeKey]*arrangement{}
	}
	c := &arrangement{in: slices.Clone(rows), out: out, groups: groups}
	for _, e := range out {
		if !e.b.Pre {
			c.hasBlocks = true
			break
		}
	}
	if len(groups) > 0 { // each group's heading before its results, in one pass
		c.lines = make([]int, 0, len(out)+len(groups))
		k := 0
		for i := range out {
			for ; k < len(groups) && groups[k].start == i; k++ {
				c.lines = append(c.lines, -1-k)
			}
			c.lines = append(c.lines, i)
		}
	}
	a.arranged[key] = c
	return c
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
	hasBlocks bool
	in, out   []taggedBlock
	groups    []resultGroup
	lines     []int // the list's: a result's index, or -1-k for group k's heading; nil, the results alone
	// opening is what most of these cards' previews open with
	// (sharedOpening), none when its prefix is ""; read once for this
	// result set.
	opening   sharedLine
	openingOK bool
}

// line is the list's line i: a result's index, or -1-k for group k's
// heading.
func (c *arrangement) line(i int) int {
	if c.lines == nil {
		return i
	}
	return c.lines[i]
}

// count is how many lines the list has.
func (c *arrangement) count() int {
	return len(c.out) + len(c.groups)
}

func (a *app) arrangeNow(tag string, rows []taggedBlock, v tableView) ([]taggedBlock, []resultGroup) {
	format := a.g.dateFmt
	out := slices.Clone(rows)
	if v.Sort != "" {
		def := a.fieldDefOf(tag, v.Sort)
		keys := make(map[*core.Block]core.SortKey, len(out))
		for _, e := range out {
			var value string
			switch v.Sort {
			case columnTitle:
				value, def = a.resultTitle(tag, e), core.Field{Type: core.TypeText}
			case columnPage:
				value, def = e.p.name, core.Field{Type: core.TypeText}
			default:
				value = a.viewValue(tag, e.b, def)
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
		value := strings.TrimSpace(a.viewValue(tag, e.b, def))
		key := def.Key(value, format)
		id, label := key.ID(), value // one group a value as its type reads it
		if fit, ok := def.Fit(value, format); ok && value != "" {
			label = fit // a choice as its option is spelled, a box as Yes or No
		}
		if value == "" {
			label = "No " + def.Name
		}
		g := byID[id]
		if g == nil {
			g = &group{resultGroup: resultGroup{id: id, label: label}, key: key}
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
	for _, f := range a.viewFields(tag) {
		if strings.EqualFold(f.Name, field) {
			return true
		}
	}
	return false
}

// tagViewKey is where the settings keep a tag's table's view: by notes
// folder and tag, so another folder's tag of the same name has its own.
func tagViewKey(dir, tag string) string {
	return filepath.Clean(dir) + " #" + strings.ToLower(tag)
}

// tagView is the tag's own table's view, from the settings: a sort or
// group on a field the tag no longer defines is dropped, there and here.
func (a *app) tagView(tag string) tableView {
	key := tagViewKey(a.dir, tag)
	v, ok := a.prefs.TagViews[key]
	if before, kept := a.viewsBefore[key]; kept && (!ok || before != v) {
		if _, unknown := a.checkView(tag, before, true); unknown == "" { // an undo brought the field back (kept: a redo and undo again do the same)
			a.setTagView(tag, before)
			return before
		}
	}
	if !ok {
		return defaultTagView
	}
	if followed := a.followRename(tag, v); followed != v {
		a.setTagView(tag, followed)
		v = followed
	}
	if clean, unknown := a.checkView(tag, v, true); unknown != "" {
		a.setTagView(tag, clean)
		return clean
	}
	return v
}

// moveTagView carries a tag's table's view to its new name.
func (a *app) moveTagView(old, name string) {
	from, to := tagViewKey(a.dir, old), tagViewKey(a.dir, name)
	if v, ok := a.prefs.TagViews[from]; ok && from != to {
		delete(a.prefs.TagViews, from)
		a.prefs.TagViews[to] = v
		a.saveSettings()
	}
}

// setTagView keeps the tag's own table's view in the settings.
func (a *app) setTagView(tag string, v tableView) {
	key := tagViewKey(a.dir, tag)
	if v == defaultTagView {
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
// ascending, descending, then not. col is what the view names the column
// by (a field's name, or columnTitle or columnPage), label what it shows.
func (a *app) sortHeading(c *ui.Context, col, label string, v tableView, set func(tableView)) ui.Element {
	th := a.th
	state := "not sorted"
	if strings.EqualFold(v.Sort, col) {
		state = pick(v.Desc, "sorted descending", "sorted ascending")
	}
	h := ui.Row(c.Key("sort " + col)).Grow(1).MinWidth(0).Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable().
		Label("Sort by " + label).Description(state)
	h.Children(func() {
		tsCaption.on(ui.Text(c, label+sortArrow(v, col))).SingleLine().TextColor(pick(v.Sort != "" && strings.EqualFold(v.Sort, col), th.text, th.text2)).
			Shrink(1).MinWidth(0)
	})
	if h.Clicked() || h.Shortcut(0, ui.KeyEnter) {
		set(v.nextSort(col))
		c.Invalidate()
	}
	return h
}

// groupControl is a button whose menu groups results by one of fields,
// or not at all; compact, it is no taller than a caption's line.
func (a *app) groupControl(c *ui.Context, fields []string, v tableView, set func(tableView), compact bool) {
	th := a.th
	b := ui.Row(c.Key("group by")).Height(pick(compact, tsCaption.lh()*tsCaption.size, 24)).PaddingX(pick(compact, float32(4), 8)).Gap(4).AlignItems(ui.Center).Radius(5).Shrink(1).MinWidth(0).
		Cursor(ui.CursorPointer).Role(ui.RoleButton).Focusable().Label("Group by").Tooltip("Group by a field")
	b.Transition(hoverMotion)
	if b.Hovered() || b.Focused() {
		b.Background(th.hover)
	}
	b.Children(func() {
		controlSt(!compact).on(ui.Text(c, pick(v.Group == "", "Group", "Group: "+v.Group))).TextColor(pick(v.Group == "", th.text2, th.text)).SingleLine().
			MaxWidth(controlLabelW).Shrink(1).MinWidth(0) // a long field name ends in an ellipsis
		iconEl(c, "chevron-down", th.text3)
	})
	a.pickerMenu(c, b, func(m *ui.Menu) {
		if m.Item("No grouping").Checked(v.Group == "").Chosen() {
			v.Group = ""
			set(v)
			c.Invalidate()
		}
		for _, f := range fields {
			if m.Item(f).Checked(strings.EqualFold(v.Group, f)).Chosen() {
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
// group: the tag and condition as written, then "| sort Field asc|desc"
// (the direction always written, so a field named "Due desc" reads back
// as itself) and "| group Field" when set.
func queryLine(content string, v tableView) string {
	line := strings.TrimSpace(firstLine(content))
	head, rest, pipe := strings.Cut(line, "|")
	out := []string{strings.TrimSpace(head)}
	if pipe { // the condition as written, a quoted pipe in it kept
		parts, _ := querySegments(rest)
		out = append(out, strings.TrimSpace(parts[0]))
	}
	if v.Sort != "" {
		out = append(out, "sort "+v.Sort+pick(v.Desc, " desc", " asc"))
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

// displayField resolves the tag's type once for both tables and cards.
// Invalid values stay literal, including brackets in the source.
func (a *app) displayField(def core.Field, value string) (kind, shown string) {
	if def.TypeOf() == core.TypeDate {
		if day, ok := core.DateOf(value, a.g.dateFmt); ok {
			return core.TypeDate, shownDay(day)
		}
	} else if fit, ok := def.Fit(value, a.g.dateFmt); ok {
		return def.TypeOf(), fit
	} else if def.TypeOf() == core.TypeMulti {
		// Keep the recognized options visible beside undeclared values.
		if parts := core.SplitOptions(value); len(parts) > 0 {
			return core.TypeMulti, strings.Join(parts, ", ")
		}
	}
	return "", value
}

// cellRuns is a value as a cell shows it at rest: a date as Dec 4, 2026,
// in the secondary text colour, however the note writes it
// (2026-02-01, [[2026-01-01]], [[Dec 5th, 2026]]); anything else with
// its links' brackets left out, whatever the brackets setting. The note
// keeps its text; the editor shows it as written.
func (a *app) cellRuns(def core.Field, value string) []run {
	kind, shown := a.displayField(def, value)
	return a.displayRuns(def, value, kind, shown)
}

func (a *app) displayRuns(def core.Field, value, kind, shown string) []run {
	th := a.th
	switch kind {
	case core.TypeDate:
		return []run{{span: ui.Span{Text: shown, Color: th.text2}}}
	case core.TypeURL, core.TypeEmail:
		return []run{{span: ui.Span{Text: shown, Color: th.link}}}
	}
	if kind == "" || kind == core.TypeChoice && slices.ContainsFunc(def.Options, func(o string) bool { return strings.Contains(o, "[[") }) {
		return []run{{span: ui.Span{Text: value, Color: th.text}}}
	}
	return propRuns(value, th, a.g.resolve, a.g.supertagName)
}

// dateColumnW is how wide a date field's column must be for its longest
// day in the graph's journal title format, beside its cell's padding
// and the mark of a value that doesn't fit.
func (a *app) dateColumnW(st textStyle) float32 {
	key := a.g.dateFmt + "\x00" + uiFace + "\x00" + strconv.FormatFloat(float64(st.size), 'f', 2, 64)
	if w, ok := a.dateWs[key]; ok {
		return w
	}
	widest := float32(0)
	for _, day := range []string{"2026-09-30", "2026-12-31", "2026-05-27"} { // the longest month, weekday and day names
		l := ui.ShapeRichText([]ui.Span{{Text: shownDay(day)}}, fontIn(uiFace, st.size, wt(st.weight)), 0)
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
