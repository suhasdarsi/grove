package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

func (a *app) dailyTick(c *ui.Context, poll bool) {
	s := a.daily
	if s == nil {
		return
	}
	a.pollAgentFolder(c)
	if s.action != nil {
		fn := s.action
		s.action = nil
		fn()
	}
	if s.login != nil {
		select {
		case err := <-s.login:
			s.login = nil
			if err != nil {
				a.notice = err.Error()
				s.agentProviders[codexAgent] = agentProviderStatus{Status: "Sign-in did not finish"}
			} else {
				a.notice = "Codex sign-in finished"
				delete(s.agentProviders, codexAgent)
			}
		default:
		}
	}
	for engine, result := range s.providerResults {
		select {
		case status := <-result:
			s.agentProviders[engine] = status
			delete(s.providerResults, engine)
		default:
		}
	}
	a.tickAgentSession()
	if s.finished != nil {
		select {
		case result := <-s.finished:
			a.finishDaily(result)
		default:
		}
	}
	if s.planning != nil {
		select {
		case result := <-s.planning:
			a.finishDailyPlanning(result)
		default:
		}
	}
	if s.finished != nil || s.login != nil || s.planning != nil || len(s.providerResults) != 0 {
		c.After(100 * time.Millisecond)
	}
	day := a.clock().Format(dayLayout)
	a.checkTaskSource(c, day)
	a.refreshDaily(day)
	if poll || s.recover {
		if s.recover {
			s.readLegacyReplyAuthors()
		}
		s.recover = false
		a.recoverDailyReplies()
	}
	if a.groveOperation != nil || a.groveRelease != nil {
		c.After(100 * time.Millisecond)
		return
	}
	if s.active == "" && s.planning == nil && a.launchNextAgent() {
		c.After(100 * time.Millisecond)
	} else if s.active == "" && s.planning == nil {
		if i := a.nextDailySubmissionIndex(); i >= 0 {
			next := s.queue[i]
			s.queue = slices.Delete(s.queue, i, i+1)
			a.startDaily(next.Parent, next.Text, next.Child)
			if s.finished != nil || a.nextDailySubmissionIndex() >= 0 {
				c.After(100 * time.Millisecond)
			}
		}
	}
}

func (a *app) checkAgentStatus(c *ui.Context, engine string) {
	s := a.daily
	if _, known := s.agentProviders[engine]; known || s.providerResults[engine] != nil ||
		engine == codexAgent && s.login != nil {
		return
	}
	result := make(chan agentProviderStatus, 1)
	s.providerResults[engine] = result
	buildCodex, buildClaude := s.buildBridge, s.buildClaude
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		if engine == claudeAgent {
			api, err := buildClaude()
			if err != nil {
				result <- agentProviderStatus{Status: "API key needed"}
				return
			}
			result <- api.models(ctx)
			return
		}
		bridge, err := buildCodex()
		if err != nil {
			result <- agentProviderStatus{Status: "Codex unavailable"}
			return
		}
		result <- bridge.models(ctx)
	}()
	c.After(100 * time.Millisecond)
}

func (a *app) dailySettings(c *ui.Context) {
	s := a.daily
	if s == nil {
		return
	}
	if s.path == "" {
		tsUI.on(ui.Text(c, "Daily action storage is unavailable")).TextColor(a.th.canceledText)
		return
	}
	a.checkAgentStatus(c, codexAgent)
	a.checkAgentStatus(c, claudeAgent)
	codex := s.agentProviders[codexAgent]
	status := pick(codex.Status != "", codex.Status, "Checking sign-in…")
	if s.login != nil {
		status = "Signing in…"
	}
	ui.Row(c.Key("agent status")).Height(30).Gap(12).AlignItems(ui.Center).Children(func() {
		tsUI.w(500).on(ui.Text(c, "Codex")).TextColor(a.th.text)
		tsUI.on(ui.Text(c, status)).TextColor(a.th.text2)
	})
	ui.Row(c.Key("agent sign in")).Gap(6).Children(func() {
		if a.settingsPrimary(c, "daily sign in", pick(codex.Ready, "Sign in again…", "Sign in to Codex…"), s.login == nil && s.providerResults[codexAgent] == nil).Clicked() {
			bridge, err := s.buildBridge()
			if err != nil {
				a.notice = err.Error()
				return
			}
			s.login = make(chan error, 1)
			ch := s.login
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
				defer cancel()
				ch <- bridge.signIn(ctx)
			}()
			c.Invalidate()
		}
	})
	claude := s.agentProviders[claudeAgent]
	ui.Row(c.Key("claude status")).Height(30).Gap(12).AlignItems(ui.Center).Children(func() {
		tsUI.w(500).on(ui.Text(c, "Claude API")).TextColor(a.th.text)
		tsUI.on(ui.Text(c, pick(claude.Status != "", claude.Status, "Checking API key…"))).TextColor(a.th.text2)
	})
	tsCaption.on(ui.Text(c, "Set a workspace-scoped Claude Console API key as GROVE_ANTHROPIC_API_KEY in the environment that launches Grove. Restart Grove to use a new key. Claude API usage is billed by Anthropic.")).TextColor(a.th.text2)
	if a.settingsSegment(c.Key("refresh providers"), "Refresh model lists", false, 0).Clicked() {
		for _, engine := range []string{codexAgent, claudeAgent} {
			delete(s.agentProviders, engine)
			a.checkAgentStatus(c, engine)
		}
		c.Invalidate()
	}
	if a.settingsSegment(c, "Open agent note", false, 0).Clicked() {
		a.settingsOpen = false
		a.openAgentNote(a.daily.builtInAgent(), false)
		c.Invalidate()
	}
	if a.settingsSegment(c, "Manage named agents", false, 0).Clicked() {
		a.settingsOpen = false
		a.navigate(place{agents: true})
		c.Invalidate()
	}
}

func (a *app) queueDaily(c *ui.Context, fn func()) {
	a.daily.action = fn
	c.Invalidate()
}

func (s *dailyState) checkpoint(id string) string {
	return filepath.Join(filepath.Dir(s.path), "turns", id+".json")
}

func (a *app) startDaily(id, text, childID string) {
	s := a.daily
	if s.path == "" || s.active != "" || s.planning != nil || childID == "" {
		return
	}
	p, b := a.g.block(id)
	if b == nil {
		a.notice = "The queued task was removed before @agent could start."
		return
	}
	if err := a.open(p); err != nil {
		a.notice = "Could not open the source task."
		return
	}
	p, b = a.g.block(id)
	if b == nil || !taskOpen(b) {
		a.notice = "The task is no longer open. Reopen it before running @agent."
		return
	}
	childPage, child := a.g.block(childID)
	if childPage != p || !immediateDailyChild(p, b, child) || strings.TrimSpace(child.Content) != text {
		a.notice = "The queued @agent instruction changed. Submit it again."
		return
	}
	prompt, ok := agentInstruction(text)
	if !ok {
		return
	}
	r := s.record(id)
	if unfinishedGrove(r.Job) {
		a.notice = a.explainGroveBlock(&dailyJob{Grove: &groveRun{}}, r.Job.Agent.Project, errGroveDirty)
		return
	}
	if r.Job != nil && (r.Job.State == "Failed" || r.Job.State == agentWaiting || r.Job.Text != "" && !r.Job.Delivered) {
		a.notice = "Resolve the earlier Codex result first."
		return
	}
	replyHash := instructionFingerprint(childID, text)
	if r.Replies[replyHash] {
		return
	}
	if err := a.dailySave(p); err != nil {
		a.notice = "Could not save the source task before starting Codex."
		return
	}
	context, prompt, err := a.agentContext(a.daily.builtInAgent(), prompt)
	if err != nil {
		a.notice = err.Error()
		return
	}
	task := taskContext(b)
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(task)))
	if a.isAssignedAgentItem(b) || isSupertagQuerySource(b.Content) {
		task = "" // Agent items are supplied only through approved agent context.
	} else {
		task = taskContextExcept(b, func(child *core.Block) bool {
			_, remembered := s.MemoryReceipts[child.ID]
			return remembered || a.isAssignedAgentItem(child) || isSupertagQuerySource(child.Content)
		})
	}
	instruction := "User instruction: " + trimRunes(prompt, 4000)
	if prompt == "" {
		instruction = "User instruction: prepare the task's next step from the context."
		for _, t := range s.suggestions() {
			if t.ID == id && t.Planned {
				instruction += "\nPreviously proposed draft scope: " + t.Plan
				break
			}
		}
	}
	access := a.daily.builtInAgent().Access
	j := &dailyJob{
		Access: &access,
		ID:     newUUID(), Parent: id, Child: childID, Input: instruction + "\n\nTask context:\n" + task,
		ReviewRequired: actionNeedsReview(prompt) || actionNeedsReview(taskTitle(b)),
	}
	if context.Instructions || context.Memory != 0 || context.Skill != "" || context.ReadQuery != "" {
		j.Input += "\n\nDefault agent guidance:\n" + context.Text
		j.TaskAgent = &agentRun{ContextVersion: context.Version, InstructionsUsed: context.Instructions,
			MemoryCount: context.Memory, Skill: context.Skill, ReadQuery: context.ReadQuery}
	}
	oldJob, oldStarted := r.Job, r.Started
	oldThread := r.Thread
	if oldJob != nil && oldJob.Grove != nil {
		r.Thread = "" // never restore a source thread as a drafting thread
		if s.GroveHistory == nil {
			s.GroveHistory = map[string]*dailyJob{}
		}
		s.GroveHistory[oldJob.Child] = oldJob
	}
	priorLen := len(r.PriorJobs)
	if oldJob != nil && oldJob.Access != nil && oldJob.Grove == nil {
		r.PriorJobs = append(r.PriorJobs, oldJob)
	}
	r.Job, r.Started = j, hash
	if r.Replies == nil {
		r.Replies = map[string]bool{}
	}
	if r.Submitted == nil {
		r.Submitted = map[string]bool{}
	}
	wasSubmitted := r.Submitted[childID]
	r.Replies[replyHash], r.Submitted[childID] = true, true
	if err := a.launchDaily(r); err != nil {
		delete(r.Replies, replyHash)
		if !wasSubmitted {
			delete(r.Submitted, childID)
		}
		if oldJob != nil && oldJob.Grove != nil {
			delete(s.GroveHistory, oldJob.Child)
		}
		r.Job, r.Started, r.Thread = oldJob, oldStarted, oldThread
		r.PriorJobs = r.PriorJobs[:priorLen]
		a.notice = err.Error()
	}
}

func taskAgentContext(j *dailyJob) string {
	if j.TaskAgent != nil {
		return j.TaskAgent.ContextVersion
	}
	return ""
}

func (a *app) launchDaily(r *dailyRecord) error {
	s := a.daily
	if s.active != "" || s.planning != nil || a.groveOperation != nil || a.groveRelease != nil || r.Job == nil || r.Job.Text != "" {
		return errors.New("There is already an agent run or a saved result")
	}
	j := r.Job
	if j.Grove != nil && (j.Grove.Publish || j.Agent.Project == "" || j.Grove.Base == "") {
		return errors.New("Prepare Grove’s source before starting this run.")
	}
	if _, task := a.jobBoardTask(j); task != nil {
		if reason := a.boardTaskGate(task); reason != "" {
			return errors.New(reason)
		}
	}
	if err := a.checkAgentRunAccess(r); err != nil {
		return err
	}
	if err := a.checkDailyAgentContext(r); err != nil {
		j.State, j.Error = "Failed", err.Error()
		a.updateDailyInstructionStatus(j)
		a.version++
		return s.persist()
	}
	j.State, j.Error = "Running", ""
	j.StartedAt = time.Now()
	if j.Agent != nil && j.ObjectiveContext == "" {
		j.ObjectiveContext = a.objectiveContext(j)
	}
	if err := s.persist(); err != nil {
		j.State, j.Error = "Failed", err.Error()
		return err
	}
	a.version++
	provider, err := s.jobProvider(r, j)
	if err != nil {
		j.State, j.Error = "Failed", err.Error()
		a.updateDailyInstructionStatus(j)
		return s.persist()
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.active, s.cancel, s.finished = r.key(), cancel, make(chan codexResult, 1)
	if interactive, ok := provider.(interactiveAgentProvider); ok && j.Access != nil && j.Grove == nil {
		s.runSession = newAgentSession()
		interactive.setAgentSession(s.runSession)
		if j.Access.level() == agentThisMac {
			if s.fullAccessShown == nil {
				s.fullAccessShown = make(map[string]string)
			}
			id := authorOfReply(r, j).ProfileID
			if s.fullAccessShown[id] == "" {
				s.fullAccessShown[id] = j.ID
			}
		}
	}
	checkpointID := j.ID
	if j.FollowUpID != "" {
		checkpointID = j.FollowUpID
	}
	if j.Grove != nil {
		checkpointID = groveCheckpointID(j)
	}
	ch, job, thread, checkpoint := s.finished, *j, r.Thread, s.checkpoint(checkpointID)
	job.Input += job.ObjectiveContext
	if job.FollowUp != "" {
		job.Input = job.FollowUp
	}
	a.updateDailyInstructionStatus(j)
	if r.Agent != nil && (r.Agent.ProviderScope != j.Agent.providerScope() ||
		r.Agent.ProviderContext != j.Agent.ContextVersion ||
		pick(r.Agent.ProviderEngine == "", codexAgent, r.Agent.ProviderEngine) != j.Agent.Engine) {
		thread = ""
	}
	if r.Agent == nil {
		if j.Grove != nil {
			thread = j.Grove.Thread
		} else if r.TaskAgentContext != taskAgentContext(j) {
			thread = ""
		}
	}
	if job.FollowUp != "" && j.State == "Running" {
		thread = r.Thread
	}
	go func() { ch <- provider.run(ctx, job, thread, checkpoint) }()
	return nil
}

func (a *app) finishDaily(result codexResult) {
	a.tickAgentSession()
	s := a.daily
	r := s.Records[s.active]
	if s.runSession != nil && r.Job.Access.level() != agentNotesOnly {
		a.applyScan(a.scan(), a.now)
	}
	s.cancel()
	s.active, s.cancel, s.finished, s.runSession = "", nil, nil, nil
	j := r.Job
	finishState := "interrupted"
	if j.State == "Canceling" {
		finishState = "canceled"
	}
	for i := range j.Activity {
		if j.Activity[i].Ended.IsZero() {
			j.Activity[i].Ended = time.Now()
			j.Activity[i].State = finishState
		}
	}
	for i := range j.Commands {
		if j.Commands[i].State == "inProgress" {
			j.Commands[i].State = finishState
		}
	}
	if j.State == "Canceling" {
		result.Err = errors.New("The run was canceled")
	}
	if result.Err == nil && j.Grove == nil && result.State == "Ready" &&
		(result.Text == groveChangeMarker || result.Text == grovePublishMarker) {
		if a.handoffToGrove(r, result.Text == grovePublishMarker) {
			return
		}
		result = codexResult{Err: errors.New("Couldn’t pass the request to Grove. Send it again from its block.")}
	}
	if result.Err == nil && result.State == "Ready" && j.Grove != nil && !j.Grove.Publish {
		if result.Text != groveChangeMarker && result.Text != grovePublishMarker {
			a.finishGroveEdit(r, result)
			return
		}
		result = codexResult{Err: errors.New("Grove’s source agent returned an incomplete result. Retry the run.")}
	}
	a.saveDailyResult(r, result)
}

func (a *app) saveDailyResult(r *dailyRecord, result codexResult) {
	s, j := a.daily, r.Job
	if result.Thread != "" {
		switch {
		case r.Agent != nil:
			r.Thread = result.Thread
			r.Agent.ProviderScope, r.Agent.ProviderEngine, r.Agent.ProviderContext = j.Agent.providerScope(), j.Agent.Engine, j.Agent.ContextVersion
		case j.Grove != nil:
			j.Grove.Thread = result.Thread
		default:
			r.Thread, r.TaskAgentContext = result.Thread, taskAgentContext(j)
		}
	}
	if result.Err != nil {
		if j.Question != nil && j.State != "Canceling" && !result.Terminal {
			j.State, j.Error = agentWaiting, ""
		} else if j.State == "Canceling" {
			j.State, j.Error, j.Question = "Canceled", "", nil
		} else {
			j.State, j.Error, j.Question = "Failed", result.Err.Error(), nil
		}
	} else {
		j.State, j.Text, j.Question = result.State, result.Text, nil
		if j.Agent != nil && j.Agent.CompletionCheck != "" && j.State == "Ready" && result.CompletionVerified {
			j.Text += " Verified: `" + j.Agent.CompletionCheck + "` exited 0."
		}
		j.readNoteProposal()
		j.readMemorySuggestion()
		if j.ReviewRequired && j.State == "Ready" && j.Grove == nil {
			// External actions remain reviewable drafts.
			j.State = "Needs your review"
		}
	}
	if err := s.persist(); err != nil {
		a.notice = "Could not save the agent result locally: " + err.Error()
	} else {
		if j.Text != "" {
			a.deliverDaily(r, j)
		}
		a.updateDailyInstructionStatus(j)
		a.finishDelegatedObjective(j, result)
	}
	a.version++
}

func (a *app) recoverDailyReplies() {
	s := a.daily
	if s.path == "" {
		return
	}
	for id, r := range s.Records {
		j := r.Job
		if j == nil {
			continue
		}
		interruptedAgent := (j.State == "Running" || j.State == "Canceling") && s.active != id
		interruptedGrove := (j.State == grovePreparing || j.State == groveChecking || j.State == grovePublishing) && a.groveOperation == nil ||
			j.State == groveReleaseReady && a.groveRelease == nil
		if interruptedAgent || interruptedGrove {
			switch {
			case j.State == "Canceling" && j.Access != nil && j.Grove == nil:
				j.State, j.Error, j.Question = "Canceled", "", nil
			case j.Question != nil:
				j.State, j.Error = agentWaiting, ""
			default:
				j.State, j.Error = "Failed", "Grove closed during the turn. Retry checks its saved status first."
			}
			a.updateDailyInstructionStatus(j)
			if err := s.persist(); err != nil {
				a.notice = err.Error()
			}
			a.version++
		}
		if j.Text != "" && !j.Delivered {
			a.deliverDaily(r, j)
		}
		if r.Agent != nil || j.Grove != nil {
			a.updateDailyInstructionStatus(j)
		}
	}
}

func (a *app) deliverDaily(r *dailyRecord, j *dailyJob) {
	s := a.daily
	// Store the provider result before touching Markdown. A stable Grove
	// block ID makes the insertion idempotent if the process stops here.
	p, b := a.g.block(j.Parent)
	if b == nil {
		message := "Task was deleted. The result is saved locally."
		if j.Agent != nil {
			message = "The source block is missing. The result is saved locally."
		}
		if j.Error != message {
			j.Error = message
			a.version++
			_ = s.persist()
		}
		return
	}
	if p.exists {
		if _, err := os.Stat(filepath.Join(a.dir, filepath.FromSlash(p.rel))); err != nil {
			return
		}
	}
	if p.st == nil {
		if err := a.open(p); err != nil {
			j.Error = "Could not open the task to save the reply."
			return
		}
		checked, current := a.g.block(j.Parent)
		if checked != p || current != b {
			return
		} // let the watcher settle the move
	}
	if data, changed := p.st.changedOnDisk(); changed {
		a.reload(p, data, a.now)
		return
	}
	id := importedID("reply:" + j.ID)
	if replyPage, reply := a.g.block(id); reply == nil {
		parent := b
		if childPage, child := a.g.block(j.Child); childPage == p && child != nil && withinBlock(p, b, child) {
			parent = child
		}
		author := s.rememberReplyAuthor(r, j, id, false)
		prefix := author.prefix(author.Handle)
		if j.Agent != nil && j.Agent.Project != "" {
			core.AppendBlock(p.doc, parent, prefix+strings.Join(strings.Fields(j.Text), " "), [2]string{"id", id})
		} else {
			appendDraft(p, parent, id, prefix, j.Text)
		}
		a.dailyEdit(p)
	} else if j.Grove != nil && j.Grove.Attempt > 0 && replyPage == p {
		if reply == a.editing {
			return
		}
		text := "@grove: " + strings.Join(strings.Fields(j.Text), " ")
		if reply.Content != text {
			if err := core.ApplyOps(p.doc, []core.Op{{Op: "set_content", At: p.doc.PathOf(reply), Content: text}}); err != nil {
				j.Error = "Couldn’t update the saved Grove reply."
				return
			}
			a.dailyEdit(p)
		}
	}
	j.Error = ""
	if j.Agent != nil || j.TaskAgent != nil {
		a.updateDailyInstructionStatus(j)
	}
	if err := a.dailySave(p); err != nil {
		j.Error = pick(j.Agent != nil, "Could not save the reply to the note.", "Could not save the reply to the task.")
		return
	}
	j.Delivered = true
	if err := s.persist(); err != nil {
		a.notice = err.Error()
	}
	a.version++
}

func (s *dailyState) statusIDs() []string {
	var ids []string
	for id, r := range s.Records {
		if r.Job != nil && !r.Job.Acknowledged {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

func (s *dailyState) reviewIDs() []string {
	var ids []string
	for _, id := range s.statusIDs() {
		if s.Records[id].Agent == nil && s.Records[id].Job.State == "Needs your review" {
			ids = append(ids, id)
		}
	}
	return ids
}

func (a *app) focusDaily(id string) {
	if p, b := a.g.block(id); b != nil {
		a.navigate(place{p: p, zoom: p.doc.PathOf(b)})
	}
}

func (a *app) recoverDeletedDaily(r *dailyRecord) {
	j := r.Job
	p := a.g.page(a.g.dayName(a.daily.today))
	if err := a.open(p); err != nil {
		a.notice = "Could not open Today for recovery."
		return
	}
	id := importedID("recover:" + j.ID)
	if _, b := a.g.block(id); b == nil {
		author := a.daily.rememberReplyAuthor(r, j, id, true)
		prefix := author.prefix(author.Handle)
		appendDraft(p, nil, id, prefix, j.Text)
		a.dailyEdit(p)
	}
	if err := a.dailySave(p); err != nil {
		a.notice = "Could not save the recovered result."
		return
	}
	j.Acknowledged, j.Delivered = true, true
	if err := a.daily.persist(); err != nil {
		a.notice = err.Error()
	}
	a.version++
}

func (a *app) startDailyFeature() {
	a.daily = newDaily(a.dir)
	a.recoverObjectiveArchive()
	a.daily.recover = true
}

func (a *app) stopDailyFeature() {
	if a.daily == nil {
		return
	}
	a.daily.stopTaskSource()
	a.daily.closeSourceSetup()
	if a.daily.cancel != nil {
		a.daily.cancel()
	}
	if a.daily.cancelPlanning != nil {
		a.daily.cancelPlanning()
	}
}

func withinBlock(p *pageState, parent, child *core.Block) bool {
	root, path := p.doc.PathOf(parent), p.doc.PathOf(child)
	return len(root) > 0 && len(path) > len(root) && slices.Equal(root, path[:len(root)])
}

func appendDraft(p *pageState, parent *core.Block, id, prefix, text string) {
	head, rest, _ := strings.Cut(text, "\n")
	parts := draftParts(rest)
	if tableAt(strings.Split(text, "\n"), 0) > 0 { // a reply that opens with a table
		head, parts = "", draftParts(text)
	}
	reply := core.AppendBlock(p.doc, parent, prefix+head, [2]string{"id", id})
	for _, part := range parts {
		b := core.AppendBlock(p.doc, reply, part)
		if strings.Contains(part, "\n") { // a table: one block, its lines kept
			_ = core.ApplyOps(p.doc, []core.Op{{Op: "set_content", At: p.doc.PathOf(b), Content: part}})
		}
	}
}
