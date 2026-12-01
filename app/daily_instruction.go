package main

import (
	"fmt"
	"os"
	"strings"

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

// A mention in Markdown is inert. The editor must observe typed input in
// this editing session and then receive an unmodified Enter at the end.
func (a *app) submitDailyInstruction(r row, text string) {
	s := a.daily
	if s == nil || s.path == "" || s.input.block != r.b || !s.input.typed || s.input.pasted ||
		strings.TrimSpace(s.input.before) == strings.TrimSpace(text) {
		return
	}
	a.submitAgentMention(r, text, false)
}

func agentMention(text string) (handle, prompt string) {
	if prompt, builtIn := agentInstruction(text); builtIn {
		return "agent", prompt
	}
	return namedAgentMention(text)
}

func (a *app) submitAgentMention(r row, text string, manual bool) {
	s := a.daily
	handle, prompt := agentMention(text)
	if handle == "" {
		return
	}
	if r.parent == nil || r.b.Pre || r.parent.Pre || !immediateDailyChild(r.p, r.parent, r.b) {
		if manual {
			a.notice = "Put the agent mention in a child block under the note or task it should use."
		}
		return
	}
	profile, known := s.agentByHandle(handle)
	if !known {
		if manual {
			a.notice = "No agent named @" + handle + ". Check the handle in Agents."
		}
		return
	}
	if profile.Archived {
		a.notice = "That agent is archived."
		return
	}
	builtInTask := profile.ID == defaultAgentID && taskOpen(r.parent)
	_, _, memory := memoryRequest(prompt)
	if !manual {
		before, _ := agentMention(s.input.before)
		taskRecord := s.Records[r.parent.ID]
		taskRevision := builtInTask && !memory && before == "agent" && taskRecord != nil && taskRecord.Submitted[r.b.ID]
		if before != "" && !taskRevision {
			return // A saved mention stays inert without an explicit action.
		}
	}
	if profile.ID == defaultAgentID && !builtInTask && !memory && marker(r.parent.Content) != "" {
		if manual {
			a.notice = "Put @agent under an open task or an ordinary block."
		}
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
		if next == queued {
			return
		}
	}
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
	a.notice = ""
	if a.daily.path == "" {
		a.notice = "Agent run history is unavailable. Reopen Grove before trying again."
		return
	}
	if a.editing != nil {
		a.syncText(a.text)
		a.stopEditing()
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
	if err := a.dailySave(p); err != nil {
		a.notice = "Could not save the mention’s note."
		return
	}
	a.submitAgentMention(row{p: p, b: b, parent: parent}, expected, true)
}

// Agent mentions have a quiet explicit action for saved text, including
// input methods that do not generate the editor's typed-input event.
func (a *app) agentMentionControls(c *ui.Context, r row) (func(*ui.Menu), func()) {
	if a.daily == nil || r.projected {
		return nil, nil
	}
	text := r.b.Content
	if handle, _ := agentMention(text); handle == "" {
		return nil, nil
	}
	if state, submitted := a.daily.mentionSubmission(r.b.ID); submitted {
		switch state {
		case "Queued", "Running", "Canceling", "Failed":
			return nil, func() { tsCaption.on(ui.Text(c, state)).TextColor(a.th.text2) }
		default:
			return nil, nil
		}
	}
	run := func() { a.queueThreadAction(c, func() { a.runSavedAgentMention(r.p, r.b, text) }) }
	menu := func(m *ui.Menu) {
		if m.Item("Run agent").Chosen() {
			run()
		}
	}
	trailing := func() {
		link := tsCaption.on(ui.Text(c.Key("run agent"), "Run agent")).SingleLine().Shrink(0).
			TextColor(a.th.link).Role(ui.RoleButton).Focusable().Cursor(ui.CursorPointer).
			Tooltip("Run this saved agent mention")
		if link.Clicked() || link.Shortcut(0, ui.KeyEnter) {
			run()
		}
	}
	return menu, trailing
}

func (a *app) updateDailyInstructionStatus(j *dailyJob) {
	p, b := a.g.block(j.Parent)
	childPage, child := a.g.block(j.Child)
	if p == nil || childPage != p || !immediateDailyChild(p, b, child) {
		return
	}
	id := importedID("status:" + j.ID)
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
	if len(used) == 0 {
		return ""
	}
	return "Used: " + strings.Join(used, " · ")
}
