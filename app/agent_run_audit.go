package main

import (
	"slices"
)

func (a *app) flagExternalAgentNote(name string) {
	s := a.daily
	if s == nil || s.runSession == nil || name == "" {
		return
	}
	j := s.Records[s.active].Job
	if j.Access == nil || j.Access.level() == agentNotesOnly || slices.Contains(j.ExternalNotes, name) {
		return
	}
	j.ExternalNotes = append(j.ExternalNotes, name)
	if err := s.persist(); err != nil {
		a.notice = err.Error()
	}
	a.version++
}
