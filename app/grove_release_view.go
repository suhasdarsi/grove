package main

import (
	"context"
	"strings"
	"time"
)

type groveReleasePrompt struct {
	job       *dailyJob
	plan      *groveReleasePlan
	line      string
	version   string
	confirmed bool
}

func (a *app) requestGroveRelease(j *dailyJob) {
	if a.groveBusy() || a.daily.active != "" || a.daily.planning != nil {
		a.notice = "Wait for the current agent run before publishing."
		return
	}
	_, b := a.g.block(j.Child)
	if b == nil || strings.TrimSpace(b.Content) != j.Agent.Mention {
		a.notice = "The request changed. Send it again."
		return
	}
	tools, folder, graph, daily := a.sourceTools(), a.prefs.GroveSource, a.dir, a.groveDailyDir()
	if folder == "" || folder != j.Agent.Project {
		a.notice = "Grove’s code folder changed. Send the request again."
		return
	}
	a.setGroveReleaseLine(j, "Checking the changes…", "")
	a.groveReleaseJob, a.groveReleaseVer = j, ""
	a.runGroveOperation(5*time.Minute, func(ctx context.Context) groveResult {
		folder, err := groveCheckout(folder, graph, daily)
		if err != nil {
			return groveResult{err: err}
		}
		plan, err := tools.planRelease(ctx, folder)
		return groveResult{release: plan, err: err}
	}, func(result groveResult) {
		a.groveReleaseJob = nil
		if result.err != nil {
			a.setGroveReleaseFailure(j, result.err, a.explainGroveBlock(j, folder, result.err))
			return
		}
		a.showGroveRelease(j, result.release)
	})
}

func (a *app) setGroveReleaseLine(j *dailyJob, line, url string) {
	j.Grove.ReleaseLine, j.Grove.ReleaseURL = line, url
	if err := a.daily.persist(); err != nil {
		a.notice = "Couldn’t save Grove’s release status."
	}
	a.version++
}

func (a *app) setGroveReleaseFailure(j *dailyJob, err error, line string) {
	failure := *groveErrorDetails(err)
	if line != "" {
		failure.Message = line
	}
	j.Grove.ReleaseFailure = &failure
	line = failure.Message
	if failure.Kind != groveReleaseLeft && failure.Kind != grovePushUnknown {
		line += " Nothing was sent."
	}
	a.setGroveReleaseLine(j, line, "")
}

func (a *app) showGroveRelease(j *dailyJob, plan *groveReleasePlan) {
	blockByCommit := map[string]string{}
	for job := range a.daily.groveJobs() {
		if job.Agent.Project == plan.Source && job.Grove.Commit != "" {
			if _, block := a.g.block(job.Child); block != nil {
				blockByCommit[job.Grove.Commit] = job.Child
				if job.Grove.Revert != "" {
					blockByCommit[job.Grove.Revert] = job.Child
				}
			}
		}
	}
	var subjects []string
	for i := range plan.Changes {
		change := &plan.Changes[i]
		change.Block = blockByCommit[change.ID]
		subjects = append(subjects, change.Subject)
	}
	line := strings.Join(subjects, "; ")
	if line == "" {
		line = plan.Suggestion
	}
	if plan.Commit != "" {
		line = plan.Line
	}
	j.Grove.ReleaseFailure, j.Grove.ReleaseStage, j.Grove.BlockedBy = nil, "", ""
	if j.Grove.Publish {
		a.setGroveReleaseLine(j, "", "")
		a.groveJobState(j, groveReleaseReady, "")
	} else {
		a.setGroveReleaseLine(j, "", "")
	}
	a.groveRelease = &groveReleasePrompt{job: j, plan: plan, line: trimRunes(line, 240), version: plan.Version}
}

func (a *app) closeGroveRelease() {
	prompt := a.groveRelease
	a.groveRelease = nil
	if prompt.job.Grove.Publish {
		a.groveJobState(prompt.job, "Canceled", "")
	}
}

func (a *app) startGroveRelease(prompt *groveReleasePrompt) {
	a.groveRelease = nil
	plan := *prompt.plan
	if plan.Commit == "" && plan.hasVersion(prompt.version) {
		plan.Version = prompt.version
	}
	plan.Line = strings.Join(strings.Fields(prompt.line), " ")
	if prompt.plan.Commit != "" { // the checksummed version commit already contains this line
		plan.Line = prompt.plan.Line
	}
	j := prompt.job
	if j.Grove.Publish {
		a.groveJobState(j, grovePublishing, "")
	} else {
		a.setGroveReleaseLine(j, "Publishing Grove "+plan.Version+"…", "")
	}
	tools := a.sourceTools()
	a.groveReleaseJob, a.groveReleaseVer = j, plan.Version
	progress := make(chan groveReleaseStage, 4)
	a.runGroveOperation(45*time.Minute, func(ctx context.Context) groveResult {
		url, line, err := tools.publishRelease(ctx, &plan, func(stage groveReleaseStage) { progress <- stage })
		return groveResult{url: url, line: line, err: err}
	}, func(result groveResult) {
		a.groveReleaseJob, a.groveReleaseVer = nil, ""
		if result.err != nil {
			a.setGroveReleaseFailure(j, result.err, "")
			if j.Grove.Publish {
				a.groveJobState(j, "Failed", j.Grove.ReleaseLine)
			}
			return
		}
		j.Grove.ReleaseStage, j.Grove.ReleaseFailure, j.Grove.ReleaseVersion = "", nil, plan.Version
		included := map[string]bool{}
		for _, change := range plan.Changes {
			included[change.ID] = true
		}
		for job := range a.daily.groveJobs() {
			if job.Agent.Project == plan.Source && included[job.Grove.Commit] {
				job.Grove.ReleaseLine, job.Grove.ReleaseURL, job.Grove.ReleaseVersion = "Published in Grove "+plan.Version, result.url, plan.Version
			}
		}
		a.setGroveReleaseLine(j, result.line, result.url)
		if j.Grove.Publish {
			a.groveJobState(j, "Ready", "")
		}
	})
	a.groveOperation.progress = progress
	a.groveOperation.onProgress = func(stage groveReleaseStage) {
		j.Grove.ReleaseStage = stage
		line := stage.line(plan.Version)
		a.setGroveReleaseLine(j, line, "")
		if j.Grove.Publish {
			a.groveJobState(j, grovePublishing, line)
		}
	}
}
