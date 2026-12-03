package main

import (
	"grove/core"
)

const dailyParentLink = "[[Action Item]]"

// Locate an ordinary outline block, preferring a user-written link.
// An edited generated parent keeps its carried rows by its stable ID.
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
// projected rows under its [[Action Item]] block.
func (a *app) dailyCarry(day *pageState) []row {
	s := a.daily
	if s == nil || day.date() != s.today || s.today == "" {
		return nil
	}
	carried := make([]row, 0, len(s.items))
	for _, t := range s.items {
		carried = append(carried, row{b: t.b, p: t.p, ref: true, projected: true})
	}
	return carried
}
