package main

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Writing: find and replace in the page shown, focus mode, typewriter
// mode, block focus and text zoom.

// --- Text zoom -------------------------------------------------------------

// zoomText steps the notes' text size (Settings › Appearance › Text size)
// up or down through textSizes; 0 puts the default back. The interface
// keeps its size, as the zoom is for reading.
func (a *app) zoomText(step int) {
	base := classicType.body.size
	cur := base
	if a.prefs.TextSize > 0 { // not tsBody's: two steps may come in one frame
		cur = float32(a.prefs.TextSize)
	}
	if step == 0 {
		a.prefs.TextSize = 0
	} else {
		i := slices.Index(textSizes, cur)
		if i < 0 { // between steps: the nearest on the side asked
			i = 0
			for i < len(textSizes)-1 && textSizes[i] < cur {
				i++
			}
			if step > 0 && textSizes[i] > cur {
				i--
			}
		}
		i = min(max(i+step, 0), len(textSizes)-1)
		a.prefs.TextSize = int(textSizes[i])
		if textSizes[i] == base {
			a.prefs.TextSize = 0
		}
	}
	a.version++
	a.saveSettings()
	size := base
	if a.prefs.TextSize > 0 {
		size = float32(a.prefs.TextSize)
	}
	a.notice = "Text " + strconv.Itoa(int(size*100/base+0.5)) + "%"
}

// zoomWheel is ⌘ with the scroll wheel or two fingers over the note: a
// step of text size for each notch's worth.
func (a *app) zoomWheel(ev ui.InputEvent) bool {
	if ev.Kind != ui.InputScroll || ev.Mods&ui.Cmd == 0 {
		return false
	}
	a.zoomAcc -= ev.DY // toward the top is bigger, as browsers zoom
	const notch = 40
	for a.zoomAcc >= notch {
		a.zoomAcc -= notch
		a.zoomText(1)
	}
	for a.zoomAcc <= -notch {
		a.zoomAcc += notch
		a.zoomText(-1)
	}
	return true
}

// --- Focus mode, typewriter, block focus --------------------------------

// toggleFocusMode hides everything but the note: the sidebar, the
// header's buttons and crumbs, the right sidebar. A strip stays at the
// top to drag the window, with Exit focus mode at its right. The same
// key, Escape with nothing else to close, or ⌘\ leave it; the sidebar
// comes back as it was. Not kept: a window opened again shows everything.
func (a *app) toggleFocusMode() {
	if a.focusMode {
		a.focusMode = false
		a.sideHidden = a.focusSide
		return
	}
	a.focusMode, a.focusSide = true, a.sideHidden
	a.sideHidden = true
}

// focusStrip is the header in focus mode: empty, dragging the window, with
// the way out at the right while the pointer is over it.
func (a *app) focusStrip(c *ui.Context) {
	th := a.th
	strip := ui.Row(c.Key("focus strip")).Height(headerH).Shrink(0).PaddingX(12).AlignItems(ui.Center).Justify(ui.End).DragWindow()
	strip.Children(func() {
		if !strip.Hovered() {
			return
		}
		b := tsUI.on(ui.Text(c.Key("exit focus"), "Exit focus mode")).TextColor(th.text2).Padding(4, 10).Radius(6).
			Cursor(ui.CursorPointer).Role(ui.RoleButton).Label("Exit focus mode")
		if b.Hovered() {
			b.Background(th.hover).TextColor(th.text)
		}
		if b.Clicked() {
			a.toggleFocusMode()
			c.Invalidate()
		}
	})
}

// typewriterScroll keeps the block edited in the middle of the note while
// the caret moves in it or to another block: the list scrolls to it when
// the block or the caret's line changes.
func (a *app) typewriterScroll() {
	if !a.prefs.Typewriter || a.editing == nil {
		a.twKey = [2]int{}
		return
	}
	line := 0
	if r := []rune(a.text); a.caret <= len(r) {
		line = strings.Count(string(r[:a.caret]), "\n") + a.caret/80 // a long line wraps: a step every so often
	}
	key := [2]int{a.id(a.editing), line + 1}
	if key == a.twKey {
		return
	}
	a.twKey = key
	for i, it := range a.items {
		if it.kind == itemRow && a.rows[it.row].b == a.editing {
			a.list.ScrollTo(i, ui.Center)
			return
		}
	}
}

// --- Find and replace ----------------------------------------------------

// A findAct is what a key in the find bar's fields asked for.
type findAct int

const (
	findNone findAct = iota
	findNext
	findPrev
	findReplace
	findGo
	findClose
)

type findState struct {
	act            findAct
	query, repl    string
	regex, replace bool
	ref, replRef   ui.Ref
	matches        []findMatch
	cur            int
	key            string // what the matches were found for
	bad            string // the pattern's error
	marks          map[*core.Block]bool
}

// A findMatch is a match in a block's text: runes start to end.
type findMatch struct {
	p          *pageState
	b          *core.Block
	start, end int
}

// openFind shows the find bar (with replace), its field taking the keys.
func (a *app) openFind(replace bool) {
	if a.find == nil {
		a.find = &findState{}
	}
	if a.editing != nil { // the selection is what to find
		r := []rune(a.text)
		lo, hi := min(a.anchor, a.caret), max(a.anchor, a.caret)
		if lo < hi && hi <= len(r) && !strings.Contains(string(r[lo:hi]), "\n") {
			a.find.query = string(r[lo:hi])
		}
	}
	a.find.replace = a.find.replace || replace
	a.find.ref.Focus()
}

// closeFind closes the bar; the current match, if any, is opened with it
// chosen in the block's text.
func (a *app) closeFind(goThere bool) {
	f := a.find
	a.find = nil
	if f == nil || !goThere || f.cur >= len(f.matches) {
		a.outline.Focus()
		return
	}
	m := f.matches[f.cur]
	a.unfoldTo(m.p, m.b)
	a.cur = m.p
	a.edit(m.b, m.end)
	a.wantAnchor = m.start
}

// findScope is the blocks find looks in: the page shown (the zoomed
// block's, when zoomed), or the journal's days loaded.
func (a *app) findScope(each func(p *pageState, b *core.Block)) {
	var pages []*pageState
	if a.journal {
		pages = a.days
	} else if a.shown != nil {
		pages = []*pageState{a.shown}
	}
	for _, p := range pages {
		blocks := p.doc.Blocks
		if p == a.shown && a.zoom != nil {
			blocks = []*core.Block{a.zoom}
		}
		walk(blocks, func(b *core.Block) {
			if !b.Pre {
				each(p, b)
			}
		})
	}
}

// findPattern is the query as a regular expression: as typed with .*
// on, else the words literally, either way without regard to case.
func (f *findState) findPattern() (*regexp.Regexp, error) {
	if f.query == "" {
		return nil, nil
	}
	q := f.query
	if !f.regex {
		q = regexp.QuoteMeta(q)
	}
	return regexp.Compile("(?i)" + q)
}

// findMatches finds the matches again when the query, the options or the
// text changed.
func (a *app) findMatches() {
	f := a.find
	key := f.query + "\x00" + strconv.FormatBool(f.regex) + "\x00" + strconv.Itoa(a.version) + "\x00" + strconv.Itoa(len(a.days))
	if a.shown != nil {
		key += a.shown.rel
	}
	if key == f.key {
		return
	}
	f.key = key
	f.matches, f.bad = f.matches[:0], ""
	f.marks = map[*core.Block]bool{}
	re, err := f.findPattern()
	if err != nil {
		f.bad = "Not a pattern: " + strings.TrimPrefix(err.Error(), "error parsing regexp: ")
		return
	}
	if re == nil {
		return
	}
	a.findScope(func(p *pageState, b *core.Block) {
		s := b.Content
		for _, loc := range re.FindAllStringIndex(s, -1) {
			if loc[0] == loc[1] {
				continue
			}
			f.matches = append(f.matches, findMatch{p, b, runeLen(s[:loc[0]]), runeLen(s[:loc[1]])})
			f.marks[b] = true
		}
	})
	f.cur = min(f.cur, max(len(f.matches)-1, 0))
}

// findStep moves to the next (1) or the one before (-1), and shows it.
func (a *app) findStep(c *ui.Context, d int) {
	f := a.find
	if len(f.matches) == 0 {
		return
	}
	f.cur = (f.cur + d + len(f.matches)) % len(f.matches)
	a.showMatch()
}

// showMatch scrolls the current match's block into the middle.
func (a *app) showMatch() {
	f := a.find
	if f.cur >= len(f.matches) {
		return
	}
	m := f.matches[f.cur]
	b := m.b
	a.unfoldTo(m.p, b) // a match in a folded block is shown, not just counted
	a.flatten()
	for i, it := range a.items {
		if it.kind == itemRow && a.rows[it.row].b == b {
			a.list.ScrollTo(i, ui.Center)
			return
		}
	}
}

// replaceMatches replaces the current match, or all of them; each page
// changed is one step of undo, and only the blocks changed are written.
func (a *app) replaceMatches(all bool) {
	f := a.find
	// The text being edited first, then the matches found again: typing
	// does not move a.version, and offsets from before it would cut the
	// wrong span (or past the end). Editing ends, so the input's text is
	// not written back over the replacement next frame.
	if a.editing != nil {
		a.syncText(a.text)
		a.stopEditing()
	}
	f.key = ""
	a.findMatches()
	re, err := f.findPattern()
	if err != nil || re == nil || len(f.matches) == 0 {
		return
	}
	todo := f.matches
	if !all {
		todo = f.matches[f.cur : f.cur+1]
	}
	byPage := map[*pageState]map[*core.Block][]findMatch{}
	var order []*pageState
	for _, m := range todo {
		if byPage[m.p] == nil {
			byPage[m.p] = map[*core.Block][]findMatch{}
			order = append(order, m.p)
		}
		byPage[m.p][m.b] = append(byPage[m.p][m.b], m)
	}
	n := 0
	for _, p := range order {
		var ops []core.Op
		for b, ms := range byPage[p] {
			r := []rune(b.Content)
			out := ""
			last := 0
			for _, m := range ms {
				if m.start < last || m.end > len(r) {
					continue // never past the text
				}
				hit := string(r[m.start:m.end])
				with := f.repl
				if f.regex { // $1 and the like
					with = re.ReplaceAllString(hit, f.repl)
				}
				out += string(r[last:m.start]) + with
				last = m.end
				n++
			}
			out += string(r[last:])
			if out != b.Content {
				ops = append(ops, core.Op{Op: "set_content", At: p.doc.PathOf(b), Content: out})
			}
		}
		if len(ops) > 0 {
			a.flushEditing()
			a.cur = p
			a.do(ops...)
		}
	}
	f.key = "" // find again
	a.notice = "Replaced " + plural(n, "match")
	if n == 1 {
		a.notice = "Replaced 1 match"
	}
}

// findBar is the bar under the header while finding.
func (a *app) findBar(c *ui.Context) {
	f := a.find
	th := a.th
	a.findMatches()
	act := f.act // the fields' keys, last frame
	f.act = findNone
	switch act {
	case findNext:
		a.findStep(c, 1)
	case findPrev:
		a.findStep(c, -1)
	case findReplace:
		a.replaceMatches(false)
		a.findMatches()
	case findGo, findClose:
		a.closeFind(act == findGo)
		c.Invalidate()
		return
	}
	// Enter goes to the next match (⇧ the one before) or, in the replace
	// field, replaces it; Escape closes, opening the match in the find field.
	field := func(key, placeholder string, value *string, ref *ui.Ref, enter, shiftEnter, esc findAct) ui.Element {
		return ui.TextInput(c.Key(key), value).Placeholder(placeholder).PlaceholderColor(th.text2).Label(placeholder).
			FontSize(tsUI.size).Width(240).Height(28).PaddingX(8).Radius(6).Border(0.5, th.border).
			Background(th.surface).TextColor(th.text).CaretColor(th.accent).FocusRingColor(th.accent).Bind(ref).
			OnTextKey(func(k ui.TextKey) bool {
				*value = k.Text()
				switch {
				case k.Key == ui.KeyEnter && k.Mods == 0:
					f.act = enter
				case k.Key == ui.KeyEnter && k.Mods == ui.Shift:
					f.act = shiftEnter
				case k.Key == ui.KeyEscape && k.Mods == 0:
					f.act = esc
				default:
					return false
				}
				c.Invalidate()
				return true
			})
	}
	bar := ui.Column(c.Key("find bar")).Transition(surfaceMotion).Padding(8, 16).Gap(6).Background(th.raised).Label("Find bar").Shrink(0)
	bar.Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			field("find", "Find in page", &f.query, &f.ref, findNext, findPrev, findGo)
			if a.button(c, "regex", ".*", f.regex).Tooltip("Regular expression").Label("Regular expression").Clicked() {
				f.regex = !f.regex
				c.Invalidate()
			}
			count := "No matches"
			switch {
			case f.bad != "":
				count = f.bad
			case f.query == "":
				count = ""
			case len(f.matches) > 0:
				count = strconv.Itoa(f.cur+1) + " of " + strconv.Itoa(len(f.matches))
			}
			tsCaption.w(400).on(ui.Text(c.Key("count"), count)).TextColor(pick(f.bad != "", th.canceledText, th.text2)).Grow(1).SingleLine()
			if a.iconButton(c, "previous match", "chevron-left", "Previous match", len(f.matches) > 0).Clicked() {
				a.findStep(c, -1)
			}
			if a.iconButton(c, "next match", "chevron-right", "Next match", len(f.matches) > 0).Clicked() {
				a.findStep(c, 1)
			}
			if a.button(c, "replace mode", "Replace", f.replace).Clicked() {
				f.replace = !f.replace
				if f.replace {
					f.replRef.Focus()
				}
				c.Invalidate()
			}
			if a.iconButton(c, "close find", "x", "Close find", true).Clicked() {
				a.closeFind(false)
				c.Invalidate()
			}
		})
		if f.replace {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				field("replace", "Replace with", &f.repl, &f.replRef, findReplace, findNone, findClose)
				if a.button(c, "replace one", "Replace", false).Clicked() {
					a.replaceMatches(false)
					c.Invalidate()
				}
				if a.button(c, "replace all", "Replace all", false).Clicked() {
					a.replaceMatches(true)
					c.Invalidate()
				}
			})
		}
	})
}

// rowMarks washes a row that has a match (the current one stronger) and,
// in block focus, fades every block but the one edited.
func (a *app) rowMarks(content ui.Element, b *core.Block, editing bool) {
	th := a.th
	if f := a.find; f != nil && f.marks[b] {
		cur := f.cur < len(f.matches) && f.matches[f.cur].b == b
		content.Background(pick(cur, th.highlight, th.hover))
	}
	if a.prefs.BlockFocus && a.editing != nil && !editing {
		content.Opacity(0.3)
	}
}

// unfoldTo expands the folded blocks above b in p, below the zoomed
// block when p is zoomed (which shows its children folded or not), so
// b has a row.
func (a *app) unfoldTo(p *pageState, b *core.Block) {
	path := p.doc.PathOf(b)
	from := 1
	if p == a.shown && a.zoom != nil {
		if zp := p.doc.PathOf(a.zoom); zp != nil {
			from = len(zp) + 1
		}
	}
	var ops []core.Op
	for k := from; k < len(path); k++ {
		if anc := p.doc.At(path[:k]); anc != nil && anc.Collapsed {
			ops = append(ops, core.Op{Op: "toggle_collapse", At: slices.Clone(path[:k])})
		}
	}
	if len(ops) == 0 {
		return
	}
	cur := a.cur
	a.cur = p
	a.do(ops...)
	a.cur = cur
}
