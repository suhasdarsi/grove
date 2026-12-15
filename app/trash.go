package main

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Trash: the pages deleted from the graph, as core keeps them in
// grove/.recycle, in Settings or from Go › Trash. Each row is the page's
// name, when it was deleted and where its
// file is kept (two deletions of one page differ there). ↑↓ choose one,
// Enter restores it, Delete or Backspace asks to delete it for good;
// Empty Trash asks for them all. Restoring never writes over a page: a
// name that is taken asks for another (Restore as…). Deleting for good
// is the one place Grove removes a file, and only ever inside
// grove/.recycle (core.Purge).

// What the Trash screen asks.
const (
	askPurge     = iota + 1 // delete one for good
	askEmpty                // delete them all for good
	askRestoreAs            // its name is taken: under which?
)

type trashAsk struct {
	kind  int
	item  core.Recycled
	count int             // askEmpty: how many, as asked
	items []core.Recycled // askEmpty: the entries shown when it asked, all it deletes
	name  string
	ref   ui.Ref
	done  int // the name field's answer, from its keys: 1 restore, -1 cancel
}

// loadTrash reads grove/.recycle again (after Grove deletes, restores or
// purges; scans read it too).
func (a *app) loadTrash() {
	if list, err := core.ListRecycled(a.dir); err == nil {
		a.setTrash(list)
	}
}

// setTrash updates the Trash screen from grove/.recycle.
func (a *app) setTrash(list []core.Recycled) {
	if slices.EqualFunc(a.trash, list, func(x, y core.Recycled) bool { return x.Same(y) }) {
		return
	}
	a.trash = list
	a.trashSel = max(0, min(a.trashSel, len(list)-1))
	if ask := a.trashAsk; ask != nil && ask.kind != askEmpty && !slices.ContainsFunc(list, func(r core.Recycled) bool { return r.File == ask.item.File }) {
		a.trashAsk = nil // what it asked about is gone
	}
}

// restoreTrash puts r back: under its own name, or as. A name a page has
// (with a file, or edits not yet saved) is never written over: Restore
// as… asks for another.
func (a *app) restoreTrash(r core.Recycled, as string) {
	as = strings.TrimSpace(as)
	name := r.Page
	if as != "" {
		name = as
	}
	askAs := func(why string) {
		a.trashAsk = &trashAsk{kind: askRestoreAs, item: r, name: name}
		a.trashAsk.ref.Focus()
		a.notice = why
	}
	if p := a.g.find(name); p != nil && (p.exists || p.dirty) {
		askAs(fmt.Sprintf("A page %q exists: restore it under another name.", name))
		return
	}
	to, err := core.RestoreEntry(a.dir, r, as)
	if err != nil && to != "" { // put back, but its copy stayed in Trash: both exist
		a.loadTrash()
		a.notice = strings.ToUpper(err.Error()[:1]) + err.Error()[1:] + "."
		return
	}
	if err != nil {
		if errors.Is(err, core.ErrRestoreNameTaken) {
			askAs(fmt.Sprintf("%s exists: restore it under another name.", core.PageFileFor(name, a.g.dateFmt)))
			return
		}
		if errors.Is(err, core.ErrRecycledChanged) {
			a.trashAsk = nil
			a.loadTrash()
			a.notice = "Not restored: " + err.Error()
			return
		}
		// Core's message ends with what to type at the command line (--as);
		// here the answer is the name field.
		msg, hint, _ := strings.Cut(err.Error(), "; nothing restored")
		if strings.Contains(hint, "--as") {
			askAs("Not restored: " + msg + ". Restore it under another name.")
			return
		}
		a.notice = "Not restored: " + err.Error()
		return
	}
	a.trashAsk = nil
	sub, file := path.Split(to)
	f := pageFile{name: displayName(strings.TrimSuffix(sub, "/"), file, a.g.dateFmt), rel: to}
	if st, err := stampOf(filepath.Join(a.dir, filepath.FromSlash(to))); err == nil {
		a.added(f, st)
	}
	a.loadTrash()
	if as != "" {
		a.notice = fmt.Sprintf("Restored %q as %q, in %s.", r.Page, f.name, to)
	} else {
		a.notice = fmt.Sprintf("Restored %q to %s.", f.name, to)
	}
}

// purgeTrash deletes for good what the question showed: its one entry,
// or every entry Trash listed when it asked, and only while each is still
// the one shown. Newer entries, and one changed since, stay; the notice
// says how many.
func (a *app) purgeTrash(ask *trashAsk) {
	a.trashAsk = nil
	entries := []core.Recycled{ask.item}
	if ask.kind == askEmpty {
		entries = ask.items
	}
	gone, left, err := core.PurgeEntries(a.dir, entries, false)
	a.loadTrash()
	switch {
	case err != nil && len(gone) == 0:
		a.notice = "Nothing deleted: " + err.Error()
	case err != nil:
		a.notice = fmt.Sprintf("Deleted %s for good, then stopped: %v", plural(len(gone), "page"), err)
	case ask.kind == askEmpty:
		a.notice = fmt.Sprintf("Emptied Trash: %s deleted for good.", plural(len(gone), "page"))
		if n := len(a.trash); n > 0 {
			a.notice += fmt.Sprintf(" %s %s left: deleted or changed after you confirmed.", plural(n, "page"), pick(n == 1, "was", "were"))
		}
	case len(left) > 0:
		a.notice = fmt.Sprintf("Not deleted: %q in Trash is no longer the one shown (it changed or went). Look again.", ask.item.Page)
	default:
		a.notice = fmt.Sprintf("Deleted %q for good.", ask.item.Page)
	}
}

// trashFolder is where r came from, as a person says it: "From Pages",
// "From Journals", or "From Pages/Work" for a page in a folder.
func trashFolder(r core.Recycled) string {
	dir := path.Dir(r.From)
	if dir == "." || dir == "" {
		dir = "pages"
	}
	parts := strings.Split(dir, "/")
	parts[0] = strings.ToUpper(parts[0][:1]) + parts[0][1:]
	return "From " + strings.Join(parts, "/")
}

// trashWhen is when r was deleted, as the screen says it.
func (a *app) trashWhen(r core.Recycled) string {
	return shownTime(r.Moved)
}

func (a *app) trashView(c *ui.Context) {
	th := a.th
	list := a.trash
	ask := a.trashAsk
	width, inset, top := float32(collectionWidth), a.gut, float32(16)
	if a.settingsOpen {
		width, inset, top = settingsColW, pick[float32](a.phone, 14, 24), 8
	}
	ui.Column(c.Key("trash")).Transition(surfaceMotion).Width(width).MaxWidthPercent(100).AlignSelf(ui.Center).Grow(1).
		Padding(top, inset, 0, inset).Gap(12).Children(func() {
		ui.Row(c.Key("title")).AlignItems(ui.Baseline).Gap(10).Children(func() {
			sectionTitle().on(ui.Text(c, "Trash")).TextColor(th.headingColor())
			if len(list) > 0 {
				tsCaption.on(ui.Text(c.Key("count"), plural(len(list), "page"))).TextColor(th.text2).Grow(1)
			}
			if len(list) > 0 && a.button(c, "empty trash", "Empty Trash…", false).Label("Empty Trash").Clicked() {
				a.trashAsk = &trashAsk{kind: askEmpty, count: len(list), items: slices.Clone(list)}
				c.Invalidate()
			}
		})
		if ask != nil {
			a.trashAskBar(c, ask)
		}
		if len(list) == 0 {
			a.emptyResult(c, "trash-2", "Trash is empty.")
			return
		}
		tsCaption.on(ui.Text(c.Key("hint"), "Newest first. ↑↓ to choose, Enter to restore, Delete to delete for good.")).TextColor(th.text3)
		a.trashKeys(c, list, ask)
		a.trashListState.Key = func(i int) any { return list[i].File }
		ui.List(c, &a.trashListState, len(list), func(i int) {
			r := list[i]
			chosen := i == a.trashSel
			row := ui.Row(c).Transition(hoverMotion).Height(40).PaddingX(10).Gap(10).AlignItems(ui.Center).Radius(6).
				Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(r.Page)
			switch {
			case chosen:
				row.Background(th.sideChosen)
			case row.Hovered():
				row.Background(th.hover)
			}
			restore, purge := false, false
			row.Children(func() {
				iconEl(c, pick(strings.HasPrefix(r.From, "journals/"), "calendar", "file-text"), th.text2)
				listText().on(ui.Text(c.Key("name"), r.Page)).TextColor(th.text).SingleLine().Shrink(1).MinWidth(0)
				tsCaption.on(ui.Text(c.Key("where"), trashFolder(r))).TextColor(th.text3).
					SingleLine().Grow(1).Shrink(1).MinWidth(0).Label(trashFolder(r))
				when := a.trashWhen(r)
				tsCaption.on(ui.Text(c.Key("when"), "Deleted "+when)).TextColor(th.text2).SingleLine().Shrink(0)
				if chosen || row.Hovered() {
					restore = a.button(c, "restore", "Restore", false).Label("Restore " + r.Page).Clicked()
					del := a.button(c, "purge", "Delete…", false).Label("Delete " + r.Page + " for good")
					del.TextColor(th.danger())
					purge = del.Clicked()
				}
			})
			switch {
			case restore:
				a.trashSel = i
				a.restoreTrash(r, "")
			case purge:
				a.trashSel = i
				a.trashAsk = &trashAsk{kind: askPurge, item: r}
			case row.Clicked():
				a.trashSel = i
			default:
				return
			}
			c.Invalidate()
		}).Grow(1)
	})
}

// trashKeys are the screen's keys while no field has them: ↑↓ choose,
// Enter restores, Delete or Backspace asks to delete for good; with a
// question open, Enter answers yes and Escape no.
func (a *app) trashKeys(c *ui.Context, list []core.Recycled, ask *trashAsk) {
	if a.editing != nil || a.pal != nil || ask != nil && ask.kind == askRestoreAs {
		return
	}
	if ask != nil {
		switch {
		case c.Shortcut(0, ui.KeyEnter):
			a.purgeTrash(ask)
		case c.Shortcut(0, ui.KeyEscape):
			a.trashAsk = nil
		default:
			return
		}
		c.Invalidate()
		return
	}
	move := func(d int) {
		a.trashSel = max(0, min(len(list)-1, a.trashSel+d))
		a.trashListState.ScrollIntoView(a.trashSel)
	}
	switch {
	case c.Shortcut(0, ui.KeyDown):
		move(1)
	case c.Shortcut(0, ui.KeyUp):
		move(-1)
	case c.Shortcut(0, ui.KeyEnter):
		a.restoreTrash(list[a.trashSel], "")
	case c.Shortcut(0, ui.KeyBackspace) || c.Shortcut(0, ui.KeyDelete):
		a.trashAsk = &trashAsk{kind: askPurge, item: list[a.trashSel]}
	default:
		return
	}
	c.Invalidate()
}

// trashAskBar is the open question: delete one or all for good (the
// count said), or the name to restore under.
func (a *app) trashAskBar(c *ui.Context, ask *trashAsk) {
	th := a.th
	bar := ui.Row(c.Key("trash ask")).Padding(8, 12).Gap(8).AlignItems(ui.Center).Radius(6)
	switch ask.kind {
	case askPurge, askEmpty:
		bar.Background(th.canceled.Alpha(0.12)).Label("Delete for good").Children(func() {
			msg := fmt.Sprintf("Delete %q for good? 1 page: its file is removed from grove/.recycle and cannot be restored.", ask.item.Page)
			yes := "Delete for good"
			if ask.kind == askEmpty {
				msg = fmt.Sprintf("Empty Trash? %s: their files are removed from grove/.recycle and cannot be restored.", plural(ask.count, "page"))
				yes = "Empty Trash"
			}
			tsUI.on(ui.Text(c, msg)).TextColor(th.text).Grow(1).Shrink(1).MinWidth(0)
			if a.button(c, "confirm purge", yes, true).Clicked() {
				a.purgeTrash(ask)
				c.Invalidate()
			}
			if a.button(c, "cancel purge", "Cancel", false).Clicked() {
				a.trashAsk = nil
				c.Invalidate()
			}
		})
	case askRestoreAs:
		bar.Background(th.hover).Label("Restore as").Children(func() {
			tsUI.on(ui.Text(c, fmt.Sprintf("%q is taken. Restore as", ask.item.Page))).TextColor(th.text).Shrink(0)
			ui.TextInput(c.Key("restore as"), &ask.name).Placeholder("Page name").PlaceholderColor(th.text2).Label("Restore as").
				FontSize(tsUI.size).Grow(1).Height(28).PaddingX(8).Radius(6).Border(0.5, th.border).
				Background(th.surface).TextColor(th.text).CaretColor(th.accent).FocusRingColor(th.accent).Bind(&ask.ref).
				OnTextKey(func(k ui.TextKey) bool {
					ask.name = k.Text()
					switch {
					case k.Key == ui.KeyEnter && k.Mods == 0:
						ask.done = 1
					case k.Key == ui.KeyEscape && k.Mods == 0:
						ask.done = -1
					default:
						return false
					}
					c.Invalidate()
					return true
				})
			if a.button(c, "confirm restore as", "Restore", true).Clicked() {
				ask.done = 1
			}
			if a.button(c, "cancel restore as", "Cancel", false).Clicked() {
				ask.done = -1
			}
			done := ask.done
			ask.done = 0
			switch done {
			case 1:
				a.restoreTrash(ask.item, ask.name)
			case -1:
				a.trashAsk = nil
			}
			if done != 0 {
				c.Invalidate()
			}
		})
	}
}
