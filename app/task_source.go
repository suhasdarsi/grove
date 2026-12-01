package main

import (
	"context"
	"errors"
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
	previous := s.Sources
	s.Sources = append(slices.Clone(previous), source)
	if err := s.persist(); err != nil {
		s.Sources, s.sourceError = previous, err.Error()
		return
	}
	s.sourceDraft = mcpTaskSource{Kind: source.Kind, Server: source.Server}
	s.scheduleTaskRefresh()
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
	default:
		c.After(100 * time.Millisecond)
	}
}

func (a *app) taskSourceSettings(c *ui.Context) {
	s := a.daily
	if s == nil || s.path == "" {
		tsUI.on(ui.Text(c, "Task connections are unavailable for this graph.")).TextColor(a.th.text2)
		return
	}
	th := a.th
	if !s.discoveryAttempted {
		s.startSourceDiscovery(c, "")
	}
	if len(s.Sources) > 0 {
		for _, source := range s.Sources {
			ui.Row(c.Key(source.key())).Gap(8).AlignItems(ui.Center).Children(func() {
				tsUI.on(ui.Text(c, source.label())).Grow(1).SingleLine().TextColor(th.text)
				if a.button(c, "remove source", "Disconnect", false).Clicked() {
					a.queueDaily(c, func() { a.removeTaskSource(source) })
				}
			})
		}
		if a.button(c, "refresh sources", "Refresh tasks", false).Clicked() {
			a.queueDaily(c, s.scheduleTaskRefresh)
		}
	}
	tsCaption.on(ui.Text(c, "MCP servers")).TextColor(th.text2).Padding(8, 0, 0, 0)
	if s.discoveryResult != nil {
		tsUI.on(ui.Text(c, "Checking MCP connections…")).TextColor(th.text2)
	}
	if s.discoveryError != "" {
		tsUI.on(ui.Text(c, s.discoveryError)).TextColor(th.canceledText)
	}
	if s.discoveryResult == nil && len(s.sourceServers) == 0 && s.discoveryError == "" {
		tsUI.on(ui.Text(c, "Add an MCP server in Codex, then reload this list.")).TextColor(th.text2)
	}
	for _, server := range s.sourceServers {
		if a.button(c, "mcp server "+server, server, s.sourceDraft.Server == server).Clicked() {
			s.sourceDraft = mcpTaskSource{Server: server, Kind: "Resource"}
			s.sourceOptions = mcpTaskOptions{}
			s.sourceError = ""
			s.startSourceDiscovery(c, server)
		}
	}
	ui.Row(c.Key("discovery actions")).Gap(6).Children(func() {
		if a.button(c, "reload servers", "Reload servers", false).Clicked() {
			s.startSourceDiscovery(c, "")
		}
		if s.sourceDraft.Server != "" && a.button(c, "check server", "Check server", false).Clicked() {
			s.startSourceDiscovery(c, s.sourceDraft.Server)
		}
	})
	if s.sourceDraft.Server != "" {
		a.taskSourceEditor(c, s)
	}
	switch {
	case s.sourceResult != nil:
		tsUI.on(ui.Text(c, "Checking connected tasks…")).TextColor(th.text2)
	case s.sourceError != "":
		tsUI.on(ui.Text(c, s.sourceError)).TextColor(th.canceledText)
	case len(s.Sources) > 0 && !s.sourceNext.IsZero():
		tsUI.on(ui.Text(c, "Connected tasks checked")).TextColor(th.text2)
	}
}

func (a *app) taskSourceEditor(c *ui.Context, s *dailyState) {
	th := a.th
	draft := &s.sourceDraft
	ui.Row(c.Key("source kind")).Gap(6).Children(func() {
		for _, kind := range []string{"Resource", "Tool"} {
			if a.button(c, "kind "+kind, kind, draft.Kind == kind).Clicked() && draft.Kind != kind {
				draft.Kind, draft.Target, draft.Arguments = kind, "", ""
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
	a.sourceInput(c, "Task list path", &draft.Path)
	a.settingsGroup(c, "Field mapping", "", func(c *ui.Context) {
		a.sourceInput(c, "ID key", &draft.IDKey)
		a.sourceInput(c, "Title key", &draft.TitleKey)
		a.sourceInput(c, "Status key", &draft.StatusKey)
		a.sourceInput(c, "Due date key", &draft.DueKey)
		a.sourceInput(c, "Link key", &draft.LinkKey)
	})
	tsCaption.on(ui.Text(c, "Leave the task list path and field mapping empty for standard task JSON.")).TextColor(th.text2)
	if a.button(c, "connect task source", "Connect source", draft.Target != "").Clicked() {
		value := *draft
		a.queueDaily(c, func() { a.addTaskSource(value) })
	}
}

func (a *app) sourceInput(c *ui.Context, label string, value *string) {
	th := a.th
	ui.TextInputBase(c.Key("source "+label), value).Label(label).Placeholder(label).PlaceholderColor(th.text2).
		TextColor(th.text).Height(30).PaddingX(8).Background(th.surface).Radius(6).Border(1, th.border)
}
