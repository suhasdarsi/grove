package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// A tag with a definition is a type: a page takes at most one, from
// "+ Add type" under its title. Action Item, the old task tag, is not a
// type of note.
func (a *app) pickerType(name string) bool {
	return !strings.EqualFold(name, actionSupertag) && templateBlock(a.g.find(name)) != nil
}

// linkEndingAt is the target of the [[link]] or #[[tag]] whose closing
// brackets end at caret.
func linkEndingAt(text string, caret int) string {
	r := []rune(text)
	for _, t := range tokenize(text) {
		bracketed := t.kind == tokTag && t.start >= 3 && string(r[t.start-3:t.start]) == "#[["
		if (t.kind == tokLink || bracketed) && t.end+2 == caret {
			return strings.TrimSpace(t.target)
		}
	}
	return ""
}

// closeTypedLink accepts typed closers as well as the ones Grove paired
// for the user. Typing over an automatic bracket advances the caret.
func (a *app) closeTypedLink(c *ui.Context, prev string, caret int) bool {
	before := []rune(prev)
	if at := caret - 1; at < len(before) && before[at] == ']' &&
		(linkEndingAt(prev, caret) != "" || linkEndingAt(prev, caret+1) != "") {
		a.putText(prev, caret)
		c.Invalidate()
		return true
	}
	return false
}

func (a *app) newPageName(name string) bool {
	if name == "" || strings.ContainsAny(name, "[]\r\n") || strings.HasPrefix(core.PageFileFor(name, a.g.dateFmt), "journals/") {
		return false
	}
	p := a.g.find(name)
	return p == nil || p != a.cur && !p.exists && !p.unsaved()
}

func (a *app) noteTypes() []acItem {
	var types []acItem
	for p := range a.g.templates {
		if a.pickerType(p.name) {
			types = append(types, acItem{name: p.name, p: p})
		}
	}
	sort.Slice(types, func(i, j int) bool {
		return strings.ToLower(types[i].name) < strings.ToLower(types[j].name)
	})
	return types
}

func (a *app) pageType(tags []string) string {
	for _, tag := range tags {
		if a.pickerType(tag) {
			return tag
		}
	}
	return ""
}

// createTypedPage writes a new page carrying the type. The page view
// shows its fields on demand, even before their lines are written.
func (a *app) createTypedPage(name string, definition *pageState) error {
	if templateBlock(definition) == nil {
		return fmt.Errorf("%s has no template", definition.name)
	}
	if !a.newPageName(name) {
		return fmt.Errorf("%q already exists", name)
	}
	rel, err := a.tagPageFile(name, a.g.find(name))
	if err != nil {
		return err
	}
	doc := core.ParseBytes(nil)
	if _, err := core.AddPageTag(doc, definition.name, func(string) []core.Field { return nil }); err != nil {
		return err
	}
	if err := a.writeNewPage(name, rel, doc); err != nil {
		return err
	}
	a.notice = fmt.Sprintf("Created %q as %s.", name, definition.name)
	return nil
}

func (a *app) writeNewPage(name, rel string, doc *core.Document) error {
	if _, err := core.WriteBacked(a.dir, rel, nil, false, core.Serialize(doc), a.clock()); err != nil {
		return err
	}
	st, err := stampOf(filepath.Join(a.dir, filepath.FromSlash(rel)))
	if err != nil {
		return err
	}
	a.added(pageFile{name: name, rel: rel}, st)
	return nil
}

// addNewType gives p the type named, making the type first if there is
// none of that name.
func (a *app) addNewType(p *pageState, typed string) {
	name := tagName(typed)
	if name == "" {
		return
	}
	if err := a.createType(p, name); err != nil {
		a.notice = "Could not create the type: " + err.Error()
		return
	}
	a.addPageTag(p, name)
}

func (a *app) createType(p *pageState, name string) error {
	if strings.ContainsAny(name, "[]#\r\n") {
		return errors.New("enter a name without brackets, # or line breaks.")
	}
	if strings.EqualFold(p.name, name) {
		return errors.New("give the type a different name from this note.")
	}
	found := a.g.find(name)
	if templateBlock(found) != nil {
		return nil
	}
	if !a.newPageName(name) {
		return fmt.Errorf("%q is already a page. Configure its supertag there or choose another name.", name)
	}
	rel, err := a.tagPageFile(name, found)
	if err != nil {
		return err
	}
	page := &pageState{doc: core.ParseBytes(nil)}
	if _, err := ensureSupertagTemplate(page); err != nil {
		return err
	}
	return a.writeNewPage(name, rel, page.doc)
}
