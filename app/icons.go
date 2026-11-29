package main

import (
	"embed"

	"github.com/egoist/mygo/ui"
)

// DESIGN.md section 0: 16px line icons on sidebar and menu rows and in
// the header. They are Lucide's (lucide.dev, v0.460.0, ISC license, in
// icons/LICENSE), drawn in the color of the text beside them.
//
//go:embed icons/*.svg icons/LICENSE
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

// iconButton is a 28px square button showing an icon, named for
// assistive technology (and tests) by label.
func (a *app) iconButton(c *ui.Context, key any, name, label string, enabled bool) ui.Element {
	th := a.th
	b := ui.Box(c.Key(key)).Size(28, 28).Shrink(0).Radius(6).Center().Label(label).Role(ui.RoleButton).Transition(hoverMotion)
	col := th.text3
	if enabled {
		b.Cursor(ui.CursorPointer)
		col = th.text2
		if b.Hovered() {
			b.Background(th.hover)
			col = th.text
		}
	}
	b.Children(func() { iconEl(c, name, col) })
	return b
}
