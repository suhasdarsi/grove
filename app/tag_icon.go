package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
	"grove/reicon"
)

// A tag's icon, as Bear and Capacities give one: a Reicon outline icon
// named on the tag's page (core.IconProperty), drawn in the text colour
// wherever the tag has a row of its own. No icon, or a name Grove does
// not know, draws #.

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

// tagIcon is a tag's icon, size square, in ink: # when it has none.
func (a *app) tagIcon(c *ui.Context, tag string, size float32, ink ui.Color) ui.Element {
	s := reiconSVG(a.tagIconName(tag))
	if s == nil {
		s = icon("hashtag")
	}
	return ui.Icon(c, s).Size(size, size).Shrink(0).TextColor(ink)
}

// setTagIcon names tag's icon on its page ("" for none). Only icon lines
// change (core.SetTagIcon normalises them), and the page is the tag's
// own, never a file another page owns. It is an ordinary edit of the
// page's document: one undo step on that page, saved by its writer. A
// page not open yet is first opened as showing it would (its file read
// and watched), but not shown; one with no file is made. The current
// page, the caret and the block being edited stay as they are.
func (a *app) setTagIcon(tag, name string) {
	if err := a.writeTagIcon(tag, name); err != nil {
		a.notice = "Icon not changed: " + err.Error()
	}
}

// tagIconHook runs after an icon change: tests change the file there.
var tagIconHook func()

func (a *app) writeTagIcon(tag, name string) error {
	if name != "" && !core.ValidIconName(name) {
		return fmt.Errorf("not an icon name: %q", name)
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
	err := a.editTagPage(p, name)
	if tagIconHook != nil {
		tagIconHook()
	}
	return err
}

// editTagPage sets the icon in p's document, in place (the blocks, and
// so one being edited, stay the same blocks), as one undo step on p. A
// new page's empty first block makes way for the definition, as for a
// new field (appendSupertagRoot), unless it is being edited.
func (a *app) editTagPage(p *pageState, name string) error {
	before := p.doc.Clone()
	if bs := p.doc.Blocks; name != "" && !p.exists && len(bs) == 1 && bs[0] != a.editing && !bs[0].Pre && bs[0].Content == "" && len(bs[0].Properties) == 0 && len(bs[0].Children) == 0 {
		if err := core.ApplyOps(p.doc, []core.Op{{Op: "delete", At: []int{0}}}); err != nil {
			return err
		}
	}
	changed, err := core.SetTagIcon(p.doc, name) // the name is valid: it fails before changing anything
	if err != nil || !changed {
		return err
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

// iconPicker is the open icon picker: a search box over a grid of every
// icon, "No icon" first.
type iconPicker struct {
	tag    string
	query  string
	madeQ  string
	made   bool
	items  []reicon.Icon
	chosen int // an index in items; -1 is No icon
	list   ui.ListState
	ref    ui.Ref
	done   int // 1 sets the chosen icon, -1 closes
	reveal bool
}

func (a *app) openIconPicker(tag string) {
	pk := &iconPicker{tag: a.g.supertagName(tag), chosen: -1}
	pk.find()
	if cur := a.tagIconName(tag); cur != "" {
		for i, ic := range pk.items {
			if ic.Name == cur {
				pk.chosen = i
				pk.reveal = true
			}
		}
	}
	pk.ref.Focus()
	a.picker = pk
}

func (pk *iconPicker) find() {
	if pk.made && pk.madeQ == pk.query {
		return
	}
	pk.items = reicon.Search(pk.query)
	pk.madeQ, pk.made = pk.query, true
	pk.chosen = pick(strings.TrimSpace(pk.query) == "", -1, 0)
	if len(pk.items) == 0 {
		pk.chosen = -1
	}
	pk.list.ScrollTo(0, ui.Start)
}

// move steps the choice by d: ±1 along a row, ±pickCols down a column.
// No icon sits above the first row.
func (pk *iconPicker) move(d int) {
	switch i := pk.chosen + d; {
	case pk.chosen == -1 && d > 0:
		pk.chosen = 0
	case i < 0:
		pk.chosen = -1
	case i >= len(pk.items):
		if d == 1 || pk.chosen/pickCols == (len(pk.items)-1)/pickCols {
			return
		}
		pk.chosen = len(pk.items) - 1
	default:
		pk.chosen = i
	}
	if len(pk.items) == 0 {
		pk.chosen = -1
	}
	pk.reveal = true
}

func (a *app) iconPickerCommit() {
	pk := a.picker
	if pk == nil || pk.done == 0 {
		return
	}
	done := pk.done
	pk.done = 0
	a.picker = nil
	if done < 0 {
		return
	}
	pk.find()
	name := ""
	if pk.chosen >= 0 && pk.chosen < len(pk.items) {
		name = pk.items[pk.chosen].Name
	}
	a.setTagIcon(pk.tag, name)
}

func (a *app) iconPickerView(c *ui.Context) {
	pk := a.picker
	if pk == nil {
		return
	}
	th := a.th
	pk.find()
	w, h := c.Size()
	ui.Overlay(c, func() {
		scrim := ui.Box(c.Key("icon scrim")).Absolute().Left(0).Top(0).Size(w, h)
		if scrim.Clicked() {
			pk.done = -1
			c.Invalidate()
		}
		top := max(h*0.16, 24)
		panel := typed(ui.Column(c.Key("icon picker"))).Label("Icon for #"+pk.tag).Absolute().Left((w-pickWidth)/2).Top(top).Width(pickWidth).
			Background(th.raised).Radius(12).Border(0.5, th.border).Shadow(0, 6, 20, 0, th.shadow).Transition(popMotion)
		panel.Children(func() {
			ui.Row(c).Height(palInput).PaddingX(16).Gap(10).AlignItems(ui.Center).Shrink(0).Children(func() {
				iconEl(c, "search", th.text2)
				ui.TextInputBase(c.Key("icon query"), &pk.query).Bind(&pk.ref).Label("Search icons").Grow(1).
					Font(uiFace).FontSize(tsBody.size).LineHeight(tsBody.lh()).TextColor(th.text).CaretColor(th.accent).SelectionColor(th.textSel).FocusRingColor(th.accent).
					Placeholder("Search icons").PlaceholderColor(th.text2).
					OnTextKey(func(k ui.TextKey) bool {
						pk.query = k.Text()
						pk.find()
						if k.Mods != 0 {
							return false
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
			ui.Box(c).Height(1).Shrink(0).Background(th.divider)
			none := ui.Row(c.Key("no icon")).Height(36).Margin(6, 6, 0, 6).PaddingX(10).Gap(10).AlignItems(ui.Center).Radius(8).
				Role(ui.RoleButton).Label("No icon")
			if pk.chosen == -1 || none.Hovered() {
				none.Background(th.hover)
			}
			none.Children(func() {
				ui.Icon(c, icon("hashtag")).Size(18, 18).Shrink(0).TextColor(th.text2)
				tsUI.on(ui.Text(c, "No icon")).TextColor(th.text)
			})
			if none.Clicked() {
				pk.chosen, pk.done = -1, 1
				c.Invalidate()
			}
			if len(pk.items) == 0 {
				tsUI.on(ui.Text(c.Key("no icons"), "No icons match")).TextColor(th.text2).Padding(14, 16)
			} else {
				rows := (len(pk.items) + pickCols - 1) / pickCols
				if pk.reveal && pk.chosen >= 0 {
					pk.list.ScrollIntoView(pk.chosen / pickCols)
				}
				pk.reveal = false
				ui.List(c.Key("icon grid"), &pk.list, rows, func(r int) {
					ui.Row(c.Key(r)).Height(pickCell).Children(func() {
						for i := r * pickCols; i < min((r+1)*pickCols, len(pk.items)); i++ {
							a.pickerCell(c, i)
						}
					})
				}).Height(min(float32(rows), pickRows)*pickCell+12).Padding(6, 12).Shrink(0)
			}
			ui.Box(c).Height(1).Shrink(0).Background(th.divider)
			hint := "↑↓←→ to choose, Enter to set"
			if pk.chosen >= 0 && pk.chosen < len(pk.items) {
				hint = pk.items[pk.chosen].Name
			}
			tsCaption.on(ui.Text(c.Key("hint"), hint)).TextColor(th.text2).Padding(8, 16).Shrink(0).SingleLine()
		})
		if pk.done != 0 {
			c.Invalidate()
		}
	})
}

func (a *app) pickerCell(c *ui.Context, i int) {
	th := a.th
	pk := a.picker
	ic := pk.items[i]
	cell := ui.Row(c.Key(ic.Name)).Size(pickCell, pickCell).Shrink(0).Radius(8).AlignItems(ui.Center).Justify(ui.Center).
		Role(ui.RoleButton).Label(ic.Name).Tooltip(ic.Name)
	ink := th.text2
	switch {
	case i == pk.chosen:
		cell.Background(th.selection)
		ink = th.text
	case cell.Hovered():
		cell.Background(th.hover)
		ink = th.text
	}
	cell.Children(func() {
		if s := reiconSVG(ic.Name); s != nil {
			ui.Icon(c, s).Size(pickIcon, pickIcon).TextColor(ink)
		}
	})
	if cell.Clicked() {
		pk.chosen, pk.done = i, 1
		c.Invalidate()
	}
}

// tagIconButton is a tag's icon, size square, as a button that opens the
// picker: the tag view's and the definition's title.
func (a *app) tagIconButton(c *ui.Context, tag string, size float32) {
	th := a.th
	b := ui.Box(c.Key("tag icon")).Size(size+8, size+8).Shrink(0).Radius(6).Center().
		Label("Change icon for #" + a.g.supertagName(tag)).Tooltip("Change icon").Role(ui.RoleButton).Cursor(ui.CursorPointer).Focusable()
	if b.Hovered() {
		b.Background(th.hover)
	}
	b.Children(func() { a.tagIcon(c, tag, size, th.text) })
	if b.Clicked() || b.Shortcut(0, ui.KeyEnter) {
		a.openIconPicker(tag)
		c.Invalidate()
	}
}
