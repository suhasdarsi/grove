package main

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

func (s *dailyState) agentProfiles() []agentProfile {
	return slices.SortedFunc(maps.Values(s.Agents), func(x, y agentProfile) int { return cmp.Compare(x.Handle, y.Handle) })
}

func (a *app) agentsView(c *ui.Context) {
	s := a.daily
	th := a.th
	ui.Column(c.Key("agents directory")).Width(itemMaxW).MaxWidthPercent(100).AlignSelf(ui.Center).Grow(1).
		Padding(16, a.gut, 0, a.gut).Gap(12).Children(func() {
		if s == nil || s.path == "" {
			tsTitle.on(ui.Text(c, "Agents")).TextColor(th.text)
			tsUI.on(ui.Text(c, "Agents are unavailable for this graph.")).TextColor(th.text2)
			return
		}
		a.checkAgentStatus(c)
		if s.agentDraft.Engine != "" {
			ui.Scroll(c.Key("agent form scroll")).Grow(1).Children(func() {
				ui.Column(c).Gap(8).Padding(0, 12, 24, 0).Children(func() { a.agentForm(c) })
			})
			return
		}
		if a.agentID != "" {
			a.agentProfileView(c, s.Agents[a.agentID])
			return
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			tsTitle.on(ui.Text(c, "Agents")).TextColor(th.text).Grow(1)
			if a.settingsPrimary(c, "new agent", "New agent", true).Clicked() {
				s.agentDraft = agentProfile{Engine: codexAgent}
				c.Invalidate()
			}
		})
		ui.Row(c.Key("agent filter")).Height(34).PaddingX(10).Gap(8).AlignItems(ui.Center).
			Background(th.raised).Radius(6).Border(1, th.taskRim).Shrink(0).Children(func() {
			iconEl(c, "search", th.text2)
			ui.TextInputBase(c, &a.agentQuery).Label("Filter agents").Placeholder("Filter agents").
				TextColor(th.text).PlaceholderColor(th.text2).Grow(1)
		})
		query := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(a.agentQuery), "@")))
		profiles := append([]agentProfile{{Handle: "agent", Role: "Default for task hand-offs"}}, s.agentProfiles()...)
		profiles = slices.DeleteFunc(profiles, func(p agentProfile) bool {
			return !strings.Contains(strings.ToLower(p.Handle+" "+p.Name+" "+p.Role), query)
		})
		if len(s.Agents) == 0 && query == "" {
			tsUI.on(ui.Text(c, "No named agents yet. Create one to call it from a note with @name.")).TextColor(th.text2)
		}
		if len(profiles) == 0 {
			tsUI.on(ui.Text(c, "No matching agents")).TextColor(th.text2)
			return
		}
		a.agentList.Key = func(i int) any { return profiles[i].Handle }
		ui.List(c.Key("profiles"), &a.agentList, len(profiles), func(i int) {
			a.agentDirectoryRow(c, profiles[i])
		}).Grow(1)
	})
}

func (a *app) agentDirectoryRow(c *ui.Context, p agentProfile) {
	th := a.th
	status := a.agentProviderStatus(p)
	if p.ID == "" {
		status = "Built in"
	} else if p.Archived {
		status = "Archived"
	}
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		open := ui.Row(c.Key("open")).Height(34).PaddingX(10).Gap(8).Grow(1).MinWidth(0).AlignItems(ui.Center).Radius(6).
			Role(ui.RoleButton).Label("@" + p.Handle).Cursor(ui.CursorPointer).Focusable()
		if open.Hovered() {
			open.Background(th.hover)
		}
		open.Children(func() {
			tsUI.w(500).on(ui.Text(c, "@"+p.Handle)).TextColor(th.accentText).SingleLine()
			label := p.Role
			if label == "" {
				label = p.Name
			}
			tsUI.on(ui.Text(c, label)).TextColor(th.text2).SingleLine().Grow(1).Shrink(1)
			tsCaption.on(ui.Text(c, status)).TextColor(th.text2).SingleLine()
		})
		if open.Clicked() || open.Shortcut(0, ui.KeyEnter) {
			if p.ID == "" {
				a.openAgentTab("Agent")
			} else {
				a.navigate(place{agents: true, agentID: p.ID})
			}
		}
		if p.ID != "" {
			label := "Edit settings for @" + p.Handle
			edit := a.iconButton(c, "configure", "settings", label, true).Tooltip(label).Focusable()
			if edit.Clicked() || edit.Shortcut(0, ui.KeyEnter) {
				a.navigate(place{agents: true, agentID: p.ID})
				a.editAgentProfile(p)
				c.Invalidate()
			}
		}
	})
}

func (a *app) openAgentTab(tab string) {
	a.openSettings()
	a.settingsTab, a.settingsExpanded = tab, ""
}

func (a *app) agentProviderStatus(p agentProfile) string {
	if p.Engine == claudeAgent {
		return "Claude · Unavailable"
	}
	if p.Archived {
		return "Archived"
	}
	status := a.daily.agentStatus
	if status == "Codex unavailable" {
		return status
	}
	if status == "" {
		status = "Checking sign-in…"
	}
	return "Codex · " + status
}

func (a *app) editAgentProfile(p agentProfile) {
	p.Connections = slices.Clone(p.Connections)
	a.daily.agentDraft, a.daily.agentError = p, ""
}

func (a *app) agentProfileView(c *ui.Context, p agentProfile) {
	th := a.th
	ui.Scroll(c.Key("profile scroll")).Grow(1).Children(func() {
		ui.Column(c).Gap(10).Padding(0, 12, 24, 0).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				tsTitle.on(ui.Text(c, p.Name)).TextColor(th.text).Grow(1)
				if a.settingsPrimary(c, "edit agent", "Agent settings", true).Clicked() {
					a.editAgentProfile(p)
					c.Invalidate()
				}
			})
			tsUI.w(500).on(ui.Text(c, "@"+p.Handle)).TextColor(th.accentText)
			if p.Role != "" {
				tsUI.on(ui.Text(c, p.Role)).TextColor(th.text2)
			}
			tsCaption.on(ui.Text(c, a.agentProviderStatus(p))).TextColor(th.text2)
			if p.Instructions != "" {
				tsUI.on(ui.Text(c, p.Instructions)).TextColor(th.text)
			}
			tsUI.w(500).on(ui.Text(c, "Threads")).TextColor(th.text)
			a.agentThreadList(c, p)
		})
	})
}

func (a *app) agentThreadList(c *ui.Context, p agentProfile) {
	var threads []*dailyRecord
	for _, r := range a.daily.Records {
		if r.Agent != nil && r.Agent.ProfileID == p.ID {
			threads = append(threads, r)
		}
	}
	slices.SortFunc(threads, func(x, y *dailyRecord) int {
		if byTime := y.Job.Agent.QueuedAt.Compare(x.Job.Agent.QueuedAt); byTime != 0 {
			return byTime
		}
		return cmp.Compare(x.Agent.ID, y.Agent.ID)
	})
	if len(threads) == 0 {
		tsUI.on(ui.Text(c, "No threads yet. Type @"+p.Handle+" in a child block and press Enter.")).TextColor(a.th.text2)
	}
	for _, thread := range threads {
		first := thread.Job
		if len(thread.Agent.History) > 0 {
			first = thread.Agent.History[0]
		}
		page, block := a.g.block(first.Child)
		ui.Row(c.Key(thread.Agent.ID)).Height(34).Gap(8).AlignItems(ui.Center).Children(func() {
			title := "Original note unavailable"
			if block != nil {
				title = page.name + " · " + firstLine(block.Content)
			}
			tsUI.on(ui.Text(c, title)).TextColor(a.th.text).SingleLine().Grow(1).Shrink(1)
			tsCaption.on(ui.Text(c, thread.Job.State)).TextColor(a.th.text2).SingleLine()
			if a.settingsPrimary(c, "open original", "Open in note", block != nil).Clicked() {
				a.focusDaily(first.Child)
			}
		})
	}
}

func (a *app) agentForm(c *ui.Context) {
	s := a.daily
	draft := &s.agentDraft
	th := a.th
	tsTitle.on(ui.Text(c, pick(draft.ID == "", "New agent", "Agent settings"))).TextColor(th.text)
	a.sourceInput(c, "Display name", &draft.Name)
	a.sourceInput(c, "Mention handle", &draft.Handle)
	if handle := strings.ToLower(strings.TrimSpace(draft.Handle)); handle != "" {
		tsCaption.on(ui.Text(c, "Call this agent with @"+handle)).TextColor(th.text2)
	}
	a.sourceInput(c, "Role", &draft.Role)
	ui.Column(c.Key("instructions")).Gap(4).Children(func() {
		tsUI.on(ui.Text(c, "Instructions")).TextColor(th.text)
		ui.TextAreaBase(c.Key("agent instructions"), &draft.Instructions).Label("Agent instructions").
			Height(80).Padding(8).TextColor(th.text).Background(th.raised).Radius(6).Border(1, th.taskRim)
	})
	settingsTrack(c.Key("engine"), th).Children(func() {
		for _, choice := range [][2]string{{codexAgent, "Codex"}, {claudeAgent, "Claude"}} {
			if a.settingsSegment(c, choice[1], draft.Engine == choice[0], 0).Clicked() && draft.Engine != choice[0] {
				draft.Engine, draft.Model = choice[0], ""
				c.Invalidate()
			}
		}
	})
	tsCaption.on(ui.Text(c, a.agentProviderStatus(*draft))).TextColor(th.text2)
	if draft.Engine == codexAgent && s.agentStatus != "Signed in with ChatGPT" {
		if a.settingsSegment(c.Key("auth"), "Connection settings", false, 0).Clicked() {
			a.openAgentTab("Agent")
		}
	}
	a.sourceInput(c, "Model ID (optional)", &draft.Model)
	tsCaption.on(ui.Text(c, "Leave blank to use the provider default.")).TextColor(th.text2)
	a.agentConnectionSettings(c, draft)
	if s.agentError != "" {
		tsUI.on(ui.Text(c, s.agentError)).TextColor(th.canceledText)
	}
	ui.Row(c.Key("agent actions")).Gap(8).Children(func() {
		if a.settingsPrimary(c, "save agent", "Save agent", true).Clicked() {
			a.saveAgentDraft(c, *draft)
		}
		if draft.ID != "" && a.settingsSegment(c, pick(draft.Archived, "Restore", "Archive"), false, 0).Clicked() {
			p := s.Agents[draft.ID]
			p.Archived = !p.Archived
			a.saveAgentDraft(c, p)
		}
		if a.settingsSegment(c, "Cancel", false, 0).Clicked() {
			s.agentDraft, s.agentError = agentProfile{}, ""
			c.Invalidate()
		}
	})
}

func (a *app) saveAgentDraft(c *ui.Context, p agentProfile) {
	s := a.daily
	if saved, err := s.saveAgent(p); err != nil {
		s.agentError = err.Error()
	} else {
		s.agentDraft, s.agentError = agentProfile{}, ""
		a.navigate(place{agents: true, agentID: saved.ID})
	}
	c.Invalidate()
}

func (a *app) agentConnectionSettings(c *ui.Context, draft *agentProfile) {
	tsUI.w(500).on(ui.Text(c, "Apps")).TextColor(a.th.text)
	labels := map[string]string{}
	for _, source := range a.daily.Sources {
		if source.AgentRead || slices.Contains(draft.Connections, source.recordKey()) {
			label := source.label() + pick(source.AgentRead, " · Saved read", " · Agent reads disabled")
			if _, ok := a.daily.AppChecks[source.recordKey()]; ok && source.AgentRead {
				label = source.label() + " · Checked"
			}
			labels[source.recordKey()] = label
		}
	}
	for _, id := range draft.Connections {
		if _, exists := labels[id]; !exists {
			labels[id] = "Unavailable app"
		}
	}
	if len(labels) == 0 {
		tsCaption.on(ui.Text(c, "No apps enabled for agent reads.")).TextColor(a.th.text2)
		if a.settingsSegment(c, "Open Apps settings", false, 0).Clicked() {
			a.openAgentTab("Apps")
		}
		return
	}
	tsCaption.on(ui.Text(c, "Use /app followed by the app name in a note request to run its saved read.")).TextColor(a.th.text2)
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
		_, target := a.g.block(proposal.Target)
		switch {
		case proposal.Dismissed:
			tsCaption.on(ui.Text(c, "Proposal dismissed")).TextColor(a.th.text2).Padding(0, 8, 4, 8)
		case target != nil && target.Content == proposal.Replacement:
			tsCaption.on(ui.Text(c, "Edit applied")).TextColor(a.th.text2).Padding(0, 8, 4, 8)
		default:
			add("apply note edit", "check", "Apply proposed edit", func() { a.applyAgentNoteChange(proposal) })
			add("dismiss note edit", "x", "Dismiss proposal", func() { a.dismissAgentNoteChange(proposal) })
		}
	}
}

func (a *app) agentThreadActions(c *ui.Context) {
	if a.daily == nil || a.zoom == nil || a.zoom.ID == "" {
		return
	}
	p := a.pageOf(a.zoom)
	if p == nil {
		return
	}
	r := a.enclosingAgentThread(p, a.zoom)
	if r == nil {
		return
	}
	profile := a.daily.Agents[r.Agent.ProfileID]
	if profile.Archived || profile.ID == "" || !r.Job.Delivered && r.Job.State != "Canceled" {
		return
	}
	ui.Row(c.Key("agent thread actions")).Padding(0, 12, 4, 12).Justify(ui.End).Children(func() {
		if a.settingsSegment(c, "Continue thread", false, 0).Clicked() {
			root := a.zoom
			a.queueDaily(c, func() { a.writeAgentContinuation(p, root, profile.Handle) })
		}
	})
}

func (a *app) writeAgentContinuation(p *pageState, root *core.Block, handle string) {
	if p != a.cur || len(p.doc.PathOf(root)) == 0 {
		return
	}
	var child *core.Block
	text := "@" + handle + " + "
	if a.change(func() error {
		child = core.AppendBlock(p.doc, root, text)
		return core.ApplyOps(p.doc, []core.Op{{Op: "set_content", At: p.doc.PathOf(child), Content: text}})
	}) {
		a.edit(child, runeLen(text))
		// Programmatic insertion needs user input and a subsequent Enter.
		a.daily.input.before = ""
	}
}
