package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"
)

const taskSourceInterval = 10 * time.Minute

type appCheck struct {
	Tools, Resources int
}

type taskSourceResult struct {
	source mcpTaskSource
	items  []sourceContextItem
	tasks  []sourceTask
	err    error
}

type taskSourceDiscovery struct {
	connection mcpTaskSource
	options    mcpTaskOptions
	err        error
}

func taskSourceID(id string) bool {
	return id != "" && len(id) <= 128 && !strings.ContainsFunc(id, func(r rune) bool {
		return r > unicode.MaxASCII || !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_')
	})
}

func (s *dailyState) activeSourceTasks() map[string]bool {
	active := map[string]bool{}
	for _, ids := range s.MCPTaskIDs {
		for _, id := range ids {
			active[id] = true
		}
	}
	return active
}

func (a *app) addTaskSource(draft mcpTaskSource) {
	s := a.daily
	source, err := normalizeTaskSource(draft)
	if err != nil {
		s.sourceError = err.Error()
		return
	}
	if s.sourcePreview == nil || s.sourcePreview.source != source || s.sourcePreview.err != nil {
		s.sourceError = "Check the context before connecting it."
		return
	}
	previous := s.Sources
	next := slices.Clone(previous)
	if slices.Contains(next, source) {
		s.sourceError = "This source is already connected."
		return
	}
	if i := slices.IndexFunc(next, func(item mcpTaskSource) bool { return item.key() == s.sourceEditingKey }); i >= 0 {
		next[i] = source
	} else {
		next = append(next, source)
	}
	s.Sources = next
	previousChecks := s.AppChecks
	s.AppChecks = maps.Clone(previousChecks)
	if s.AppChecks == nil {
		s.AppChecks = map[string]appCheck{}
	}
	for _, old := range previous {
		if !slices.ContainsFunc(next, func(app mcpTaskSource) bool { return old.recordKey() == app.recordKey() }) {
			delete(s.AppChecks, old.recordKey())
		}
	}
	s.AppChecks[source.recordKey()] = appCheck{Tools: len(s.sourceOptions.Tools), Resources: len(s.sourceOptions.Resources)}
	if err := s.persist(); err != nil {
		s.Sources, s.AppChecks, s.sourceError = previous, previousChecks, err.Error()
		return
	}
	preview := *s.sourcePreview
	s.closeSourceSetup()
	s.scheduleTaskRefresh()
	s.sourceInitial = &preview
}

func (a *app) removeTaskSource(source mcpTaskSource) {
	s := a.daily
	previous, previousChecks := s.Sources, s.AppChecks
	s.Sources = slices.DeleteFunc(slices.Clone(previous), func(item mcpTaskSource) bool { return item == source })
	s.AppChecks = maps.Clone(previousChecks)
	if !slices.ContainsFunc(s.Sources, func(app mcpTaskSource) bool { return source.recordKey() == app.recordKey() }) {
		delete(s.AppChecks, source.recordKey())
	}
	if err := s.persist(); err != nil {
		s.Sources, s.AppChecks, s.sourceError = previous, previousChecks, err.Error()
		return
	}
	s.scheduleTaskRefresh()
}

func (s *dailyState) hasReviewSources() bool {
	return slices.ContainsFunc(s.Sources, func(source mcpTaskSource) bool { return source.Purpose != "" })
}

func (s *dailyState) scheduleTaskRefresh() {
	s.stopTaskSource()
	s.sourceNext, s.sourceError, s.sourceSummary, s.sourceInitial = time.Time{}, "", "", nil
}

func (s *dailyState) stopTaskSource() {
	if s.sourceCancel != nil {
		s.sourceCancel()
		s.sourceCancel, s.sourceResult = nil, nil
	}
}

func (a *app) checkTaskSource(c *ui.Context, day string) {
	s := a.daily
	s.readSourceDiscovery(c)
	s.readSourceCheck(c)
	a.readSourceOAuth(c)
	if !s.hasReviewSources() || s.path == "" {
		return
	}
	now := c.Now()
	if s.sourceResult != nil {
		select {
		case results := <-s.sourceResult:
			s.stopTaskSource()
			s.sourceNext = now.Add(taskSourceInterval)
			a.acceptTaskSource(day, results)
		default:
			c.After(100 * time.Millisecond)
			return
		}
	}
	if now.Before(s.sourceNext) {
		c.After(s.sourceNext.Sub(now))
		return
	}
	if s.active != "" || s.planning != nil {
		c.After(time.Second)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan []taskSourceResult, 1)
	s.sourceCancel, s.sourceResult = cancel, finished
	sources, read, review := slices.Clone(s.Sources), s.readTaskSource, s.reviewSource
	reviewed, initial := maps.Clone(s.ReviewedContext), s.sourceInitial
	s.sourceInitial = nil
	go func() {
		var results []taskSourceResult
		for _, source := range sources {
			if ctx.Err() != nil {
				return
			}
			if source.Purpose == "" {
				continue
			} // Older imports need an explicit review instruction.
			result := taskSourceResult{source: source}
			if initial != nil && initial.source == source {
				result.items = initial.items
			} else {
				request, done := context.WithTimeout(ctx, 30*time.Second)
				result.items, result.err = read(request, source)
				done()
			}
			if result.err == nil {
				result.items = pendingSourceContext(result.items, reviewed[source.key()])
				if len(result.items) > 0 {
					proposals, err := review(ctx, source, result.items)
					result.err = err
					if err == nil {
						result.tasks = sourceProposalTasks(source, result.items, proposals, day)
					}
				}
			}
			results = append(results, result)
		}
		finished <- results
	}()
	c.After(100 * time.Millisecond)
}

func (a *app) acceptTaskSource(day string, results []taskSourceResult) {
	s := a.daily
	s.sourceError = ""
	var reviewed, added int
	for _, result := range results {
		var newTasks int
		for _, task := range result.tasks {
			if !s.Imported[importedID(task.ID)] {
				newTasks++
			}
		}
		if err := a.acceptTaskSnapshot(day, result); err != nil {
			s.sourceError = result.source.Server + " · " + err.Error()
		} else {
			reviewed += len(result.items)
			added += newTasks
		}
	}
	if reviewed > 0 {
		s.sourceSummary = fmt.Sprintf("Reviewed %d new or changed %s. Added %d action %s.", reviewed, pick(reviewed == 1, "item", "items"), added, pick(added == 1, "item", "items"))
	} else if len(results) > 0 && s.sourceError == "" {
		s.sourceSummary = "No new context to review."
	}
}

func (a *app) acceptTaskSnapshot(day string, result taskSourceResult) error {
	if result.err != nil {
		return result.err
	}
	if len(result.items) == 0 {
		return nil
	}
	s := a.daily
	message := s.sourceError
	s.sourceError = ""
	a.importDaily(day, result.tasks)
	if s.sourceError != "" {
		return errors.New(s.sourceError)
	}
	s.sourceError = message
	key := result.source.key()
	previous := s.ReviewedContext[key]
	s.ReviewedContext[key] = mergeSourceReceipts(result.items, previous)
	if err := s.persist(); err != nil {
		s.ReviewedContext[key] = previous
		return err
	}
	s.force = true
	return nil
}

func sourceConnection(source mcpTaskSource) mcpTaskSource {
	return mcpTaskSource{Server: source.Server, Endpoint: source.Endpoint, Command: source.Command, CommandArgs: source.CommandArgs, TokenEnv: source.TokenEnv}
}

func (s *dailyState) startSourceDiscovery(c *ui.Context) {
	connection, err := normalizeMCPConnection(sourceConnection(s.sourceDraft))
	if err != nil {
		s.discoveryError = err.Error()
		return
	}
	if s.discoveryCancel != nil {
		s.discoveryCancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	finished := make(chan taskSourceDiscovery, 1)
	s.discoveryCancel, s.discoveryResult = cancel, finished
	s.discoveryError, s.sourceOptions = "", mcpTaskOptions{}
	s.sourceDiscovered = mcpTaskSource{}
	inspect := s.inspectTaskServer
	go func() {
		options, err := inspect(ctx, connection)
		finished <- taskSourceDiscovery{connection, options, err}
	}()
	c.After(100 * time.Millisecond)
}

func (s *dailyState) readSourceDiscovery(c *ui.Context) {
	if s.discoveryResult == nil {
		return
	}
	select {
	case result := <-s.discoveryResult:
		s.discoveryCancel()
		s.discoveryCancel, s.discoveryResult = nil, nil
		current, _ := normalizeMCPConnection(sourceConnection(s.sourceDraft))
		if result.connection != current {
			return
		}
		if result.err != nil {
			s.discoveryError = result.err.Error()
			return
		}
		s.sourceOptions, s.sourceDiscovered = result.options, current
		if len(result.options.Tools)+len(result.options.Resources) == 0 {
			s.discoveryError = "No readable resources or tools found. Sign in if the server requires it."
		}
		if s.sourceDraft.Target == "" && len(result.options.Tools)+len(result.options.Resources) == 1 {
			if len(result.options.Resources) == 1 {
				s.sourceDraft.Kind, s.sourceDraft.Target = "Resource", result.options.Resources[0]
			} else {
				s.sourceDraft.Kind, s.sourceDraft.Target = "Tool", result.options.Tools[0]
			}
		}
	default:
		c.After(100 * time.Millisecond)
	}
}

func (a *app) checkSourceDraft(c *ui.Context, draft mcpTaskSource) {
	s := a.daily
	s.stopSourceCheck()
	s.sourcePreview, s.sourceError = nil, ""
	source, err := normalizeTaskSource(draft)
	if err != nil {
		s.sourceError = err.Error()
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	result := make(chan taskSourceResult, 1)
	s.draftCheckCancel, s.draftCheckResult = cancel, result
	read := s.readTaskSource
	if source.AgentRead {
		read = s.readAgentApp
	}
	go func() {
		items, err := read(ctx, source)
		result <- taskSourceResult{source: source, items: items, err: err}
	}()
	c.After(100 * time.Millisecond)
}

func (s *dailyState) stopSourceCheck() {
	if s.draftCheckCancel != nil {
		s.draftCheckCancel()
		s.draftCheckCancel, s.draftCheckResult = nil, nil
	}
}

func (s *dailyState) readSourceCheck(c *ui.Context) {
	if s.draftCheckResult == nil {
		return
	}
	select {
	case result := <-s.draftCheckResult:
		s.stopSourceCheck()
		s.sourcePreview = &result
	default:
		c.After(100 * time.Millisecond)
	}
}

func (a *app) startSourceOAuth(c *ui.Context) {
	s := a.daily
	connection, err := normalizeMCPConnection(sourceConnection(s.sourceDraft))
	if err != nil {
		s.discoveryError = err.Error()
		return
	}
	if a.openDailyURL == nil || s.sourceOAuth != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	out := make(chan sourceOAuthEvent, 2)
	s.sourceOAuthCancel, s.sourceOAuth = cancel, out
	s.discoveryError = ""
	go signInSourceMCP(ctx, connection, out)
	c.After(100 * time.Millisecond)
}

func (a *app) readSourceOAuth(c *ui.Context) {
	s := a.daily
	if s.sourceOAuth == nil {
		return
	}
	select {
	case event := <-s.sourceOAuth:
		if event.URL != "" {
			a.openDailyURL(event.URL)
		} else {
			s.sourceOAuthCancel()
			s.sourceOAuthCancel, s.sourceOAuth = nil, nil
			if event.Err != nil {
				s.discoveryError = event.Err.Error()
			} else if s.sourceSetup {
				s.startSourceDiscovery(c)
			}
		}
	default:
	}
	if s.sourceOAuth != nil {
		c.After(100 * time.Millisecond)
	}
}

func (s *dailyState) closeSourceSetup() {
	s.stopSourceCheck()
	if s.discoveryCancel != nil {
		s.discoveryCancel()
	}
	if s.sourceOAuthCancel != nil {
		s.sourceOAuthCancel()
	}
	s.discoveryCancel, s.discoveryResult = nil, nil
	s.sourceOAuthCancel, s.sourceOAuth = nil, nil
	s.sourceSetup, s.sourceEditingKey = false, ""
	s.sourceDraft, s.sourceDiscovered = mcpTaskSource{}, mcpTaskSource{}
	s.sourceOptions, s.sourcePreview, s.discoveryError = mcpTaskOptions{}, nil, ""
}

func (s *dailyState) openSourceSetup(source mcpTaskSource) {
	s.closeSourceSetup()
	s.sourceSetup, s.sourceDraft = true, source
	s.sourceTransport = "Remote"
	if source.Server != "" {
		s.sourceEditingKey = source.key()
		if source.Command != "" {
			s.sourceTransport = "Local"
		} else if source.Endpoint == "" {
			s.sourceTransport = "Existing"
		}
	}
	s.sourceError = ""
}

func (a *app) taskSourceSettings(c *ui.Context) {
	s := a.daily
	th := a.th
	if s == nil || s.path == "" {
		tsUI.on(ui.Text(c, "Apps are unavailable for this graph.")).TextColor(th.text2)
		return
	}
	ui.Row(c.Key("sources heading")).Height(30).AlignItems(ui.Center).Children(func() {
		tsUI.w(500).on(ui.Text(c, "Apps")).TextColor(th.text).Grow(1)
		if !s.sourceSetup && a.settingsPrimary(c, "add source", "Add app", true).Clicked() {
			s.openSourceSetup(mcpTaskSource{})
			c.Invalidate()
		}
	})
	if len(s.Sources) == 0 && !s.sourceSetup {
		tsUI.on(ui.Text(c, "Connect an app so agents can read a resource or so Grove can review it for Today.")).TextColor(th.text2)
	}
	for _, source := range s.Sources {
		ui.Row(c.Key(source.key())).Gap(8).AlignItems(ui.Center).Children(func() {
			title := source.label()
			tsUI.on(ui.Text(c, title)).TextColor(th.text).Grow(1).SingleLine()
			status := "Review setup needed"
			switch {
			case source.AgentRead && source.Purpose != "":
				status = "Saved read · Today and agents"
			case source.AgentRead:
				status = "Saved read · Agents"
			case source.Purpose != "":
				status = "Saved read · Today"
			}
			if check, ok := s.AppChecks[source.recordKey()]; ok {
				status += fmt.Sprintf(" · Checked %d", check.Tools+check.Resources)
			}
			tsCaption.on(ui.Text(c, status)).TextColor(th.text2).SingleLine()
			if a.button(c, "edit source", "Edit", false).Clicked() {
				s.openSourceSetup(source)
				c.Invalidate()
			}
			if a.button(c, "remove source", "Disconnect", false).Clicked() {
				a.queueDaily(c, func() { a.removeTaskSource(source) })
			}
		})
	}
	if s.hasReviewSources() && !s.sourceSetup {
		if a.button(c, "review sources", "Review sources now", false).Clicked() {
			a.queueDaily(c, s.scheduleTaskRefresh)
		}
	}
	if s.sourceResult != nil {
		tsUI.on(ui.Text(c, "Reviewing source context…")).TextColor(th.text2)
	} else if s.sourceSummary != "" {
		tsUI.on(ui.Text(c, s.sourceSummary)).TextColor(th.text2)
	}
	if s.sourceError != "" {
		tsUI.on(ui.Text(c, s.sourceError)).TextColor(th.canceledText)
	}
	if s.sourceSetup {
		a.taskSourceEditor(c, s)
		for _, source := range s.Sources {
			if source.key() == s.sourceEditingKey && source.AgentRead {
				a.appAssignments(c, source)
				break
			}
		}
	}
}

func (a *app) taskSourceEditor(c *ui.Context, s *dailyState) {
	th := a.th
	draft := &s.sourceDraft
	ui.Column(c.Key("connection details")).Gap(6).Padding(12, 0, 0, 0).Children(func() {
		tsUI.w(500).on(ui.Text(c, "Connection")).TextColor(th.text)
		settingsTrack(c.Key("source transport"), th).Children(func() {
			for _, transport := range []string{"Remote", "Local", "Existing"} {
				if a.settingsSegment(c, transport, s.sourceTransport == transport, 0).Clicked() && s.sourceTransport != transport {
					s.sourceTransport = transport
					draft.Endpoint, draft.Command, draft.CommandArgs, draft.TokenEnv, draft.Target, draft.Arguments = "", "", "", "", "", ""
					draft.AgentRead = false
					s.sourceDiscovered, s.sourceOptions, s.sourcePreview = mcpTaskSource{}, mcpTaskOptions{}, nil
					c.Invalidate()
				}
			}
		})
		a.sourceInput(c, "Connection name", &draft.Server)
		switch s.sourceTransport {
		case "Remote":
			a.sourceInput(c, "MCP server URL", &draft.Endpoint)
			a.settingsGroup(c, "Connection options", "", func(c *ui.Context) { a.sourceInput(c, "Bearer token environment variable (optional)", &draft.TokenEnv) })
		case "Local":
			a.sourceInput(c, "Local executable", &draft.Command)
			a.sourceInput(c, "Command arguments (JSON array)", &draft.CommandArgs)
			tsCaption.on(ui.Text(c, "Use an executable you trust. Grove runs it to read the source.")).TextColor(th.text2)
		case "Existing":
			tsCaption.on(ui.Text(c, "Enter the exact name of a connection you set up in Codex.")).TextColor(th.text2)
		}
		ready := (s.sourceTransport == "Remote" && strings.TrimSpace(draft.Endpoint) != "") ||
			(s.sourceTransport == "Local" && strings.TrimSpace(draft.Command) != "") || s.sourceTransport == "Existing"
		ui.Row(c).Gap(8).Children(func() {
			if a.settingsPrimary(c, "inspect source", "Discover context", ready && s.discoveryResult == nil && s.sourceOAuth == nil).Clicked() {
				s.startSourceDiscovery(c)
			}
			if s.sourceTransport != "Local" && a.button(c, "oauth source", "Sign in to source…", false).Clicked() && ready {
				a.startSourceOAuth(c)
			}
			if a.button(c, "cancel source setup", "Cancel", false).Clicked() {
				s.closeSourceSetup()
				c.Invalidate()
			}
		})
		switch {
		case s.sourceOAuth != nil:
			tsUI.on(ui.Text(c, "Waiting for source sign-in…")).TextColor(th.text2)
		case s.discoveryResult != nil:
			tsUI.on(ui.Text(c, "Discovering readable context…")).TextColor(th.text2)
		case s.discoveryError != "":
			tsUI.on(ui.Text(c, s.discoveryError)).TextColor(th.canceledText)
		}
	})
	connection, _ := normalizeMCPConnection(sourceConnection(*draft))
	if s.sourceDiscovered.Server == "" || s.sourceDiscovered != connection {
		return
	}
	ui.Column(c.Key("source context")).Gap(6).Padding(14, 0, 0, 0).Children(func() {
		tsUI.w(500).on(ui.Text(c, "Saved read")).TextColor(th.text)
		settingsTrack(c.Key("source kind"), th).Children(func() {
			for _, kind := range []string{"Resource", "Tool"} {
				if a.settingsSegment(c, kind, draft.Kind == kind, 0).Clicked() && draft.Kind != kind {
					draft.Kind, draft.Target, draft.Arguments = kind, "", ""
					s.stopSourceCheck()
					s.sourcePreview = nil
					c.Invalidate()
				}
			}
		})
		options, label := s.sourceOptions.Resources, "Resource URI"
		if draft.Kind == "Tool" {
			options, label = s.sourceOptions.Tools, "Read-only tool"
		}
		if draft.Target == "" {
			for _, option := range options {
				if a.button(c, "context "+option, option, false).Clicked() {
					draft.Target = option
					c.Invalidate()
				}
			}
		}
		a.sourceInput(c, label, &draft.Target)
		if draft.Kind == "Tool" {
			a.sourceInput(c, "Tool arguments (JSON)", &draft.Arguments)
		}
		if s.sourceTransport != "Existing" {
			toggle := a.settingsSegment(c.Key("agent reads"), pick(draft.AgentRead, "Agent reads enabled", "Enable agent reads"), draft.AgentRead, 0)
			if toggle.Clicked() {
				draft.AgentRead = !draft.AgentRead
				c.Invalidate()
			}
			tsCaption.on(ui.Text(c, "Assigned agents can request this exact resource or read-only tool with /app.")).TextColor(th.text2)
		}
		a.sourceInput(c, "What should become an action item?", &draft.Purpose)
		tsCaption.on(ui.Text(c, pick(draft.AgentRead, "Optional. Leave empty to use this app only in agent threads.", "For example, surface emails that need my reply or a decision."))).TextColor(th.text2)
	})
	ui.Column(c.Key("context review")).Gap(6).Padding(14, 0, 0, 0).Children(func() {
		tsUI.w(500).on(ui.Text(c, "Test connection")).TextColor(th.text)
		value, err := normalizeTaskSource(*draft)
		checked := err == nil && s.sourcePreview != nil && s.sourcePreview.source == value
		switch {
		case s.draftCheckResult != nil:
			tsUI.on(ui.Text(c, "Checking what the source returns…")).TextColor(th.text2)
		case checked && s.sourcePreview.err != nil:
			tsUI.on(ui.Text(c, s.sourcePreview.err.Error())).TextColor(th.canceledText)
		case checked:
			tsUI.on(ui.Text(c, fmt.Sprintf("Read %d source %s", len(s.sourcePreview.items), pick(len(s.sourcePreview.items) == 1, "item", "items")))).TextColor(th.text)
		}
		if strings.TrimSpace(draft.Purpose) != "" {
			tsCaption.on(ui.Text(c, "Codex reviews excerpts from this app and proposes action items in Today.")).TextColor(th.text2)
		}
		ui.Row(c).Gap(8).Children(func() {
			ui.Box(c).Grow(1)
			if a.button(c, "check context", "Check context", false).Clicked() {
				a.checkSourceDraft(c, *draft)
			}
			if a.settingsPrimary(c, "connect source", pick(strings.TrimSpace(draft.Purpose) == "", "Connect app", "Connect and review"), checked && s.sourcePreview.err == nil).Clicked() {
				a.queueDaily(c, func() { a.addTaskSource(value) })
			}
		})
	})
}

func (a *app) sourceInput(c *ui.Context, label string, value *string) {
	th := a.th
	ui.Column(c.Key("field " + label)).Gap(4).Children(func() {
		tsUI.on(ui.Text(c, label)).TextColor(th.text)
		ui.TextInputBase(c.Key("source "+label), value).Label(label).TextColor(th.text).Height(30).PaddingX(8).
			Background(th.raised).Radius(6).Border(1, th.taskRim)
	})
}

func (a *app) appAssignments(c *ui.Context, app mcpTaskSource) {
	s := a.daily
	tsUI.w(500).on(ui.Text(c, "Agents that can use this app")).TextColor(a.th.text)
	key := app.recordKey()
	for _, p := range s.agentProfiles() {
		if p.Archived {
			continue
		}
		assigned := slices.Contains(p.Connections, key)
		if a.settingsSegment(c.Key(p.ID), pick(assigned, "Remove @", "Assign @")+p.Handle, assigned, 0).Clicked() {
			p.Connections = slices.Clone(p.Connections)
			if assigned {
				p.Connections = slices.DeleteFunc(p.Connections, func(id string) bool { return id == key })
			} else {
				p.Connections = append(p.Connections, key)
			}
			if _, err := s.saveAgent(p); err != nil {
				s.sourceError = err.Error()
			}
			c.Invalidate()
		}
	}
}
