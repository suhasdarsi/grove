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

// A tag's icon and colour: an icon named on the tag's page
// (core.IconProperty, by the grove command or by hand), drawn in the tag's
// colour (core.ColorProperty, one of the theme's tagHues; by default one
// picked from its name) wherever the tag has a row or a chip of its own.
// No icon, or a name Grove does not ship, draws #. The tag's name stays in
// the text colours.

// The icons parsed, nil for a name that failed: at most svgKeep, those
// drawn most lately. Two generations: a lookup finds an icon in either
// and keeps it in the newer; when the newer is full it becomes the older
// and the older ones go.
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
	return a.tagTile(tag, ink).element(c, size)
}

// setTagColor names tag's colour on its page: one of core.TagColors,
// core.NoColor, or "" (the line off: its default). Only colour lines
// change, and the page is the tag's own, never a file another page owns.
// It is an ordinary edit of the page's document: one undo step on that
// page, saved by its writer. A page not open yet is first opened as
// showing it would (its file read and watched), but not shown; one with
// no file is made. The current page, the caret and the block being edited
// stay as they are.
func (a *app) setTagColor(tag, name string) {
	if err := a.writeTagColor(tag, name); err != nil {
		a.notice = "Colour not changed: " + err.Error()
	}
}

// tagColorHook runs after a colour change: tests change the file there.
var tagColorHook func()

func (a *app) writeTagColor(tag, color string) error {
	if color != "" && !core.ValidTagColor(color) {
		return fmt.Errorf("not a colour: %q", color)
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
	err := a.editTagColor(p, color)
	if tagColorHook != nil {
		tagColorHook()
	}
	return err
}

// editTagColor sets the colour in p's document, in place (the blocks, and
// so one being edited, stay the same blocks), as one undo step on p. A new
// page's empty first block makes way for the definition, as for a new
// field (appendSupertagRoot), unless it is being edited.
func (a *app) editTagColor(p *pageState, color string) error {
	before := p.doc.Clone()
	if bs := p.doc.Blocks; color != "" && !p.exists && len(bs) == 1 && bs[0] != a.editing && !bs[0].Pre && bs[0].Content == "" && len(bs[0].Properties) == 0 && len(bs[0].Children) == 0 {
		if err := core.ApplyOps(p.doc, []core.Op{{Op: "delete", At: []int{0}}}); err != nil {
			return err
		}
	}
	changed, err := core.SetTagColor(p.doc, color) // a valid name: this fails before changing anything
	if err != nil {
		return err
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

// colorTitle is a tag colour's name as a menu says it.
func colorTitle(name string) string {
	if name == core.NoColor {
		return "No colour"
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

// tagColorItems are the colours of a tag's "Colour" menu, its own ticked.
func (a *app) tagColorItems(m *ui.Menu, tag string) {
	current := a.tagColorName(tag)
	for _, name := range append(slices.Clone(core.TagColors), core.NoColor) {
		label := colorTitle(name)
		item := m.Item(label).Checked(name == current).Content(func(x ui.MenuItemContent) {
			ui.Row(x.Context).Gap(9).AlignItems(ui.Center).Children(func() {
				dot := ui.Box(x.Context).Size(11, 11).Radius(6)
				if name == core.NoColor {
					dot.Border(1.5, x.Muted)
				} else {
					dot.Background(a.hueOf(name, x.Text))
				}
				tsUI.on(ui.Text(x.Context, label)).TextColor(x.Text)
			})
		})
		if item.Chosen() && name != current {
			if name == core.DefaultTagColor(a.g.supertagName(tag)) {
				name = "" // its own colour again: the line comes off
			}
			a.setTagColor(tag, name)
		}
	}
}

// tagIconButton is a tag's icon, size square, in its colour, as a button
// that opens its colour menu: the definition's title.
func (a *app) tagIconButton(c *ui.Context, tag string, size float32) {
	th := a.th
	b := ui.Box(c.Key("tag icon")).Size(size+8, size+8).Shrink(0).Radius(6).Center().
		Label("Colour for #" + a.g.supertagName(tag)).Tooltip("Change colour").Role(ui.RoleButton).Cursor(ui.CursorPointer).Focusable()
	if b.Hovered() {
		b.Background(th.hover)
	}
	b.Children(func() { a.tagIcon(c, tag, size, th.text) })
	a.pickerMenu(c, b, func(m *ui.Menu) { a.tagColorItems(m, tag) })
}
