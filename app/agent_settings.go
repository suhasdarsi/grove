package main

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *app) namedAgentSettings(c *ui.Context) {
	s := a.daily
	a.settingsGroup(c, "Named agents", "", func(c *ui.Context) {
		tsCaption.on(ui.Text(c, "Type @handle followed by a request in a child block, then press Enter. Use @handle + under a thread message to continue, or /edit to propose a change to the source block.")).TextColor(a.th.text2)
		profiles := slices.SortedFunc(maps.Values(s.Agents), func(x, y agentProfile) int { return cmp.Compare(x.Handle, y.Handle) })
		for _, p := range profiles {
			ui.Row(c.Key(p.ID)).Gap(8).AlignItems(ui.Center).Children(func() {
				label := p.Name + " (@" + p.Handle + ")"
				if p.Archived {
					label += " · Archived"
				}
				tsUI.on(ui.Text(c, label)).TextColor(a.th.text).Grow(1)
				if a.settingsSegment(c, "Edit", false, 0).Clicked() {
					s.agentDraft = p
					s.agentDraft.Connections = slices.Clone(p.Connections)
					c.Invalidate()
				}
			})
		}
		if a.settingsPrimary(c, "new agent", "New agent", true).Clicked() {
			s.agentDraft = agentProfile{Engine: codexAgent}
			c.Invalidate()
		}
		draft := &s.agentDraft
		if draft.Engine == "" {
			return
		}
		a.sourceInput(c, "Display name", &draft.Name)
		a.sourceInput(c, "Mention handle", &draft.Handle)
		ui.Column(c.Key("instructions")).Gap(4).Children(func() {
			tsUI.on(ui.Text(c, "Instructions")).TextColor(a.th.text)
			ui.TextAreaBase(c.Key("agent instructions"), &draft.Instructions).Label("Agent instructions").
				Height(80).Padding(8).TextColor(a.th.text).Background(a.th.raised).Radius(6).Border(1, a.th.taskRim)
		})
		settingsTrack(c.Key("engine"), a.th).Children(func() {
			for _, choice := range [][2]string{{codexAgent, "Codex"}, {claudeAgent, "Claude"}} {
				if a.settingsSegment(c, choice[1], draft.Engine == choice[0], 0).Clicked() {
					if draft.Engine != choice[0] {
						draft.Model = ""
					}
					draft.Engine = choice[0]
					c.Invalidate()
				}
			}
		})
		if draft.Engine == claudeAgent {
			tsCaption.on(ui.Text(c, "Claude runtime unavailable")).TextColor(a.th.text2)
		}
		a.sourceInput(c, "Model (optional)", &draft.Model)
		a.agentConnectionSettings(c, draft)
		ui.Row(c.Key("agent actions")).Gap(8).Children(func() {
			if a.settingsPrimary(c, "save agent", "Save agent", strings.TrimSpace(draft.Name) != "" && strings.TrimSpace(draft.Handle) != "").Clicked() {
				a.saveAgentDraft(c, *draft)
			}
			if draft.ID != "" && a.settingsSegment(c, pick(draft.Archived, "Restore", "Archive"), false, 0).Clicked() {
				p := s.Agents[draft.ID]
				p.Archived = !p.Archived
				a.saveAgentDraft(c, p)
			}
			if a.settingsSegment(c, "Cancel", false, 0).Clicked() {
				s.agentDraft = agentProfile{}
				c.Invalidate()
			}
		})
	})
}

func (a *app) saveAgentDraft(c *ui.Context, p agentProfile) {
	if _, err := a.daily.saveAgent(p); err != nil {
		a.notice = err.Error()
	} else {
		a.daily.agentDraft = agentProfile{}
	}
	c.Invalidate()
}

func (a *app) agentConnectionSettings(c *ui.Context, draft *agentProfile) {
	labels := map[string]string{}
	for _, source := range a.daily.Sources {
		labels[source.recordKey()] = source.label()
	}
	for _, id := range draft.Connections {
		if _, exists := labels[id]; !exists {
			labels[id] = "Unavailable connection"
		}
	}
	if len(labels) == 0 {
		return
	}
	tsCaption.on(ui.Text(c, "MCP assignments are stored here. Tool access from note threads is unavailable.")).TextColor(a.th.text2)
	for _, id := range slices.Sorted(maps.Keys(labels)) {
		selected := slices.Contains(draft.Connections, id)
		if a.settingsSegment(c.Key(id), pick(selected, "Remove ", "Assign ")+labels[id], selected, 0).Clicked() {
			if selected {
				draft.Connections = slices.DeleteFunc(draft.Connections, func(key string) bool { return key == id })
			} else {
				draft.Connections = append(draft.Connections, id)
			}
			c.Invalidate()
		}
	}
}

func (a *app) agentThreadMenu(c *ui.Context, r *dailyRecord, add func(string, string, string, func())) {
	j := r.Job
	tsCaption.on(ui.Text(c, j.State)).TextColor(a.th.text2).Padding(0, 8, 4, 8)
	if j.Error != "" {
		tsUI.on(ui.Text(c, j.Error)).TextColor(a.th.canceledText).Padding(0, 8, 4, 8)
	}
	switch {
	case j.State == "Queued" || j.State == "Running":
		add("cancel agent run", "x", "Cancel agent run", func() { a.cancelAgent(r) })
	case j.State == "Failed" && a.daily.active == "" && a.daily.planning == nil:
		add("retry agent run", "rotate-cw", "Retry agent run", func() {
			if err := a.launchDaily(r); err != nil {
				a.notice = err.Error()
			}
		})
	}
	shownJob := j
	for _, run := range r.Agent.History {
		if run.Child == a.zoom.ID {
			shownJob = run
			break
		}
	}
	if proposal := shownJob.Agent.Proposal; proposal != nil && proposal.Replacement != "" {
		add("apply note edit", "check", "Apply proposed edit", func() { a.applyAgentNoteChange(proposal) })
	}
}
