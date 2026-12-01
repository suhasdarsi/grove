package main

import (
	"net/url"

	"github.com/egoist/mygo/ui"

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

// Keep the actual tasks and their threads on their source pages. A pending
// decision remains in view even when the corresponding task leaves the
// ranked list of open work.
func (a *app) dailyCarry(day *pageState) []row {
	s := a.daily
	if s == nil || day.date() != s.today || s.today == "" {
		return nil
	}
	var carried []row
	seen := map[*core.Block]bool{}
	add := func(id string) {
		p, b := a.g.block(id)
		if b != nil && p != day && !seen[b] {
			seen[b] = true
			carried = append(carried, row{b: b, p: p, ref: true, projected: true})
		}
	}
	for _, id := range s.reviewIDs() {
		add(id)
	}
	for _, task := range s.items {
		add(task.ID)
	}
	return carried
}

func (a *app) dailyMenu(c *ui.Context, closeMenu func()) {
	s := a.daily
	if s == nil || s.path == "" {
		return
	}
	add := func(key, glyph, label string, fn func()) {
		if a.menuRow(c, key, glyph, label, true).Clicked() {
			closeMenu()
			a.queueDaily(c, fn)
		}
	}
	if a.zoom == nil && (a.journal || a.shown.date() == s.today) {
		switch {
		case s.planning != nil:
			add("cancel planning", "x", "Cancel planning", s.cancelPlanning)
		case s.active == "" && (s.PlanPending != nil || len(s.planTargets()) > 0):
			add("suggest actions", "plus", "Suggest actions", a.startDailyPlanning)
			tsCaption.on(ui.Text(c, "Shares up to three task excerpts with Codex.")).TextColor(a.th.text2).Padding(0, 8, 4, 8)
		}
		for _, id := range s.statusIDs() {
			j := s.Records[id].Job
			if _, b := a.g.block(j.Parent); b == nil && j.Text != "" && !j.Delivered {
				add("recover "+id, "copy", "Recover deleted draft", func() { a.recoverDeletedDaily(s.Records[id]) })
			}
		}
		return
	}
	root := a.zoom
	if root == nil {
		return
	}
	if p := a.pageOf(root); p != nil {
		if r := a.enclosingAgentThread(p, root); r != nil {
			a.agentThreadMenu(c, r, add)
		}
	}
	if marker(root.Content) == "" {
		return
	}
	id := root.ID
	if source := taskField(root, taskSource, "source"); source != "" && a.openDailyURL != nil {
		u, err := url.Parse(source)
		if err == nil && u.Host != "" && u.User == nil && (u.Scheme == "https" || u.Scheme == "http") {
			add("task source", "link", "Open task source", func() { a.openDailyURL(source) })
		}
	}
	busy := s.active != "" || s.planning != nil
	if r := s.Records[id]; r != nil && r.Job != nil && !r.Job.Acknowledged {
		j := r.Job
		tsCaption.on(ui.Text(c, j.State)).TextColor(a.th.text2).Padding(0, 8, 4, 8)
		if j.Error != "" {
			tsUI.on(ui.Text(c, j.Error)).TextColor(a.th.canceledText).Padding(0, 8, 4, 8)
		}
		switch {
		case j.State == "Running" && s.active == id:
			add("cancel task", "x", "Cancel Codex task", s.cancel)
		case j.State == "Failed" && !busy:
			add("retry task", "rotate-cw", "Retry Codex task", func() {
				if err := a.launchDaily(r); err != nil {
					a.notice = err.Error()
				}
			})
		case j.Delivered:
			add("dismiss result", "x", "Dismiss result status", func() {
				j.Acknowledged = true
				if err := s.persist(); err != nil {
					a.notice = err.Error()
				}
				a.version++
			})
		}
	}
	if busy || !taskOpen(root) {
		return
	}
	for _, t := range s.suggestions() {
		if id != t.ID {
			continue
		}

		add("dismiss suggestion", "x", "Dismiss suggestion", func() { a.dismissDaily(t) })
		break
	}
}
