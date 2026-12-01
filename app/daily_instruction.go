package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

type dailyInput struct {
	block         *core.Block
	before        string
	typed, pasted bool
}

type dailySubmission struct {
	Parent, Child, Text string
	QueuedAt            time.Time
}

func agentInstruction(text string) (string, bool) {
	text = strings.TrimSpace(text)
	if strings.ContainsAny(text, "\r\n") {
		return "", false
	}
	tail, ok := strings.CutPrefix(text, "@agent")
	if !ok || tail != "" && tail[0] != ' ' && tail[0] != '\t' {
		return "", false
	}
	return strings.TrimSpace(tail), true
}

func immediateDailyChild(p *pageState, parent, child *core.Block) bool {
	if child == nil || !withinBlock(p, parent, child) {
		return false
	}
	return len(p.doc.PathOf(child)) == len(p.doc.PathOf(parent))+1
}

func agentMention(text string) (handle, prompt string) {
	if prompt, builtIn := agentInstruction(text); builtIn {
		return "agent", prompt
	}
	return namedAgentMention(text)
}

// Resolve once for both send paths and the editor hint.
func (a *app) agentMentionTarget(r row, text string) (profile agentProfile, prompt string, builtInTask bool, problem string) {
	handle, prompt := agentMention(text)
	if handle == "" {
		return
	}
	s := a.daily
	switch {
	case s == nil || s.path == "":
		problem = "Agent run history is unavailable. Reopen Grove before trying again."
	case r.projected || r.parent == nil || r.b.Pre || r.parent.Pre || !immediateDailyChild(r.p, r.parent, r.b):
		problem = "Put the agent mention in a child block under the note or task it should use."
	default:
		var known bool
		profile, known = s.agentByHandle(handle)
		if known && profile.ID != groveAgentID && a.groveReleaseMention(r, prompt) {
			profile = groveAgent()
		}
		_, task := a.boardTaskFor(r.p, r.parent)
		_, _, memory := memoryRequest(prompt)
		attachments := a.mentionAttachments(r).count()
		builtInTask = profile.ID == defaultAgentID && taskOpen(r.parent)
		code := (profile.ID == groveAgentID || a.checkoutForPage(r.p) != "") && projectMention(prompt)
		if code || attachments > 0 && !memory {
			builtInTask = false
		}
		switch {
		case !known:
			problem = "No agent named @" + handle + ". Check the handle in Agents."
		case profile.ID == groveAgentID && !projectMention(prompt):
			problem = "Type a code change or release request after @grove."
		case profile.Archived:
			problem = "That agent is archived."
		case boardTaskCanceled(task):
			problem = "Reopen the task from the Board before sending work."
		case !memory && attachments > maxAttachments:
			problem = "Use up to four attachments per request."
		case !memory && attachments > 0 && profile.Engine != codexAgent:
			problem = "Use a Codex agent to send attachments."
		case code && (profile.Engine != codexAgent || profile.ReadOnly):
			problem = "Use a Codex agent with edits enabled on this linked page."
		case !code && attachments == 0 && profile.ID == defaultAgentID && !builtInTask && !memory && marker(r.parent.Content) != "":
			problem = "Put @agent under an open task or an ordinary block."
		}
	}
	return
}

func instructionFingerprint(id, text string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(id+"\x00"+strings.TrimSpace(text))))
}

// Plain Enter requires new typed input. Only an already-submitted built-in
// task instruction can be revised and sent again from the same block.
func (a *app) automaticAgentMention(r row, text string, builtInTask bool, prompt string) bool {
	s := a.daily
	if s.input.block != r.b || !s.input.typed || s.input.pasted ||
		strings.TrimSpace(s.input.before) == strings.TrimSpace(text) {
		return false
	}
	for _, pending := range s.queue {
		if r.b.ID != "" && pending.Child == r.b.ID {
			return false
		}
	}
	before, _ := agentMention(s.input.before)
	if _, submitted := s.mentionSubmission(r.b.ID); !submitted {
		return before == ""
	}
	_, _, memory := memoryRequest(prompt)
	record := s.Records[r.parent.ID]
	return builtInTask && !memory && before == "agent" && record != nil &&
		record.Submitted[r.b.ID] && !record.Replies[instructionFingerprint(r.b.ID, text)]
}

func (a *app) submitAgentMention(r row, text string, manual bool) {
	s := a.daily
	profile, prompt, builtInTask, problem := a.agentMentionTarget(r, text)
	if problem != "" {
		if manual || s.input.typed && (a.mentionAttachments(r).count() > 0 || problem == "Reopen the task from the Board before sending work.") {
			a.notice = problem
		}
		return
	}
	if profile.ID == "" || !manual && !a.automaticAgentMention(r, text, builtInTask, prompt) {
		return
	}
	if a.submitAgentMemory(r, text, prompt, profile) {
		return
	}
	if !builtInTask {
		a.submitNamedAgent(r, text, prompt, profile)
		return
	}
	parentID := a.blockID(acItem{p: r.p, b: r.parent})
	childID := a.blockID(acItem{p: r.p, b: r.b})
	if parentID == "" || childID == "" {
		return
	}
	next := dailySubmission{Parent: parentID, Child: childID, Text: strings.TrimSpace(text)}
	for _, queued := range s.queue {
		if next.Parent == queued.Parent && next.Child == queued.Child && next.Text == queued.Text {
			return
		}
	}
	if a.beginObjective(r.p, r.parent) == "" && agentNoteID(r.p) == "" {
		return
	}
	next.QueuedAt = time.Now()
	s.queue = append(s.queue, next)
	s.input.typed = false
}

func (s *dailyState) mentionSubmission(id string) (string, bool) {
	if id == "" {
		return "", false
	}
	for _, pending := range s.queue {
		if pending.Child == id {
			return "Queued", true
		}
	}
	if record := s.agentThreadAt(id); record != nil {
		if record.Job.Child == id {
			return record.Job.State, true
		}
		return "", true
	}
	if _, saved := s.MemoryReceipts[id]; saved {
		return "", true
	}
	for _, record := range s.Records {
		if record.Agent == nil && record.Submitted[id] {
			if record.Job != nil && record.Job.Child == id {
				return record.Job.State, true
			}
			return "", true
		}
	}
	return "", false
}

func (a *app) runSavedAgentMention(p *pageState, b *core.Block, expected string) {
	a.sendSavedAgentMention(p, b, expected, false)
}

func (a *app) sendSavedAgentMention(p *pageState, b *core.Block, expected string, durable bool) {
	a.notice = ""
	if a.daily.path == "" {
		a.notice = "Agent run history is unavailable. Reopen Grove before trying again."
		return
	}
	if a.editing != nil {
		a.syncText(a.text)
	}
	if err := a.open(p); err != nil {
		a.notice = "Could not open the mention’s note."
		return
	}
	p.st.flush()
	if p.exists {
		if _, err := os.Stat(p.st.path); err != nil {
			a.notice = "Could not find the mention’s saved note."
			return
		}
	}
	if data, changed := p.st.changedOnDisk(); changed {
		a.reload(p, data, a.now)
		a.notice = "The note changed on disk. Review the mention before running it."
		return
	}
	path := p.doc.PathOf(b)
	if len(path) == 0 || b.Content != expected {
		a.notice = "The mention changed. Review it before running it."
		return
	}
	if _, submitted := a.daily.mentionSubmission(b.ID); submitted {
		a.notice = "This mention was already submitted. Use a new child block for another run."
		return
	}
	var parent *core.Block
	if len(path) > 1 {
		parent = p.doc.At(path[:len(path)-1])
	}
	r := row{p: p, b: b, parent: parent}
	profile, prompt, _, problem := a.agentMentionTarget(r, expected)
	if problem != "" {
		a.notice = problem
		return
	}
	if err := a.dailySave(p); err != nil {
		a.notice = "Could not save the mention’s note."
		return
	}
	if a.editing != nil {
		a.stopEditing()
	}
	if durable {
		a.submitNamedAgent(r, expected, prompt, profile)
	} else {
		a.submitAgentMention(r, expected, true)
	}
}

// Saved mentions can be sent explicitly once, from their row menu or editor.
func (a *app) agentMentionControls(c *ui.Context, r row) (func(*ui.Menu), func()) {
	s := a.daily
	if s == nil || r.projected {
		return nil, nil
	}
	text := r.b.Content
	var job *dailyJob
	if handle, _ := agentMention(text); handle != "" {
		job = s.groveJobAt(r.b.ID)
	} else if r.parent != nil && s.ReplyAuthors[r.b.ID].ProfileID == groveAgentID {
		if parent := s.groveJobAt(r.parent.ID); parent != nil && r.b.ID == importedID("reply:"+parent.ID) {
			job = parent
		}
	}
	if menu, trailing := a.groveChangeControls(c, job); menu != nil || trailing != nil {
		return menu, trailing
	}
	if state, submitted := s.mentionSubmission(r.b.ID); submitted {
		if run := s.poweredRunAt(r.b.ID); run != nil && (state == "Running" || state == agentWaiting || len(run.Job.NoteWrites) > 0 || len(run.Job.ExternalNotes) > 0 || len(run.Job.Commands) > 0 || run.Job.WebLookups > 0) {
			return nil, func() {
				if !r.title && state != "Running" && state != agentWaiting {
					if a.threadSecondary(c.Key("run changes link"), "Run details").Clicked() {
						a.focusDaily(r.b.ID)
						c.Invalidate()
					}
				} else {
					a.agentRunControls(c, run, !r.title)
				}
			}
		}
		switch state {
		case "Queued", "Running", "Canceling", "Failed", grovePreparing, groveChecking, groveReleaseReady, grovePublishing:
			handle := "agent" // built-in task or queued hand-off
			if job != nil && !r.b.Collapsed && a.groveStatusShowing(r.b, job) {
				return nil, nil // its status row under the request already says it
			}
			if job != nil {
				handle = "grove"
			} else if record := s.agentThreadAt(r.b.ID); record != nil {
				handle = s.currentHandle(authorOfReply(record, record.Job))
			}
			return nil, func() {
				label := state
				if job != nil {
					label, _, _ = groveStatusWords(state, "")
				}
				if agentHandle.MatchString(handle) {
					label += " · @" + handle
				}
				tsCaption.on(ui.Text(c, label)).TextColor(a.th.text2)
			}
		default:
			return nil, nil
		}
	}
	handle, prompt := agentMention(text)
	if handle == "" {
		return nil, nil
	}
	if profile, ok := s.agentByHandle(handle); ok {
		handle = profile.Handle
	}
	_, _, memory := memoryRequest(prompt)
	refs := pick(memory, requestAttachments{}, a.mentionAttachments(r))
	return func(m *ui.Menu) {
		if m.Item(refs.sendLabel("Send to @" + handle)).Chosen() {
			a.queueThreadAction(c, func() { a.runSavedAgentMention(r.p, r.b, text) })
		}
	}, nil
}

func (a *app) agentSendHint(r row) string {
	profile, prompt, builtInTask, problem := a.agentMentionTarget(r, a.text)
	if problem != "" || profile.ID == "" {
		return ""
	}
	_, _, memory := memoryRequest(prompt)
	refs := pick(memory, requestAttachments{}, a.mentionAttachments(r))
	automatic := a.anchor == a.caret && a.caret == runeLen(a.text) &&
		!a.completionTakesEnter(a.text) && a.ownedAgentQuery(r).tag == "" &&
		a.automaticAgentMention(r, a.text, builtInTask, prompt)
	if automatic {
		return refs.sendLabel("↵ Send to @" + profile.Handle)
	}
	if _, submitted := a.daily.mentionSubmission(r.b.ID); !submitted {
		return refs.sendLabel("⇧⌘↵ Send to @" + profile.Handle)
	}
	return ""
}

func (a *app) updateDailyInstructionStatus(j *dailyJob) {
	p, b := a.g.block(j.Parent)
	childPage, child := a.g.block(j.Child)
	if p == nil || childPage != p || !immediateDailyChild(p, b, child) {
		return
	}
	id := importedID("status:" + j.ID)
	if j.Agent != nil && j.Agent.Project != "" && j.State == "Ready" && j.Error == "" {
		if owner, old := a.g.block(id); old != nil && owner == p && immediateDailyChild(p, child, old) &&
			old != a.editing && len(old.Children) == 0 && strings.HasPrefix(old.Content, "Grove status: ") {
			if core.ApplyOps(p.doc, []core.Op{{Op: "delete", At: p.doc.PathOf(old)}}) == nil {
				a.dailyEdit(p)
			}
		}
		return
	}
	text := "Grove status: " + a.agentVisibleState(j)
	if use := agentStatusDetails(j); use != "" {
		text += " · " + use
	}
	if j.Error != "" {
		text += " — " + j.Error
	}
	if owner, old := a.g.block(id); old != nil {
		if owner != p || !immediateDailyChild(p, child, old) || !strings.HasPrefix(old.Content, "Grove status: ") || old.Content == text {
			return
		}
		if core.ApplyOps(p.doc, []core.Op{{Op: "set_content", At: p.doc.PathOf(old), Content: text}}) != nil {
			return
		}
	} else {
		core.AppendBlock(p.doc, child, text, [2]string{"id", id})
	}
	a.dailyEdit(p)
}

func (a *app) agentVisibleState(j *dailyJob) string {
	if j.Agent == nil {
		return j.State
	}
	if proposal := j.Agent.Proposal; proposal != nil && proposal.Replacement != "" {
		_, target := a.g.block(proposal.Target)
		if proposal.Dismissed {
			return "Proposal dismissed"
		}
		if target != nil && target.Content == proposal.Replacement {
			return "Edit applied"
		}
	}
	if suggestion := j.Agent.MemorySuggestion; suggestion != nil && suggestion.Fact != "" {
		if suggestion.Dismissed {
			return "Memory suggestion dismissed"
		}
		if receipt, ok := a.daily.MemoryReceipts[j.Child]; ok {
			if _, entry := a.g.block(receipt.Entry); entry != nil && agentEntryText(entry.Content) == receipt.After {
				return "Saved to memory"
			}
			return "Memory entry changed"
		}
	}
	return j.State
}

func agentStatusDetails(j *dailyJob) string {
	run := j.Agent
	if run == nil {
		run = j.TaskAgent
	}
	if run == nil || j.Text == "" {
		return ""
	}
	var used []string
	if run.InstructionsUsed {
		used = append(used, "Instructions")
	}
	if run.MemoryCount != 0 {
		used = append(used, fmt.Sprintf("Memory (%d)", run.MemoryCount))
	}
	if run.Skill != "" {
		used = append(used, "Skill: "+run.Skill)
	}
	if run.AppName != "" {
		used = append(used, "App: "+run.AppName)
	}
	if len(run.Images) != 0 {
		used = append(used, plural(len(run.Images), "image"))
	}
	if len(run.Files) != 0 {
		used = append(used, plural(len(run.Files), "file"))
	}
	if len(used) == 0 {
		return ""
	}
	return "Used: " + strings.Join(used, " · ")
}
