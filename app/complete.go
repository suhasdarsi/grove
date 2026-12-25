package main

import (
	"crypto/rand"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode/utf16"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// completion is the list under the caret while a [[link]], a #supertag, a
// ((block reference)) or an @ reference is typed (DESIGN.md section 5,
// Autocomplete), in a block or a field's editor.
type completion struct {
	kind   tokKind // tokLink, tokTag or tokBlockRef
	start  int     // where the typed name starts, in runes
	tail   int     // a reference field: the runes after what a pick replaces
	query  string
	items  []acItem
	chosen int
	reveal bool
	blocks []acItem // @ and a reference field: what is offered, collected once for the list
	to     string   // a reference field: the type it takes
	// a reference field: [[, (( or @ was open at the caret
	linking bool
	stale   bool // a page was read again: listed anew
	lost    bool // what was chosen could not be told again in the new list
}

// tokAt is a completion of @: pages and tagged blocks.
const tokAt tokKind = 101

// atLen is the most typed after @ that is still a name being looked for.
const atLen = 60

type acItem struct {
	name   string      // the page's name; a block's first line
	create bool        // "New page": no page has the name
	p      *pageState  // a block's page
	b      *core.Block // a block, for (( and @
	tag    string      // @: the tagged block's type
	nth    int         // a block: how many of its name come before it on its page
	of     int         // and how many there are
}

// placeTwins numbers the blocks of one name on one page, listed in the
// order they have there: what tells them again once the page is read anew.
func placeTwins(items []acItem) {
	type twin struct {
		p    *pageState
		name string
	}
	n := map[twin]int{}
	for i, it := range items {
		if it.b != nil {
			items[i].nth = n[twin{it.p, it.name}]
			n[twin{it.p, it.name}]++
		}
	}
	for i, it := range items {
		items[i].of = n[twin{it.p, it.name}]
	}
}

// is reports whether it, in a list made anew, is certainly what was chosen
// as was: a block by itself, else on its page by id, else by its place
// among as many of its name.
func (it acItem) is(was acItem) bool {
	switch {
	case was.b == nil:
		return it.b == nil && it.name == was.name && it.tag == was.tag && it.create == was.create
	case it.b == was.b:
		return true
	case it.b == nil || it.p != was.p:
		return false
	case was.b.ID != "":
		return it.b.ID == was.b.ID
	}
	return it.name == was.name && it.tag == was.tag && it.nth == was.nth && it.of == was.of
}

const (
	acWidth   = 280
	acRowH    = 32
	acPages   = 8  // pages listed at most
	acBlocks  = 10 // blocks listed at most
	acPadding = 4
	acHeadH   = 28 // a group's label in the / menu
)

// inCode reports whether caret is in code: in a ``` fence or after an odd
// number of ` on its line. ls is where that line starts.
func inCode(r []rune, caret int) (ls int, code bool) {
	ls = caret
	for ls > 0 && r[ls-1] != '\n' {
		ls--
	}
	var fence core.Fence
	lines := strings.Split(string(r[:ls]), "\n") // the last is "": the caret's line, read with the rest below
	lines = lines[:len(lines)-1]
	at := 0
	for _, line := range lines {
		at += len([]rune(line)) + 1
		fence.Line(line, core.RuneLines(r, at)) // a fence's closer may come after the caret
	}
	return ls, fence.In() || strings.Count(string(r[ls:caret]), "`")%2 == 1
}

// completionAt finds what is being typed at caret: inside an open [[ or
// ((, or a # that starts a tag. Code is left alone.
func completionAt(text string, caret int) (kind tokKind, start int, ok bool) {
	r := []rune(text)
	if caret > len(r) || caret < 0 {
		return 0, 0, false
	}
	ls, code := inCode(r, caret)
	if code {
		return 0, 0, false
	}
	for j := caret - 2; j >= ls; j-- {
		switch string(r[j : j+2]) {
		case "]]", "))":
			j = ls // closed: no completion from brackets
		case "[[":
			if j > ls && r[j-1] == '#' {
				return tokTag, j + 2, true
			}
			return tokLink, j + 2, true
		case "((":
			return tokBlockRef, j + 2, true
		}
	}
	if s, ok := slashAt(r, ls, caret); ok {
		return tokSlash, s, true
	}
	k := caret
	for k > ls && isTagChar(r[k-1]) {
		k--
	}
	if k > ls && r[k-1] == '#' && (k-1 == ls || strings.ContainsRune(" \t(", r[k-2])) {
		return tokTag, k, true
	}
	// @ at the start of a line or after a space: never in an email.
	for j := caret - 1; j >= ls && j >= caret-atLen-1; j-- {
		if r[j] != '@' {
			continue
		}
		if j > ls && r[j-1] != ' ' && r[j-1] != '\t' || j+1 < caret && r[j+1] == ' ' {
			break
		}
		return tokAt, j + 1, true
	}
	return 0, 0, false
}

// updateCompletion opens, updates or closes the list for the text and
// caret as they are now.
func (a *app) updateCompletion() {
	if old := a.ac; old != nil && old.stale {
		a.ac = nil
		defer a.chooseAgain(old)
	}
	field := a.fieldCompletes()
	if a.editing == nil && !field {
		a.ac = nil
		return
	}
	// A reference field's value lists its type's things. With [[, (( or @
	// open and none matching, and for / and # on its line, the usual lists
	// open as anywhere.
	if t := a.refTyping(); t.to != "" && (field || a.fieldAt != a.editing) {
		kind, _, ok := completionAt(a.text, a.caret)
		switch {
		case !field && ok && (kind == tokSlash || kind == tokTag):
		case a.text == a.acShut:
			a.ac = nil
			return
		case t.list && a.updateRefList(t):
			return
		case !t.linking:
			a.ac = nil
			return
		}
	}
	if a.anchor != a.caret || a.text == a.acShut {
		a.ac = nil
		return
	}
	kind, start, ok := completionAt(a.text, a.caret)
	var types []string
	if a.editing != nil && a.fieldAt == a.editing {
		if _, live := fieldQuery(a.text, a.caret); !live {
			a.fieldAt = nil // a quote now, or ordinary text
		} else if !ok {
			types = a.blockTypes(a.editing)
			kind, start, ok = tokField, 1, len(types) > 0
		}
	}
	if !ok || field && (kind == tokTag || kind == tokSlash) { // a field takes links and references
		a.ac = nil
		return
	}
	query := string([]rune(a.text)[start:a.caret])
	if a.ac != nil && a.ac.kind == kind && a.ac.start == start && a.ac.query == query {
		return
	}
	var tagged []acItem
	if a.ac != nil && a.ac.kind == tokAt && a.ac.start == start {
		tagged = a.ac.blocks
	}
	a.ac = &completion{reveal: true, kind: kind, start: start, query: query}
	switch kind {
	case tokField:
		a.ac.items = a.findFields(query, types)
	case tokAt:
		if tagged == nil {
			tagged = a.taggedChoices()
		}
		a.ac.blocks = tagged
		a.ac.items = a.findObjects(query, tagged)
	case tokSlash:
		a.ac.items = findCommands(query)
	case tokBlockRef:
		a.ac.items = a.findBlocks(query)
	case tokTag:
		a.ac.items = a.findSupertags(query)
	default:
		a.ac.items = a.findPages(query)
	}
}

// chooseAgain moves the choice in the list made anew to what was chosen
// in old. When that cannot be told for certain, nothing is chosen.
func (a *app) chooseAgain(old *completion) {
	if a.ac == nil {
		return
	}
	if old.chosen < 0 || old.chosen >= len(old.items) { // nothing was
		if old.lost || len(old.items) > 0 {
			a.ac.chosen, a.ac.lost = -1, old.lost
		}
		return
	}
	a.ac.chosen = slices.IndexFunc(a.ac.items, func(it acItem) bool { return it.is(old.items[old.chosen]) })
	a.ac.lost = a.ac.chosen < 0
}

// findPages lists the pages whose names hold query, without regard to
// case: the name itself first, then names starting with it, then the
// rest, shorter first; "New page" last when no page has the name.
func (a *app) findPages(query string) []acItem {
	return a.referenceChoices(query, false)
}

func (a *app) findSupertags(query string) []acItem {
	return a.referenceChoices(query, true)
}

// taggedChoices are the graph's tagged blocks, each by its text without
// its tags. Only pages that use a tag are read.
func (a *app) taggedChoices() []acItem {
	pages := map[*pageState]bool{}
	for _, on := range a.g.supertags {
		for p := range on {
			pages[p] = true
		}
	}
	sorted := make([]*pageState, 0, len(pages))
	for p := range pages {
		sorted = append(sorted, p)
	}
	sortPages(sorted)
	out := []acItem{}
	for _, p := range sorted {
		var last *core.Block
		walkTagged(p.doc.Blocks, func(b *core.Block, tag string) {
			if b == last || b.Pre {
				return
			}
			last = b
			title := firstLine(b.Content)
			for _, t := range core.BlockTags(b) {
				title, _ = core.RemoveTagText(title, t)
			}
			if title = strings.TrimSpace(title); title != "" {
				out = append(out, acItem{name: title, p: p, b: b, tag: tag})
			}
		})
	}
	placeTwins(out)
	return out
}

// findObjects lists the pages and tagged blocks whose names hold query:
// the name itself first, then names starting with it, then the rest.
func (a *app) findObjects(query string, tagged []acItem) []acItem {
	// A space typed last is part of what is looked for: once no name goes
	// on from it, the list is gone and the keys are the text's again.
	var all []acItem
	for lower, p := range a.g.byName {
		if p.exists || len(a.g.linked[lower]) != 0 {
			all = append(all, acItem{name: p.name})
		}
	}
	for _, it := range tagged {
		if it.b != a.editing {
			all = append(all, it)
		}
	}
	return rankChoices(query, all, acPages+2)
}

// rankChoices are the first n of all whose names hold query, without
// regard to case: the name itself first, then names starting with it,
// then the rest, shorter first.
func rankChoices(query string, all []acItem, n int) []acItem {
	q := strings.ToLower(query)
	type hit struct {
		acItem
		rank  int
		lower string
	}
	var hits []hit
	for _, it := range all {
		lower := strings.ToLower(it.name)
		switch i := strings.Index(lower, q); {
		case i < 0:
		case lower == q:
			hits = append(hits, hit{it, 0, lower})
		default:
			hits = append(hits, hit{it, pick(i == 0, 1, 2), lower})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].rank != hits[j].rank {
			return hits[i].rank < hits[j].rank
		}
		if len(hits[i].lower) != len(hits[j].lower) {
			return len(hits[i].lower) < len(hits[j].lower)
		}
		return hits[i].lower < hits[j].lower
	})
	var out []acItem
	for _, h := range hits[:min(len(hits), n)] {
		out = append(out, h.acItem)
	}
	return out
}

func (a *app) referenceChoices(query string, supertags bool) []acItem {
	q := strings.ToLower(strings.TrimSpace(query))
	type hit struct {
		name string
		rank int
	}
	var hits []hit
	exact := false
	add := func(lower, name string) {
		i := strings.Index(lower, q)
		if i < 0 {
			return
		}
		rank := 2
		switch {
		case lower == q:
			rank, exact = 0, true
		case i == 0:
			rank = 1
		}
		hits = append(hits, hit{name, rank})
	}
	if supertags {
		a.g.eachSupertag(add)
	} else {
		for lower, p := range a.g.byName {
			if p.exists || len(a.g.linked[lower]) != 0 {
				add(lower, p.name)
			}
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].rank != hits[j].rank {
			return hits[i].rank < hits[j].rank
		}
		if len(hits[i].name) != len(hits[j].name) {
			return len(hits[i].name) < len(hits[j].name)
		}
		return strings.ToLower(hits[i].name) < strings.ToLower(hits[j].name)
	})
	var out []acItem
	for _, h := range hits {
		if len(out) == acPages {
			break
		}
		out = append(out, acItem{name: h.name})
	}
	if q != "" && !exact {
		out = append(out, acItem{name: strings.TrimSpace(query), create: true})
	}
	return out
}

// findBlocks lists the blocks whose text holds query, without regard to
// case, across the graph; not the block being edited.
func (a *app) findBlocks(query string) []acItem {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	var out []acItem
	for _, p := range a.g.files() {
		walk(p.doc.Blocks, func(b *core.Block) {
			if b == a.editing || b.Pre {
				return
			}
			if line, match := matchingLine(b.Content, q); match != nil {
				out = append(out, acItem{name: line, p: p, b: b})
			}
		})
		if len(out) >= acBlocks {
			break
		}
	}
	placeTwins(out) // whole pages were read: each name's count is right
	return out[:min(len(out), acBlocks)]
}

// completed is the text with item put in for what was typed, and where
// the caret goes: after the closing ]] or )), added when missing. A /
// command runs instead; reopen says a list is to open at the caret.
func (a *app) completed(text string, caret int, it acItem) (s string, at int, reopen bool) {
	r := []rune(text)
	ac := a.ac
	if ac.kind == tokSlash {
		if start := min(ac.start, caret); start >= 1 && caret <= len(r) {
			return applySlash(text, start, caret, it.name, a.clock(), a.dayName)
		}
		return text, caret, false // the / went before the list was drawn again
	}
	start := min(ac.start, caret)
	head, tail := string(r[:start]), string(r[caret:])
	var ins, closer string
	switch ac.kind {
	case tokAt: // the @ goes, a link or a block reference comes
		head = string(r[:max(start-1, 0)])
		if it.b == nil {
			ins = "[[" + it.name + "]]"
		} else if id := a.blockID(it); id != "" {
			ins = "((" + id + "))"
		} else {
			return text, caret, false
		}
	case tokLink:
		ins, closer = it.name, "]]"
	case tokBlockRef:
		ins, closer = a.blockID(it), "))"
	case tokTag:
		ins = it.name
		if strings.HasSuffix(head, "#[[") {
			closer = "]]"
		} else if strings.ContainsFunc(ins, func(r rune) bool { return !isTagChar(r) }) {
			ins = "[[" + ins + "]]"
		}
	}
	if closer != "" && !strings.HasPrefix(tail, closer) {
		tail = closer + tail
	}
	n := runeLen(head) + runeLen(ins) + runeLen(closer)
	return head + ins + tail, n, false
}

// blockID is the id of a block chosen after (( or @, given one (an id::
// property, written to its page's file) if it has none.
func (a *app) blockID(it acItem) string {
	if it.b.ID != "" {
		if _, b := a.g.block(it.b.ID); b == nil { // deleted since the list was made
			a.notice = "That block was deleted; choose another."
			return ""
		}
		return it.b.ID
	}
	if err := a.openQuiet(it.p); err != nil { // the file as it is now: the id is written into it
		a.notice = err.Error()
		return ""
	}
	at := it.p.doc.PathOf(it.b)
	if at == nil { // deleted since the list was made
		a.notice = "That block was deleted; choose another."
		return ""
	}
	id, err := core.EnsureID(it.p.doc, at, newUUID)
	if err != nil {
		a.notice = "Could not give the block an id: " + err.Error()
		return ""
	}
	a.markDirty(it.p)
	a.g.reindex(it.p)
	return id
}

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// completionKey takes the list's keys while it is open: Up and Down
// choose, Enter or Tab puts the choice in, Escape closes it.
func (a *app) completionKey(k ui.TextKey, text string, caret int) bool {
	ac := a.ac
	n := len(ac.items)
	if n == 0 && !ac.lost && (ac.kind == tokAt || ac.kind == tokField || ac.kind == tokRefField) {
		return false // no list shown: the keys are the text's
	}
	switch {
	case k.Key == ui.KeyDown && k.Mods == 0 && n > 0:
		ac.chosen = (ac.chosen + 1) % n
		ac.reveal = true
	case k.Key == ui.KeyUp && k.Mods == 0 && n > 0:
		ac.chosen = (max(ac.chosen, 0) + n - 1) % n
		ac.reveal = true
	case (k.Key == ui.KeyEnter || k.Key == ui.KeyTab) && k.Mods == 0 && ac.lost && ac.chosen < 0:
		// What was chosen is gone: the key neither links nor splits the
		// line. With no list on screen it closes the list.
		if n == 0 {
			a.acShut, a.ac = text, nil
		}
	case (k.Key == ui.KeyEnter || k.Key == ui.KeyTab) && k.Mods == 0 && n > 0 && ac.chosen >= 0:
		s := a.selectCompletion(text, caret, ac.items[ac.chosen])
		if s != text {
			k.SetText(s)
		}
	case k.Key == ui.KeyEscape && k.Mods == 0:
		if ac.kind == tokField {
			a.fieldAt = nil // the > stays, as text
		}
		a.acShut, a.ac = text, nil
	default:
		return false
	}
	return true
}

// selectCompletion runs the same choice from the keyboard and mouse.
func (a *app) selectCompletion(text string, caret int, it acItem) string {
	a.editHere()
	ac := a.ac
	switch ac.kind {
	case tokField:
		return a.chooseField(text, it)
	case tokRefField:
		return a.chooseRef(text, it)
	}
	s, at, reopen := a.completed(text, caret, it)
	a.putText(s, at)
	if ac.kind == tokTag {
		a.applySupertag(it.name)
	}
	if reopen {
		a.acShut = ""
	}
	return s
}

// putText makes s the edited text with the caret at caret, the list
// closed.
func (a *app) putText(s string, caret int) {
	if a.editing == nil && a.supertagEdit != nil { // a field's editor
		a.supertagEdit.text, a.supertagEdit.caretTo = s, caret+1
	}
	a.syncText(s)
	a.text, a.caretText, a.prevText = s, s, s
	a.anchor, a.caret, a.wantCaret = caret, caret, caret
	a.acShut, a.ac = s, nil
}

// wrapSelection, in a block, puts back a selection that [ or ( was typed over, inside
// the bracket and its closer, still selected: so [ twice over a word makes
// it a [[page link]], as in Logseq. lo and hi are last frame's selection.
func (a *app) wrapSelection(c *ui.Context, lo, hi int) bool {
	prev, text := []rune(a.prevText), []rune(a.text)
	if lo >= hi || hi > len(prev) || a.anchor != a.caret || a.caret != lo+1 || len(text) != len(prev)-(hi-lo)+1 {
		return false
	}
	closer := map[rune]string{'[': "]", '(': ")"}[text[lo]]
	if closer == "" || string(text[:lo]) != string(prev[:lo]) || string(text[lo+1:]) != string(prev[hi:]) {
		return false
	}
	if _, code := inCode(prev, lo); code {
		return false
	}
	s := string(text[:lo+1]) + string(prev[lo:hi]) + closer + string(prev[hi:])
	a.syncText(s)
	a.text, a.caretText, a.prevText = s, s, s
	a.wantAnchor, a.wantCaret = lo+1, hi+1
	c.Invalidate()
	return true
}

// autoPair closes a [[ or (( just typed: ]] or )) goes after the caret.
func (a *app) autoPair(c *ui.Context) {
	lo, hi := a.prevLo, a.prevHi
	a.prevLo, a.prevHi = min(a.anchor, a.caret), max(a.anchor, a.caret)
	// A field's editor opens with its value selected: what is typed there
	// replaces it.
	if a.editing != nil && a.wrapSelection(c, lo, hi) {
		a.prevLo, a.prevHi = lo+1, hi+1
		return
	}
	prev, text, caret := a.prevText, a.text, a.caret
	a.prevText = text
	if text == prev || caret < 2 || a.anchor != caret || runeLen(text) != runeLen(prev)+1 {
		return
	}
	r := []rune(text)
	if caret > len(r) || string(r[:caret-1])+string(r[caret:]) != prev {
		return // not one character typed at the caret
	}
	if r[caret-1] == ']' && a.closeTypedLink(c, prev, caret) {
		return
	}
	pair := map[string]string{"[[": "]]", "((": "))"}[string(r[caret-2:caret])]
	if pair == "" || strings.HasPrefix(string(r[caret:]), pair) {
		return
	}
	if _, _, ok := completionAt(text, caret); !ok {
		return // in code
	}
	s := string(r[:caret]) + pair + string(r[caret:])
	a.syncText(s)
	a.text, a.caretText, a.prevText = s, s, s
	a.wantCaret = caret
	c.Invalidate()
}

// completionView draws the list under the caret of the input in: 280
// wide, the elevated treatment, rows 32 tall with a 16px glyph, the
// chosen row washed in hover.
func (a *app) completionView(c *ui.Context, in ui.Element) {
	th := a.th
	box := in.Bounds()
	if box.W <= 0 || a.ac == nil || len(a.ac.items) == 0 {
		return
	}
	r := []rune(a.text)
	at := len(utf16.Encode(r[:min(a.caret, len(r))]))
	fs, _ := a.editFont()
	f := textFont(fs, 400)
	wrap := box.W
	if e := a.supertagEdit; e != nil && a.editing == nil { // a field's one line, in its own type
		st := e.textStyle()
		f = fontIn(faceName(st.face), st.size, 400)
		wrap = 1e6
	}
	f.LineHeight = 1.5
	l := ui.ShapeRichText([]ui.Span{{Text: a.text}}, f, wrap)
	cr := l.Caret(at)
	x, y := box.X+cr.X-acPadding-8, box.Y+cr.Y+cr.H+4
	ww, wh := c.Size()
	top, right, bottom, left := c.SafeArea()
	ww -= right
	wh -= bottom
	h := float32(len(a.ac.items)*acRowH+2*acPadding) + float32(len(a.ac.heads()))*acHeadH
	above, below := box.Y+cr.Y-12-top, wh-8-y
	switch {
	case h <= below: // directly under the caret
	case h <= above:
		y = box.Y + cr.Y - h - 4
	case h <= wh-top-16:
		// The complete menu fits beside the caret. Keep the typing position clear.
		y = min(y, wh-8-h)
		caretX := box.X + cr.X
		if caretX+acWidth+16 <= ww {
			x = caretX + 8
		} else {
			x = caretX - acWidth - 8
		}
	case above > below:
		h, y = above, top+8
	default:
		h = below
	}
	x = max(left+8, min(x, ww-acWidth-8))
	y = max(top+8, min(y, wh-8-h))
	ac := a.ac
	ui.Overlay(c, func() {
		panel := typed(ui.Column(c.Key("completion"))).Absolute().Left(x).Top(y).Width(acWidth).MaxHeight(max(h, 2*acRowH)).Padding(acPadding).
			Background(th.raised).Radius(12).Shadow(0, 6, 20, 0, th.shadow).Label("Suggestions").Transition(popMotion).KeepFocus()
		panel.Children(func() {
			ui.Scroll(c.Key("choices")).Shrink(1).Children(func() {
				ui.Column(c).Padding(0, 8, 0, 0).Children(func() { a.completionRows(c, ac) })
			})
		})
	})
}
func (a *app) completionRows(c *ui.Context, ac *completion) {
	th := a.th
	heads := ac.heads()
	for i, it := range ac.items {
		if g, ok := heads[i]; ok {
			head := ui.Text(c.Key("group-"+g), g).TextColor(th.text2).Height(acHeadH).Padding(10, 8, 0, 8).Shrink(0)
			tsCaption.w(500).on(head)
		}
		row := ui.Row(c.Key(i)).Height(acRowH).PaddingX(8).Gap(8).AlignItems(ui.Center).Radius(8).Transition(hoverMotion)
		row.Cursor(ui.CursorPointer)
		if i == ac.chosen && ac.reveal {
			row.ScrollIntoView()
			ac.reveal = false
		}
		if i == ac.chosen || row.Hovered() {
			row.Background(th.hover)
		}
		row.Children(func() {
			if ac.kind == tokSlash {
				slashGlyph(c, th, it.name)
			} else if ac.kind == tokRefField && !it.create {
				a.tagIcon(c, ac.to, 18, th.text2)
			} else if ac.kind == tokField {
				icon := "plus"
				if !it.create {
					icon = fieldIcon(a.fieldDefOf(it.tag, it.name))
				}
				iconEl(c.Key("glyph"), icon, th.text3)
			} else if !it.create && ac.kind == tokTag {
				a.tagIcon(c, it.name, 18, th.text2)
			} else if ac.kind == tokAt && it.b != nil {
				a.tagIcon(c, it.tag, 18, th.text2)
			} else if !it.create && (ac.kind == tokLink || ac.kind == tokAt) {
				a.pageIcon(c, a.g.find(it.name), th.text2)
			} else {
				glyph(c, th, ac.kind, it.create)
			}
			var label ui.Element
			switch {
			case it.create && ac.kind == tokRefField:
				label = ui.RichText(c, ui.Span{Text: "New " + it.tag + " ", Color: th.text2}, ui.Span{Text: it.name, Color: th.text})
			case it.create && ac.kind == tokField:
				label = ui.RichText(c, ui.Span{Text: "New field ", Color: th.text2}, ui.Span{Text: it.name, Color: th.text}, ui.Span{Text: " on #" + it.tag, Color: th.text2})
			case it.create:
				prefix := pick(ac.kind == tokTag, "New tag ", "New page ")
				label = ui.RichText(c, ui.Span{Text: prefix, Color: th.text2}, ui.Span{Text: it.name, Color: th.text})
			case ac.kind == tokTag:
				label = ui.Text(c, it.name).TextColor(th.text).Label("#" + it.name)
			case ac.kind == tokBlockRef || ac.kind == tokAt && it.b != nil:
				label = a.mentionText(c, restRuns(it.name, th, a.g.resolve, a.g.supertagName), tsUI.size)
			default:
				label = ui.Text(c, it.name).TextColor(th.text)
			}
			tsUI.on(label).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		})
		if row.Clicked() {
			a.selectCompletion(a.text, a.caret, it)
			if a.editing != nil {
				a.ref(a.editing).Focus()
			} else if a.supertagEdit != nil {
				a.supertagEdit.ref.Focus()
			}
			c.Invalidate()
		}
	}
}

// heads are the / menu's group labels: the item index each goes above.
// Other lists have none.
func (ac *completion) heads() map[int]string {
	if ac != nil && ac.kind == tokTag {
		return map[int]string{0: "Tags"}
	}
	if ac == nil || ac.kind != tokSlash {
		return nil
	}
	out, last := map[int]string{}, ""
	for i, it := range ac.items {
		if g := slashGroup(it.name); g != last {
			out[i], last = g, g
		}
	}
	return out
}

// glyph is the icon before a page, block, tag or create suggestion.
func glyph(c *ui.Context, th *theme, kind tokKind, create bool) {
	name := "file-text"
	switch {
	case create:
		name = "plus"
	case kind == tokBlockRef:
		name = "text"
	case kind == tokTag:
		name = "hashtag"
	}
	iconEl(c.Key("glyph"), name, th.text3)
}
