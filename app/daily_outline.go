package main

import (
	"fmt"
	"net/url"
	"slices"

	"github.com/egoist/mygo/ui"
)

const (
	dailyHeading = iota
	dailyAgent
	dailyReview
	dailyOther
)

type dailyGroup struct {
	heading int
	ids     []string
}

// Today's own tasks stay where the user wrote them. Only tasks from
// elsewhere enter this projection, and its rows point at the real blocks.
func (a *app) dailyOutline(day *pageState) []dailyGroup {
	s := a.daily
	reviews := s.reviewIDs()
	groups := []dailyGroup{{heading: dailyAgent}, {heading: dailyReview}, {heading: dailyOther}}
	seen := map[string]bool{}
	add := func(id string, group int) {
		if seen[id] {
			return
		}
		seen[id] = true
		p, b := a.g.block(id)
		if b != nil && p != day {
			g := &groups[group-dailyAgent]
			g.ids = append(g.ids, id)
		}
	}
	if !s.ReviewClosed {
		for _, id := range reviews {
			add(id, dailyReview)
		}
	}
	for _, t := range s.suggestions() {
		add(t.ID, pick(t.Group == "agent", dailyAgent, dailyReview))
	}
	for _, t := range s.items {
		add(t.ID, dailyOther)
	}
	return slices.DeleteFunc(groups, func(g dailyGroup) bool {
		return len(g.ids) == 0 && (g.heading != dailyReview || len(reviews) == 0)
	})
}

func (a *app) dailyOutlineHeading(c *ui.Context, heading int) {
	s, th := a.daily, a.th
	name := "Action items"
	switch heading {
	case dailyAgent:
		name = "Agent can handle"
	case dailyReview:
		name = "Needs your review"
		if n := len(s.reviewIDs()); n != 0 {
			name = fmt.Sprintf("%s (%d pending)", name, n)
		}
	}
	ui.Column(c).Padding(headAbove-rowGap, a.gut, headBelow, a.gut).Children(func() {
		t := tsH2.on(ui.Text(c, name)).TextColor(th.text)
		if heading == dailyReview && len(s.reviewIDs()) > 0 {
			t.Role(ui.RoleButton).Cursor(ui.CursorPointer)
			if t.Clicked() {
				a.queueDaily(c, func() {
					s.ReviewClosed = !s.ReviewClosed
					if err := s.persist(); err != nil {
						a.notice = err.Error()
					}
					a.version++
				})
			}
		}
		if heading == dailyHeading && s.feedError != "" {
			tsUI.on(ui.Text(c, s.feedError)).TextColor(th.canceledText)
		}
	})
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
			if _, b := a.g.block(id); b == nil && j.Text != "" && !j.Delivered {
				add("recover "+id, "copy", "Recover deleted draft", func() { a.recoverDeletedDaily(j) })
			}
		}
		return
	}
	root := a.zoom
	if root == nil || marker(root.Content) == "" {
		return
	}
	id := root.ID
	if source := property(root, "source"); source != "" && a.openDailyURL != nil {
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
