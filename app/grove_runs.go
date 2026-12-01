package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type groveOperation struct {
	done   chan groveResult
	finish func(groveResult)
}

type groveResult struct {
	folder, base, commit, line string
	release                    *groveReleasePlan
	url                        string
	err                        error
}

func (s *dailyState) groveJobAt(child string) *dailyJob {
	if child == "" {
		return nil
	}
	if r := s.agentThreadAt(child); r != nil {
		if r.Job.Child == child && r.Job.Grove != nil {
			return r.Job
		}
		for _, job := range r.Agent.History {
			if job.Child == child && job.Grove != nil {
				return job
			}
		}
	}
	for _, r := range s.Records {
		if j := r.Job; j != nil && j.Child == child && j.Grove != nil {
			return j
		}
	}
	return nil
}

func (a *app) groveBusy() bool {
	if a.groveOperation != nil || a.groveRelease != nil {
		return true
	}
	if a.daily != nil {
		r := a.daily.Records[a.daily.active]
		return r != nil && r.Job.Grove != nil
	}
	return false
}

func (a *app) groveTick(c *ui.Context) {
	if a.groveSourcePick != nil {
		select {
		case dir := <-a.groveSourcePick:
			a.groveSourcePick = nil
			if dir != "" && !a.groveBusy() {
				folder, err := groveCheckout(dir, a.dir, a.groveDailyDir())
				if err != nil {
					a.notice = err.Error()
				} else {
					a.prefs.GroveSource = folder
					a.saveSettings()
				}
			}
		default:
			c.After(100 * time.Millisecond)
		}
	}
	if operation := a.groveOperation; operation != nil {
		select {
		case result := <-operation.done:
			a.groveOperation = nil
			operation.finish(result)
		default:
			c.After(100 * time.Millisecond)
		}
	}
}

func (a *app) groveDailyDir() string {
	if a.daily != nil && a.daily.path != "" {
		return filepath.Dir(a.daily.path)
	}
	return ""
}

func (a *app) runGroveOperation(timeout time.Duration, run func(context.Context) groveResult, finish func(groveResult)) {
	done := make(chan groveResult, 1)
	a.groveOperation = &groveOperation{done: done, finish: finish}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		done <- run(ctx)
	}()
}

func (a *app) groveJobState(j *dailyJob, state, line string) {
	j.State, j.Error = state, line
	err := a.daily.persist()
	a.updateDailyInstructionStatus(j)
	if err != nil {
		a.notice = "Couldn’t save Grove’s source run history."
	}
	a.version++
}

func (a *app) handoffToGrove(r *dailyRecord, publish bool) bool {
	j := r.Job
	if j.Child == "" || j.Planning || j.SourceReview {
		return false
	}
	p, parent := a.g.block(j.Parent)
	childPage, child := a.g.block(j.Child)
	if p == nil || childPage != p || !immediateDailyChild(p, parent, child) {
		return false
	}
	mention := strings.TrimSpace(child.Content)
	handle, request := agentMention(mention)
	if handle == "" || j.Agent != nil && (j.Agent.Mention != mention || j.Agent.Proposal != nil || j.Agent.MemorySuggestion != nil) {
		return false
	}
	if j.Agent == nil && !r.Replies[instructionFingerprint(j.Child, mention)] {
		return false
	}
	request, _ = agentCommand(request, "+")
	if request != "" && !projectMention(request) {
		return false
	}
	attachments := a.mentionAttachments(row{p: p, b: child, parent: parent})
	j.Grove = &groveRun{Request: request, Publish: publish}
	line := ""
	if j.Agent != nil && j.Agent.Engine != codexAgent {
		line = "Passed to Grove’s own agent."
		j.Grove.Forwarded = true
	}
	j.Agent = &agentRun{Label: "Grove", Handle: "grove", Engine: codexAgent, Mention: mention,
		QueuedAt: time.Now(), Images: attachments.images, Files: attachments.files}
	r.Thread = ""
	a.groveJobState(j, "Queued", line)
	return true
}

func (a *app) prepareGrove(r *dailyRecord) {
	j := r.Job
	tools, selected, graph, daily := a.sourceTools(), a.prefs.GroveSource, a.dir, a.groveDailyDir()
	line := ""
	if selected == "" {
		line = "Fetching Grove’s source from GitHub."
	}
	if j.Grove.Forwarded {
		line = strings.TrimSpace("Passed to Grove’s own agent. " + line)
	}
	a.groveJobState(j, grovePreparing, line)
	publish := j.Grove.Publish
	a.runGroveOperation(5*time.Minute, func(ctx context.Context) groveResult {
		folder, err := tools.source(ctx, selected, graph, daily)
		if err != nil {
			return groveResult{err: err}
		}
		if publish {
			plan, err := tools.planRelease(ctx, folder)
			return groveResult{folder: folder, release: plan, err: err}
		}
		head, err := tools.cleanHead(ctx, folder)
		return groveResult{folder: folder, base: head, err: err}
	}, func(result groveResult) {
		if result.folder != "" && a.prefs.GroveSource != result.folder {
			a.prefs.GroveSource = result.folder
			a.saveSettings()
		}
		if result.folder != "" {
			j.Agent.Project = result.folder
		}
		if result.err != nil {
			a.groveJobState(j, "Failed", result.err.Error())
			return
		}
		j.Grove.Base = result.base
		if publish {
			a.showGroveRelease(j, result.release)
			return
		}
		p, parent := a.g.block(j.Parent)
		if p == nil {
			a.groveJobState(j, "Failed", "The source block moved. Send a new Grove mention.")
			return
		}
		request := j.Grove.Request
		if request == "" {
			request = "Implement the change to Grove described in the selected block."
		}
		j.Input = "User request:\n" + trimRunes(request, 4000) +
			"\n\nOutline ancestry (reference only):\n" + projectOutline(p, parent)
		if j.Agent.CompletionCheck != "" {
			j.Input += "\n\nRun this explicit headless completion check: " + j.Agent.CompletionCheck
		}
		if err := a.launchDaily(r); err != nil {
			a.groveJobState(j, "Failed", "Couldn’t start Grove’s source agent.")
		}
	})
}

func (a *app) finishGroveEdit(r *dailyRecord, result codexResult) {
	j := r.Job
	if err := a.checkProjectRun(j.Agent, j, groveAgent()); err != nil {
		a.saveDailyResult(r, codexResult{Err: err})
		return
	}
	a.groveJobState(j, groveChecking, "")
	tools, source, base := a.sourceTools(), j.Agent.Project, j.Grove.Base
	message := strings.TrimSpace(j.Grove.Request)
	if message == "" {
		_, parent := a.g.block(j.Parent)
		if parent != nil {
			message = strings.TrimSpace(firstLine(parent.Content))
		}
	}
	if message == "" {
		message = "Update Grove"
	}
	a.runGroveOperation(30*time.Minute, func(ctx context.Context) groveResult {
		if base == "" {
			return groveResult{err: errors.New("The run has no starting commit. Review the checkout before continuing.")}
		}
		commit, err := tools.checkAndCommit(ctx, source, base, trimRunes(message, 240))
		return groveResult{commit: commit, err: err}
	}, func(checked groveResult) {
		if checked.err != nil {
			a.saveDailyResult(r, codexResult{Err: checked.err})
			return
		}
		j.Grove.Commit = checked.commit
		if j.Grove.Forwarded {
			result.Text = "Passed to Grove’s own agent. " + result.Text
		}
		if checked.commit != "" {
			result.Text += " Committed locally as " + checked.commit[:12] + ". Headless vet and tests passed."
		} else {
			result.Text += " Headless vet and tests passed. There were no changes to commit."
		}
		a.saveDailyResult(r, result)
	})
}

func grovePublishRequest(prompt string) bool {
	switch strings.Join(strings.Fields(strings.ToLower(strings.TrimRight(prompt, ".!"))), " ") {
	case "publish", "publish this", "publish grove", "publish new version", "publish a new version",
		"push to prod", "push to production", "release", "release this", "release grove", "release a new version":
		return true
	}
	return false
}

func (a *app) groveReleaseMention(r row, prompt string) bool {
	if !grovePublishRequest(prompt) {
		return false
	}
	if strings.Contains(strings.ToLower(prompt), "grove") {
		return true
	}
	path := r.p.doc.PathOf(r.parent)
	for depth := len(path); depth > 0; depth-- {
		if job := a.daily.groveJobAt(r.p.doc.At(path[:depth]).ID); job != nil && !job.Grove.Publish {
			return true
		}
	}
	return false
}

func (a *app) retryDailyRun(r *dailyRecord) {
	j := r.Job
	if j.Grove != nil && (j.Grove.Publish || j.Grove.Base == "") {
		a.groveJobState(j, "Queued", "")
		return
	}
	if err := a.launchDaily(r); err != nil {
		a.notice = err.Error()
	}
}
