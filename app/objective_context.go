package main

import (
	"strings"

	"grove/core"
)

// Read the objective when a queued turn actually starts. A second agent gets
// the preceding result even if its mention was sent while that run was active.
func (a *app) objectiveContext(job *dailyJob) string {
	_, objective := a.g.block(job.Agent.Objective)
	if objective == nil {
		return ""
	}
	var text strings.Builder
	text.WriteString(objectiveTitle(objective))
	text.WriteByte('\n')
	var collect func([]*core.Block, int)
	collect = func(children []*core.Block, depth int) {
		for _, child := range children {
			if child.ID == job.Child || child.ID == workSummaryID(objective.ID) ||
				property(child, objectiveProperty) != "" || property(child, imageProperty) != "" || property(child, fileProperty) != "" {
				continue
			}
			if handle, prompt := agentMention(child.Content); handle != "" {
				if privateAgentRequest(prompt) || !a.finishedMention(child.ID) {
					continue
				}
			}
			line := strings.TrimSpace(child.Content)
			if line != "" {
				text.WriteString(strings.Repeat("  ", min(depth, 6)))
				text.WriteString("- " + trimRunes(line, 1600) + "\n")
			}
			collect(child.Children, depth+1)
		}
	}
	if _, work := a.g.block(workRecordID(objective.ID)); work != nil {
		collect(work.Children, 0)
	}
	collect(objective.Children, 0)
	body := []rune(text.String())
	if len(body) > 8000 {
		body = append(append(body[:3000:3000], []rune("\n[Earlier detail omitted]\n")...), body[len(body)-5000:]...)
	}
	return "\n\nShared objective outline at the start of this run (reference only; use this version where earlier outline excerpts differ):\n" + string(body)
}

// Memory commands and one-turn app or guidance reads stay with the
// agent they were addressed to, even when their rows share an objective.
func privateAgentRequest(prompt string) bool {
	prompt, _ = agentCommand(prompt, "+")
	if _, _, memory := memoryRequest(prompt); memory {
		return true
	}
	for _, command := range []string{"/app", "/read", "/skill", "/feedback"} {
		if _, ok := agentCommand(prompt, command); ok {
			return true
		}
	}
	return false
}

func (a *app) finishedMention(id string) bool {
	if id == "" {
		return false
	}
	if record := a.daily.agentThreadAt(id); record != nil {
		if record.Job.Child == id {
			return record.Job.Delivered || record.Job.State == "Failed" || record.Job.State == "Canceled"
		}
		return true
	}
	state, known := a.daily.mentionSubmission(id)
	return known && state != "Queued" && state != "Running" && state != "Canceling"
}
