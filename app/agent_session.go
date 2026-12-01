package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"time"

	"grove/core"
	"strings"

	"github.com/egoist/mygo/ui"
)

const agentWaiting = "Waiting for you"

type agentStep struct {
	ID, Kind, Label, Command, Detail, State string
	Started, Ended                          time.Time
	Exit                                    *int
	FailureTail                             string
}

type agentCommandRecord struct {
	ID, Command, State, FailureTail string
	Exit                            *int
}

type agentOption struct {
	Label, Description string
}

type agentPrompt struct {
	ID, Header, Question string
	IsOther              bool
	Options              []agentOption
}

type agentQuestion struct {
	Thread, Turn, NoteID string
	Prompts              []agentPrompt
	Decisions            []string
}

type agentAnswer struct {
	Values   map[string]string
	Decision string
}

// The provider exchanges run events and tool operations with the UI thread.
// Callbacks returning a value wait for that frame or for run cancellation.
type agentSession struct {
	events chan func(*app, *dailyRecord)
	answer chan agentAnswer
}

func newAgentSession() *agentSession {
	return &agentSession{events: make(chan func(*app, *dailyRecord), 32), answer: make(chan agentAnswer, 1)}
}

func (s *agentSession) post(ctx context.Context, apply func(*app, *dailyRecord)) bool {
	select {
	case s.events <- apply:
		return true
	case <-ctx.Done():
		return false
	}
}

func (s *agentSession) step(ctx context.Context, step agentStep) {
	s.post(ctx, func(a *app, r *dailyRecord) {
		j := r.Job
		if j.State != "Running" && j.State != "Canceling" {
			return
		}
		if len(j.Activity) > 0 && j.Activity[len(j.Activity)-1].Kind == "thinking" && step.Kind != "thinking" {
			j.Activity[len(j.Activity)-1].Ended = time.Now()
			j.Activity[len(j.Activity)-1].State = "completed"
		}
		i := slices.IndexFunc(j.Activity, func(old agentStep) bool { return old.ID != "" && old.ID == step.ID })
		now := time.Now()
		if i >= 0 {
			step.Started = j.Activity[i].Started
		} else {
			step.Started = now
		}
		if step.State != "" && step.State != "inProgress" {
			step.Ended = now
		}
		if i >= 0 {
			j.Activity[i] = step
		} else {
			j.Activity = append(j.Activity, step)
		}
		if len(j.Activity) > 12 {
			j.Activity = j.Activity[len(j.Activity)-12:]
		}
		if step.Command != "" {
			receipt := agentCommandRecord{ID: step.ID, Command: step.Command, State: step.State, Exit: step.Exit, FailureTail: step.FailureTail}
			if i := slices.IndexFunc(j.Commands, func(old agentCommandRecord) bool { return old.ID == receipt.ID }); i >= 0 {
				j.Commands[i] = receipt
			} else {
				j.Commands = append(j.Commands, receipt)
			}
		}
		if (step.Kind == "webSearch" || step.Kind == "webOpen") && !step.Ended.IsZero() {
			j.WebLookups++
		}
		if err := a.daily.persist(); err != nil {
			a.notice = err.Error()
		}
		a.version++
	})
}

func (a *app) tickAgentSession() {
	s := a.daily
	if s.runSession == nil {
		return
	}
	for range 32 {
		select {
		case apply := <-s.runSession.events:
			apply(a, s.Records[s.active])
		default:
			return
		}
	}
}

func (b *codexBridge) requestHandler(ctx context.Context, r *codexRPC, checkpoint *codexCheckpoint, pendingItems map[string]codexItem) func(rpcMessage) error {
	pending := make(chan struct{}, 1)
	return func(m rpcMessage) error {
		answer := func(result any) error { return r.send(map[string]any{"id": m.ID, "result": result}) }
		question, ok := b.question(m, *checkpoint, pendingItems)
		if !ok {
			return r.refuse(m)
		}
		select {
		case pending <- struct{}{}:
		default:
			return r.refuse(m)
		}
		if !b.session.post(ctx, func(a *app, record *dailyRecord) {
			j := record.Job
			if j.State != "Running" {
				return
			}
			j.Question, j.State = question, agentWaiting
			record.Thread = question.Thread
			if record.Agent != nil {
				record.Agent.ProviderScope = j.Agent.providerScope()
				record.Agent.ProviderEngine = j.Agent.Engine
				record.Agent.ProviderContext = j.Agent.ContextVersion
			}
			if err := a.daily.persist(); err != nil {
				j.Question, j.State = nil, "Canceling"
				a.notice = err.Error()
				a.daily.cancel()
			}
			if j.Question != nil {
				a.saveQuestionNote(record, question, nil)
			}
			a.updateDailyInstructionStatus(j)
			a.version++
		}) {
			return ctx.Err()
		}
		go func() {
			defer func() { <-pending }()
			var err error
			select {
			case choice := <-b.session.answer:
				if len(question.Decisions) > 0 {
					err = answer(map[string]string{"decision": choice.Decision})
				} else {
					values := make(map[string]map[string][]string, len(choice.Values))
					for id, value := range choice.Values {
						values[id] = map[string][]string{"answers": {value}}
					}
					err = answer(map[string]any{"answers": values})
				}
			case <-ctx.Done():
			}
			if err != nil {
				_ = r.in.Close()
			}
		}()
		return nil
	}
}

func (b *codexBridge) question(m rpcMessage, cp codexCheckpoint, pendingItems map[string]codexItem) (*agentQuestion, bool) {
	var params struct {
		ThreadID, TurnID, ItemID, Reason, Command, Cwd, GrantRoot string
		NetworkApprovalContext, AdditionalPermissions             json.RawMessage
		Questions                                                 []agentPrompt
		AvailableDecisions                                        []json.RawMessage
	}
	if json.Unmarshal(m.Params, &params) != nil || cp.Thread == "" || params.ThreadID != cp.Thread ||
		params.TurnID == "" || cp.Turn != "" && cp.Turn != params.TurnID {
		return nil, false
	}
	q := &agentQuestion{Thread: cp.Thread, Turn: params.TurnID, NoteID: newUUID()}
	switch m.Method {
	case "item/tool/requestUserInput", "tool/requestUserInput":
		if len(params.Questions) == 0 || len(params.Questions) > 3 {
			return nil, false
		}
		ids := map[string]bool{}
		for i, prompt := range params.Questions {
			if prompt.ID == "" || ids[prompt.ID] || prompt.Question == "" || len(prompt.Options) > 12 {
				return nil, false
			}
			ids[prompt.ID] = true
			prompt.Options = slices.DeleteFunc(prompt.Options, func(option agentOption) bool {
				return option.Label == "" || option.Label != strings.TrimSpace(option.Label) || runeLen(option.Label) > 200
			})
			if len(prompt.Options) > 4 {
				prompt.Options = prompt.Options[:4]
			}
			params.Questions[i] = prompt
			if len(prompt.ID) > 200 {
				return nil, false
			}
		}
		q.Prompts = params.Questions
	case "item/commandExecution/requestApproval", "item/fileChange/requestApproval":
		if b.approvalPolicy() != "on-request" {
			return nil, false
		}
		item := pendingItems[params.ItemID]
		command, cwd := params.Command, params.Cwd
		if command == "" {
			command = item.Command
		}
		if cwd == "" {
			cwd = item.Cwd
		}
		prompt := agentPrompt{Header: "Approve a command?", Question: command}
		if m.Method == "item/fileChange/requestApproval" {
			prompt.Header, prompt.Question = "Approve the proposed file changes?", params.GrantRoot
			for _, change := range item.Changes {
				prompt.Question += "\n" + change.Path
			}
		}
		if strings.HasPrefix(prompt.Question, "\n") {
			prompt.Question = strings.TrimPrefix(prompt.Question, "\n")
		}
		hasTarget := strings.TrimSpace(prompt.Question) != ""

		for _, detail := range []string{cwd, params.Reason, string(params.NetworkApprovalContext), string(params.AdditionalPermissions)} {
			if detail != "" && detail != "null" {
				prompt.Question += "\n" + detail
			}
		}
		q.Prompts = []agentPrompt{prompt}
		q.Decisions = []string{"accept", "decline"}
		if len(params.AvailableDecisions) > 0 {
			q.Decisions = nil
			for _, raw := range params.AvailableDecisions {
				var value string
				if json.Unmarshal(raw, &value) == nil && (value == "accept" || value == "decline" || value == "cancel") {
					q.Decisions = append(q.Decisions, value)
				}
			}
			if len(q.Decisions) == 0 {
				return nil, false
			}
		}
		if !hasTarget || runeLen(prompt.Question) > 6000 {
			q.Decisions = slices.DeleteFunc(q.Decisions, func(d string) bool { return d == "accept" })
			q.Prompts[0].Question = "Codex could not show the complete action. " + trimRunes(prompt.Question, 5900)
			if len(q.Decisions) == 0 {
				return nil, false
			}
		}
	default:
		return nil, false
	}
	if len(q.Decisions) > 0 && (strings.TrimSpace(q.Prompts[0].Question) == "" || runeLen(q.Prompts[0].Question) > 6000) {
		return nil, false
	}
	for i := range q.Prompts {
		p := &q.Prompts[i]
		p.Header, p.Question = trimRunes(p.Header, 200), trimRunes(p.Question, 6000)
		for j := range p.Options {
			p.Options[j].Label = trimRunes(p.Options[j].Label, 200)
			p.Options[j].Description = trimRunes(p.Options[j].Description, 400)
		}
	}
	return q, true
}

func activityFor(item codexItem, ended bool) agentStep {
	step := agentStep{ID: item.ID, State: "inProgress"}
	if ended {
		step.State = item.Status
		if step.State == "" || step.State == "inProgress" {
			step.State = "completed"
		}
	}
	switch item.Type {
	case "commandExecution":
		step.Kind, step.Label = "command", "Running a command"
		step.Command = trimRunes(item.Command, 8000)
		step.Exit = item.ExitCode
		if len(item.CommandActions) > 0 && item.CommandActions[0].Type == "read" {
			step.Kind, step.Label = "readFile", "Reading a file"
			step.Detail = trimRunes(item.CommandActions[0].Path, 1000)
		}
		if ended && (step.State == "failed" || step.Exit != nil && *step.Exit != 0) {
			step.State = "failed"
			lines := strings.Split(strings.TrimRight(item.AggregatedOutput, "\r\n"), "\n")
			for i := max(0, len(lines)-3); i < len(lines); i++ {
				step.FailureTail += trimRunes(lines[i], 400) + "\n"
			}
			step.FailureTail = strings.TrimSpace(step.FailureTail)
		}
	case "webSearch":
		step.Kind, step.Label, step.Detail = "webSearch", "Searching the web", trimRunes(item.Query, 200)
		if item.Action.Type == "openPage" {
			step.Kind, step.Label, step.Detail = "webOpen", "Reading a web page", ""
			if u, err := url.Parse(item.Action.URL); err == nil {
				step.Detail = u.Hostname()
			}
		}
	case "fileChange":
		step.Kind, step.Label = "writeFile", "Editing files"
		if len(item.Changes) > 0 {
			step.Detail = trimRunes(item.Changes[0].Path, 1000)
		}
	case "mcpToolCall":
		if item.Server == "grove_notes" {
			var args struct{ Page, Query string }
			_ = json.Unmarshal(item.Arguments, &args)
			switch item.Tool {
			case "search_notes":
				step.Kind, step.Label, step.Detail = "searchNotes", "Searching notes", args.Query
			case "add_block", "edit_block":
				step.Kind, step.Label, step.Detail = "writePage", "Writing a note", args.Page
			case "create_page":
				step.Kind, step.Label, step.Detail = "makePage", "Making a page", args.Page
			case "create_task":
				step.Kind, step.Label, step.Detail = "makeTask", "Adding a task", args.Page
			default:
				step.Kind, step.Label, step.Detail = "readPage", "Reading notes", args.Page
			}
			step.Detail = trimRunes(step.Detail, 200)
		}
	case "agentMessage":
		step.Kind, step.Label = "reply", "Writing a reply"
	}
	return step
}

func (step agentStep) display() string {
	label := step.Label
	detail := step.Detail
	if detail != "" {
		if step.Kind == "readFile" || step.Kind == "writeFile" {
			detail = filepath.Base(detail)
		}
		label += " · " + detail
	}
	if step.State == "failed" {
		label += " — failed"
	}
	return label
}

func (a *app) saveQuestionNote(r *dailyRecord, q *agentQuestion, answer *agentAnswer) {
	if q.NoteID == "" {
		return
	}
	p, request := a.g.block(r.Job.Child)
	if request == nil || a.openAgentWritePage(p) != nil {
		return
	}
	owner, note := a.g.block(q.NoteID)
	if note == nil {
		author := a.daily.rememberReplyAuthor(r, r.Job, q.NoteID, false)
		var prompts []string
		for _, prompt := range q.Prompts {
			prompts = append(prompts, strings.TrimSpace(prompt.Header+" "+prompt.Question))
		}
		note = core.AppendBlock(p.doc, request, author.prefix(author.Handle)+strings.Join(prompts, " "), [2]string{"id", q.NoteID})
	} else if owner != p || !immediateDailyChild(p, request, note) {
		return
	}
	if answer != nil {
		addAnswer := func(index int, text string) {
			id := importedID(fmt.Sprintf("question answer:%s:%d:%s", q.NoteID, index, text))
			if _, exists := a.g.block(id); exists == nil {
				core.AppendBlock(p.doc, note, text, [2]string{"id", id})
			}
		}
		if answer.Decision != "" {
			addAnswer(0, map[string]string{"accept": "Approved once", "decline": "Declined", "cancel": "Canceled request"}[answer.Decision])
		} else {
			for i, prompt := range q.Prompts {
				addAnswer(i, answer.Values[prompt.ID])
			}
		}
	}
	a.dailyEdit(p)
	if err := a.dailySave(p); err != nil {
		a.notice = "Could not save the question and answer to the note."
	}
	_ = a.daily.persist()
}

func (q *agentQuestion) validAnswer(choice agentAnswer) bool {
	if len(q.Decisions) > 0 {
		return slices.Contains(q.Decisions, choice.Decision)
	}
	if len(choice.Values) != len(q.Prompts) {
		return false
	}
	for _, p := range q.Prompts {
		value := choice.Values[p.ID]
		if strings.TrimSpace(value) == "" || runeLen(value) > 4000 ||
			len(p.Options) > 0 && !p.IsOther && !slices.ContainsFunc(p.Options, func(option agentOption) bool { return option.Label == value }) {
			return false
		}
	}
	return true
}

func (a *app) answerAgent(r *dailyRecord, q *agentQuestion, choice agentAnswer) {
	s, j := a.daily, r.Job
	if j.State != agentWaiting || j.Question != q || !q.validAnswer(choice) {
		return
	}
	if s.active == r.key() && s.runSession != nil {
		j.State = "Running"
		if err := s.persist(); err != nil {
			j.State = agentWaiting
			a.notice = err.Error()
			return
		}
		a.saveQuestionNote(r, q, &choice)
		s.runSession.answer <- choice
		a.updateDailyInstructionStatus(j)
		a.version++
		return
	}
	if s.active != "" || s.planning != nil || a.groveBusy() {
		a.notice = "Wait for the active agent to finish before answering."
		return
	}
	// A restarted process cannot accept an old JSON-RPC response. A fresh
	// turn on the same provider thread receives the question and answer.
	var followUp strings.Builder
	if len(q.Decisions) > 0 {
		if choice.Decision == "accept" {
			followUp.WriteString("Grove restarted before this approval could be delivered. If the action is still necessary, request approval for it again.")
		} else {
			followUp.WriteString("The person declined the pending approval. Continue without the declined action.")
		}
		followUp.WriteString("\n" + q.Prompts[0].Question)
	} else {
		followUp.WriteString("Grove restarted after this question. Continue the previous request with the person's answer below.")
		for _, p := range q.Prompts {
			fmt.Fprintf(&followUp, "\nQuestion: %s\nAnswer: %s", p.Question, choice.Values[p.ID])
		}
	}
	original := *j
	j.FollowUp, j.FollowUpID, j.Question = followUp.String(), newUUID(), nil
	if err := a.launchDaily(r); err != nil {
		*j = original
		a.notice = err.Error()
	} else {
		a.saveQuestionNote(r, q, &choice)
	}
}

func (s *dailyState) poweredRunAt(id string) *dailyRecord {
	if id == "" {
		return nil
	}
	if r := s.agentThreadAt(id); r != nil {
		if r.Job.Child == id && r.Job.Access != nil && r.Job.Grove == nil {
			return r
		}
		for _, job := range r.Agent.History {
			if job.Child == id && job.Access != nil && job.Grove == nil {
				return &dailyRecord{Agent: r.Agent, Job: job}
			}
		}
	}
	for _, r := range s.Records {
		if r.Agent != nil {
			continue
		}
		if r.Job != nil && r.Job.Child == id && r.Job.Access != nil && r.Job.Grove == nil {
			return r
		}
		for _, job := range r.PriorJobs {
			if job.Child == id && job.Access != nil && job.Grove == nil {
				return &dailyRecord{Job: job}
			}
		}
	}
	return nil
}

func (a *app) agentRunControls(c *ui.Context, r *dailyRecord, onOutline bool) {
	j := r.Job
	if j.Access == nil || j.Grove != nil {
		return
	}
	if a.daily.fullAccessShown[authorOfReply(r, j).ProfileID] == j.ID {
		tsCaption.on(ui.Text(c, "This run can change or delete any file your account can access.")).TextColor(a.th.text2).SingleLine().
			Tooltip("Change access in Agent settings")
	}
	if j.State == "Running" && len(j.Activity) > 0 {
		latest := j.Activity[len(j.Activity)-1]
		tsCaption.on(ui.Text(c, latest.display())).TextColor(a.th.text2).SingleLine().Tooltip(strings.TrimSpace(latest.Detail + " " + latest.Command))
		if latest.Command != "" {
			tsCaption.on(ui.Text(c, latest.Command)).TextColor(a.th.text2).SingleLine().
				Tooltip(strings.TrimSpace(latest.Command + "\n" + latest.FailureTail))
		}
		if !onOutline && len(j.Activity) > 1 {
			s := a.daily
			if a.threadSecondary(c.Key("agent step history"), pick(s.activityRun == j.ID, "Hide earlier steps", fmt.Sprintf("Show %d earlier steps", len(j.Activity)-1))).Clicked() {
				s.activityRun = pick(s.activityRun == j.ID, "", j.ID)
				c.Invalidate()
			}
			if s.activityRun == j.ID {
				for i, step := range j.Activity[:len(j.Activity)-1] {
					label := step.display()
					if step.Command != "" {
						label += " · " + step.Command
					}
					tsCaption.on(ui.Text(c.Key(i), label)).TextColor(a.th.text2).SingleLine().
						Tooltip(strings.TrimSpace(step.Command + "\n" + step.FailureTail))
				}
			}
		}
	}
	if !onOutline && j.State != "Running" && j.State != agentWaiting && j.State != "Canceling" {
		a.agentRunAudit(c, j)
	}
	q := j.Question
	if j.State == agentWaiting && q != nil {
		if onOutline {
			if a.threadSecondary(c.Key("open question"), agentWaiting).Tooltip(questionPreview(j)).Clicked() {
				a.focusAgentQuestion(j)
				c.Invalidate()
			}
		} else {
			a.agentQuestionControls(c, r, q)
		}
	}
	if j.State == "Running" || j.State == agentWaiting {
		if a.threadSecondary(c.Key("cancel active agent"), "Cancel run").Clicked() {
			a.queueThreadAction(c, func() { a.cancelAgent(r) })
		}
	}
}

func (a *app) focusAgentQuestion(j *dailyJob) {
	a.daily.focusQuestion = j.Child
	a.focusDaily(j.Child)
}

func (a *app) agentQuestionControls(c *ui.Context, r *dailyRecord, q *agentQuestion) {
	s := a.daily
	if s.questionDraftFor != q {
		s.questionDraftFor, s.questionDraft = q, make(map[string]*string)
	}
	submit := false
	ui.Column(c.Key("agent question")).Gap(4).AlignItems(ui.Start).Children(func() {
		tsCaption.on(ui.Text(c, agentWaiting)).TextColor(a.th.link)
		for i, prompt := range q.Prompts {
			ui.Column(c.Key(fmt.Sprintf("question %d", i))).Gap(4).AlignItems(ui.Start).Children(func() {
				if prompt.Header != "" {
					tsUI.on(ui.Text(c, prompt.Header)).TextColor(a.th.text)
				}
				tsCaption.on(ui.Text(c, prompt.Question)).TextColor(a.th.text2).Tooltip(prompt.Question)
				if len(q.Decisions) != 0 {
					return
				}
				value := s.questionDraft[prompt.ID]
				if value == nil {
					value = new(string)
					s.questionDraft[prompt.ID] = value
				}
				for i, option := range prompt.Options {
					if a.settingsSegment(c.Key(i), option.Label, *value == option.Label, 0).Tooltip(option.Description).Clicked() {
						*value = option.Label
						c.Invalidate()
					}
				}
				if len(prompt.Options) == 0 || prompt.IsOther {
					input := ui.TextInputBase(c.Key("agent answer"), value).Label("Your answer").
						Placeholder("Type your answer and press Enter").TextColor(a.th.text).Padding(6).Border(1, a.th.taskRim)
					if i == 0 {
						input.Bind(&s.questionRef)
						if s.focusQuestion == r.Job.Child {
							s.focusQuestion = ""
							s.questionRef.Focus()
							c.Invalidate()
						}
					}
					if input.Shortcut(0, ui.KeyEnter) {
						submit = true
					}
				}
			})
		}
		if len(q.Decisions) > 0 {
			for _, decision := range q.Decisions {
				label := map[string]string{"accept": "Approve once", "decline": "Decline", "cancel": "Cancel request"}[decision]
				if decision == "accept" && s.active != r.key() {
					label = "Resume and ask again"
				}
				if a.threadSecondary(c.Key(decision), label).Clicked() {
					a.queueThreadAction(c, func() { a.answerAgent(r, q, agentAnswer{Decision: decision}) })
				}
			}
			return
		}
		values := make(map[string]string, len(q.Prompts))
		for _, prompt := range q.Prompts {
			if value := strings.TrimSpace(*s.questionDraft[prompt.ID]); value != "" && runeLen(value) <= 4000 {
				values[prompt.ID] = value
			}
		}
		if (a.settingsPrimary(c, "send agent answer", "Send answer", len(values) == len(q.Prompts)).Clicked() || submit) && len(values) == len(q.Prompts) {
			a.queueThreadAction(c, func() { a.answerAgent(r, q, agentAnswer{Values: values}) })
		}
	})
}

func (a *app) checkAgentRunAccess(r *dailyRecord) error {
	scope := r.Job.Access
	if scope == nil || r.Job.Grove != nil {
		return nil
	}
	p := a.daily.builtInAgent()
	if r.Agent != nil {
		p, _ = a.daily.agentProfileByID(r.Agent.ProfileID)
	}
	checked := *scope
	if p.ID == "" || p.Archived || p.Engine != codexAgent || p.Access != checked || checked.validate() != nil || checked != *scope {
		return errors.New("The agent’s computer access changed. Submit a new mention.")
	}
	return nil
}
