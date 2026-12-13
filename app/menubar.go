package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The menu bar is the command table's (commands.go): every command is in
// its menu with the key it has now, and is enabled only where it applies,
// so the menus, Settings › Shortcuts, the palette and the keys say the
// same thing. The system's own items (Undo, Copy, Hide, Quit, Full
// Screen, the Window menu) keep MyGo's roles, which the text fields know.

// While a block is edited, the Edit menu's Undo and Redo are Grove's
// (undoBlock, redoBlock): macOS gives Cmd+Z to the menu before the window,
// and the system's items would send the block's input its own text undo,
// which knows nothing of the splits, moves and indents around the typing
// and takes the block's text back instead. Elsewhere the system's items
// show, so a search or rename field keeps its own undo.
const (
	undoBlockID = "undoBlock"
	redoBlockID = "redoBlock"
	undoSystem  = "role:undo" // the system's items, in menuBar's items
	redoSystem  = "role:redo"
)

// menuOrder is the menu bar's menus after the app's, by the commands'
// menu names.
var menuOrder = []string{"File", "Edit", "Format", "Block", "View", "Go", "Window", "Help"}

// A menuEntry is an item of a menu: a command (id) or a system role, or a
// separator (neither), or a submenu.
type menuEntry struct {
	id    string
	role  mygo.MenuRole
	label string
	sub   []menuEntry
}

// menuSpec is the menu bar as entries, for the window to build and for
// the tests to read: the app's menu first ("Grove"), then menuOrder.
func menuSpec() []menuEntry {
	byMenu := map[string][]menuEntry{}
	for _, c := range commands {
		if c.fixed || c.menu == "" || c.menu == "app" {
			continue
		}
		m := c.menu
		if m == "Turn into" { // a submenu of Format
			continue
		}
		byMenu[m] = append(byMenu[m], menuEntry{id: c.id, label: c.name})
	}
	var turn []menuEntry
	for _, c := range commands {
		if c.menu == "Turn into" {
			turn = append(turn, menuEntry{id: c.id, label: c.name})
		}
	}
	sep := menuEntry{}
	app := menuEntry{label: "Grove", sub: []menuEntry{
		{id: "about", label: "About Grove"}, sep,
		{id: "settings", label: "Settings…"}, sep,
		{role: mygo.RoleServices}, sep,
		{role: mygo.RoleHide}, {role: mygo.RoleHideOthers}, {role: mygo.RoleUnhide}, sep,
		{role: mygo.RoleQuit},
	}}
	out := []menuEntry{app}
	for _, m := range menuOrder {
		items := byMenu[m]
		switch m {
		case "File":
			items = append(items, sep, menuEntry{role: mygo.RoleClose})
		case "Edit":
			items = append([]menuEntry{
				{role: mygo.RoleUndo}, {role: mygo.RoleRedo},
				{id: undoBlockID, label: "Undo"}, {id: redoBlockID, label: "Redo"}, sep,
				{role: mygo.RoleCut}, {role: mygo.RoleCopy}, {role: mygo.RolePaste}, {role: mygo.RoleSelectAll}, sep,
			}, items...)
		case "Format":
			items = append(items, sep, menuEntry{label: "Turn into", sub: turn})
		case "View":
			items = append(items, sep, menuEntry{role: mygo.RoleToggleFullScreen})
		case "Window":
			out = append(out, menuEntry{role: mygo.RoleWindowMenu})
			continue
		case "Help":
			out = append(out, menuEntry{label: "Help", role: mygo.RoleHelp, sub: items})
			continue
		}
		out = append(out, menuEntry{label: m, sub: items})
	}
	return out
}

// menuState is whether command id is enabled and checked now. While
// Settings records keys, every command is off, so that the keys pressed
// reach it rather than the menus.
func (a *app) menuState(id string) (enabled, checked bool) {
	switch id {
	case undoBlockID:
		return a.undoMenu.undo, false
	case redoBlockID:
		return a.undoMenu.redo, false
	}
	c := commandByID(id)
	if c == nil || a.recording != "" {
		return false, false
	}
	enabled = c.enabled == nil || c.enabled(a)
	if c.checked != nil {
		checked = c.checked(a)
	}
	return enabled, checked
}

// installMenu puts the menu bar up for the window, built again when a key
// changes; each frame brings its items' enabled and checked state up to
// date. A command chosen runs in the next frame, as a key would.
func installMenu(s *shell, w *mygo.Window) {
	var items map[string]*mygo.MenuItem
	last := map[string]*[2]bool{} // what each item was given; nil before the first
	var ownUndo *bool             // whether Grove's Undo and Redo show; nil before the first
	build := func() {
		m, its := s.a.menuBar(func(id string) {
			s.a.menuRan = append(s.a.menuRan, id)
			w.Invalidate()
		})
		items, last, ownUndo = its, map[string]*[2]bool{}, nil
		mygo.App.SetMenu(m)
	}
	s.a.menuChanged = build
	s.a.menuSync = func(a *app) {
		if own := a.ownsUndo(); ownUndo == nil || *ownUndo != own {
			ownUndo = &own
			items[undoBlockID].SetVisible(own)
			items[redoBlockID].SetVisible(own)
			items[undoSystem].SetVisible(!own)
			items[redoSystem].SetVisible(!own)
		}
		for id, it := range items {
			if id == undoSystem || id == redoSystem {
				continue // the system enables them
			}
			e, c := a.menuState(id)
			if st, old := [2]bool{e, c}, last[id]; old == nil || *old != st {
				last[id] = &st
				it.SetEnabled(e)
				it.SetChecked(c)
			}
		}
	}
	build()
}

// menuBar is the native menu bar; chosen runs a command id in the window.
func (a *app) menuBar(chosen func(id string)) (*mygo.Menu, map[string]*mygo.MenuItem) {
	items := map[string]*mygo.MenuItem{}
	var build func(es []menuEntry) []*mygo.MenuItem
	build = func(es []menuEntry) []*mygo.MenuItem {
		var out []*mygo.MenuItem
		for _, e := range es {
			switch {
			case e.sub != nil || e.role == mygo.RoleHelp:
				out = append(out, &mygo.MenuItem{Label: e.label, Role: e.role, Submenu: build(e.sub)})
			case e.role != "":
				it := &mygo.MenuItem{Role: e.role}
				switch e.role {
				case mygo.RoleUndo:
					items[undoSystem] = it
				case mygo.RoleRedo:
					items[redoSystem] = it
				}
				out = append(out, it)
			case e.id == "":
				out = append(out, mygo.Separator())
			default:
				id := e.id
				key := a.binding(id).String()
				switch id {
				case undoBlockID:
					key = "Cmd+Z"
				case redoBlockID:
					key = "Shift+Cmd+Z"
				}
				it := &mygo.MenuItem{ID: id, Label: e.label, Accelerator: key, Hidden: id == undoBlockID || id == redoBlockID,
					Click: func(*mygo.MenuItem, *mygo.Window) { chosen(id) }}
				if c := commandByID(id); c != nil && c.checked != nil {
					it.Type = mygo.MenuItemCheckbox
				}
				items[id] = it
				out = append(out, it)
			}
		}
		return out
	}
	return mygo.NewMenu(build(menuSpec())), items
}

// An undoOwner is who has Edit › Undo and Redo, and whether Grove's would
// do something: own while the keyboard is in the block being edited. With
// the keyboard in any other field (search, find, rename, Settings) they
// are the system's, and undo that field's typing.
type undoOwner struct{ own, undo, redo bool }

// undoState decides it, the one test both for the menu, each frame, and
// for Grove's Undo and Redo when they run. Text typed and not yet synced
// is a step to undo, and wipes out the redo; with no step left, undo
// renames a page back (undoRename). carried is that it follows, with no
// other command between, a Grove Undo or Redo that ran since the last
// frame (menuUndo): it is Grove's again, as the block left edited binds its
// focus only when drawn.
func (a *app) undoState(c *ui.Context, carried bool) undoOwner {
	b := a.editing
	if a.settingsOpen || a.recording != "" || !carried && (b == nil || !c.Focused(*a.ref(b))) {
		return undoOwner{}
	}
	unsynced := b != nil && a.text != b.Content
	return undoOwner{own: true, undo: len(a.undo) > 0 || unsynced || a.renamed != nil, redo: len(a.redo) > 0 && !unsynced}
}

// ownsUndo is whether the Edit menu's Undo and Redo are Grove's this frame.
func (a *app) ownsUndo() bool { return a.undoMenu.own }

// syncMenu brings the menu bar up to date with the frame: every frame,
// Settings' too.
func (a *app) syncMenu(c *ui.Context) {
	a.undoMenu = a.undoState(c, false)
	if a.menuSync != nil {
		a.menuSync(a)
	}
}
