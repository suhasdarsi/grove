package main

import "strings"

// Include tags used in the graph and templates that have never been used.
func (g *graph) eachSupertag(visit func(key, name string)) {
	visit(actionKey, actionSupertag)
	for key, p := range g.byName {
		if key != actionKey && (p.exists || p.dirty) && templateBlock(p) != nil && len(g.supertags[key]) == 0 {
			visit(key, p.name)
		}
	}
	for key := range g.supertags {
		if key != actionKey {
			visit(key, g.supertagName(key))
		}
	}
}

// actionKey is the built-in supertag's key.
var actionKey = strings.ToLower(actionSupertag)

func (g *graph) supertagName(name string) string {
	key := strings.ToLower(name)
	if key == actionKey {
		return actionSupertag
	}
	if p := g.byName[key]; p != nil && (p.exists || templateBlock(p) != nil) {
		return p.name
	}
	spelling, ok := g.spelling[key]
	if !ok {
		for _, n := range g.supertags[key] {
			if spelling == "" || n < spelling {
				spelling = n
			}
		}
		if g.spelling == nil {
			g.spelling = map[string]string{}
		}
		g.spelling[key] = spelling // bounded by the tags supertagName is asked about
	}
	if spelling != "" {
		return spelling
	}
	return name
}

func (a *app) supertagPlace(name string) place {
	return place{p: a.g.page(a.g.supertagName(name)), tagDetail: true}
}
