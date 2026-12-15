package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// A command is something Grove does that a key, the menu bar, the search
// palette and Settings › Shortcuts all name: one table, so they cannot
// drift apart. Its key is its default ("" none); the user's keys are in
// the settings (keymap.go). A fixed command is only listed: its keys are
// the outline's own (Enter, Tab, the arrows) or the system's (⌘C).
type command struct {
	id, name string
	group    string // Settings › Shortcuts' heading
	menu     string // the menu bar's menu ("" none)
	key      string
	scope    scope
	fixed    bool
	keys     []string // a fixed command's keys, as combos where they are one
	shows    string   // a fixed command's keys as written, when not combos (chords)
	run      func(a *app, c *ui.Context)
	enabled  func(a *app) bool // nil: always
	checked  func(a *app) bool // a menu checkbox's state; nil: none
}

// A scope is where a command's key is heard.
type scope uint8

const (
	scopeWindow scope = iota // anywhere, as a window shortcut
	scopeEdit                // while a block is edited
	scopeBlock               // while a block is edited or blocks are chosen
)

// alsoKeys is a fixed command's combos.
func (c *command) alsoKeys() []combo {
	var out []combo
	for _, k := range c.keys {
		if k := parseCombo(k); !k.zero() {
			out = append(out, k)
		}
	}
	return out
}

func commandByID(id string) *command {
	for i := range commands {
		if commands[i].id == id {
			return &commands[i]
		}
	}
	return nil
}

// The groups in Settings' order.
var commandGroups = []string{"App & window", "Navigate", "Page", "Writing", "Editing", "Format", "Turn into", "Chosen blocks"}

// Whether there is a page shown, a block edited, blocks chosen.
func pageShown(a *app) bool {
	return !a.offNote() && !a.journal && a.shown != nil
}
func editingBlock(a *app) bool { return a.editing != nil && a.blockFocused }
func blocksChosen(a *app) bool {
	if !a.outlineFocused {
		return false
	}
	if s := a.selIn; s != nil && s != a.sheet && a.live(s) { // chosen in the sidebar: read there
		defer a.use(s)()
	}
	_, _, ok := a.selection()
	return ok
}
func onBlocks(a *app) bool { return editingBlock(a) || blocksChosen(a) }

var commands []command

func init() {
	commands = []command{
		// App & window
		{id: "about", name: "About Grove", group: "App & window", menu: "app",
			run: func(a *app, c *ui.Context) { a.openSettingsAt("About") }},
		{id: "settings", name: "Settings…", group: "App & window", menu: "app", key: "Cmd+,",
			run: func(a *app, c *ui.Context) { a.openSettings() }},
		{id: "shortcuts", name: "Keyboard shortcuts", group: "App & window", menu: "Help", key: "Cmd+/",
			run: func(a *app, c *ui.Context) { a.openSettingsAt("Shortcuts") }},
		{id: "sidebar", name: "Show or hide the sidebar", group: "App & window", menu: "View", key: "Cmd+\\",
			run: func(a *app, c *ui.Context) {
				if a.focusMode {
					a.toggleFocusMode()
					return
				}
				a.toggleSidebar()
			}, checked: func(a *app) bool { return pick(a.compactSplit, a.sideDrawer, !a.sideHidden) }},
		{id: "darkMode", name: "Toggle dark mode", group: "App & window", menu: "View", key: "Ctrl+Cmd+D",
			run: func(a *app, c *ui.Context) { a.toggleDark(c) }, checked: func(a *app) bool { return a.th.dark }},
		{id: "fixedQuit", name: "Quit, hide, minimise, close", group: "App & window", fixed: true,
			keys: []string{"Cmd+Q", "Cmd+H", "Cmd+M", "Cmd+W"}},

		// Writing (writing.go)
		{id: "find", name: "Find in page", group: "Writing", menu: "Edit", key: "Cmd+F",
			run: func(a *app, c *ui.Context) { a.openFind(false) }},
		{id: "replace", name: "Find and replace", group: "Writing", menu: "Edit", key: "Alt+Cmd+F",
			run: func(a *app, c *ui.Context) { a.openFind(true) }},
		{id: "focusMode", name: "Focus mode", group: "Writing", menu: "View", key: "Shift+Cmd+\\",
			run: func(a *app, c *ui.Context) { a.toggleFocusMode() }, checked: func(a *app) bool { return a.focusMode }},
		{id: "typewriter", name: "Typewriter mode", group: "Writing", menu: "View", key: "Shift+Cmd+T",
			run: func(a *app, c *ui.Context) {
				a.prefs.Typewriter = !a.prefs.Typewriter
				a.twKey = [2]int{}
				a.saveSettings()
			},
			checked: func(a *app) bool { return a.prefs.Typewriter }},
		{id: "blockFocus", name: "Block focus", group: "Writing", menu: "View", key: "Shift+Cmd+P",
			run:     func(a *app, c *ui.Context) { a.prefs.BlockFocus = !a.prefs.BlockFocus; a.saveSettings() },
			checked: func(a *app) bool { return a.prefs.BlockFocus }},
		{id: "textBigger", name: "Bigger text", group: "Writing", menu: "View", key: "Cmd+=",
			run: func(a *app, c *ui.Context) { a.zoomText(1) }},
		{id: "textSmaller", name: "Smaller text", group: "Writing", menu: "View", key: "Cmd+-",
			run: func(a *app, c *ui.Context) { a.zoomText(-1) }},
		{id: "textActual", name: "Actual text size", group: "Writing", menu: "View", key: "Cmd+0",
			run: func(a *app, c *ui.Context) { a.zoomText(0) }},

		// Navigate
		{id: "search", name: "Search pages and blocks", group: "Navigate", menu: "Go", key: "Cmd+K",
			run: func(a *app, c *ui.Context) { a.openPalette() }},
		{id: "back", name: "Back", group: "Navigate", menu: "Go", key: "Cmd+[",
			run:     func(a *app, c *ui.Context) { a.flushEditing(); a.goBack() },
			enabled: func(a *app) bool { return len(a.back) > 0 }},
		{id: "forward", name: "Forward", group: "Navigate", menu: "Go", key: "Cmd+]",
			run:     func(a *app, c *ui.Context) { a.flushEditing(); a.goForward() },
			enabled: func(a *app) bool { return len(a.fwd) > 0 }},
		{id: "journals", name: "Journals", group: "Navigate", menu: "Go",
			run: func(a *app, c *ui.Context) { a.navigate(place{journal: true}) }},
		{id: "trash", name: "Trash", group: "Navigate", menu: "Go",
			run: func(a *app, c *ui.Context) { a.navigate(place{pages: pagesTrash}) }},
		{id: "dayBefore", name: "The day before", group: "Navigate", menu: "Go",
			run: func(a *app, c *ui.Context) { a.stepDay(-1) }},
		{id: "dayAfter", name: "The day after", group: "Navigate", menu: "Go",
			run: func(a *app, c *ui.Context) { a.stepDay(1) }},
		{id: "fixedChords", name: "Sidebar, journals, day before and after (no text focused)", group: "Navigate", fixed: true,
			shows: "t l   g j   g p   g n"},

		// Page
		{id: "newPage", name: "New page", group: "Page", menu: "File", key: "Cmd+N",
			run: func(a *app, c *ui.Context) { a.newPage() }},
		{id: "renamePage", name: "Rename page", group: "Page", menu: "File",
			run:     func(a *app, c *ui.Context) { a.startRename() },
			enabled: func(a *app) bool { return pageShown(a) && !a.shown.journal() }},
		{id: "tagPage", name: "Add tag to page", group: "Page", menu: "File",
			run: func(a *app, c *ui.Context) {
				if a.zoom != nil {
					a.zoom = nil
					a.version++
				}
				a.startPageTag(c, a.shown)
			},
			enabled: pageShown},
		{id: "deleteTag", name: "Delete tag…", group: "Page", menu: "File",
			run: func(a *app, c *ui.Context) { a.askDeleteTag(a.shown.name) },
			enabled: func(a *app) bool {
				return a.supertagDetail && a.shown != nil && !strings.EqualFold(a.g.supertagName(a.shown.name), actionSupertag)
			}},
		{id: "favorite", name: "Favorite", group: "Page", menu: "File",
			run:     func(a *app, c *ui.Context) { a.toggleFavorite(a.shown.name) },
			enabled: pageShown, checked: func(a *app) bool { return pageShown(a) && a.isFavorite(a.shown.name) }},
		{id: "openBeside", name: "Open page in the right sidebar", group: "Page", menu: "File",
			run: func(a *app, c *ui.Context) { a.pushPane(paneEntry{p: a.shown}) }, enabled: pageShown},
		{id: "copyPage", name: "Copy page as Markdown", group: "Page", menu: "Edit",
			run: func(a *app, c *ui.Context) {
				a.flushEditing()
				c.WriteClipboard(string(core.Serialize(a.shown.doc)))
				a.notice = fmt.Sprintf("Copied %q as Markdown.", a.shown.name)
			},
			enabled: pageShown},

		// Editing
		{id: "fixedEdit", name: "New block, indent, outdent, choose the block", group: "Editing", fixed: true,
			keys: []string{"Enter", "Tab", "Shift+Tab", "Escape"}},
		{id: "fixedUndo", name: "Undo, redo", group: "Editing", fixed: true, keys: []string{"Cmd+Z", "Cmd+Shift+Z"}},
		{id: "cycleTask", name: "Cycle TODO, DOING, DONE", group: "Editing", menu: "Block", key: "Cmd+Enter", scope: scopeEdit,
			run: func(a *app, c *ui.Context) { a.cycleTask() }, enabled: editingBlock},
		{id: "zoomIn", name: "Zoom into the block", group: "Editing", menu: "Block", key: "Cmd+.", scope: scopeEdit,
			run:     func(a *app, c *ui.Context) { b := a.editing; a.zoomTo(b); a.edit(b, a.caret) },
			enabled: editingBlock},
		{id: "zoomOut", name: "Zoom out", group: "Editing", menu: "Block", key: "Alt+Cmd+,", scope: scopeEdit,
			run:     func(a *app, c *ui.Context) { a.zoomOut(); a.edit(a.editing, a.caret) },
			enabled: func(a *app) bool { return editingBlock(a) && a.zoom != nil }},
		{id: "collapse", name: "Collapse", group: "Editing", menu: "Block", key: "Cmd+Up", scope: scopeEdit,
			run: func(a *app, c *ui.Context) { a.foldEdited(true) }, enabled: editingBlock},
		{id: "expand", name: "Expand", group: "Editing", menu: "Block", key: "Cmd+Down", scope: scopeEdit,
			run: func(a *app, c *ui.Context) { a.foldEdited(false) }, enabled: editingBlock},
		{id: "openLink", name: "Open the link at the caret", group: "Editing", menu: "Block", key: "Cmd+O", scope: scopeEdit,
			run: func(a *app, c *ui.Context) {
				if target, kind, ok := linkAt(a.text, a.caret); ok {
					a.follow(nil, target, kind)
				}
			},
			enabled: editingBlock},
		{id: "moveUp", name: "Move up", group: "Editing", menu: "Block", key: "Alt+Shift+Up", scope: scopeBlock,
			run: func(a *app, c *ui.Context) { a.moveBlocks(true) }, enabled: onBlocks},
		{id: "moveDown", name: "Move down", group: "Editing", menu: "Block", key: "Alt+Shift+Down", scope: scopeBlock,
			run: func(a *app, c *ui.Context) { a.moveBlocks(false) }, enabled: onBlocks},

		// Format: Markdown around the selection, or a pair at the caret
		{id: "bold", name: "Bold", group: "Format", menu: "Format", key: "Cmd+B", scope: scopeEdit,
			run: func(a *app, c *ui.Context) { a.wrapEdited("**", "**") }, enabled: editingBlock},
		{id: "italic", name: "Italic", group: "Format", menu: "Format", key: "Cmd+I", scope: scopeEdit,
			run: func(a *app, c *ui.Context) { a.wrapEdited("_", "_") }, enabled: editingBlock},
		{id: "strike", name: "Strikethrough", group: "Format", menu: "Format", key: "Cmd+Shift+X", scope: scopeEdit,
			run: func(a *app, c *ui.Context) { a.wrapEdited("~~", "~~") }, enabled: editingBlock},
		{id: "code", name: "Inline code", group: "Format", menu: "Format", key: "Cmd+E", scope: scopeEdit,
			run: func(a *app, c *ui.Context) { a.wrapEdited("`", "`") }, enabled: editingBlock},
		{id: "highlight", name: "Highlight", group: "Format", menu: "Format", key: "Cmd+Shift+H", scope: scopeEdit,
			run: func(a *app, c *ui.Context) { a.wrapEdited("==", "==") }, enabled: editingBlock},
		{id: "pageLink", name: "Link to a page", group: "Format", menu: "Format", key: "Cmd+L", scope: scopeEdit,
			run: func(a *app, c *ui.Context) { a.wrapEdited("[[", "]]") }, enabled: editingBlock},

		// Turn into: the block edited, or every block chosen
		{id: "toText", name: "Text", group: "Turn into", menu: "Turn into", key: "Alt+Cmd+0", scope: scopeBlock,
			run: func(a *app, c *ui.Context) { a.turnBlocks("text") }, enabled: onBlocks},
		{id: "toH1", name: "Heading 1", group: "Turn into", menu: "Turn into", key: "Alt+Cmd+1", scope: scopeBlock,
			run: func(a *app, c *ui.Context) { a.turnBlocks("h1") }, enabled: onBlocks},
		{id: "toH2", name: "Heading 2", group: "Turn into", menu: "Turn into", key: "Alt+Cmd+2", scope: scopeBlock,
			run: func(a *app, c *ui.Context) { a.turnBlocks("h2") }, enabled: onBlocks},
		{id: "toH3", name: "Heading 3", group: "Turn into", menu: "Turn into", key: "Alt+Cmd+3", scope: scopeBlock,
			run: func(a *app, c *ui.Context) { a.turnBlocks("h3") }, enabled: onBlocks},
		{id: "toTask", name: "Task", group: "Turn into", menu: "Turn into", scope: scopeBlock,
			run: func(a *app, c *ui.Context) { a.turnBlocks("task") }, enabled: onBlocks},
		{id: "toQuote", name: "Quote", group: "Turn into", menu: "Turn into", scope: scopeBlock,
			run: func(a *app, c *ui.Context) { a.turnBlocks("quote") }, enabled: onBlocks},
		{id: "toCode", name: "Code block", group: "Turn into", menu: "Turn into", scope: scopeBlock,
			run: func(a *app, c *ui.Context) { a.turnBlocks("code") }, enabled: onBlocks},

		// Chosen blocks
		{id: "fixedChosen", name: "Choose more, copy, cut, paste as Markdown, delete", group: "Chosen blocks", fixed: true,
			keys: []string{"Shift+Up", "Shift+Down", "Cmd+C", "Cmd+X", "Cmd+V", "Backspace"}},
	}
}

// runCommand runs command id where it applies: a block command on the
// block edited (its text as typed so far) or the blocks chosen.
func (a *app) runCommand(c *ui.Context, id string) bool {
	if id == undoBlockID || id == redoBlockID { // the Edit menu's, while the block edited has the keyboard
		return a.menuUndo(c, id, false)
	}
	cmd := commandByID(id)
	if cmd == nil || cmd.fixed || cmd.run == nil || cmd.enabled != nil && !cmd.enabled(a) {
		return false
	}
	if a.editing != nil {
		a.syncText(a.text)
	}
	if a.settingsOpen && cmd.group != "App & window" && !strings.HasPrefix(cmd.id, "text") {
		// A command for the note (New page, Search, Back…) closes Settings
		// first: run behind it, it would act on a page nobody sees.
		a.closeSettings()
	}
	if s := a.selIn; a.editing == nil && s != nil && s != a.sheet && a.live(s) && cmd.enabled != nil && blocksChosen(a) {
		defer a.use(s)() // a command for chosen blocks runs where they were chosen
	}
	cmd.run(a, c)
	a.version++
	c.Invalidate()
	return true
}

// menuUndo runs Grove's Edit › Undo or Redo (id) when Grove has them, and
// reports whether it did. carried: it follows Grove Undos and Redos queued
// since the last frame, with no other command between, of which one ran:
// it is Grove's though the block left edited has its focus bound only
// when it is drawn.
func (a *app) menuUndo(c *ui.Context, id string, carried bool) bool {
	if st := a.undoState(c, carried); !st.own || id == undoBlockID && !st.undo || id == redoBlockID && !st.redo {
		return false
	}
	a.syncText(a.text)
	if id == undoBlockID {
		a.undoStep()
	} else {
		a.redoStep()
	}
	a.version++
	c.Invalidate()
	return true
}

// windowKeys runs the window commands whose keys were pressed.
func (a *app) windowKeys(c *ui.Context) {
	if a.recording != "" { // the keys go to Settings › Shortcuts
		return
	}
	for i := range commands {
		cmd := &commands[i]
		if cmd.fixed || cmd.scope != scopeWindow {
			continue
		}
		if k := a.binding(cmd.id); !k.zero() && c.Shortcut(k.mods, k.key) {
			a.runCommand(c, cmd.id)
		}
	}
}

// keyCommand is the block command a key is bound to, in the scopes given.
func (a *app) keyCommand(mods ui.Modifiers, key ui.Key, scopes ...scope) *command {
	for i := range commands {
		cmd := &commands[i]
		if cmd.fixed || cmd.scope == scopeWindow {
			continue
		}
		in := false
		for _, s := range scopes {
			in = in || cmd.scope == s
		}
		if k := a.binding(cmd.id); in && !k.zero() && k.mods == mods && k.key == key {
			return cmd
		}
	}
	return nil
}

// --- What the block commands do ----------------------------------------

func (a *app) cycleTask() {
	b := a.editing
	before, caret := runeLen(b.Content), a.caret
	if a.do(core.Op{Op: "cycle_todo", At: a.path(b)}) {
		c := max(caret+runeLen(b.Content)-before, 0)
		a.edit(b, c)
	}
}

// foldEdited collapses or expands the block edited.
func (a *app) foldEdited(fold bool) {
	b := a.editing
	a.flatten()
	i, ok := a.rowOf[b]
	if !ok {
		return
	}
	r := a.rows[i]
	if r.noteLink {
		return
	}
	if fold && (len(b.Children) > 0 || r.carryParent) && !b.Collapsed || !fold && b.Collapsed {
		a.toggleLater(a.cur, b, a.now, r.carryParent)
	}
}

func (a *app) moveBlocks(up bool) {
	if b := a.editing; b != nil {
		caret := a.caret
		a.move(b, up)
		a.edit(b, caret)
		return
	}
	a.moveChosen(up)
}

// wrapEdited puts left and right around the selection of the block
// edited, or takes them off when they are there; with no selection it puts
// the pair at the caret, which goes between them.
func (a *app) wrapEdited(left, right string) {
	b := a.editing
	text, lo, hi := wrapRunes([]rune(b.Content), min(a.anchor, a.caret), max(a.anchor, a.caret), left, right)
	if a.do(core.Op{Op: "set_content", At: a.path(b), Content: text}) {
		a.edit(b, hi)
		a.anchor = lo
	}
}

func wrapRunes(r []rune, lo, hi int, left, right string) (text string, nlo, nhi int) {
	lo, hi = min(max(lo, 0), len(r)), min(max(hi, 0), len(r))
	l, rr := []rune(left), []rune(right)
	if lo >= len(l) && hi+len(rr) <= len(r) && string(r[lo-len(l):lo]) == left && string(r[hi:hi+len(rr)]) == right && lo < hi {
		out := string(r[:lo-len(l)]) + string(r[lo:hi]) + string(r[hi+len(rr):])
		return out, lo - len(l), hi - len(l)
	}
	out := string(r[:lo]) + left + string(r[lo:hi]) + right + string(r[hi:])
	return out, lo + len(l), hi + len(l)
}

// turnBlocks turns the block edited, or each block chosen, into kind, as
// one step of undo.
func (a *app) turnBlocks(kind string) {
	if b := a.editing; b != nil {
		before := runeLen(b.Content)
		caret := a.caret
		if a.do(core.Op{Op: "set_content", At: a.path(b), Content: turnInto(b.Content, kind)}) {
			a.edit(b, max(caret+runeLen(b.Content)-before, 0))
		}
		return
	}
	lo, hi, ok := a.selection()
	if !ok {
		return
	}
	a.cur = a.rows[lo].p
	var ops []core.Op
	for _, r := range a.rows[lo : hi+1] {
		if r.p == a.cur && !r.projected {
			ops = append(ops, core.Op{Op: "set_content", At: a.path(r.b), Content: turnInto(r.b.Content, kind)})
		}
	}
	a.do(ops...)
}

// turnInto is a block's text as kind: plain text, a heading, a task, a
// quote or a code block. What made it the kind it was (a task marker, a
// heading's #s, a quote's >, a code fence) goes; a priority stays.
func turnInto(s, kind string) string {
	if strings.HasPrefix(s, "```") { // a code block: its code
		if i := strings.IndexByte(s, '\n'); i >= 0 {
			s = strings.TrimSuffix(strings.TrimSuffix(s[i+1:], "```"), "\n")
		}
	}
	if m := marker(s); m != "" {
		s = strings.TrimPrefix(s[len(m):], " ")
	}
	// A priority stays first, before a heading as the slash command writes
	// it ("[#A] ## x"); a heading or quote after it goes as one before it.
	pri := ""
	if loc := priorityRe.FindStringIndex(s); loc != nil {
		pri, s = s[:loc[1]], s[loc[1]:]
	}
	for {
		if loc := headingRe.FindStringIndex(s); loc != nil {
			s = s[loc[1]:]
		} else if strings.HasPrefix(s, "> ") {
			s = s[2:]
		} else {
			break
		}
	}
	switch kind {
	case "h1", "h2", "h3":
		return pri + strings.Repeat("#", int(kind[1]-'0')) + " " + s
	case "task":
		return "TODO " + pri + s
	case "quote":
		return "> " + pri + s
	case "code":
		return "```\n" + pri + s + "\n```"
	}
	return pri + s
}

// newPage makes a page "Untitled" (numbered if that is taken) and starts
// its title's rename; its file is written once something is in it.
func (a *app) newPage() {
	name := "Untitled"
	for n := 2; a.g.find(name) != nil; n++ {
		name = fmt.Sprintf("Untitled %d", n)
	}
	a.flushEditing()
	a.navigate(place{p: a.g.page(name)})
	a.startRename()
}

// toggleDark draws the other of light and dark, and keeps it.
func (a *app) toggleDark(c *ui.Context) {
	a.prefs.Theme = pick(a.th.dark, "light", "dark")
	a.saveSettings()
}
