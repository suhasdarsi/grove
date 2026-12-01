package main

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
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
		a.notice = "Wait for the current agent run before preparing a Grove release."
		return
	}
	_, b := a.g.block(j.Child)
	if b == nil || strings.TrimSpace(b.Content) != j.Agent.Mention {
		a.notice = "The Grove request changed. Send a new release mention."
		return
	}
	tools, folder, graph, daily := a.sourceTools(), a.prefs.GroveSource, a.dir, a.groveDailyDir()
	if folder == "" || folder != j.Agent.Project {
		a.notice = "Grove’s source changed. Send a new @grove release request."
		return
	}
	a.setGroveReleaseLine(j, "Preparing Grove release…", "")
	a.runGroveOperation(5*time.Minute, func(ctx context.Context) groveResult {
		folder, err := groveCheckout(folder, graph, daily)
		if err != nil {
			return groveResult{err: err}
		}
		plan, err := tools.planRelease(ctx, folder)
		return groveResult{release: plan, err: err}
	}, func(result groveResult) {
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
	progress := make(chan groveReleaseStage, 4)
	a.runGroveOperation(45*time.Minute, func(ctx context.Context) groveResult {
		url, line, err := tools.publishRelease(ctx, &plan, func(stage groveReleaseStage) { progress <- stage })
		return groveResult{url: url, line: line, err: err}
	}, func(result groveResult) {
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

func (a *app) groveReleaseView(c *ui.Context) {
	prompt := a.groveRelease
	if prompt == nil {
		return
	}
	if prompt.confirmed {
		a.startGroveRelease(prompt)
		c.Invalidate()
		return
	}
	w, h := c.Size()
	width := min(w-32, 470)
	ui.Overlay(c, func() {
		overlay := ui.Box(c.Key("grove release scrim")).Absolute().Size(w, h).Background(ui.Hex("#000000").Alpha(0.30))
		if overlay.Clicked() {
			a.closeGroveRelease()
			c.Invalidate()
		}
		ui.Column(c.Key("grove release")).Absolute().Left((w-width)/2).Top(max(18, h*0.19)).
			Width(width).Padding(20).Gap(12).Background(a.th.raised).Radius(12).
			Border(0.5, a.th.border).Label("Publish Grove").Children(func() {
			tsH3.on(ui.Text(c, "Publish Grove "+prompt.version)).TextColor(a.th.text)
			tsUI.on(ui.Text(c, "Publish the local commits ahead of origin/main to GitHub.")).TextColor(a.th.text2)
			if prompt.plan.Commit != "" {
				tsUI.on(ui.Text(c, prompt.line)).TextColor(a.th.text)
			} else {
				tsUI.on(ui.TextInputBase(c.Key("grove changelog"), &prompt.line)).Label("Changelog entry").
					TextColor(a.th.text).Height(32).PaddingX(8).Radius(6).Border(1, a.th.border)
			}
			ui.Scroll(c.Key("outgoing Grove changes")).MaxHeight(max(60, h*0.38)).Children(func() {
				ui.Column(c).Gap(4).Children(func() {
					for _, change := range prompt.plan.Changes {
						date := change.Date
						if parsed, err := time.Parse(time.RFC3339, date); err == nil {
							date = parsed.Local().Format("Jan 2, 2006")
						}
						text := change.Subject + " · " + date
						if change.Block == "" {
							tsCaption.on(ui.Text(c.Key(change.ID), "Made outside Grove · "+text)).TextColor(a.th.text2)
						} else {
							row := tsCaption.on(ui.Text(c.Key(change.ID), text)).TextColor(a.th.link).Cursor(ui.CursorPointer)
							if row.Clicked() {
								a.queueDaily(c, func() { a.focusDaily(change.Block) })
							}
						}
					}
				})
			})
			ui.Row(c).Gap(8).Children(func() {
				ui.Box(c).Grow(1)
				if prompt.plan.Commit == "" && prompt.plan.MinorVersion != "" {
					other := pick(prompt.version == prompt.plan.PatchVersion, prompt.plan.MinorVersion, prompt.plan.PatchVersion)
					if a.button(c, "grove release version", "Use "+other+" instead", false).Clicked() {
						prompt.version = other
						c.Invalidate()
					}
				}
				if a.button(c, "cancel grove release", "Cancel", false).Clicked() {
					a.closeGroveRelease()
					c.Invalidate()
				}
				if line := strings.TrimSpace(prompt.line); line != "" && runeLen(line) <= 240 {
					if a.button(c, "confirm grove release", "Publish new version", true).Clicked() {
						prompt.confirmed = true
						c.Invalidate()
					}
				}
			})
		})
	})
}

func (a *app) groveReleaseLine(c *ui.Context, j *dailyJob) {
	if j.Grove.ReleaseLine == "" {
		return
	}
	line := tsCaption.on(ui.Text(c.Key("grove release result"), j.Grove.ReleaseLine)).TextColor(a.th.text2)
	if j.Grove.ReleaseURL != "" && a.openDailyURL != nil {
		line.TextColor(a.th.link).Cursor(ui.CursorPointer).Tooltip(j.Grove.ReleaseURL)
		if line.Clicked() {
			a.openDailyURL(j.Grove.ReleaseURL)
		}
	}
}
