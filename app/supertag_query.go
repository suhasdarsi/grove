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
	field, value, equal := strings.Cut(expression, "=")
	q := supertagQuery{tag: tag, field: strings.TrimSpace(field), value: strings.TrimSpace(value)}
	q.valid = equal && q.field != "" && q.value != "" && !strings.ContainsAny(q.field, "|[]") &&
		!strings.ContainsRune(q.value, '|') && !strings.ContainsAny(strings.TrimSpace(content), "\r\n")
	return q, true
}

func equalSupertagValues(actual, expected string) bool {
	normalize := func(value string) string {
		value = strings.TrimSpace(value)
		if strings.HasPrefix(value, "[[") && strings.HasSuffix(value, "]]") {
			value = value[2 : len(value)-2]
		}
		return strings.TrimSpace(value)
	}
	return actual != "" && strings.EqualFold(normalize(actual), normalize(expected))
}

func (a *app) querySupertags(q supertagQuery) []taggedBlock {
	if !q.valid {
		return nil
	}
	var results []taggedBlock
	for _, entry := range a.g.taggedBlocks(q.tag) {
		if equalSupertagValues(valueOfSupertagField(entry.b, q.field), q.value) {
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

// supertagQueryProjection draws a live query's result as its block, with
// its page after it; the page opens the original.
func (a *app) supertagQueryProjection(c *ui.Context, r row) {
	a.outlineRowView(c.Key("item"), r, false, func() {
		source := tsCaption.on(ui.Text(c.Key("source"), r.p.name)).SingleLine().Shrink(1).MinWidth(0).
			TextColor(a.th.link).Label("Open original in " + r.p.name).Role(ui.RoleButton).Focusable().
			Tooltip("Open original in " + r.p.name).Cursor(ui.CursorPointer)
		if source.Clicked() || source.Shortcut(0, ui.KeyEnter) {
			a.openOutlineSource(c, r)
		}
	})
}
