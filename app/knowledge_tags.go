package main

import (
	"fmt"
	"grove/core"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The sidebar, type picker, generated notes and hand-written tags use the
// same template block. An existing singular or plural tag wins.
func (a *app) predefined(kind string) string {
	name := singularKind[kind]
	if name == "" {
		return ""
	}
	for _, n := range []string{name, kind} {
		key := strings.ToLower(n)
		if len(a.g.supertags[key]) > 0 || templateBlock(a.g.byName[key]) != nil {
			return a.g.supertagName(n)
		}
	}
	return name
}

func (a *app) prepareTag(kind string) (*pageState, error) {
	name := a.predefined(kind)
	p := a.g.page(name)
	if p.exists || p.unsaved() || templateBlock(p) != nil || len(a.g.supertags[strings.ToLower(name)]) > 0 {
		return p, nil
	}
	tmp := &pageState{doc: core.ParseBytes(nil)}
	t, err := ensureSupertagTemplate(tmp)
	if err != nil {
		return nil, err
	}
	fields := []core.Field{{Name: "Summary"}}
	switch kind {
	case "Tasks":
		fields = append(fields, core.Field{Name: "Due", Type: core.TypeDate}, core.Field{Name: "Done", Type: core.TypeCheckbox})
	case "References":
		fields = append(fields, core.Field{Name: "URL", Type: core.TypeURL})
	case "People":
		fields = append(fields, core.Field{Name: "Company", Type: core.TypeRelation})
	}
	fields = append(fields, core.Field{Name: "Source", Type: core.TypeRelation})
	for _, f := range fields {
		if err = core.AppendField(tmp.doc, t, f); err != nil {
			return nil, err
		}
		if f.Type != "" {
			if err = core.SetFieldType(tmp.doc, t, f.Name, f.Type); err != nil {
				return nil, err
			}
		}
	}
	if _, err = core.SetTagIcon(tmp.doc, collectionIcons[kind]); err != nil {
		return nil, err
	}
	if _, err = core.SetTagColor(tmp.doc, collectionColors[kind]); err != nil {
		return nil, err
	}
	// As with a new page, only the first edit or actual use creates a file.
	p.doc = tmp.doc
	a.g.reindex(p)
	a.forgetDefs()
	return p, nil
}

func (a *app) openGroup(kind string) {
	p, err := a.prepareTag(kind)
	if err != nil {
		a.notice = err.Error()
		return
	}
	a.goTo = placePtr(a.supertagPlace(p.name))
}

type generatedFile struct{ Name, Hash string }

func (a *app) createObject(source *pageState, f observation) (generatedFile, error) {
	var none generatedFile
	name := f.Name
	if f.Skipped || len(f.Candidates) > 0 || !a.newLinkTarget(name) || strings.ContainsAny(name, "/\\\x00#\r\n[]") || strings.HasPrefix(name, ".") || len(name) > 160 {
		return none, nil
	}
	tag, err := a.prepareTag(f.Kind)
	if err != nil {
		return none, err
	}
	if strings.EqualFold(tag.name, name) || templateBlock(a.g.find(name)) != nil {
		return none, nil
	}
	if !tag.exists && !tag.unsaved() && templateBlock(tag) != nil {
		if err = a.writeNewLinkPage(tag.name, tag.rel, tag.doc); err != nil {
			return none, err
		}
	}
	rel, doc, err := a.typedLinkDoc(name, tag.name)
	if err != nil {
		return none, err
	}
	// Only populate fields that the user's existing schema accepts.
	values := map[string]string{"summary": strings.Join(strings.Fields(f.Summary), " "), "source": "[[" + source.name + "]]", "due": f.Due}
	if f.Kind == "References" {
		for _, part := range strings.Fields(f.Quote) {
			if strings.HasPrefix(part, "https://") || strings.HasPrefix(part, "http://") {
				values["url"] = part
				break
			}
		}
	}
	if f.Kind == "People" {
		for _, n := range f.Related {
			if p := a.g.find(n); p != nil && p.exists && slices.ContainsFunc(core.ReadHeader(p.doc, nil).Tags, func(t string) bool { return strings.EqualFold(t, a.predefined("Companies")) }) {
				values["company"] = "[[" + p.name + "]]"
				break
			}
		}
	}
	for _, field := range a.tagDefs(tag.name) {
		v := values[strings.ToLower(field.Name)]
		if v == "" || field.TypeOf() == core.TypeRollup {
			continue
		}
		if fit, ok := field.Fit(v, a.g.dateFmt); ok {
			if _, err := core.SetPageField(doc, field.Name, fit, a.tagDefs); err != nil {
				return none, err
			}
		}
	}
	core.AppendBlock(doc, nil, "[["+source.name+"]] — "+strings.Join(strings.Fields(f.Quote), " "))
	if err = a.writeNewLinkPage(name, rel, doc); err != nil {
		return none, err
	}
	return generatedFile{name, sourceHash(core.Serialize(doc))}, nil
}

func (a *app) applyExtraction(p *pageState, x extraction) {
	k := &a.knowledge
	var created []generatedFile
	var failures []string
	// Companies must exist before a Person's relation is populated.
	order := make([]int, 0, len(x.Facts))
	for _, companies := range []bool{true, false} {
		for i, f := range x.Facts {
			if (f.Kind == "Companies") == companies {
				order = append(order, i)
			}
		}
	}
	for _, i := range order {
		f := x.Facts[i]
		x.Facts[i].Tag = a.predefined(f.Kind)
		file, err := a.createObject(p, f)
		if err != nil {
			failures = append(failures, err.Error())
		} else if file.Name != "" {
			created = append(created, file)
		}
	}
	k.replace(p.rel, "Organized", x, a.clock(), created...)
	if len(failures) > 0 {
		k.problem = fmt.Sprintf("%d notes could not be created. %s", len(failures), failures[0])
	}
}

// Undo recycles only unmodified notes created by this particular operation.
func (a *app) undoOrganization() {
	k := &a.knowledge
	if len(k.History) == 0 {
		return
	}
	last := k.History[len(k.History)-1]
	kept := 0
	for _, file := range last.Created {
		p := a.g.find(file.Name)
		if p == nil || !p.exists {
			continue
		}
		data, err := os.ReadFile(filepath.Join(a.dir, p.rel))
		if err != nil || p.unsaved() || sourceHash(data) != file.Hash || sourceHash(core.Serialize(p.doc)) != file.Hash {
			kept++
			continue
		}
		g := &core.Graph{Dir: a.dir}
		if _, err = g.TrashPage(&core.Page{Name: p.name, File: p.rel, HasFile: true}); err != nil {
			k.problem = err.Error()
			return
		}
		a.removed(p)
	}
	if len(last.Created) > 0 {
		a.loadTrash()
	}
	k.undo()
	if kept > 0 {
		k.problem = fmt.Sprintf("Kept %d notes that changed since organization.", kept)
	}
}

// Each fact is held once. All views and relationships reuse the index
// until a successful update invalidates it.
type knowledgeIndex struct {
	all                             []factRef
	objects, byPage, names, reverse map[string][]int
	review                          []int
}

func (k *organizer) lookup() *knowledgeIndex {
	if k.index != nil {
		return k.index
	}
	idx := &knowledgeIndex{objects: map[string][]int{}, byPage: map[string][]int{}, names: map[string][]int{}, reverse: map[string][]int{}}
	var pages []string
	count := 0
	for rel, src := range k.Sources {
		pages = append(pages, rel)
		count += len(src.Facts)
	}
	slices.Sort(pages)
	slices.Reverse(pages)
	idx.all = make([]factRef, 0, count)
	for _, rel := range pages {
		for i, f := range k.Sources[rel].Facts {
			if f.Skipped {
				continue
			}
			j := len(idx.all)
			idx.all = append(idx.all, factRef{f, rel, i})
			idx.byPage[rel] = append(idx.byPage[rel], j)
			idx.objects[f.key()] = append(idx.objects[f.key()], j)
			idx.names[f.Name] = append(idx.names[f.Name], j)
			if len(f.Candidates) > 0 {
				idx.review = append(idx.review, j)
			}
			for _, n := range f.Related {
				idx.reverse[n] = append(idx.reverse[n], j)
			}
		}
	}
	k.index = idx
	return idx
}
func (k *organizer) reviewCount() int { return len(k.lookup().review) }

// Only send object names from the predefined tag tables, never another
// note's body, custom field values, or the rest of the workspace.
func (a *app) taggedNames(kind string) []string {
	tag := a.predefined(kind)
	var names []string
	for p := range a.g.supertags[strings.ToLower(tag)] {
		if p.exists && !privateBlock(p.doc.Pre()) && slices.ContainsFunc(core.ReadHeader(p.doc, nil).Tags, func(n string) bool { return strings.EqualFold(tag, n) }) {
			names = append(names, p.name)
		}
	}
	slices.Sort(names)
	return names
}
func (a *app) knownPeople() []string { return a.taggedNames("People") }
func (a *app) knownObjects() map[string][]string {
	objects := map[string][]string{}
	for _, kind := range collections {
		names := a.taggedNames(kind)
		if len(names) > 0 {
			objects[kind] = names[:min(len(names), 100)]
		}
	}
	return objects
}
