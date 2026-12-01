package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"
)

const taskSourceInterval = 10 * time.Minute

type taskSourceResult struct {
	source mcpTaskSource
	items  []sourceTask
	err    error
}

type taskSourceDiscovery struct {
	server  string
	names   []string
	options mcpTaskOptions
	err     error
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
	if slices.Contains(s.Sources, source) {
		s.sourceError = "This source is already connected."
		return
	}
	if s.sourcePreview == nil || s.sourcePreview.source != source || s.sourcePreview.err != nil {
		s.sourceError = "Check this source before connecting it."
		return
	}
	previous := s.Sources
	s.Sources = append(slices.Clone(previous), source)
	if err := s.persist(); err != nil {
		s.Sources, s.sourceError = previous, err.Error()
		return
	}
	s.sourceDraft = mcpTaskSource{Kind: source.Kind, Server: source.Server}
	a.acceptTaskSource(a.clock().Format(dayLayout), []taskSourceResult{*s.sourcePreview})
	s.sourcePreview = nil
	if s.sourceResult == nil {
		s.sourceNext = a.now.Add(taskSourceInterval)
	}
}

func (a *app) removeTaskSource(source mcpTaskSource) {
	s := a.daily
	previous := s.Sources
	s.Sources = slices.DeleteFunc(slices.Clone(previous), func(item mcpTaskSource) bool { return item == source })
	key := source.key()
	ids := s.MCPTaskIDs[key]
	delete(s.MCPTaskIDs, key)
	if err := s.persist(); err != nil {
		s.Sources, s.sourceError = previous, err.Error()
		if ids != nil {
			s.MCPTaskIDs[key] = ids
		}
		return
	}
	s.scheduleTaskRefresh()
	s.force = true
}

func (s *dailyState) scheduleTaskRefresh() {
	s.stopTaskSource()
	s.sourceNext, s.sourceError = time.Time{}, ""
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
	if len(s.Sources) == 0 || s.path == "" {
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
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan []taskSourceResult, 1)
	s.sourceCancel, s.sourceResult = cancel, finished
	sources, read := slices.Clone(s.Sources), s.readTaskSource
	go func() {
		results := make([]taskSourceResult, 0, len(sources))
		for _, source := range sources {
			if ctx.Err() != nil {
				return
			}
			request, done := context.WithTimeout(ctx, 30*time.Second)
			items, err := read(request, source, day)
			done()
			results = append(results, taskSourceResult{source: source, items: items, err: err})
		}
		finished <- results
	}()
	c.After(100 * time.Millisecond)
}

func (a *app) acceptTaskSource(day string, results []taskSourceResult) {
	s := a.daily
	s.sourceError = ""
	for _, result := range results {
		if err := a.acceptTaskSnapshot(day, result); err != nil {
			s.sourceError = result.source.Server + " · " + err.Error()
		}
	}
}

func (a *app) acceptTaskSnapshot(day string, result taskSourceResult) error {
	if result.err != nil {
		return result.err
	}
	s := a.daily
	message := s.sourceError
	s.sourceError = ""
	a.importDaily(day, result.items)
	if s.sourceError != "" {
		return errors.New(s.sourceError)
	}
	s.sourceError = message
	ids := make([]string, 0, len(result.items))
	for _, item := range result.items {
		ids = append(ids, importedID(item.ID))
	}
	key := result.source.key()
	previous := s.MCPTaskIDs[key]
	s.MCPTaskIDs[key] = ids
	if err := s.persist(); err != nil {
		s.MCPTaskIDs[key] = previous
		return err
	}
	s.force = true
	return nil
}

func (s *dailyState) startSourceDiscovery(c *ui.Context, server string) {
	if s.discoveryCancel != nil {
		s.discoveryCancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	finished := make(chan taskSourceDiscovery, 1)
	s.discoveryCancel, s.discoveryResult = cancel, finished
	s.discoveryAttempted, s.discoveryError = true, ""
	list, inspect := s.listTaskServers, s.inspectTaskServer
	go func() {
		result := taskSourceDiscovery{server: server}
		if server == "" {
			result.names, result.err = list(ctx)
		} else {
			result.options, result.err = inspect(ctx, server)
		}
		finished <- result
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
		if result.err != nil {
			s.discoveryError = result.err.Error()
		} else if result.server == "" {
			s.sourceServers = result.names
		} else if result.server == s.sourceDraft.Server {
			s.sourceOptions = result.options
			if result.options.AuthStatus == "notLoggedIn" && len(result.options.Tools)+len(result.options.Resources) == 0 {
				s.discoveryError = "Sign in to this MCP server in Codex, then check it again here."
			} else if len(result.options.Tools)+len(result.options.Resources) == 0 {
				s.discoveryError = "This server did not report any resources or read-only tools."
			}
		}
		if result.server != "" {
			if s.serverStates == nil {
				s.serverStates = map[string]string{}
			}
			s.serverStates[result.server] = pick(s.discoveryError == "", "Available", "Needs attention")
		}
	default:
		c.After(100 * time.Millisecond)
	}
}

func (a *app) checkSourceDraft(c *ui.Context, draft mcpTaskSource) {
	s := a.daily
	s.stopSourceCheck()
	s.sourcePreview = nil
	s.sourceError = ""
	source, err := normalizeTaskSource(draft)
	if err != nil {
		s.sourceError = err.Error()
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	result := make(chan taskSourceResult, 1)
	s.draftCheckCancel, s.draftCheckResult = cancel, result
	day, read := a.clock().Format(dayLayout), s.readTaskSource
	go func() {
		items, err := read(ctx, source, day)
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

func (a *app) taskSourceSettings(c *ui.Context) {
	s := a.daily
	th := a.th
	if s == nil || s.path == "" {
		tsUI.on(ui.Text(c, "Task connections are unavailable for this graph.")).TextColor(th.text2)
		return
	}
	if !s.discoveryAttempted {
		s.startSourceDiscovery(c, "")
	}
	if len(s.Sources) > 0 {
		a.connectedSourcesSettings(c, s)
	}
	ui.Column(c.Key("source servers")).Gap(6).Children(func() {
		ui.Row(c.Key("servers heading")).Height(30).AlignItems(ui.Center).Children(func() {
			tsUI.w(500).on(ui.Text(c, "MCP servers")).TextColor(th.text).Grow(1)
			reload := tsUI.on(ui.Text(c.Key("reload servers"), "Reload servers")).TextColor(th.text).Underline().
				Role(ui.RoleButton).Label("Reload servers").Focusable().Cursor(ui.CursorPointer)
			if reload.Clicked() {
				s.startSourceDiscovery(c, "")
			}
		})
		switch {
		case s.discoveryResult != nil:
			tsUI.on(ui.Text(c, "Checking MCP connections…")).TextColor(th.text2)
		case s.discoveryError != "":
			tsUI.on(ui.Text(c, s.discoveryError)).TextColor(th.canceledText)
		case len(s.sourceServers) == 0:
			tsUI.on(ui.Text(c, "Add an MCP server in Codex, then reload this list.")).TextColor(th.text2)
		}
		for _, server := range s.sourceServers {
			a.sourceServerRow(c, s, server)
		}
	})
	if s.sourceDraft.Server != "" {
		a.taskSourceEditor(c, s)
	}
}

func (a *app) connectedSourcesSettings(c *ui.Context, s *dailyState) {
	th := a.th
	ui.Column(c.Key("connected sources")).Gap(6).Padding(0, 0, 12, 0).Children(func() {
		ui.Row(c).Height(30).Gap(8).AlignItems(ui.Center).Children(func() {
			tsUI.w(500).on(ui.Text(c, "Connected sources")).Grow(1).TextColor(th.text)
			if a.button(c, "refresh sources", "Refresh tasks", false).Clicked() {
				a.queueDaily(c, s.scheduleTaskRefresh)
			}
		})
		for _, source := range s.Sources {
			ui.Row(c.Key(source.key())).Gap(8).AlignItems(ui.Center).Children(func() {
				tsUI.on(ui.Text(c, source.label())).Grow(1).SingleLine().TextColor(th.text).Tooltip(source.label())
				if a.button(c, "remove source", "Disconnect", false).Clicked() {
					a.queueDaily(c, func() { a.removeTaskSource(source) })
				}
			})
		}
		switch {
		case s.sourceResult != nil:
			tsUI.on(ui.Text(c, "Refreshing connected tasks…")).TextColor(th.text2)
		case s.sourceError != "":
			tsUI.on(ui.Text(c, s.sourceError)).TextColor(th.canceledText)
		}
	})
}

func (a *app) sourceServerRow(c *ui.Context, s *dailyState, server string) {
	th := a.th
	selected := s.sourceDraft.Server == server
	state := s.serverStates[server]
	if state == "" {
		state = "Unchecked"
	}
	color := th.text3
	switch state {
	case "Available":
		color = th.tag
	case "Needs attention":
		color = th.canceledText
	}
	line := ui.Row(c.Key("mcp server " + server)).Height(29).AlignItems(ui.Stretch).Radius(6)
	if selected || line.Hovered() {
		line.Background(th.hover)
	}
	line.Children(func() {
		row := ui.ButtonBase(c.Key("select server")).Label(server).AccessSelected(selected).Grow(1).
			PaddingX(8).Cursor(ui.CursorPointer).AlignItems(ui.Center)
		row.Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
				if selected {
					iconEl(c, "check", th.text)
				} else {
					ui.Box(c).Size(16, 16).Shrink(0)
				}
				ui.Box(c).Size(7, 7).Shrink(0).Radius(4).Background(color)
				tsUI.on(ui.Text(c, server)).Grow(1).SingleLine().TextColor(th.text)
				tsCaption.on(ui.Text(c, state)).TextColor(th.text2).SingleLine()
			})
		})
		if row.Clicked() && !selected {
			s.stopSourceCheck()
			s.sourceDraft = mcpTaskSource{Server: server, Kind: "Resource"}
			s.sourceOptions, s.sourcePreview, s.sourceError = mcpTaskOptions{}, nil, ""
			s.startSourceDiscovery(c, server)
		}
		if selected {
			check := ui.ButtonBase(c.Key("check server")).Label("Check server").Width(60).Shrink(0).Radius(6).
				Center().Cursor(ui.CursorPointer)
			if check.Hovered() {
				check.Background(th.sideChosen)
			}
			check.Children(func() { tsUI.on(ui.Text(c, "Check")).SingleLine().TextColor(th.text) })
			if check.Clicked() {
				s.startSourceDiscovery(c, server)
			}
		} else {
			ui.Box(c).Width(60).Shrink(0)
		}
	})
}

func (a *app) taskSourceEditor(c *ui.Context, s *dailyState) {
	th := a.th
	draft := &s.sourceDraft
	ui.Column(c.Key("read source")).Gap(6).Padding(18, 0, 0, 0).Children(func() {
		tsUI.w(500).on(ui.Text(c, "Read tasks from")).TextColor(th.text)
		settingsTrack(c.Key("source kind"), th).Children(func() {
			for _, kind := range []string{"Resource", "Tool"} {
				if a.settingsSegment(c, kind, draft.Kind == kind, 0).Clicked() && draft.Kind != kind {
					s.stopSourceCheck()
					draft.Kind, draft.Target, draft.Arguments = kind, "", ""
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
				if a.button(c, "target "+option, option, false).Clicked() {
					draft.Target = option
					c.Invalidate()
				}
			}
		}
		a.sourceInput(c, label, &draft.Target)
		if draft.Kind == "Tool" {
			a.sourceInput(c, "Tool arguments (JSON)", &draft.Arguments)
		}
		a.sourceInput(c, "Task list path (optional)", &draft.Path)
		tsCaption.on(ui.Text(c, "Use a path like data.tasks when tasks are nested.")).TextColor(th.text2)
		a.settingsGroup(c, "Field mapping (optional)", "", func(c *ui.Context) {
			a.sourceInput(c, "ID key", &draft.IDKey)
			a.sourceInput(c, "Title key", &draft.TitleKey)
			a.sourceInput(c, "Status key", &draft.StatusKey)
			a.sourceInput(c, "Due date key", &draft.DueKey)
			a.sourceInput(c, "Link key", &draft.LinkKey)
		})
	})
	ui.Column(c.Key("connect source")).Gap(6).Padding(18, 0, 0, 0).Children(func() {
		tsUI.w(500).on(ui.Text(c, "Connect")).TextColor(th.text)
		value, err := normalizeTaskSource(*draft)
		checked := err == nil && s.sourcePreview != nil && s.sourcePreview.source == value
		switch {
		case s.draftCheckResult != nil:
			tsUI.on(ui.Text(c, "Checking for tasks…")).TextColor(th.text2)
		case checked && s.sourcePreview.err != nil:
			tsUI.on(ui.Text(c, s.sourcePreview.err.Error())).TextColor(th.canceledText)
		case checked:
			count := len(s.sourcePreview.items)
			tsUI.on(ui.Text(c, fmt.Sprintf("Found %d open %s", count, pick(count == 1, "task", "tasks")))).TextColor(th.text)
		case s.sourceError != "" && len(s.Sources) == 0:
			tsUI.on(ui.Text(c, s.sourceError)).TextColor(th.canceledText)
		default:
			tsCaption.on(ui.Text(c, "Check the source before importing tasks into Today.")).TextColor(th.text2)
		}
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Box(c).Grow(1)
			if a.button(c, "check tasks", "Check tasks", false).Clicked() {
				a.checkSourceDraft(c, *draft)
			}
			if a.settingsPrimary(c, "connect task source", "Connect source", checked && s.sourcePreview.err == nil).Clicked() {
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
