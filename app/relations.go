package main

import (
	"slices"
	"strconv"
	"strings"

	"grove/core"
)

// Incoming properties are views of the forward links. They never create
// a second copy in a target file, or require an ID on a source block.
type relationIndex struct {
	graph    *graph
	at       [2]int
	inverse  map[string][]core.Field
	incoming map[[2]string]map[*core.Block][]taggedBlock
}

func (a *app) viewFields(tag string) []core.Field {
	defs := a.tagDefs(tag)
	at := [2]int{a.edits, a.g.gen}
	idx := &a.relations
	if idx.graph != a.g || idx.at != at {
		*idx = relationIndex{graph: a.g, at: at, inverse: map[string][]core.Field{}, incoming: map[[2]string]map[*core.Block][]taggedBlock{}}
		for p := range a.g.templates {
			if a.g.find(p.name) != p || templateBlock(p) == nil {
				continue
			}
			for _, f := range a.tagDefs(p.name) {
				if f.Type != core.TypeRelation || f.Target == "" || f.Reverse == "" {
					continue
				}
				key := strings.ToLower(f.Target)
				if slices.ContainsFunc(a.tagDefs(f.Target), func(x core.Field) bool { return strings.EqualFold(x.Name, f.Reverse) }) {
					continue
				}
				idx.inverse[key] = append(idx.inverse[key], core.Field{Name: f.Reverse, Type: core.TypeRelation, Inverse: true, LinkSpec: core.LinkSpec{Target: p.name, Via: f.Name}})
			}
		}
		for _, fields := range idx.inverse {
			slices.SortFunc(fields, func(x, y core.Field) int { return strings.Compare(x.Name, y.Name) })
		}
	}
	extra := idx.inverse[strings.ToLower(tag)]
	if len(extra) == 0 {
		return defs
	}
	return slices.Concat(defs, extra)
}

func (a *app) linkedNode(link string) taggedBlock {
	name := strings.TrimSpace(link[2 : len(link)-2])
	if strings.HasPrefix(link, "((") {
		p, b := a.g.block(name)
		return taggedBlock{p, b}
	}
	p := a.g.find(name)
	if p == nil || p.doc == nil || (!p.exists && !p.unsaved()) {
		return taggedBlock{}
	}
	return taggedBlock{p, p.doc.Pre()}
}

func matchesTarget(n taggedBlock, tag string) bool {
	return n.p != nil && (tag == "" || n.b != nil && slices.ContainsFunc(core.BlockTags(n.b), func(t string) bool { return strings.EqualFold(t, tag) }))
}

func (a *app) related(b *core.Block, f core.Field) []taggedBlock {
	if f.Inverse {
		idx := &a.relations
		key := [2]string{f.Target, f.Via}
		if idx.incoming[key] == nil {
			refs := map[*core.Block][]taggedBlock{}
			src := a.fieldDefOf(f.Target, f.Via)
			if !src.Inverse && src.Type == core.TypeRelation {
				for _, e := range a.tagged(f.Target) {
					for _, target := range a.related(e.b, src) {
						refs[target.b] = append(refs[target.b], e)
					}
				}
			}
			idx.incoming[key] = refs
		}
		return idx.incoming[key][b]
	}
	links, _ := core.RelationLinks(a.fieldValue(b, f.Name))
	var out []taggedBlock
	for _, link := range links {
		n := a.linkedNode(link)
		if matchesTarget(n, f.Target) && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

func (a *app) nodeTitle(n taggedBlock, tag string) string {
	if n.b == nil || n.b.Pre {
		return n.p.name
	}
	if title := a.resultTitle(tag, n); title != "" {
		return title
	}
	return n.p.name
}

func (a *app) viewValue(tag string, b *core.Block, f core.Field) string {
	if f.Inverse {
		var titles []string
		for _, n := range a.related(b, f) {
			titles = append(titles, a.nodeTitle(n, f.Target))
		}
		return strings.Join(titles, ", ")
	}
	if f.Type != core.TypeRollup {
		return a.fieldValue(b, f.Name)
	}
	via := a.fieldDefOf(tag, f.Via)
	if via.Type != core.TypeRelation {
		return ""
	}
	targets := a.related(b, via)
	if f.Calculation == "Count" {
		return strconv.Itoa(len(targets))
	}
	if f.Property == "" || via.Target == "" || !a.tagDefines(via.Target, f.Property) {
		return ""
	}
	var values []string
	var sum float64
	var count int
	var day string
	for _, n := range targets {
		if n.b == nil {
			continue
		}
		v := strings.TrimSpace(a.fieldValue(n.b, f.Property))
		if v == "" {
			if f.Calculation == "Unchecked" { // a checkbox left blank is not checked
				count++
			}
			continue
		}
		switch f.Calculation {
		case "Sum", "Average":
			if num, ok := core.NumberValue(v); ok {
				sum += num
				count++
			}
		case "Latest", "Earliest":
			if d, ok := core.DateOf(v, a.g.dateFmt); ok && (day == "" || f.Calculation == "Latest" && d > day || f.Calculation == "Earliest" && d < day) {
				day = d
			}
		case "Unchecked":
			if fit, ok := (core.Field{Type: core.TypeCheckbox}).Fit(v, a.g.dateFmt); ok && fit == core.CheckboxNo {
				count++
			}
		case "Show values":
			if !slices.Contains(values, v) {
				values = append(values, v)
			}
		}
	}
	switch f.Calculation {
	case "Sum", "Average":
		if f.Calculation == "Average" {
			if count == 0 {
				return ""
			}
			sum /= float64(count)
		}
		return strconv.FormatFloat(sum, 'f', -1, 64)
	case "Unchecked":
		return strconv.Itoa(count)
	case "Latest", "Earliest":
		return day
	}
	return strings.Join(values, ", ")
}
