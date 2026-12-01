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
			a.setGroveReleaseLine(j, result.err.Error(), "")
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

func (a *app) showGroveRelease(j *dailyJob, plan *groveReleasePlan) {
	line := plan.Suggestion
	if !j.Grove.Publish && j.Grove.Request != "" {
		line = j.Grove.Request
	}
	if plan.Commit != "" {
		line = plan.Line
	}
	if j.Grove.Publish {
		a.groveJobState(j, groveReleaseReady, "")
	} else {
		a.setGroveReleaseLine(j, "", "")
	}
	a.groveRelease = &groveReleasePrompt{job: j, plan: plan, line: trimRunes(line, 240)}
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
	a.runGroveOperation(45*time.Minute, func(ctx context.Context) groveResult {
		url, line, err := tools.publishRelease(ctx, &plan)
		return groveResult{url: url, line: line, err: err}
	}, func(result groveResult) {
		if result.err != nil {
			if j.Grove.Publish {
				a.groveJobState(j, "Failed", result.err.Error())
			} else {
				a.setGroveReleaseLine(j, result.err.Error(), "")
			}
			return
		}
		a.setGroveReleaseLine(j, result.line, result.url)
		if j.Grove.Publish {
			a.groveJobState(j, "Ready", "")
		}
	})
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
			tsH3.on(ui.Text(c, "Publish Grove "+prompt.plan.Version)).TextColor(a.th.text)
			tsUI.on(ui.Text(c, "Publish the local commits ahead of origin/main to GitHub.")).TextColor(a.th.text2)
			if prompt.plan.Commit != "" {
				tsUI.on(ui.Text(c, prompt.line)).TextColor(a.th.text)
			} else {
				tsUI.on(ui.TextInputBase(c.Key("grove changelog"), &prompt.line)).Label("Changelog entry").
					TextColor(a.th.text).Height(32).PaddingX(8).Radius(6).Border(1, a.th.border)
			}
			ui.Row(c).Gap(8).Children(func() {
				ui.Box(c).Grow(1)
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
