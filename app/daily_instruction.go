package main

import (
	"strings"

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
	if s == nil || s.path == "" || s.input.block != r.b || !s.input.typed || s.input.pasted || r.parent == nil || !immediateDailyChild(r.p, r.parent, r.b) {
		return
	}
	if strings.TrimSpace(s.input.before) == strings.TrimSpace(text) {
		return
	}
	if _, legacy := agentInstruction(text); !legacy {
		a.submitNamedAgent(r, text)
		return
	}
	if !taskOpen(r.parent) {
		return
	}
	if _, wasMention := agentInstruction(s.input.before); wasMention {
		record := s.Records[r.parent.ID]
		if record == nil || !record.Submitted[r.b.ID] {
			return // a loaded or pasted mention never becomes an instruction
		}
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

func (a *app) updateDailyInstructionStatus(j *dailyJob) {
	p, b := a.g.block(j.Parent)
	childPage, child := a.g.block(j.Child)
	if p == nil || childPage != p || !immediateDailyChild(p, b, child) {
		return
	}
	id := importedID("status:" + j.ID)
	text := "Grove status: " + j.State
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
