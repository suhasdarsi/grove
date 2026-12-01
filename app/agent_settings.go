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
		a.checkAgentStatus(c, codexAgent)
		a.checkAgentStatus(c, claudeAgent)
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
		profiles := append([]agentProfile{defaultAgent()}, s.agentProfiles()...)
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
	if p.ID == defaultAgentID {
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
			tsUI.w(500).on(ui.Text(c, "@"+p.Handle)).TextColor(th.link).SingleLine()
			label := p.Role
			if label == "" {
				label = p.Name
			}
			tsUI.on(ui.Text(c, label)).TextColor(th.text2).SingleLine().Grow(1).Shrink(1)
			tsCaption.on(ui.Text(c, status)).TextColor(th.text2).SingleLine()
		})
		if open.Clicked() || open.Shortcut(0, ui.KeyEnter) {
			a.openAgentNote(p, false)
		}
		if p.ID != defaultAgentID {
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
	if p.Archived {
		return "Archived"
	}
	status := a.daily.agentProviders[p.Engine].Status
	if status == "" {
		status = "Checking connection…"
	}
	if status == "Codex unavailable" || status == "Codex status unavailable" {
		return status
	}
	return pick(p.Engine == claudeAgent, "Claude API", "Codex") + " · " + status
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
				tsTitle.on(ui.Text(c, "@"+p.Handle)).TextColor(th.text).Grow(1)
				if a.settingsPrimary(c, "edit agent", "Agent settings", true).Clicked() {
					a.editAgentProfile(p)
					c.Invalidate()
				}
			})
			tsUI.w(500).on(ui.Text(c, p.Name)).TextColor(th.text)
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
		legacy := r.Agent == nil && r.Job != nil && r.Job.Child != ""
		if legacy && p.ID == defaultAgentID || r.Agent != nil && r.Agent.ProfileID == p.ID {
			threads = append(threads, r)
		}
	}
	slices.SortFunc(threads, func(x, y *dailyRecord) int {
		if x.Agent != nil && y.Agent != nil {
			if byTime := y.Job.Agent.QueuedAt.Compare(x.Job.Agent.QueuedAt); byTime != 0 {
				return byTime
			}
		} else if (x.Agent == nil) != (y.Agent == nil) {
			return pick(x.Agent != nil, -1, 1)
		}
		return cmp.Compare(x.key(), y.key())
	})
	if len(threads) == 0 {
		tsUI.on(ui.Text(c, "No threads yet. Type @"+p.Handle+" in a child block and press Enter.")).TextColor(a.th.text2)
	}
	for _, thread := range threads {
		target := thread.Job.Parent
		if thread.Agent != nil {
			first := thread.Job
			if len(thread.Agent.History) > 0 {
				first = thread.Agent.History[0]
			}
			target = first.Child
		}
		page, block := a.g.block(target)
		ui.Row(c.Key(thread.key())).Height(34).Gap(8).AlignItems(ui.Center).Children(func() {
			title := "Original note unavailable"
			if block != nil {
				title = page.name + " · " + firstLine(block.Content)
			}
			tsUI.on(ui.Text(c, title)).TextColor(a.th.text).SingleLine().Grow(1).Shrink(1)
			tsCaption.on(ui.Text(c, a.agentVisibleState(thread.Job))).TextColor(a.th.text2).SingleLine()
			if a.settingsPrimary(c, "open original", "Open in note", block != nil).Clicked() {
				a.focusDaily(target)
			}
		})
	}
}

func (a *app) agentForm(c *ui.Context) {
	s := a.daily
	draft := &s.agentDraft
	th := a.th
	tsTitle.on(ui.Text(c, pick(draft.ID == "", "New agent", "Agent settings"))).TextColor(th.text)
	if draft.ID == "" {
		a.agentPresetChoices(c, draft)
	}
	a.sourceInput(c, "Display name", &draft.Name)
	a.sourceInput(c, "Mention handle", &draft.Handle)
	if handle := strings.ToLower(strings.TrimSpace(draft.Handle)); handle != "" {
		tsCaption.on(ui.Text(c, "Call this agent with @"+handle)).TextColor(th.text2)
	}
	a.sourceInput(c, "Role", &draft.Role)
	if draft.ID == "" {
		ui.Column(c.Key("instructions")).Gap(4).Children(func() {
			tsUI.on(ui.Text(c, "Instructions")).TextColor(th.text)
			ui.TextAreaBase(c.Key("agent instructions"), &draft.Instructions).Label("Agent instructions").
				Height(80).Padding(8).TextColor(th.text).Background(th.raised).Radius(6).Border(1, th.taskRim)
		})
	} else {
		note, err := a.findAgentNote(draft.ID)
		switch {
		case err != nil:
			tsCaption.on(ui.Text(c, err.Error())).TextColor(th.canceledText)
		case note == nil && s.Agents[draft.ID].NoteInitialized:
			tsCaption.on(ui.Text(c, "Agent note missing. Recreating it starts with empty memory.")).TextColor(th.canceledText)
			if a.threadSecondary(c, "Recreate agent note").Clicked() {
				profile := s.Agents[draft.ID]
				page, createErr := a.createAgentNote(profile)
				if createErr != nil {
					s.agentError = createErr.Error()
				} else {
					a.navigate(place{p: page})
				}
			}
		default:
			tsCaption.on(ui.Text(c, "Instructions and memory are editable on the agent note.")).TextColor(th.text2)
			if a.threadSecondary(c, "Open agent note").Clicked() {
				a.openAgentNote(*draft, false)
			}
		}
	}
	settingsTrack(c.Key("engine"), th).Children(func() {
		for _, choice := range [][2]string{{codexAgent, "Codex"}, {claudeAgent, "Claude"}} {
			if a.settingsSegment(c, choice[1], draft.Engine == choice[0], 0).Clicked() && draft.Engine != choice[0] {
				draft.Engine, draft.Model = choice[0], ""
				c.Invalidate()
			}
		}
	})
	tsCaption.on(ui.Text(c, a.agentProviderStatus(*draft))).TextColor(th.text2)
	if !s.agentProviders[draft.Engine].Ready {
		if a.settingsSegment(c.Key("auth"), "Connection settings", false, 0).Clicked() {
			a.openAgentTab("Agent")
		}
	}
	a.agentModelSettings(c, draft)
	tsUI.w(500).on(ui.Text(c, "Note access")).TextColor(th.text)
	settingsTrack(c.Key("note access"), th).Children(func() {
		for _, readOnly := range []bool{false, true} {
			if a.settingsSegment(c, pick(readOnly, "Draft replies only", "Allow edit proposals"), draft.ReadOnly == readOnly, 0).Clicked() {
				draft.ReadOnly = readOnly
				c.Invalidate()
			}
		}
	})
	allowMemory := !draft.MemoryDisabled
	if a.agentAssignment(c.Key("memory policy"), "Save memory when I ask", &allowMemory).Changed() {
		draft.MemoryDisabled = !allowMemory
		c.Invalidate()
	}
	suggestMemory := !draft.SuggestionsDisabled
	if a.agentAssignment(c.Key("memory suggestions policy"), "Suggest memory from feedback", &suggestMemory).Changed() {
		draft.SuggestionsDisabled = !suggestMemory
		c.Invalidate()
	}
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
			id := draft.ID
			s.agentDraft, s.agentError = agentProfile{}, ""
			if id != "" {
				a.openAgentNote(s.Agents[id], false)
			}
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
		a.openAgentNote(saved, false)
	}
	c.Invalidate()
}

func (a *app) agentConnectionSettings(c *ui.Context, draft *agentProfile) {
	type assignment struct{ name, status string }
	tsUI.w(500).on(ui.Text(c, "Apps")).TextColor(a.th.text)
	apps := map[string]assignment{}
	for _, source := range a.daily.Sources {
		if source.AgentRead || slices.Contains(draft.Connections, source.recordKey()) {
			status := pick(source.AgentRead, "Saved read", "Agent reads disabled")
			if _, ok := a.daily.AppChecks[source.recordKey()]; ok && source.AgentRead {
				status = "Connection checked"
			}
			apps[source.recordKey()] = assignment{source.label(), status}
		}
	}
	for _, id := range draft.Connections {
		if _, exists := apps[id]; !exists {
			apps[id] = assignment{"Unavailable app", "Disconnected"}
		}
	}
	if len(apps) == 0 {
		tsCaption.on(ui.Text(c, "No apps enabled for agent reads.")).TextColor(a.th.text2)
		if a.settingsSegment(c, "Open Apps settings", false, 0).Clicked() {
			a.openAgentTab("Apps")
		}
		return
	}
	tsCaption.on(ui.Text(c, "Use /app followed by the app name in a note request to run its saved read.")).TextColor(a.th.text2)
	for _, id := range slices.Sorted(maps.Keys(apps)) {
		app := apps[id]
		selected := slices.Contains(draft.Connections, id)
		ui.Row(c.Key(id)).Gap(8).AlignItems(ui.Center).Children(func() {
			if a.agentAssignment(c, app.name, &selected).Grow(1).Changed() {
				if selected {
					draft.Connections = append(draft.Connections, id)
				} else {
					draft.Connections = slices.DeleteFunc(draft.Connections, func(key string) bool { return key == id })
				}
				c.Invalidate()
			}
			tsCaption.on(ui.Text(c, app.status)).TextColor(a.th.text2)
		})
	}
}

func (a *app) agentAssignment(c *ui.Context, label string, checked *bool) ui.Element {
	return ui.CheckboxBase(c.Key(label), checked).Label(label).Height(28).Gap(8).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Children(func() {
		ui.Box(c.Key("box")).Size(taskBox, 28).Shrink(0).Draw(func(p *ui.Painter, bounds ui.Rect) {
			drawTaskBox(p, bounds, 28, pick(*checked, "DONE", "TODO"), a.th)
		})
		tsUI.on(ui.Text(c, label)).TextColor(a.th.text)
	})
}

func (a *app) agentThreadMenu(c *ui.Context, r *dailyRecord, add func(string, string, string, func())) {
	j := r.Job
	tsCaption.on(ui.Text(c, a.agentVisibleState(j))).TextColor(a.th.text2).Padding(0, 8, 4, 8)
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
}

func (a *app) agentThreadActions(c *ui.Context, row row, r *dailyRecord) {
	shownJob := r.Job
	for _, run := range r.Agent.History {
		if run.Child == row.b.ID {
			shownJob = run
			break
		}
	}
	profile, _ := a.daily.agentProfileByID(r.Agent.ProfileID)
	ui.Column(c.Key("agent thread actions")).AlignItems(ui.Start).Gap(8).Padding(8, a.gut, 24, a.gut).Children(func() {
		if handle := a.daily.currentHandle(authorOfReply(r, shownJob)); agentHandle.MatchString(handle) {
			tsCaption.on(ui.Text(c, "@"+handle)).TextColor(a.th.link)
		}
		if proposal := shownJob.Agent.Proposal; proposal != nil && proposal.Replacement != "" {
			a.agentProposalView(c, proposal)
		}
		a.memorySuggestionView(c, profile, shownJob)
		if !profile.Archived && profile.ID != "" && (r.Job.Delivered || r.Job.State == "Canceled") {
			if a.threadSecondary(c, "Continue thread").Clicked() {
				a.queueThreadAction(c, func() { a.writeAgentContinuation(row.p, row.b, profile.Handle) })
			}
		}
	})
}

func (a *app) queueThreadAction(c *ui.Context, action func()) {
	sheet := a.sheet
	a.queueDaily(c, func() {
		if a.live(sheet) {
			defer a.use(sheet)()
			action()
		}
	})
}

func (a *app) threadSecondary(c *ui.Context, label string) ui.Element {
	button := a.settingsSegment(c, label, false, 0)
	return button.Background(pick(button.Hovered(), a.th.hover, a.th.raised)).Border(1, a.th.taskRim)
}

func (a *app) agentProposalView(c *ui.Context, proposal *agentNoteChange) {
	th := a.th
	_, target := a.g.block(proposal.Target)
	switch {
	case proposal.Dismissed:
		tsCaption.on(ui.Text(c, "Proposal dismissed")).TextColor(th.text2)
	case target != nil && target.Content == proposal.Replacement && proposal.Replacement != proposal.Before:
		label := pick(a.daily.lastAppliedAgent == proposal, "Edit applied · Undo with ⌘Z", "Edit applied")
		tsCaption.on(ui.Text(c, label)).TextColor(th.text2)
	default:
		ui.Column(c.Key("edit preview")).Gap(4).FillWidth().Padding(10).Radius(6).Background(th.raised).Children(func() {
			tsCaption.w(500).on(ui.Text(c, "Before")).TextColor(th.text2)
			tsUI.on(ui.Text(c, proposal.Before)).TextColor(th.text)
			tsCaption.w(500).on(ui.Text(c, "After")).TextColor(th.text2)
			tsUI.on(ui.Text(c, proposal.Replacement)).TextColor(th.text)
			if target == nil || target.Content != proposal.Before {
				tsCaption.on(ui.Text(c, "The original block changed. Request a new proposal.")).TextColor(th.canceledText)
			}
			ui.Row(c.Key("proposal actions")).Gap(8).Children(func() {
				if a.settingsPrimary(c, "apply edit", "Apply proposed edit", target != nil && target.Content == proposal.Before).Clicked() {
					a.queueThreadAction(c, func() { a.applyAgentNoteChange(proposal) })
				}
				if a.threadSecondary(c, "Dismiss proposal").Clicked() {
					a.queueThreadAction(c, func() { a.dismissAgentNoteChange(proposal) })
				}
			})
		})
	}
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

func (a *app) agentPresetChoices(c *ui.Context, draft *agentProfile) {
	tsCaption.on(ui.Text(c, "Start from")).TextColor(a.th.text2)
	settingsTrack(c.Key("agent presets"), a.th).Children(func() {
		for _, preset := range []struct{ name, role, instructions string }{
			{"Blank", "", ""},
			{"Note editor", "Edits and summarizes notes", "Use clear, concise language. Preserve facts, dates, and decisions. Ask when the source is ambiguous."},
			{"Research assistant", "Synthesizes selected references", "Answer from the note and supplied app extracts. Attribute claims to their source and identify gaps in the evidence."},
		} {
			selected := draft.Role == preset.role && draft.Instructions == preset.instructions
			if a.settingsSegment(c, preset.name, selected, 0).Clicked() {
				draft.Role, draft.Instructions = preset.role, preset.instructions
				c.Invalidate()
			}
		}
	})
}

func (a *app) agentModelSettings(c *ui.Context, draft *agentProfile) {
	provider := a.daily.agentProviders[draft.Engine]
	fallback := "Provider default"
	if draft.Engine == claudeAgent {
		fallback = "Newest available Claude model"
	}
	detail := fallback
	if draft.Model != "" {
		detail = draft.Model
	}
	for _, model := range provider.Models {
		if model.ID == draft.Model || draft.Model == "" && model.IsDefault {
			detail = model.Name
			if draft.Model == "" {
				detail += " · Default"
			}
			break
		}
	}
	a.settingsGroup(c, "Choose model", detail, func(c *ui.Context) {
		if a.settingsSegment(c, fallback, draft.Model == "", 0).Clicked() {
			draft.Model = ""
			c.Invalidate()
		}
		for _, model := range provider.Models {
			if a.settingsSegment(c.Key(model.ID), model.Name, draft.Model == model.ID, 0).Clicked() {
				draft.Model = model.ID
				c.Invalidate()
			}
		}
		if provider.CatalogError {
			tsCaption.on(ui.Text(c, "Model discovery failed. Refresh in Settings → Agent or enter a model ID.")).TextColor(a.th.text2)
		} else if len(provider.Models) == 0 {
			tsCaption.on(ui.Text(c, "No model list available. You can enter a model ID below.")).TextColor(a.th.text2)
		}
	})
	a.sourceInput(c, "Model ID (optional)", &draft.Model)
}
