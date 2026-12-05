package main

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// A query occupies one outline block. Other text, including prose with an
// inline tag or a pipe away from the leading tag, remains ordinary content.
type supertagQuery struct {
	tag, field, value string
	sort, group       string // "| sort Field [asc|desc]", "| group Field" after the condition
	desc              bool
	valid             bool
}

func parseSupertagQuery(content string) (supertagQuery, bool) {
	line := strings.TrimSpace(firstLine(content))
	head, expression, pipe := strings.Cut(line, "|")
	if !pipe {
		return supertagQuery{}, false
	}
	head = strings.TrimSpace(head)
	var tag string
	switch {
	case strings.HasPrefix(head, "#[[") && strings.HasSuffix(head, "]]"):
		tag = strings.TrimSpace(head[3 : len(head)-2])
		if strings.ContainsAny(tag, "[]") {
			return supertagQuery{}, false
		}
	case strings.HasPrefix(head, "#") && !strings.ContainsAny(head, " \t"):
		supertagNames(head, func(name string) { tag = name })
		if "#"+tag != head {
			return supertagQuery{}, false
		}
	}
	if tag == "" {
		return supertagQuery{}, false
	}
	segments, closed := querySegments(expression)
	field, value, equal := strings.Cut(segments[0], "=")
	q := supertagQuery{tag: tag, field: strings.TrimSpace(field), value: strings.TrimSpace(value)}
	quoted := strings.HasPrefix(q.value, `"`)
	if quoted { // "A | B": a value that holds a pipe; nothing after its closing quote
		inner, after, _ := strings.Cut(q.value[1:], `"`)
		q.value, quoted = inner, strings.TrimSpace(after) == ""
	}
	q.valid = equal && closed && (quoted || !strings.HasPrefix(strings.TrimSpace(value), `"`)) && q.field != "" && q.value != "" &&
		!strings.ContainsAny(q.field, "[]") && !strings.ContainsAny(strings.TrimSpace(content), "\r\n")
	for _, seg := range segments[1:] { // "sort Field [asc|desc]", "group Field": once each
		verb, arg, _ := strings.Cut(strings.TrimSpace(seg), " ")
		arg = strings.TrimSpace(arg)
		switch strings.ToLower(verb) {
		case "sort":
			if q.sort != "" {
				q.valid = false
			}
			if name, dir, ok := cutLastWord(arg); ok && (strings.EqualFold(dir, "desc") || strings.EqualFold(dir, "asc")) {
				arg, q.desc = name, strings.EqualFold(dir, "desc")
			}
			q.sort = arg
		case "group":
			if q.group != "" {
				q.valid = false
			}
			q.group = arg
		default:
			q.valid = false
		}
		if arg == "" || strings.ContainsAny(arg, "[]") {
			q.valid = false
		}
	}
	return q, true
}

// querySegments splits a query's text after its tag at each pipe, but
// one in a quoted value: a quote that is the value's first character
// (after the clause's first "=" and any spaces) opens it, the next closes
// it; any other quote is text. closed is false when one is left open.
func querySegments(s string) (segments []string, closed bool) {
	in, from := false, 0
	opens := func(i int) bool {
		_, value, ok := strings.Cut(s[from:i], "=")
		return ok && strings.TrimSpace(value) == ""
	}
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '"' && in:
			in = false
		case s[i] == '"' && len(segments) == 0 && opens(i):
			in = true
		case s[i] == '|' && !in:
			segments = append(segments, s[from:i])
			from = i + 1
		}
	}
	return append(segments, s[from:]), !in
}

func (a *app) querySupertags(q supertagQuery) []taggedBlock {
	if !q.valid {
		return nil
	}
	def := core.Field{Name: q.field}
	for _, f := range a.tagDefs(q.tag) {
		if strings.EqualFold(f.Name, q.field) {
			def = f
		}
	}
	var results []taggedBlock
	for _, entry := range a.tagged(q.tag) {
		if def.MatchValue(a.fieldValue(entry.b, q.field), q.value, a.g.dateFmt) {
			results = append(results, entry)
		}
	}
	return results
}

func (a *app) queryResultItem(query *core.Block, entry taggedBlock, depth int) item {
	return item{kind: itemQueryResult, query: query, projection: row{
		b: entry.b, p: entry.p, depth: depth, ref: true, projected: true, queryResult: true,
	}}
}

// queryColW is a field column's width in query results, and queryTitleMin
// the narrowest the title column gets before a field column gives way.
const (
	queryColW     = 128
	queryTitleMin = 220
)

// queryColumns are the fields a query's results show as columns: the
// tag's fields but the queried one, as many as fit beside the title.
func (a *app) queryColumns(q supertagQuery, depth int) []string {
	var cols []string
	room := a.textWidth(depth) - queryTitleMin
	for _, f := range a.supertagFields(q.tag) {
		if strings.EqualFold(f.name, q.field) {
			continue
		}
		if room -= a.queryColWidth(q.tag, f.name); room < 0 {
			break
		}
		cols = append(cols, f.name)
	}
	return cols
}

// queryColWidth is a field column's width in query results: a date's
// fits its longest day.
func (a *app) queryColWidth(tag, field string) float32 {
	if a.fieldDefOf(tag, field).TypeOf() == core.TypeDate {
		return max(queryColW, a.dateColumnW())
	}
	return queryColW
}

// queryInset is where a result's text starts: under the query's text.
func (a *app) queryInset(depth int) float32 {
	return a.gut + float32(24*depth) + bulletW + bulletGap
}

// queryHeadView names a query's field column names, once, on a compact
// line that sits on its first result: caption type, no space around it.
// A heading sorts by its column; the group control groups by a field.
// Both are written into the query's own text.
func (a *app) queryHeadView(c *ui.Context, it item) {
	q, _ := parseSupertagQuery(it.query.Content)
	cols := a.queryColumns(q, it.projection.depth)
	v := q.view()
	set := func(v tableView) { a.setQueryView(it.p, it.query, v) }
	var fields []string
	for _, f := range a.supertagFields(q.tag) {
		fields = append(fields, f.name)
	}
	ui.Row(c.Key("query head")).Padding(0, a.gut, 0, a.queryInset(it.projection.depth)).Gap(0).AlignItems(ui.Center).Children(func() {
		if len(fields) > 0 {
			a.groupControl(c, fields, v, set, true)
		}
		ui.Box(c).Grow(1)
		for _, name := range cols {
			ui.Row(c.Key(name)).Width(a.queryColWidth(q.tag, name)).Shrink(0).PaddingX(supertagCellPad).Children(func() {
				a.sortHeading(c, name, name, v, set)
			})
		}
	})
}

// supertagQueryProjection draws one result of a live query, once: a
// tagged page as its title, a link to it; a tagged block as its text,
// without the queried tag, and its page under it when that says more.
// The tag's other fields follow in columns, each editable in place.
func (a *app) supertagQueryProjection(c *ui.Context, it item) {
	th := a.th
	r := it.projection
	q, _ := parseSupertagQuery(it.query.Content)
	cols := a.queryColumns(q, r.depth)
	fs, lh := r.font()
	page := r.b.Pre
	title := r.p.name
	var runs []run
	if !page {
		runs = queryRuns(firstLine(r.b.Content), q.tag, th, a.g.resolve, a.g.supertagName)
		title = strings.TrimSpace(plainRuns(runs))
	}
	line := ui.Row(c.Key("result")).AlignItems(ui.Start).Padding(0, a.gut, rowGap, a.gut+float32(24*r.depth))
	hovered := line.Hovered()
	line.Children(func() {
		ui.Box(c.Key("bullet")).Size(bulletW, lh).Shrink(0).Draw(func(p *ui.Painter, rc ui.Rect) {
			d := look.bulletD
			cx, cy := rc.X+bulletW/2, rc.Y+lh/2
			p.Fill(ui.Rect{X: cx - d/2, Y: cy - d/2, W: d, H: d}, pick(hovered, th.text2, th.bullet), d/2)
		})
		ui.Box(c).Width(bulletGap).Shrink(0)
		label := pick(page, "Open "+r.p.name, "Open original in "+r.p.name)
		col := ui.Column(c.Key("title")).Grow(1).Shrink(1).MinWidth(0).Gap(1).Label(label).Role(ui.RoleButton).Focusable()
		if col.Shortcut(0, ui.KeyEnter) {
			if page {
				a.goTo = &place{p: r.p}
				c.Invalidate()
			} else {
				a.openOutlineSource(c, r)
			}
		}
		col.Children(func() {
			if page { // its name, then its other tags, as a block result shows its own
				spans := []ui.Span{{Text: title, Color: pick(hovered, th.linkHover, th.link)}}
				for _, tag := range core.PreHeader(r.b, nil).Tags {
					if !strings.EqualFold(tag, q.tag) {
						spans = append(spans, ui.Span{Text: " "}, supertagSpan("#"+a.g.supertagName(tag), th))
					}
				}
				var t ui.Element
				if len(spans) == 1 {
					t = ui.Text(c.Key("page"), title).TextColor(spans[0].Color)
				} else {
					t = ui.RichText(c.Key("page"), spans...)
				}
				t.Font(textFace).FontSize(fs).LineHeight(lh / fs).MinWidth(0).Cursor(ui.CursorPointer)
				if t.Clicked() {
					a.goTo = &place{p: r.p}
					c.Invalidate()
				}
				return
			}
			t, _, clicked := a.linkText(c, "text", occurrence(r.b, true), runs, textFace, fs, lh/fs)
			t.MinWidth(0).Cursor(ui.CursorPointer)
			if clicked {
				a.openOutlineSource(c, r)
			}
			if r.p.journal() || !strings.EqualFold(title, r.p.name) {
				src := tsCaption.on(ui.Text(c.Key("source"), r.p.name)).TextColor(th.text3).SingleLine().
					Shrink(1).MinWidth(0).Cursor(ui.CursorPointer)
				if src.Clicked() {
					a.openOutlineSource(c, r)
				}
			}
		})
		for _, name := range cols {
			ui.Row(c.Key("col " + name)).Width(a.queryColWidth(q.tag, name)).Shrink(0).MinHeight(lh).AlignItems(ui.Center).Children(func() {
				a.supertagValue(c, supertagCell{p: r.p, b: r.b, field: name, in: a.sheet}, a.fieldValue(r.b, name), name+" of "+title)
			})
		}
	})
}

// queryRuns are a result's runs without the queried tag, which every row
// of the results has.
func queryRuns(text, tag string, th *theme, resolve func(string) string, tagName func(string) string) []run {
	runs := restRuns(text, th, resolve, tagName)
	out := runs[:0]
	trim := false // the space after a dropped tag
	for _, r := range runs {
		if r.kind == tokTag && strings.EqualFold(r.target, tag) {
			if n := len(out); n > 0 && out[n-1].kind == tokPlain {
				out[n-1].span.Text = strings.TrimRight(out[n-1].span.Text, " ")
			}
			trim = len(out) == 0 || out[len(out)-1].span.Text == ""
			continue
		}
		if trim && r.kind == tokPlain {
			r.span.Text = strings.TrimLeft(r.span.Text, " ")
		}
		trim = false
		out = append(out, r)
	}
	if n := len(out); n > 0 && out[n-1].kind == tokPlain {
		out[n-1].span.Text = strings.TrimRight(out[n-1].span.Text, " ")
	}
	return out
}

// cutLastWord splits s at its last space: "Published at desc" is
// "Published at" and "desc".
func cutLastWord(s string) (string, string, bool) {
	i := strings.LastIndexByte(s, ' ')
	if i < 0 {
		return s, "", false
	}
	return strings.TrimSpace(s[:i]), s[i+1:], true
}
