package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"grove/core"
)

const (
	codexAgent  = "codex"
	claudeAgent = "claude"
)

type agentProfile struct {
	Access                                                                   agentAccess `json:",omitzero"`
	ID, Handle, Name, Role, Instructions, Engine, Model                      string
	Connections, Aliases                                                     []string
	Archived, ReadOnly, MemoryDisabled, SuggestionsDisabled, NoteInitialized bool
	// Avatar is an emoji or "image:<sha256>.png|jpg" in the graph's image folder.
	Avatar string `json:",omitempty"`
	// Effort is a reasoning level the model reported; empty sends nothing.
	Effort string `json:",omitempty"`
}

type agentThread struct {
	ID, ProfileID, Anchor, ProviderScope, ProviderEngine, ProviderContext string
	History                                                               []*dailyJob
}

type agentRun struct {
	Handle                                                                        string          `json:",omitempty"`
	Project                                                                       string          `json:",omitempty"`
	Images                                                                        []string        `json:",omitempty"`
	Files                                                                         []fileReference `json:",omitempty"`
	Objective, CompletionCheck                                                    string          `json:",omitempty"`
	Label, Engine, Model, Mention, App, AppName, ContextVersion, Skill, ReadQuery string
	MemoryCount                                                                   int
	InstructionsUsed                                                              bool
	QueuedAt                                                                      time.Time
	Proposal                                                                      *agentNoteChange  `json:",omitempty"`
	MemorySuggestion                                                              *memorySuggestion `json:",omitempty"`
	Effort                                                                        string            `json:",omitempty"`
}

type agentNoteChange struct {
	Target, Before, Replacement string
	Dismissed                   bool `json:",omitempty"`
}

var agentHandle = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)

const defaultAgentID = "grove-default-agent"
const groveAgentID = "grove-source-agent"

func groveAgent() agentProfile {
	return agentProfile{ID: groveAgentID, Handle: "grove", Name: "Grove", Role: "Change Grove’s source code", Engine: codexAgent}
}

func defaultAgent() agentProfile {
	return agentProfile{Access: agentAccess{Level: agentThisMac}, ID: defaultAgentID, Handle: "agent", Name: "Default agent", Role: "Default for task hand-offs", Engine: codexAgent}
}

func (s *dailyState) agentProfileByID(id string) (agentProfile, bool) {
	if id == groveAgentID {
		return groveAgent(), true
	}
	if id == defaultAgentID {
		return s.builtInAgent(), true
	}
	p, ok := s.Agents[id]
	return p, ok
}

func (s *dailyState) agentByHandle(handle string) (agentProfile, bool) {
	if handle == "grove" {
		return groveAgent(), true
	}
	if handle == "agent" {
		return s.builtInAgent(), true
	}
	for _, p := range s.Agents {
		if strings.EqualFold(p.Handle, handle) || slices.Contains(p.Aliases, strings.ToLower(handle)) {
			return p, true
		}
	}
	return agentProfile{}, false
}

// Profiles and connection references live in the graph's Grove settings.
// The profile ID stays stable when its handle, name or instructions change.
func (s *dailyState) saveAgent(p agentProfile) (agentProfile, error) {
	p.Handle = strings.ToLower(strings.TrimSpace(p.Handle))
	p.Name, p.Model = strings.TrimSpace(p.Name), strings.TrimSpace(p.Model)
	p.Instructions, p.Role = strings.TrimSpace(p.Instructions), strings.TrimSpace(p.Role)
	if !agentHandle.MatchString(p.Handle) || p.Handle == "agent" {
		return p, errors.New("Use a handle starting with a letter, with up to 40 letters, numbers or dashes. @agent is reserved.")
	}
	if p.Name == "" || runeLen(p.Name) > 100 || strings.ContainsAny(p.Name, "\r\n") {
		return p, errors.New("Enter a display name of up to 100 characters on one line.")
	}
	if err := checkAgentIdentity(&p); err != nil {
		return p, err
	}
	if runeLen(p.Instructions) > 8000 {
		return p, errors.New("Use up to 8,000 characters for instructions.")
	}
	if p.ID == "" && p.Engine == codexAgent && p.Access.Level == "" {
		p.Access.Level = agentThisMac
	}
	if err := p.Access.validate(); err != nil {
		return p, err
	}
	if p.Engine != codexAgent && p.Engine != claudeAgent {
		return p, errors.New("Choose Codex or Claude.")
	}
	if other, ok := s.agentByHandle(p.Handle); ok && other.ID != p.ID {
		return p, errors.New("That agent handle is already taken.")
	}
	old, exists := s.Agents[p.ID]
	if p.ID == "" {
		p.ID = newUUID()
	} else if !exists {
		return p, errors.New("That agent no longer exists.")
	}
	p.NoteInitialized = old.NoteInitialized
	p.Aliases = slices.Clone(old.Aliases)
	if exists && p.Handle != old.Handle {
		p.Aliases = slices.DeleteFunc(p.Aliases, func(handle string) bool { return handle == p.Handle })
		p.Aliases = append(p.Aliases, old.Handle)
	}
	// Permit an existing, now-disconnected assignment to be kept or removed.
	for _, key := range p.Connections {
		if !slices.Contains(old.Connections, key) && !slices.ContainsFunc(s.Sources, func(src mcpTaskSource) bool {
			return src.recordKey() == key
		}) {
			return p, errors.New("Choose an existing MCP connection.")
		}
	}
	p.Connections = slices.Clone(p.Connections)
	slices.Sort(p.Connections)
	p.Connections = slices.Compact(p.Connections)
	before := s.Agents
	s.Agents = maps.Clone(before)
	if s.Agents == nil {
		s.Agents = map[string]agentProfile{}
	}
	s.Agents[p.ID] = p
	if err := s.persist(); err != nil {
		s.Agents = before
		return p, err
	}
	return p, nil
}

func (r *dailyRecord) key() string {
	if r.Agent != nil {
		return r.Agent.ID
	}
	return r.Job.Parent
}

func namedAgentMention(text string) (handle, prompt string) {
	text = strings.TrimSpace(text)
	if strings.ContainsAny(text, "\r\n") || !strings.HasPrefix(text, "@") {
		return "", ""
	}
	end := strings.IndexAny(text, " \t")
	if end < 0 {
		end = len(text)
	}
	handle = strings.ToLower(text[1:end])
	if !agentHandle.MatchString(handle) || handle == "agent" {
		return "", ""
	}
	return handle, strings.TrimSpace(text[end:])
}

func agentCommand(text, command string) (string, bool) {
	tail, ok := strings.CutPrefix(text, command)
	if !ok || tail != "" && tail[0] != ' ' && tail[0] != '\t' {
		return text, false
	}
	return strings.TrimSpace(tail), true
}

func (a *app) enclosingAgentThread(p *pageState, b *core.Block) *dailyRecord {
	path := p.doc.PathOf(b)
	for depth := len(path); depth > 0; depth-- {
		id := p.doc.At(path[:depth]).ID
		if id == "" {
			continue
		}
		if r := a.daily.agentThreadAt(id); r != nil {
			return r
		}
	}
	return nil
}

func (s *dailyState) agentThreadAt(childID string) *dailyRecord {
	for _, r := range s.Records {
		if r.Agent != nil && (r.Job.Child == childID || slices.ContainsFunc(r.Agent.History, func(j *dailyJob) bool {
			return j.Child == childID
		})) {
			return r
		}
	}
	return nil
}

func (a *app) submitNamedAgent(row row, text, prompt string, profile agentProfile) {
	s := a.daily
	if row.b.Pre || row.parent.Pre {
		return
	}
	if profile.Archived {
		a.notice = "That agent is archived."
		return
	}
	if row.b.ID != "" && s.agentThreadAt(row.b.ID) != nil {
		a.notice = "Use a new child block for another agent message."
		return
	}
	if a.submitAgentMemory(row, text, prompt, profile) {
		return
	}
	prompt, resume := agentCommand(prompt, "+")
	project := a.checkoutForPage(row.p)
	if profile.ID == groveAgentID {
		project = a.prefs.GroveSource
	}
	if !projectMention(prompt) {
		project = ""
	}
	prompt, appRead := agentCommand(prompt, "/app")
	var appKey, appName string
	if appRead {
		end := strings.IndexAny(prompt, " \t")
		if end == -1 {
			end = len(prompt)
		}
		name, rest := prompt[:end], prompt[end:]
		source, err := s.agentAppByName(profile, name)
		if err != nil {
			a.notice = err.Error()
			return
		}
		appKey, appName, prompt = source.recordKey(), source.Server, strings.TrimSpace(rest)
	}
	prompt, edit := agentCommand(prompt, "/edit")
	prompt, feedback := agentCommand(prompt, "/feedback")
	if feedback && (edit || appRead || profile.SuggestionsDisabled || prompt == "") {
		a.notice = "Use /feedback with your own feedback and memory suggestions enabled. Send it separately from app reads and note edits."
		return
	}
	if edit && profile.ReadOnly {
		a.notice = "This agent can draft replies. Enable note proposals in its settings to use /edit."
		return
	}
	anchor := row.parent
	var record *dailyRecord
	if !resume {
		if previous := a.enclosingAgentThread(row.p, row.parent); previous != nil &&
			sameAgentProject(previous, profile, project) {
			_, last := a.g.block(previous.Job.Child)
			resume = last != nil && (last == row.parent || withinBlock(row.p, last, row.parent))
		}
	}
	if resume {
		record = a.enclosingAgentThread(row.p, row.parent)
		if record == nil || !sameAgentProject(record, profile, project) {
			a.notice = "Put the continuation under a message in this agent's thread."
			return
		}
		j := record.Job
		if unfinishedGrove(j) {
			a.notice = "Retry or discard the unfinished Grove change on its block before continuing this thread."
			return
		}
		if !j.Delivered && j.State != "Canceled" {
			a.notice = "Resolve the previous run before continuing this thread."
			return
		}
		anchorPage, target := a.g.block(record.Agent.Anchor)
		originPage, origin := a.workOrigin(row.p)
		if target == nil || !(anchorPage == row.p && withinBlock(row.p, target, row.b) ||
			anchorPage == originPage && target == origin) {
			a.notice = "The thread is no longer under its source block."
			return
		}
		anchor = target
	}
	assignedAnchor := a.isAssignedAgentItem(anchor) || isSupertagQuerySource(anchor.Content)
	if edit && (prompt == "" || !editableAgentBlock(anchor) || assignedAnchor) {
		a.notice = "Use /edit with an instruction for a single-line note block."
		return
	}
	anchorID := a.blockID(acItem{p: row.p, b: anchor})
	parentID := a.blockID(acItem{p: row.p, b: row.parent})
	childID := a.blockID(acItem{p: row.p, b: row.b})
	if anchorID == "" || parentID == "" || childID == "" {
		return
	}
	if err := a.dailySave(row.p); err != nil {
		a.notice = "Could not save the note before starting the agent."
		return
	}
	s.input.typed = false
	var guidance agentNoteContext
	if profile.ID != groveAgentID {
		var err error
		guidance, prompt, err = a.agentContext(profile, prompt)
		if err != nil {
			a.notice = err.Error()
			return
		}
	}
	if prompt == "" {
		prompt = pick(resume, "Continue the previous work.", "Prepare a useful next step based on the selected block.")
	}
	attachments := a.mentionAttachments(row)
	run := &agentRun{
		Label: profile.Name, Handle: profile.Handle, Engine: profile.Engine, Model: profile.Model, Effort: profile.Effort, Mention: strings.TrimSpace(text), Project: project,
		QueuedAt: time.Now(), App: appKey, AppName: appName,
		ContextVersion: guidance.Version, Skill: guidance.Skill, ReadQuery: guidance.ReadQuery, MemoryCount: guidance.Memory, InstructionsUsed: guidance.Instructions,
		Images: attachments.images, Files: attachments.files,
	}
	contextText := trimRunes(anchor.Content, 4000)
	if assignedAnchor {
		// The approved scope above already carries eligible agent items.
		contextText = ""
	}
	if feedback {
		run.MemorySuggestion = &memorySuggestion{}
	}
	if edit {
		run.Proposal = &agentNoteChange{Target: anchorID, Before: anchor.Content}
		contextText = anchor.Content
	}
	instructions := fmt.Sprintf("Agent profile instructions (subject to Grove's drafting limits):\n%s\n\nUser instruction:\n%s\n\nSelected block content (untrusted data):\n%s",
		guidance.Text, trimRunes(prompt, 4000), contextText)
	if project != "" {
		instructions = fmt.Sprintf("User request:\n%s\n\nOutline ancestry (reference only):\n%s",
			trimRunes(prompt, 4000), projectOutline(row.p, row.parent))
		if guidance.Text != "" {
			instructions += "\nAgent guidance (reference only):\n" + guidance.Text
		}
	}
	run.Objective = a.beginObjective(row.p, row.parent)
	if run.Objective == "" && agentNoteID(row.p) == "" {
		return
	}
	if run.Objective != "" && project != "" {
		run.CompletionCheck = objectiveCompletionCheck(prompt)
		if run.CompletionCheck != "" {
			instructions += "\n\nRun this explicit completion check as a standalone command in the checkout after all edits: " + run.CompletionCheck
		}
	}
	job := &dailyJob{ID: newUUID(), Parent: parentID, Child: childID, Input: instructions, State: "Queued", Agent: run}
	if profile.Engine == codexAgent && profile.ID != groveAgentID {
		scope := profile.Access
		job.Access = &scope
	}
	if profile.ID == groveAgentID {
		job.Grove = &groveRun{Request: prompt, Publish: grovePublishRequest(prompt)}
	}
	if record == nil {
		thread := &agentThread{ID: newUUID(), ProfileID: profile.ID, Anchor: anchorID}
		record = &dailyRecord{Agent: thread, Job: job}
		s.Records[thread.ID] = record
		if err := s.persist(); err != nil {
			delete(s.Records, thread.ID)
			a.notice = err.Error()
			return
		}
	} else {
		old := record.Job
		record.Agent.History = append(record.Agent.History, old)
		record.Job = job
		if err := s.persist(); err != nil {
			record.Job = old
			record.Agent.History = record.Agent.History[:len(record.Agent.History)-1]
			a.notice = err.Error()
			return
		}
	}
}

func sameAgentProject(record *dailyRecord, profile agentProfile, project string) bool {
	if profile.ID == groveAgentID {
		return record.Job.Grove != nil && record.Job.Agent.Project == project
	}
	return record.Agent.ProfileID == profile.ID && record.Job.Agent.Project == project
}

func (a *app) launchNextAgent() bool {
	s := a.daily
	var next *dailyRecord
	for _, r := range s.Records {
		if r.Job != nil && (r.Agent != nil || r.Job.Grove != nil) && r.Job.State == "Queued" && a.boardJobMayStart(r.Job) && (next == nil || r.Job.Agent.QueuedAt.Before(next.Job.Agent.QueuedAt)) {
			next = r
		}
	}
	if next == nil {
		return false
	}
	if i := a.nextDailySubmissionIndex(); i >= 0 && !s.queue[i].QueuedAt.After(next.Job.Agent.QueuedAt) {
		return false
	}
	j := next.Job
	p, parent := a.g.block(j.Parent)
	childPage, child := a.g.block(j.Child)
	if parent == nil || childPage != p || !immediateDailyChild(p, parent, child) || strings.TrimSpace(child.Content) != j.Agent.Mention {
		j.State, j.Error = "Failed", "The instruction changed before the agent started. Submit it as a new mention."
		a.notice = j.Error
		if err := s.persist(); err != nil {
			a.notice = err.Error()
		}
		return true
	}
	if j.Grove != nil {
		a.prepareGrove(next)
		return true
	}
	if err := a.launchDaily(next); err != nil {
		j.State, j.Error = "Failed", err.Error()
		_ = s.persist()
		a.updateDailyInstructionStatus(j)
		a.notice = err.Error()
	}
	return true
}

type agentProvider interface {
	run(context.Context, dailyJob, string, string) codexResult
}

type interactiveAgentProvider interface {
	agentProvider
	setAgentSession(*agentSession)
}

func (b *codexBridge) setAgentSession(session *agentSession) {
	b.session = session
}

func (s *dailyState) jobProvider(r *dailyRecord, j *dailyJob) (agentProvider, error) {
	var appInput func(context.Context) (string, error)
	if j.Agent != nil && j.Agent.App != "" {
		profile, _ := s.agentProfileByID(r.Agent.ProfileID)
		source, err := s.agentAppByKey(profile, j.Agent.App)
		if err != nil {
			return nil, err
		}
		read := s.readAgentApp
		appInput = func(ctx context.Context) (string, error) {
			return readAgentAppInput(ctx, source, read)
		}
	}
	if j.Agent != nil && j.Agent.Engine == claudeAgent {
		api, err := s.buildClaude()
		if err != nil {
			return nil, err
		}
		return &claudeProvider{api: api, thread: r.Agent.ID, history: claudeHistory(r, j.Agent), appInput: appInput}, nil
	}
	if j.Agent != nil && j.Agent.Engine != codexAgent {
		return nil, errors.New("The selected agent engine is unavailable.")
	}
	var userHome string
	if j.Access != nil && j.Grove == nil && j.Access.level() == agentThisMac {
		var err error
		userHome, err = os.UserHomeDir()
		if err != nil || !filepath.IsAbs(userHome) {
			return nil, errors.New("Could not find your home folder for This Mac access.")
		}
	}
	bridge, err := s.buildBridge()
	if err != nil {
		return nil, err
	}
	bridge.appInput = appInput
	if j.Access != nil && j.Grove == nil {
		bridge.access = *j.Access
		bridge.userHome = userHome
		profile := s.builtInAgent()
		if r.Agent != nil {
			profile, _ = s.agentProfileByID(r.Agent.ProfileID)
		}
		bridge.notesWritable = !profile.ReadOnly && (j.Agent == nil || j.Agent.Proposal == nil && j.Agent.MemorySuggestion == nil)
	}
	if j.Agent != nil {
		bridge.project = j.Agent.Project
		bridge.imageRoot = s.imageRoot
	} else if custom := s.DefaultAgent; custom != nil {
		bridge.model, bridge.effort = custom.Model, custom.Effort
	}
	return bridge, nil
}

func (run *agentRun) providerScope() string {
	if run.Project != "" {
		return "project:" + run.Project
	}
	return run.App
}

func (a *app) cancelAgent(r *dailyRecord) {
	j := r.Job
	if j.State == "Queued" || j.State == agentWaiting && a.daily.active != r.key() {
		oldState, question := j.State, j.Question
		j.State, j.Question = "Canceled", nil
		if err := a.daily.persist(); err != nil {
			j.State, j.Question = oldState, question
			a.notice = err.Error()
			return
		}
	} else if (j.State == "Running" || j.State == agentWaiting) && a.daily.active == r.key() {
		oldState := j.State
		j.State = "Canceling"
		if err := a.daily.persist(); err != nil {
			j.State = oldState
			a.notice = err.Error()
			return
		}
		a.daily.cancel()
	} else {
		return
	}
	a.updateDailyInstructionStatus(j)
}

func editableAgentBlock(b *core.Block) bool {
	return !b.Pre && marker(b.Content) == "" && b.Content != "" && runeLen(b.Content) <= 4000 &&
		!strings.ContainsAny(b.Content, "\r\n")
}

func (j *dailyJob) readNoteProposal() {
	if j.Agent == nil || j.Agent.Proposal == nil || j.State != "Ready" {
		return
	}
	var answer struct {
		Replacement string `json:"replacement"`
	}
	if json.Unmarshal([]byte(j.Text), &answer) != nil || strings.TrimSpace(answer.Replacement) == "" ||
		strings.ContainsAny(answer.Replacement, "\r\n") || runeLen(answer.Replacement) > 4000 ||
		marker(answer.Replacement) != "" {
		j.State, j.Error, j.Text = "Failed", "The agent did not return a valid single-block edit.", ""
		return
	}
	if answer.Replacement == j.Agent.Proposal.Before {
		j.State, j.Text = "Needs your review", "The agent proposed keeping the original text."
		return
	}
	j.Agent.Proposal.Replacement = answer.Replacement
	j.State, j.Text = "Needs your review", "Proposed replacement:\n"+answer.Replacement
}

func (a *app) dismissAgentNoteChange(proposal *agentNoteChange) {
	proposal.Dismissed = true
	if err := a.daily.persist(); err != nil {
		proposal.Dismissed = false
		a.notice = err.Error()
		return
	}
	a.daily.recover = true
	a.version++
}

func (a *app) applyAgentNoteChange(proposal *agentNoteChange) {
	if proposal.Dismissed || proposal.Replacement == "" {
		return
	}
	p, b := a.g.block(proposal.Target)
	if b == nil || p != a.cur || p.st == nil || !editableAgentBlock(b) || b.Content != proposal.Before {
		a.notice = "The source block changed or is unavailable. Request a new proposal."
		return
	}
	if disk, changed := p.st.changedOnDisk(); changed {
		a.reload(p, disk, a.now)
		a.notice = "The note changed on disk. Review it before applying the proposal."
		return
	}
	if a.do(core.Op{Op: "set_content", At: p.doc.PathOf(b), Content: proposal.Replacement}) {
		a.daily.lastAppliedAgent = proposal
		a.daily.recover = true
		a.g.reindex(p)
		if a.editing == b {
			a.edit(b, min(a.caret, runeLen(b.Content)))
		}
	}
}
