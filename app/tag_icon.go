package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
	"grove/reicon"
)

// A tag's icon and colour, as Bear and Capacities give them: one of
// Grove's Reicon outline icons named on the tag's page
// (core.IconProperty), drawn in the tag's colour (core.ColorProperty, one
// of the theme's tagHues; by default one picked from its name) wherever
// the tag has a row or a chip of its own. No icon, or a name Grove does
// not ship, draws #. The tag's name stays in the text colours.

const (
	pickCols  = 8  // icons a picker row
	pickCell  = 44 // a picker cell, square
	pickIcon  = 22 // the icon in it
	pickWidth = pickCols*pickCell + 2*12
	pickRows  = 7 // rows in view
)

// The icons parsed, nil for a name that failed: at most svgKeep, those
// drawn most lately. Two generations: a lookup finds an icon in either
// and keeps it in the newer; when the newer is full it becomes the older
// and the older ones go. Scrolling the whole picker parses every icon
// once, and keeps no more than this.
const svgKeep = 512

var tagSVGs, oldSVGs = map[string]*ui.SVG{}, map[string]*ui.SVG{}

func reiconSVG(name string) *ui.SVG {
	if s, ok := tagSVGs[name]; ok {
		return s
	}
	s, ok := oldSVGs[name]
	if !ok {
		if data := reicon.SVG(name); data != nil {
			s, _ = ui.ParseSVG(data)
		}
	}
	if len(tagSVGs) >= svgKeep/2 {
		oldSVGs, tagSVGs = tagSVGs, map[string]*ui.SVG{}
	}
	tagSVGs[name] = s
	return s
}

// svgsKept is how many parsed icons are kept.
func svgsKept() int { return len(tagSVGs) + len(oldSVGs) }

// tagIconName is the icon tag's page names, when Grove has it; else "".
func (a *app) tagIconName(tag string) string {
	p := a.g.find(tag)
	if p == nil {
		return ""
	}
	if n := core.TagIcon(p.doc); reicon.Has(n) {
		return n
	}
	return ""
}

// tagColorName is the colour tag is drawn in (core.TagColor): its page's
// when Grove knows it, else the one its name gives.
func (a *app) tagColorName(tag string) string {
	var doc *core.Document
	if p := a.g.find(tag); p != nil {
		doc = p.doc
	}
	return core.TagColor(doc, a.g.supertagName(tag))
}

// hueOf is the theme's shade of the named tag colour; none (or a name
// that is not one) is ink.
func (a *app) hueOf(name string, ink ui.Color) ui.Color {
	if i := slices.Index(core.TagColors, name); i >= 0 {
		return a.th.tagHues[i]
	}
	return ink
}

// tagInk is tag's colour in this theme; ink when its colour is none.
func (a *app) tagInk(tag string, ink ui.Color) ui.Color {
	return a.hueOf(a.tagColorName(tag), ink)
}

// tagIcon is a tag's icon, size square, in the tag's colour (ink when it
// has none): # when it has no icon.
func (a *app) tagIcon(c *ui.Context, tag string, size float32, ink ui.Color) ui.Element {
	s := reiconSVG(a.tagIconName(tag))
	if s == nil {
		s = icon("hashtag")
	}
	return ui.Icon(c, s).Size(size, size).Shrink(0).TextColor(a.tagInk(tag, ink))
}

// setTagIcon names tag's icon on its page ("" for none). Only icon lines
// change (core.SetTagIcon normalises them), and the page is the tag's
// own, never a file another page owns. It is an ordinary edit of the
// page's document: one undo step on that page, saved by its writer. A
// page not open yet is first opened as showing it would (its file read
// and watched), but not shown; one with no file is made. The current
// page, the caret and the block being edited stay as they are.
func (a *app) setTagIcon(tag, name string) {
	if err := a.writeTagLook(tag, &name, nil); err != nil {
		a.notice = "Icon not changed: " + err.Error()
	}
}

// setTagColor names tag's colour on its page, as setTagIcon its icon: one
// of core.TagColors, core.NoColor, or "" (the line off: its default).
func (a *app) setTagColor(tag, name string) {
	if err := a.writeTagLook(tag, nil, &name); err != nil {
		a.notice = "Colour not changed: " + err.Error()
	}
}

// tagIconHook runs after an icon change: tests change the file there.
var tagIconHook func()

// writeTagLook sets tag's icon and colour, each when given, in one undo
// step.
func (a *app) writeTagLook(tag string, iconName, color *string) error {
	if iconName != nil && *iconName != "" && !core.ValidIconName(*iconName) {
		return fmt.Errorf("not an icon name: %q", *iconName)
	}
	if color != nil && *color != "" && !core.ValidTagColor(*color) {
		return fmt.Errorf("not a colour: %q", *color)
	}
	tag = a.g.supertagName(tag)
	p := a.g.find(tag)
	if _, err := a.tagPageFile(tag, p); err != nil {
		return err
	}
	if p == nil {
		p = a.g.page(tag)
	}
	if p.exists {
		if err := a.openQuiet(p); err != nil {
			return err
		}
	}
	err := a.editTagPage(p, iconName, color)
	if tagIconHook != nil {
		tagIconHook()
	}
	return err
}

// editTagPage sets the icon and colour given in p's document, in place
// (the blocks, and so one being edited, stay the same blocks), as one
// undo step on p. A new page's empty first block makes way for the
// definition, as for a new field (appendSupertagRoot), unless it is being
// edited.
func (a *app) editTagPage(p *pageState, iconName, color *string) error {
	before := p.doc.Clone()
	adds := iconName != nil && *iconName != "" || color != nil && *color != ""
	if bs := p.doc.Blocks; adds && !p.exists && len(bs) == 1 && bs[0] != a.editing && !bs[0].Pre && bs[0].Content == "" && len(bs[0].Properties) == 0 && len(bs[0].Children) == 0 {
		if err := core.ApplyOps(p.doc, []core.Op{{Op: "delete", At: []int{0}}}); err != nil {
			return err
		}
	}
	changed := false
	if iconName != nil { // the names are valid: these fail before changing anything
		did, err := core.SetTagIcon(p.doc, *iconName)
		if err != nil {
			return err
		}
		changed = did
	}
	if color != nil {
		did, err := core.SetTagColor(p.doc, *color)
		if err != nil {
			return err
		}
		changed = changed || did
	}
	if !changed { // (a new line always changes the page: the empty block goes only then)
		return nil
	}
	a.typing = false // a step of its own: typing after it is another
	a.undo = append(a.undo, snapshot{s: a.sheet, p: p, doc: before, quiet: true})
	a.redo = nil
	a.trimUndo()
	a.forgetDefs()
	a.version++
	a.g.reindex(p)
	a.markDirty(p)
	return nil
}

// tagPageFile is the file of tag's own page: its file when it has one,
// else the one its name gives. Refused: a name whose file is another
// page's, and any file in the folder the scanner reads as the tag's page
// that is not the one indexed (another spelling, or not scanned yet).
func (a *app) tagPageFile(tag string, p *pageState) (string, error) {
	rel := core.PageFileFor(tag, a.g.dateFmt)
	if p != nil && p.exists {
		rel = p.rel
	}
	for _, q := range a.g.byName {
		if q != p && q.exists && strings.EqualFold(q.rel, rel) {
			return "", fmt.Errorf("%s is the page %q, not #%s's page", rel, q.name, tag)
		}
	}
	for _, f := range listPages(a.dir, a.g.dateFmt) {
		if strings.EqualFold(f.name, tag) && (p == nil || !p.exists || f.rel != p.rel) {
			return "", fmt.Errorf("%s is #%s's page too and is not read yet; try again in a moment", f.rel, tag)
		}
	}
	if p == nil || !p.exists {
		if _, err := os.Lstat(filepath.Join(a.dir, filepath.FromSlash(rel))); err == nil {
			return "", fmt.Errorf("%s is there but is not #%s's page as read", rel, tag)
		}
	}
	return rel, nil
}

// iconPicker is the open icon and colour picker: a search box, a row of
// colour swatches, "No icon", then a grid of the icons in their groups
// (a quiet label over each; none while searching), drawn in the colour
// chosen.
type iconPicker struct {
	tag    string
	query  string
	madeQ  string
	made   bool
	items  []reicon.Icon
	rows   []pickRow
	chosen int // an index in items; -1 is No icon
	color  string
	swatch bool // the keys are on the swatches
	// What the person chose: only that is written. Each means the value
	// now differs, by the person's doing, from the one the picker opened
	// with (icon0, color0), or was clicked or confirmed outright; never
	// just that a key was pressed. An icon is chosen by a click (on one,
	// or on No icon), by Enter on a search's highlighted match, or by
	// arrowing to another than the one it opened on, No icon included
	// (Down into the grid, Up to No icon, Enter removes the icon). Typing
	// or clearing a search, an arrow that stops at an end, or arrowing
	// back to where it opened chooses nothing; the same goes for the
	// swatches, where a click chooses. An icon not in the set (shown as
	// No icon) stays when only the colour is changed; a colour changed
	// meanwhile on disk stays when only the icon is.
	iconSet, colorSet bool
	icon0, color0     string
	list              ui.ListState
	ref               ui.Ref
	done              int // 1 sets the chosen icon and colour, -1 closes
	reveal            bool
}

// pickRow is a row of the grid: a group's label (n == 0), or up to
// pickCols icons from items[start].
type pickRow struct {
	label    string
	start, n int
}

// pickColors are the swatches, in order: the tag colours, then none.
var pickColors = append(slices.Clone(core.TagColors), core.NoColor)

func (a *app) openIconPicker(tag string) {
	pk := &iconPicker{tag: a.g.supertagName(tag), chosen: -1, color: a.tagColorName(tag)}
	pk.find()
	if cur := a.tagIconName(tag); cur != "" {
		for i, ic := range pk.items {
			if ic.Name == cur {
				pk.chosen = i
				pk.reveal = true
			}
		}
	}
	pk.icon0, pk.color0 = pk.chosenName(), pk.color
	pk.ref.Focus()
	a.picker = pk
}

// chosenName is the highlighted icon's name, "" for No icon.
func (pk *iconPicker) chosenName() string {
	if pk.chosen >= 0 && pk.chosen < len(pk.items) {
		return pk.items[pk.chosen].Name
	}
	return ""
}

func (pk *iconPicker) find() {
	if pk.made && pk.madeQ == pk.query {
		return
	}
	pk.iconSet = false // a search is no choice: Enter on its match, a click or an arrow is
	pk.items = reicon.Search(pk.query)
	pk.madeQ, pk.made = pk.query, true
	searching := strings.TrimSpace(pk.query) != ""
	pk.chosen = pick(searching, 0, -1)
	if len(pk.items) == 0 {
		pk.chosen = -1
	}
	pk.rows = pk.rows[:0]
	for i := 0; i < len(pk.items); {
		g := pk.items[i].Group
		if !searching {
			pk.rows = append(pk.rows, pickRow{label: g})
		}
		for i < len(pk.items) && (searching || pk.items[i].Group == g) {
			start := i
			for i < len(pk.items) && i-start < pickCols && (searching || pk.items[i].Group == g) {
				i++
			}
			pk.rows = append(pk.rows, pickRow{start: start, n: i - start})
		}
	}
	pk.list.ScrollTo(0, ui.Start)
}

// rowOf is the grid row holding item i.
func (pk *iconPicker) rowOf(i int) int {
	for r, row := range pk.rows {
		if row.n > 0 && i >= row.start && i < row.start+row.n {
			return r
		}
	}
	return 0
}

// move steps the choice by d: ±1 along the items, ±pickCols to the row
// above or below at the same column (or the row's last). No icon sits
// above the first row, the swatches above that.
func (pk *iconPicker) move(d int) {
	before := pk.chosen
	defer func() {
		pk.reveal = true
		if pk.chosen != before { // up onto the swatches, or an arrow at an end, touches no icon
			pk.iconSet = pk.chosenName() != pk.icon0
		}
	}()
	if len(pk.items) == 0 {
		pk.chosen = -1
		return
	}
	switch {
	case d == 1 || d == -1:
		switch i := pk.chosen + d; {
		case pk.chosen == -1 && d > 0:
			pk.chosen = 0
		case i < 0:
			pk.chosen = -1
		case i < len(pk.items):
			pk.chosen = i
		}
		return
	case pk.chosen == -1:
		if d > 0 {
			pk.chosen = 0
		} else {
			pk.swatch = true
		}
		return
	}
	r, step := pk.rowOf(pk.chosen), pick(d > 0, 1, -1)
	col := pk.chosen - pk.rows[r].start
	for r += step; r >= 0 && r < len(pk.rows); r += step {
		if row := pk.rows[r]; row.n > 0 {
			pk.chosen = row.start + min(col, row.n-1)
			return
		}
	}
	if d < 0 {
		pk.chosen = -1
	}
}

// moveSwatch steps the colour by d along the swatches.
func (pk *iconPicker) moveSwatch(d int) {
	before := pk.color
	i := slices.Index(pickColors, pk.color)
	pk.color = pickColors[max(0, min(len(pickColors)-1, i+d))]
	if pk.color != before { // at either end the arrow changes nothing
		pk.colorSet = pk.color != pk.color0
	}
}

func (a *app) iconPickerCommit() {
	pk := a.picker
	if pk == nil || pk.done == 0 {
		return
	}
	done := pk.done
	pk.done = 0
	a.picker = nil
	// A sidebar popover may hand focus back to the row after the picker opens.
	if a.editing != nil {
		a.refocusEditor()
	}
	if done < 0 {
		return
	}
	pk.find()
	var iconName, color *string
	if pk.iconSet {
		name := ""
		if pk.chosen >= 0 && pk.chosen < len(pk.items) {
			name = pk.items[pk.chosen].Name
		}
		iconName = &name
	}
	if pk.colorSet && pk.color != a.tagColorName(pk.tag) {
		c := pk.color
		if c == core.DefaultTagColor(pk.tag) {
			c = "" // its own colour again: the line comes off
		}
		color = &c
	}
	if iconName == nil && color == nil {
		return
	}
	if err := a.writeTagLook(pk.tag, iconName, color); err != nil {
		a.notice = "Icon not changed: " + err.Error()
	}
}

func (a *app) iconPickerView(c *ui.Context) {
	pk := a.picker
	if pk == nil {
		return
	}
	th := a.th
	pk.find()
	w, h := c.Size()
	ink := a.hueOf(pk.color, th.text)
	ui.Overlay(c, func() {
		scrim := ui.Box(c.Key("icon scrim")).Absolute().Left(0).Top(0).Size(w, h)
		if scrim.Clicked() {
			pk.done = -1
			c.Invalidate()
		}
		top := max(h*0.12, 24)
		panel := typed(ui.Column(c.Key("icon picker"))).Label("Icon and colour for #"+pk.tag).Absolute().Left((w-pickWidth)/2).Top(top).Width(pickWidth).
			Background(th.raised).Radius(12).Shadow(0, 6, 20, 0, th.shadow).Transition(popMotion)
		panel.Children(func() {
			ui.Row(c).Height(palInput).PaddingX(16).Gap(10).AlignItems(ui.Center).Shrink(0).Children(func() {
				iconEl(c, "search", th.text2)
				ui.TextInputBase(c.Key("icon query"), &pk.query).Bind(&pk.ref).Label("Search icons").Grow(1).
					Font(uiFace).FontSize(listText().size).LineHeight(listText().lh()).TextColor(th.text).CaretColor(th.accent).SelectionColor(th.textSel).FocusRingColor(th.accent).
					Placeholder("Search icons").PlaceholderColor(th.text2).
					OnTextKey(func(k ui.TextKey) bool {
						pk.query = k.Text()
						pk.find()
						if k.Mods != 0 {
							return false
						}
						if pk.swatch {
							switch k.Key {
							case ui.KeyLeft:
								pk.moveSwatch(-1)
							case ui.KeyRight:
								pk.moveSwatch(1)
							case ui.KeyDown:
								pk.swatch = false
								pk.reveal = true
							case ui.KeyUp:
							case ui.KeyEnter:
								pk.done = 1
							case ui.KeyEscape:
								pk.done = -1
							default:
								pk.swatch = false // typing searches
								return false
							}
							c.Invalidate()
							return true
						}
						switch k.Key {
						case ui.KeyDown:
							pk.move(pickCols)
						case ui.KeyUp:
							pk.move(-pickCols)
						case ui.KeyRight:
							if pk.query != "" && pk.chosen < 0 {
								return false
							}
							pk.move(1)
						case ui.KeyLeft:
							if pk.query != "" && pk.chosen < 0 {
								return false
							}
							pk.move(-1)
						case ui.KeyEnter:
							if len(pk.items) > 0 { // nothing found: nothing to set (No icon is its own row)
								if strings.TrimSpace(pk.query) != "" && pk.chosen >= 0 {
									pk.iconSet = true // the search's highlighted match, chosen
								}
								pk.done = 1
							}
						case ui.KeyEscape:
							pk.done = -1
						default:
							return false
						}
						c.Invalidate()
						return true
					})
			})
			ui.Box(c).Height(4).Shrink(0)
			a.pickerSwatches(c)
			none := ui.Row(c.Key("no icon")).Height(36).Margin(0, 6, 0, 6).PaddingX(10).Gap(10).AlignItems(ui.Center).Radius(8).
				Role(ui.RoleButton).Label("No icon")
			if !pk.swatch && pk.chosen == -1 || none.Hovered() {
				none.Background(th.hover)
			}
			none.Children(func() {
				ui.Icon(c, icon("hashtag")).Size(18, 18).Shrink(0).TextColor(ink)
				tsUI.on(ui.Text(c, "No icon")).TextColor(th.text)
			})
			if none.Clicked() {
				pk.chosen, pk.done, pk.iconSet = -1, 1, true
				c.Invalidate()
			}
			if len(pk.items) == 0 {
				tsUI.on(ui.Text(c.Key("no icons"), "No icons match")).TextColor(th.text2).Padding(14, 16)
			} else {
				if pk.reveal && pk.chosen >= 0 {
					pk.list.ScrollIntoView(pk.rowOf(pk.chosen))
				}
				pk.reveal = false
				ui.List(c.Key("icon grid"), &pk.list, len(pk.rows), func(r int) {
					row := pk.rows[r]
					if row.n == 0 {
						tsCaption.on(ui.Text(c.Key(r), row.label)).TextColor(th.text3).Height(pickCell).PaddingX(6).Padding(16, 6, 0, 6).SingleLine()
						return
					}
					ui.Row(c.Key(r)).Height(pickCell).Children(func() {
						for i := row.start; i < row.start+row.n; i++ {
							a.pickerCell(c, i, ink)
						}
					})
				}).Height(pickRows*pickCell+12).Padding(6, 12).Shrink(0)
			}
			ui.Box(c).Height(4).Shrink(0)
			hint := "↑↓←→ to choose, Enter to set"
			switch {
			case pk.swatch:
				hint = colorTitle(pk.color) + " · ←→ for the colour, ↓ for the icon, Enter to set"
			case pk.chosen >= 0 && pk.chosen < len(pk.items):
				hint = pk.items[pk.chosen].Name
			}
			tsCaption.on(ui.Text(c.Key("hint"), hint)).TextColor(th.text2).Padding(8, 16).Shrink(0).SingleLine()
		})
		if pk.done != 0 {
			c.Invalidate()
		}
	})
}

// colorTitle is a tag colour's name as the picker says it.
func colorTitle(name string) string {
	if name == core.NoColor {
		return "No colour"
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

// pickerSwatches is the picker's row of colours: the chosen one ringed;
// none a circle in the text colour with a slash.
func (a *app) pickerSwatches(c *ui.Context) {
	th := a.th
	pk := a.picker
	const d, cell = 18, 30
	ui.Row(c.Key("swatches")).Height(44).PaddingX(14).Gap(2).AlignItems(ui.Center).Shrink(0).Role(ui.RoleGroup).Label("Colour").Children(func() {
		for _, name := range pickColors {
			chosen := name == pk.color
			b := ui.Box(c.Key("swatch "+name)).Size(cell, cell).Radius(cell / 2).Center().Shrink(0).
				Role(ui.RoleButton).Label(colorTitle(name)).Tooltip(colorTitle(name)).Cursor(ui.CursorPointer).Selected(chosen)
			if chosen {
				b.Border(2, pick(pk.swatch, th.accent, th.text3))
			} else if b.Hovered() {
				b.Background(th.hover)
			}
			b.Children(func() {
				dot := ui.Box(c).Size(d, d).Radius(d / 2)
				if name == core.NoColor {
					dot.Border(1.5, th.text2)
				} else {
					dot.Background(a.hueOf(name, th.text))
				}
			})
			if b.Clicked() {
				pk.color, pk.colorSet = name, true
				pk.swatch = true
				pk.ref.Focus()
				c.Invalidate()
			}
		}
	})
}

func (a *app) pickerCell(c *ui.Context, i int, ink ui.Color) {
	th := a.th
	pk := a.picker
	ic := pk.items[i]
	cell := ui.Row(c.Key(ic.Name)).Size(pickCell, pickCell).Shrink(0).Radius(8).AlignItems(ui.Center).Justify(ui.Center).
		Role(ui.RoleButton).Label(ic.Name).Tooltip(ic.Name)
	switch {
	case i == pk.chosen:
		cell.Background(pick(pk.swatch, th.hover, th.selection))
	case cell.Hovered():
		cell.Background(th.hover)
	}
	cell.Children(func() {
		if s := reiconSVG(ic.Name); s != nil {
			ui.Icon(c, s).Size(pickIcon, pickIcon).TextColor(ink)
		}
	})
	if cell.Clicked() {
		pk.chosen, pk.done, pk.iconSet = i, 1, true
		c.Invalidate()
	}
}

// tagIconButton is a tag's icon, size square, in its colour, as a button
// that opens the picker: the definition's title.
func (a *app) tagIconButton(c *ui.Context, tag string, size float32) {
	th := a.th
	b := ui.Box(c.Key("tag icon")).Size(size+8, size+8).Shrink(0).Radius(6).Center().
		Label("Change icon and colour for #" + a.g.supertagName(tag)).Tooltip("Change icon and colour").Role(ui.RoleButton).Cursor(ui.CursorPointer).Focusable()
	if b.Hovered() {
		b.Background(th.hover)
	}
	b.Children(func() { a.tagIcon(c, tag, size, th.text) })
	if b.Clicked() || b.Shortcut(0, ui.KeyEnter) {
		a.openIconPicker(tag)
		c.Invalidate()
	}
}
