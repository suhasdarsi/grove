package main

import (
	"github.com/egoist/mygo/ui"

	"grove/core"
)

const (
	dailyParentLink = "[[Action Item]]"
	carriedTitle    = "Action Item"
)

// dailyParent is the day's own [[Action Item]] block, preferring a
// user-written one; an older Grove's generated parent, edited since, is
// found by its id. nil when the day has none: the carried rows then go
// under a heading of their own, which is not in the file.
func dailyParent(day *pageState) *core.Block {
	var linked, generated *core.Block
	id := importedID("action-item-parent:" + day.date())
	walk(day.doc.Blocks, func(b *core.Block) {
		if linked == nil && !b.Pre && b.Content == dailyParentLink {
			linked = b
		}
		if b.ID == id {
			generated = b
		}
	})
	if linked != nil {
		return linked
	}
	return generated
}

// Keep the actual tasks on their source pages: Today shows them as
// projected rows.
func (a *app) dailyCarry(day *pageState) []row {
	s := a.daily
	if s == nil || a.prefs.NoCarry || day.date() != s.today || s.today == "" {
		return nil
	}
	carried := make([]row, 0, len(s.items))
	for _, t := range s.items {
		carried = append(carried, row{b: t.b, p: t.p, ref: true, projected: true})
	}
	return carried
}

// carryHead is the heading over the carried tasks of a day with no
// [[Action Item]] block: drawn as a row, folded in the settings.
func (a *app) carryHead(c *ui.Context) {
	th := a.th
	folded := a.prefs.CarryFolded
	_, lh := row{b: &core.Block{}}.font()
	line := ui.Row(c.Key("carried head")).AlignItems(ui.Start).Padding(0, a.gut, rowGap, a.gut-a.hang()-arrowW).MinHeight(a.controlHeight(lh))
	hovered := line.Hovered()
	line.Children(func() {
		// The heading is no row the fold keys act on: the arrow is a
		// button, reached by Tab and pressed by Enter or Space.
		arrow := ui.Box(c.Key("arrow")).Size(arrowW, lh).Shrink(0).Cursor(ui.CursorPointer).Radius(4).
			Role(ui.RoleButton).Focusable().Label(pick(folded, "Expand", "Collapse") + " carried tasks")
		focused := arrow.Focused()
		col := pick(arrow.Hovered() || focused, th.text2, th.text3)
		arrow.Draw(func(p *ui.Painter, rc ui.Rect) {
			if folded || hovered || focused || a.arrowsStay() {
				drawIcon(p, rc, pick(folded, "chevron-right", "chevron-down"), 14, col)
			}
		})
		if arrow.Clicked() || arrow.Shortcut(0, ui.KeyEnter) || arrow.Shortcut(0, ui.KeySpace) {
			a.prefs.CarryFolded = !folded
			a.saveSettings()
			a.version++
			c.Invalidate()
		}
		ui.Box(c.Key("bullet")).Size(bulletW, lh).Shrink(0).Draw(func(p *ui.Painter, rc ui.Rect) {
			if folded {
				p.Fill(ui.Rect{X: rc.X + bulletW/2 - 4.5, Y: rc.Y + lh/2 - 4.5, W: 9, H: 9}, th.divider, 4.5)
			}
			drawOutlineDot(p, rc.X+bulletW/2, rc.Y+lh/2, th.bullet)
		})
		ui.Box(c).Width(bulletGap).Shrink(0)
		tsBody.on(ui.Text(c, carriedTitle)).TextColor(th.text2).SingleLine()
	})
}
