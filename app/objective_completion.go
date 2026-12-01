package main

import (
	"regexp"
	"strings"
)

var completionDirective = regexp.MustCompile("(?i)(?:^|[.!?] +)mark (?:this|the objective) done if `([^`\\r\\n]{1,300})` passes[.!]?$")

func objectiveCompletionCheck(prompt string) string {
	m := completionDirective.FindStringSubmatch(strings.TrimSpace(prompt))
	if len(m) != 2 {
		return ""
	}
	return strings.TrimSpace(m[1])
}

func matchesObjectiveCheck(run *agentRun, item codexItem) bool {
	if run.CompletionCheck == "" || run.Project == "" || item.Type != "commandExecution" ||
		item.Cwd != run.Project || len(item.CommandActions) > 1 {
		return false
	}
	if strings.TrimSpace(item.Command) == run.CompletionCheck {
		return true
	}
	return len(item.CommandActions) == 1 && strings.TrimSpace(item.CommandActions[0].Command) == run.CompletionCheck
}

func (a *app) finishDelegatedObjective(job *dailyJob, result codexResult) {
	if job.Agent == nil || job.Agent.CompletionCheck == "" || !job.Delivered || job.State != "Ready" {
		return
	}
	if !result.CompletionVerified {
		a.notice = "The authorized check was not verified. The objective stays open."
		return
	}
	p, b := a.g.block(job.Agent.Objective)
	if b == nil {
		return
	}
	a.flushEditing()
	if err := a.completeObjective(p, b); err != nil {
		a.notice = err.Error()
	}
}
