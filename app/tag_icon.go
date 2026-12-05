package main

import (
	"errors"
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

// tagSVGs holds the icons drawn so far, nil for a name that failed.
var tagSVGs = map[string]*ui.SVG{}

func reiconSVG(name string) *ui.SVG {
	if s, ok := tagSVGs[name]; ok {
		return s
	}
	var s *ui.SVG
	if data := reicon.SVG(name); data != nil {
		s, _ = ui.ParseSVG(data)
	}
	tagSVGs[name] = s
	return s
}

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

// setTagIcon names tag's icon on its page ("" for none). Only the icon's
// line changes. The page is the tag's own, never a file another page
// owns; the edit starts from the file as it is on disk (or the open page,
// when it has edits not saved yet) and is written only if the file still
// holds the bytes read, after a backup, as the grove command writes. It
// leaves the page being edited, and where, as they are.
func (a *app) setTagIcon(tag, name string) {
	if err := a.writeTagIcon(tag, name); err != nil {
		a.notice = "Icon not changed: " + err.Error()
	}
}

func (a *app) writeTagIcon(tag, name string) error {
	tag = a.g.supertagName(tag)
	p := a.g.find(tag)
	if p != nil && p.exists && p.unsaved() { // its save carries the icon; a disk change is backed up then
		changed, err := core.SetTagIcon(p.doc, name)
		if err != nil || !changed {
			return err
		}
		a.forgetDefs()
		a.version++
		a.g.reindex(p)
		a.markDirty(p)
		return nil
	}
	rel, err := a.tagPageFile(tag, p)
	if err != nil {
		return err
	}
	if p != nil && p.st != nil {
		p.st.flush()
	}
	path := filepath.Join(a.dir, filepath.FromSlash(rel))
	old, err := os.ReadFile(path)
	exists := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	doc := core.ParseBytes(old)
	if changed, err := core.SetTagIcon(doc, name); err != nil || !changed {
		return err
	}
	if _, err := core.WriteBacked(a.dir, rel, old, exists, core.Serialize(doc), a.clock()); err != nil {
		if errors.Is(err, core.ErrChanged) {
			return fmt.Errorf("%s changed while Grove was writing it; nothing written, try again", rel)
		}
		return err
	}
	st, _ := stampOf(path)
	pageName := tag
	if p != nil {
		pageName = p.name
	}
	a.added(pageFile{name: pageName, rel: rel}, st)
	return nil
}

// tagPageFile is the file of tag's own page: its file when it has one,
// else the one its name gives, unless that is another page's.
func (a *app) tagPageFile(tag string, p *pageState) (string, error) {
	if p != nil && p.exists {
		return p.rel, nil
	}
	rel := core.PageFileFor(tag, a.g.dateFmt)
	for _, q := range a.g.byName {
		if q != p && q.exists && strings.EqualFold(q.rel, rel) {
			return "", fmt.Errorf("%s is the page %q, not #%s's page", rel, q.name, tag)
		}
	}
	if _, err := os.Lstat(filepath.Join(a.dir, filepath.FromSlash(rel))); err == nil {
		dir, file := filepath.Split(filepath.FromSlash(rel))
		if !strings.EqualFold(displayName(filepath.Base(dir), file, a.g.dateFmt), tag) {
			return "", fmt.Errorf("%s is not #%s's page", rel, tag)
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
