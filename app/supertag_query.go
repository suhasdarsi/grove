package main

import (
	"strings"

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

func isSupertagQuerySource(content string) bool {
	if _, query := parseSupertagQuery(content); query {
		return true
	}
	if !strings.HasPrefix(strings.TrimSpace(content), "@") {
		return false
	}
	handle, prompt := namedAgentMention(content)
	if handle == "" {
		var builtIn bool
		prompt, builtIn = agentInstruction(content)
		if !builtIn {
			return false
		}
	}
	prompt, _ = agentCommand(prompt, "+")
	if app, ok := agentCommand(prompt, "/app"); ok {
		if end := strings.IndexAny(app, " \t"); end >= 0 {
			prompt = strings.TrimSpace(app[end:])
		}
	}
	prompt, _ = agentCommand(prompt, "/edit")
	prompt, _ = agentCommand(prompt, "/feedback")
	query, ok := agentCommand(prompt, "/read")
	if !ok {
		return false
	}
	expression, _, _ := strings.Cut(query, " :: ")
	_, parsed := parseSupertagQuery(expression)
	return parsed
}

func (a *app) queryAgent(value string) *pageState {
	if a.daily == nil {
		return nil
	}
	if handle, ok := strings.CutPrefix(value, "@"); ok {
		profile, found := a.daily.agentByHandle(strings.ToLower(handle))
		if found {
			p, _ := a.findAgentNote(profile.ID)
			return p
		}
	}
	if strings.HasPrefix(value, "[[") && strings.HasSuffix(value, "]]") {
		page := a.g.find(strings.TrimSpace(value[2 : len(value)-2]))
		if id := agentNoteID(page); id != "" {
			if _, known := a.daily.agentProfileByID(id); known {
				unique, _ := a.findAgentNote(id)
				if unique == page {
					return page
				}
			}
		}
	}
	return nil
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
	var owner *pageState
	if strings.EqualFold(q.field, agentField) && agentItemTag(q.tag).tag != "" {
		owner = a.queryAgent(q.value)
		if owner == nil && strings.HasPrefix(q.value, "@") {
			return nil
		}
	}
	var results []taggedBlock
	for _, entry := range a.g.taggedBlocks(q.tag) {
		if owner != nil {
			if a.g.find(agentItemTarget(entry.b)) == owner {
				results = append(results, entry)
			}
		} else if equalSupertagValues(valueOfSupertagField(entry.b, q.field), q.value) {
			results = append(results, entry)
		}
	}
	return results
}

func agentSupertagQuery(kind agentItemKind, owner *pageState) supertagQuery {
	return supertagQuery{tag: kind.tag, field: agentField, value: "[[" + owner.name + "]]", valid: true}
}

func queryBlockFor(kind agentItemKind, handle string) string {
	return "#" + kind.tag + " | " + agentField + " = @" + handle
}

func (a *app) queryResultItem(query *core.Block, entry taggedBlock, depth int) item {
	result := item{kind: itemQueryResult, query: query, projection: row{
		b: entry.b, p: entry.p, depth: depth, ref: true, projected: true, queryResult: true,
	}}
	if a.daily != nil {
		if kind, n := agentTags(entry.b); n == 1 {
			owner := a.g.find(agentItemTarget(entry.b))
			if _, known := a.daily.agentProfileByID(agentNoteID(owner)); known {
				result.agentItem = a.agentItemFor(owner, kind, entry)
			}
		}
	}
	return result
}
