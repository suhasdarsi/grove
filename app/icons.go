package main

import (
	"embed"

	"github.com/egoist/mygo/ui"
)

// Reicon SVGs are drawn in the surrounding UI's colors. See icons/README.md
// for the upstream revision, mapping and attribution.
//
//go:embed icons/*.svg icons/LICENSE icons/README.md
var iconFiles embed.FS

var icons = map[string]*ui.SVG{}

// icon is the named icon of icons/.
func icon(name string) *ui.SVG {
	if s, ok := icons[name]; ok {
		return s
	}
	data, err := iconFiles.ReadFile("icons/" + name + ".svg")
	if err != nil {
		panic("no icon " + name)
	}
	s := ui.MustParseSVG(data)
	icons[name] = s
	return s
}

// iconEl is a 16px icon in col.
func iconEl(c *ui.Context, name string, col ui.Color) ui.Element {
	return ui.Icon(c, icon(name)).Size(16, 16).Shrink(0).TextColor(col)
}

// drawIcon centers a Reicon glyph inside its paint box or hit area.
func drawIcon(p *ui.Painter, r ui.Rect, name string, size float32, col ui.Color) {
	p.Icon(icon(name), ui.Rect{X: r.X + (r.W-size)/2, Y: r.Y + (r.H-size)/2, W: size, H: size}, col)
}

// iconButton centers an icon in a square hit target, named for
// assistive technology (and tests) by label.
func (a *app) iconButton(c *ui.Context, key any, name, label string, enabled bool) ui.Element {
	th := a.th
	hit := float32(28)
	if a.phone || onIOS {
		switch key {
		case "sidebar", "back", "forward", "search", "more", "calendar", "prev day", "next day", "back to notes":
			hit = 40
		}
	}
	b := ui.Box(c.Key(key)).Size(hit, hit).Shrink(0).Radius(6).Center().Label(label).Role(ui.RoleButton).Transition(hoverMotion)
	col := th.text3
	if enabled {
		b.Cursor(ui.CursorPointer)
		col = th.text2
		if b.Hovered() {
			b.Background(th.hover)
			col = th.text
		}
	}
	b.Children(func() { pressIcon(b, iconEl(c, name, col)) })
	return b
}
