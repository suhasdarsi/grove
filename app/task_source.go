package main

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"
)

const taskSourceInterval = 10 * time.Minute

type taskSourceResult struct {
	items []sourceTask
	err   error
}

func kaneoProject(input string) (id, link string, err error) {
	input = strings.TrimSpace(input)
	id = input
	if strings.Contains(input, "://") {
		u, parseErr := url.Parse(input)
		if parseErr != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
			return "", "", errors.New("Enter a Kaneo project URL or ID.")
		}
		u.Path = strings.TrimRight(u.Path, "/")
		base, last, _ := strings.Cut(strings.TrimPrefix(u.Path, "/"), "/project/")
		if last == "" || !strings.HasPrefix(base, "dashboard/workspace/") {
			return "", "", errors.New("Open the project in Kaneo and copy its project URL.")
		}
		id = last
		u.RawPath, u.RawQuery, u.Fragment = "", "", ""
		u.ForceQuery = false
		link = u.String()
	}
	if !taskSourceID(id) {
		return "", "", errors.New("Enter a Kaneo project URL or ID.")
	}
	return id, link, nil
}

func taskSourceID(id string) bool {
	return id != "" && len(id) <= 128 && !strings.ContainsFunc(id, func(r rune) bool {
		return r > unicode.MaxASCII || !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_')
	})
}

func (a *app) setKaneoProject(input string) {
	s := a.daily
	newProject := ""
	if strings.TrimSpace(input) != "" {
		id, link, err := kaneoProject(input)
		if err != nil {
			s.sourceError = err.Error()
			return
		}
		newProject = pick(link != "", link, id)
	}
	previous, previousTasks := s.KaneoProject, s.ConnectedTasks
	s.KaneoProject = newProject
	if previous != newProject {
		s.ConnectedTasks = nil
	}
	if err := s.persist(); err != nil {
		s.KaneoProject, s.ConnectedTasks, s.sourceError = previous, previousTasks, err.Error()
		return
	}
	s.stopTaskSource()
	s.sourceNext, s.sourceError, s.sourceProjectText = time.Time{}, "", newProject
	s.force = true
}

func (s *dailyState) stopTaskSource() {
	if s.sourceCancel != nil {
		s.sourceCancel()
		s.sourceCancel, s.sourceResult = nil, nil
	}
}

func (a *app) checkTaskSource(c *ui.Context, day string) {
	s := a.daily
	if s.KaneoProject == "" || s.path == "" {
		return
	}
	now := c.Now()
	if s.sourceResult != nil {
		select {
		case result := <-s.sourceResult:
			s.stopTaskSource()
			s.sourceNext = now.Add(taskSourceInterval)
			a.acceptTaskSource(day, result)
		default:
			c.After(100 * time.Millisecond)
			return
		}
	}
	if now.Before(s.sourceNext) {
		c.After(s.sourceNext.Sub(now))
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	finished := make(chan taskSourceResult, 1)
	s.sourceCancel, s.sourceResult = cancel, finished
	project, read := s.KaneoProject, s.readTaskSource
	go func() {
		items, err := read(ctx, project, day)
		finished <- taskSourceResult{items: items, err: err}
	}()
	c.After(100 * time.Millisecond)
}

func (a *app) acceptTaskSource(day string, result taskSourceResult) {
	s := a.daily
	if result.err != nil {
		s.sourceError = result.err.Error()
		return
	}
	s.sourceError = ""
	a.importDaily(day, result.items)
	if s.sourceError != "" {
		return
	}
	previous := s.ConnectedTasks
	s.ConnectedTasks = make(map[string]bool, len(result.items))
	for _, item := range result.items {
		s.ConnectedTasks[importedID(item.ID)] = true
	}
	if err := s.persist(); err != nil {
		s.ConnectedTasks, s.sourceError = previous, err.Error()
		return
	}
	s.force = true
}

func (a *app) taskSourceSettings(c *ui.Context) {
	s := a.daily
	if s.path == "" {
		return
	}
	th := a.th
	tsUI.on(ui.Text(c, "Connect a Kaneo project through your Codex connection to bring in tasks assigned to you.")).TextColor(th.text2)
	in := ui.TextInputBase(c.Key("kaneo project"), &s.sourceProjectText).Label("Kaneo project URL or ID").
		Placeholder("Kaneo project URL or ID").PlaceholderColor(th.text2).TextColor(th.text).Height(30).PaddingX(8).
		Background(th.surface).Radius(6).Border(1, th.border)
	in.OnTextKey(func(k ui.TextKey) bool {
		if k.Key != ui.KeyEnter || k.Mods != 0 {
			return false
		}
		if strings.TrimSpace(s.sourceProjectText) != "" {
			a.queueDaily(c, func() { a.setKaneoProject(s.sourceProjectText) })
		}
		return true
	})
	ui.Row(c).Gap(6).Children(func() {
		label := pick(s.KaneoProject == "", "Connect Kaneo", "Refresh tasks")
		if s.sourceProjectText != s.KaneoProject && s.KaneoProject != "" {
			label = "Save project"
		}
		if a.button(c, "connect kaneo", label, false).Clicked() && strings.TrimSpace(s.sourceProjectText) != "" {
			a.queueDaily(c, func() { a.setKaneoProject(s.sourceProjectText) })
		}
		if s.KaneoProject != "" && a.button(c, "disconnect kaneo", "Disconnect", false).Clicked() {
			a.queueDaily(c, func() { a.setKaneoProject("") })
		}
	})
	switch {
	case s.sourceResult != nil:
		tsUI.on(ui.Text(c, "Checking Kaneo…")).TextColor(th.text2)
	case s.sourceError != "":
		tsUI.on(ui.Text(c, s.sourceError)).TextColor(th.canceledText)
	case s.KaneoProject != "" && !s.sourceNext.IsZero():
		tsUI.on(ui.Text(c, "Kaneo tasks checked")).TextColor(th.text2)
	}
}
