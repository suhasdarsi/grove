package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Deleting a tag: off every page and block that has it, then its
// definition (core.DeleteTag). Asked first, with the numbers and one
// choice: the field lines stay on the notes as text (the default), or go
// too. Every file is kept in grove/bak first; the definition's page,
// when that is all it holds, moves to grove/.recycle.

// tagDeleteAsk is a tag delete being asked about: its plan, read when it
// was asked.
type tagDeleteAsk struct {
	tag    string
	plan   core.TagDeletion // a dry run, with and without the fields
	fields core.TagDeletion
	err    error
	remove bool // remove the fields the tag defined too
}

// askDeleteTag asks before tag is deleted. Edits are saved first: the
// plan is read from the files.
func (a *app) askDeleteTag(tag string) {
	tag = a.g.supertagName(tag)
	if strings.EqualFold(tag, actionSupertag) { // Today's actions are found by it
		a.notice = "#" + actionSupertag + " is Grove's own tag for the day's actions, so it can't be deleted."
		return
	}
	ask := &tagDeleteAsk{tag: tag}
	if err := a.leaveForFiles(); err != nil { // every draft in, so the plan is read from what is shown
		a.notice = "Could not delete #" + tag + ": " + err.Error()
		return
	}
	ask.plan, ask.err = core.DeleteTag(a.dir, tag, false, true, time.Now())
	if ask.err == nil {
		ask.fields, ask.err = core.DeleteTag(a.dir, tag, true, true, time.Now())
	}
	a.tagDeleting = ask
}

// tagDeleteText is what the bar asks: what goes, in numbers.
func tagDeleteText(tag string, r core.TagDeletion, remove bool) string {
	var parts []string
	if r.Pages > 0 {
		parts = append(parts, plural(r.Pages, "page"))
	}
	if r.Blocks > 0 {
		parts = append(parts, plural(r.Blocks, "block"))
	}
	s := "Remove #" + tag
	if len(parts) > 0 {
		s += " from " + strings.Join(parts, " and ")
	}
	if remove && r.Fields > 0 {
		s += fmt.Sprintf(", with %s", plural(r.Fields, "field line"))
	}
	if r.Definition {
		if len(parts) > 0 {
			s += ","
		}
		s += " and delete its definition"
	}
	if len(parts) == 0 && !r.Definition && r.Relations == 0 {
		return "Nothing has #" + tag + " and it has no definition."
	}
	if len(parts) == 0 && !r.Definition {
		s = "Delete #" + tag
	}
	s += "?"
	if r.Relations > 0 {
		s += fmt.Sprintf(" %s to it will take any page instead.", plural(r.Relations, "relation"))
	}
	return s + " Each file is kept in grove/bak first."
}

// tagDeleteBar asks before a tag is deleted.
func (a *app) tagDeleteBar(c *ui.Context) {
	ask := a.tagDeleting
	if ask == nil {
		return
	}
	th := a.th
	ui.Column(c.Key("tag delete bar")).Padding(8, 64).Gap(8).Background(th.canceled.Alpha(0.12)).Label("Delete tag").Children(func() {
		if ask.err != nil {
			tsUI.on(ui.Text(c, "Could not read what #"+ask.tag+" is on: "+ask.err.Error())).TextColor(th.text)
			if a.button(c, "cancel tag delete", "Close", false).Clicked() {
				a.tagDeleting = nil
				c.Invalidate()
			}
			return
		}
		r := pick(ask.remove, ask.fields, ask.plan)
		tsUI.on(ui.Text(c.Key("ask"), tagDeleteText(ask.tag, r, ask.remove))).TextColor(th.text)
		ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
			if ask.fields.Fields > 0 { // the one choice: what happens to the values
				ui.Row(c.Key("fields choice")).Role(ui.RoleRadioGroup).Label("Field lines").Gap(4).Children(func() {
					for _, remove := range []bool{false, true} {
						label := pick(remove, "Remove its fields from the notes", "Keep field lines as text")
						on := ask.remove == remove
						b := tsUI.on(ui.Text(c.Key(label), label)).Padding(4, 10).Radius(6).Cursor(ui.CursorPointer).
							Role(ui.RoleRadio).Checked(on).Focusable().TextColor(pick(on, th.text, th.text2))
						if on {
							b.Background(th.surface)
						}
						if b.Clicked() || b.Shortcut(0, ui.KeyEnter) {
							ask.remove = remove
							c.Invalidate()
						}
					}
				})
			}
			ui.Box(c).Grow(1)
			if a.button(c, "confirm tag delete", "Delete #"+ask.tag, true).Clicked() {
				a.tagDeleting = nil
				a.deleteTag(ask.tag, pick(ask.remove, ask.fields, ask.plan)) // the plan shown, as shown
				c.Invalidate()
			}
			if a.button(c, "cancel tag delete", "Cancel", false).Clicked() {
				a.tagDeleting = nil
				c.Invalidate()
			}
		})
	})
}

// deleteTag carries out the plan the bar showed (core.ApplyTagDeletion:
// a file changed since is left as it is), reads back what it wrote, and
// lets go of what was the tag's: its saved view, its favourite (its page,
// when that went), and its view, if shown. Refused while any page has
// edits that could not be saved.
func (a *app) deleteTag(tag string, plan core.TagDeletion) {
	if err := a.leaveForFiles(); err != nil {
		a.notice = "Could not delete #" + tag + ": " + err.Error()
		return
	}
	for _, p := range a.g.byName {
		if p.unsaved() {
			a.notice = fmt.Sprintf("Could not delete #%s: %s has edits that could not be saved; save it first.", tag, p.name)
			return
		}
	}
	tp := a.g.find(tag)
	res, err := core.ApplyTagDeletion(a.dir, plan, time.Now())
	var rels []string
	for _, f := range res.Written {
		rels = append(rels, f.File)
	}
	a.reloadFiles(rels)
	if res.Recycled != "" && tp != nil {
		a.removed(tp)
		if a.isFavorite(tp.name) {
			a.toggleFavorite(tp.name)
		}
	}
	if err == nil || res.Definition {
		if _, ok := a.prefs.TagViews[tagViewKey(a.dir, tag)]; ok {
			delete(a.prefs.TagViews, tagViewKey(a.dir, tag))
			a.saveSettings()
		}
	}
	if a.supertagDetail && a.shown != nil && strings.EqualFold(a.g.supertagName(a.shown.name), tag) {
		a.navigate(place{supertags: true})
	}
	a.notice = tagDeleteNotice(tag, res, err)
	a.version++
}

// tagDeleteNotice says what a delete did, and what it did not.
func tagDeleteNotice(tag string, res core.TagDeletion, err error) string {
	var sb strings.Builder
	if err != nil {
		fmt.Fprintf(&sb, "#%s was not fully deleted: %s.", tag, err)
	} else {
		fmt.Fprintf(&sb, "Deleted #%s:", tag)
	}
	fmt.Fprintf(&sb, " removed from %s and %s", plural(res.Pages, "page"), plural(res.Blocks, "block"))
	if res.Fields > 0 {
		fmt.Fprintf(&sb, ", %s removed", plural(res.Fields, "field line"))
	}
	if res.FieldsKept > 0 { // more than a line under it: left as it was
		fmt.Fprintf(&sb, ", %s kept (more than a line)", plural(res.FieldsKept, "field line"))
	}
	if res.Relations > 0 {
		fmt.Fprintf(&sb, "; %s to it now %s any page", plural(res.Relations, "relation"), pick(res.Relations == 1, "takes", "take"))
	}
	switch {
	case res.Recycled != "":
		fmt.Fprintf(&sb, "; its page is in %s", filepath.ToSlash(res.Recycled))
	case res.Definition:
		sb.WriteString("; its definition is removed")
	}
	sb.WriteString(". Earlier versions are in grove/bak.")
	for _, f := range res.NotWritten {
		fmt.Fprintf(&sb, " Not changed: %s", f.File)
		if f.Error != "" {
			fmt.Fprintf(&sb, " (%s)", f.Error)
		}
		sb.WriteString(".")
	}
	return sb.String()
}
