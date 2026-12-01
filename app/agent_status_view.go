package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

// statusPrefix starts the saved status line under an agent request. The
// saved text keeps it (other readers find status rows by it); the outline
// draws the line as "@handle · State" instead.
const statusPrefix = "Grove status: "

// agentStatus is a saved status line split into its parts.
type agentStatus struct {
	state, used, err string
}

func parseAgentStatus(content string) (agentStatus, bool) {
	rest, ok := strings.CutPrefix(content, statusPrefix)
	if !ok {
		return agentStatus{}, false
	}
	var s agentStatus
	rest, s.err, _ = strings.Cut(rest, " — ")
	s.state, s.used, _ = strings.Cut(rest, " · Used: ")
	if s.used != "" {
		s.used = "Used: " + s.used
	}
	return s, true
}

// quietStatus is a finished status row the outline leaves out: the reply
// below the request already says the run is done.
func (a *app) quietStatus(b *core.Block) bool {
	if b == a.editing || len(b.Children) != 0 {
		return false
	}
	s, ok := parseAgentStatus(b.Content)
	return ok && s.state == "Ready" && s.err == ""
}

// statusRuns draws a status row as the agent's handle in link colour and
// its state in secondary text; what the run used moves to a tooltip.
func (a *app) statusRuns(b *core.Block) []run {
	s, ok := parseAgentStatus(b.Content)
	if !ok || a.daily == nil {
		return nil
	}
	handle, grove := "Grove", false
	var groveJob *dailyJob
	if i, ok := a.rowOf[b]; ok && i < len(a.rows) && a.rows[i].parent != nil {
		if job := a.daily.groveJobAt(a.rows[i].parent.ID); job != nil {
			handle, grove, groveJob = "@grove", true, job
		} else if h := a.requestHandle(a.rows[i].parent.Content); h != "" {
			handle = "@" + h
		}
	}
	n := runeLen(b.Content)
	head := runeLen(statusPrefix)
	if grove { // a Grove's-code run says what it is doing in plain words
		words, reason, failed := groveStatusWords(s.state, s.err)
		if a.groveFrameShowing(groveJob) { // the frame below carries the detail
			reason = ""
			if s.state == grovePublishing && a.groveReleaseVer != "" {
				words = "Publishing Grove " + a.groveReleaseVer
			}
		}
		runs := []run{
			{span: ui.Span{Text: handle, Color: a.th.link, Weight: 500}, src1: head},
			{span: ui.Span{Text: " · ", Color: a.th.text2}, src0: head, src1: head},
			{span: ui.Span{Text: words, Color: pick(failed, a.th.canceledText, a.th.text2)}, src0: head, src1: n},
		}
		if reason != "" {
			runs = append(runs, run{span: ui.Span{Text: " — " + reason, Color: a.th.text2}, src0: n, src1: n})
		}
		return runs
	}
	text := " · " + s.state
	if s.err != "" {
		text += " — " + s.err
	}
	return []run{
		{span: ui.Span{Text: handle, Color: a.th.link, Weight: 500}, src1: head},
		{span: ui.Span{Text: text, Color: a.th.text2}, src0: head, src1: n},
	}
}

// turnTooltip is the quiet detail of an agent turn: what the run used, read
// from the status row of the request the block answers or reports on.
func (a *app) turnTooltip(b *core.Block) string {
	if a.daily == nil {
		return ""
	}
	used := a.turnUsed(b)
	if i, ok := a.rowOf[b]; ok && i < len(a.rows) && a.rows[i].parent != nil {
		if run := a.daily.poweredRunAt(a.rows[i].parent.ID); run != nil {
			return strings.TrimSpace(workedOn(run.Job.Access) + "\n" + used)
		}
	}
	return used
}

func (a *app) turnUsed(b *core.Block) string {
	if s, ok := parseAgentStatus(b.Content); ok {
		return s.used
	}
	if _, ok := a.daily.ReplyAuthors[b.ID]; !ok {
		return ""
	}
	i, ok := a.rowOf[b]
	if !ok || i >= len(a.rows) || a.rows[i].parent == nil {
		return ""
	}
	for _, sib := range a.rows[i].parent.Children {
		if s, ok := parseAgentStatus(sib.Content); ok {
			return s.used
		}
	}
	return ""
}
