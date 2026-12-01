package main

import (
	"github.com/egoist/mygo/ui"
	"grove/core"
)

func (a *app) objectiveMarker(p *pageState, b *core.Block) string {
	state := property(b, objectiveProperty)
	if state == "" && property(b, workOriginProperty) != "" {
		if _, source := a.workOrigin(p); source != nil {
			state = property(source, objectiveProperty)
		}
	}
	switch state {
	case objectiveDoing:
		return "DOING"
	case objectiveDone:
		return "DONE"
	default:
		return ""
	}
}

func (a *app) objectiveCheckbox(c *ui.Context, r row, marker string, lh float32) {
	if a.daily == nil {
		return
	}
	label := "Complete objective"
	if marker == "DONE" {
		label = pick(property(r.b, workOriginProperty) == "", "Open completed work", "Reopen objective")
	}
	box := ui.Box(c.Key("objective checkbox")).Size(24, lh).Shrink(0).Cursor(ui.CursorPointer).
		Role(ui.RoleCheckBox).Focusable().Checked(marker == "DONE").Label(label).Tooltip(label).
		Draw(func(p *ui.Painter, rc ui.Rect) { drawTaskBox(p, rc, lh, marker, a.th) })
	if box.Clicked() || box.Shortcut(0, ui.KeySpace) {
		a.queueThreadAction(c, func() {
			if r.queryResult {
				a.navigate(place{p: r.p, zoom: r.p.doc.PathOf(r.b)})
				return
			}
			a.toggleObjective(r.p, r.b)
		})
	}
}

// workSummary reports whether b is the outcome line Grove writes under a
// completed objective ("Summary [[Title — Work]]"). At rest it reads as a
// sentence with a link, without the brackets other links show.
func (a *app) workSummary(b *core.Block) bool {
	if b == nil || b.ID == "" {
		return false
	}
	i, ok := a.rowOf[b]
	if !ok || i >= len(a.rows) || a.rows[i].b != b {
		return false
	}
	parent := a.rows[i].parent
	return parent != nil && parent.ID != "" && b.ID == workSummaryID(parent.ID) &&
		property(parent, objectiveProperty) != ""
}
