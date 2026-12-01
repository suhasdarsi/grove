package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

// Attribution comes from Grove's saved run records, keyed by the generated
// reply block ID. The submitted handle is a fallback if the profile is gone.
type replyAuthor struct {
	ProfileID, Handle, LegacyLabel string
	Recovered                      bool
}

func authorOfReply(r *dailyRecord, j *dailyJob) replyAuthor {
	if j.Grove != nil {
		return replyAuthor{ProfileID: groveAgentID, Handle: "grove", LegacyLabel: "Grove"}
	}
	if r.Agent != nil && j.Agent != nil && r.Agent.ProfileID != "" {
		handle := j.Agent.Handle
		if handle == "" {
			handle, _ = agentMention(j.Agent.Mention)
		}
		return replyAuthor{ProfileID: r.Agent.ProfileID, Handle: handle, LegacyLabel: j.Agent.Label}
	}
	if r.Agent == nil && j.Agent == nil && j.Child != "" && !j.Planning && !j.SourceReview {
		return replyAuthor{ProfileID: defaultAgentID, Handle: "agent", LegacyLabel: "Codex"}
	}
	return replyAuthor{}
}

func (s *dailyState) rememberReplyAuthor(r *dailyRecord, j *dailyJob, id string, recovered bool) replyAuthor {
	if author, ok := s.ReplyAuthors[id]; ok {
		return author
	}
	author := authorOfReply(r, j)
	author.Recovered = recovered
	if author.ProfileID != "" {
		if s.ReplyAuthors == nil {
			s.ReplyAuthors = map[string]replyAuthor{}
		}
		s.ReplyAuthors[id] = author
	}
	return author
}

func (s *dailyState) readLegacyReplyAuthors() {
	for _, r := range s.Records {
		if r.Job != nil {
			s.readLegacyJobAuthor(r, r.Job)
		}
		if r.Agent != nil {
			for _, j := range r.Agent.History {
				if j != nil {
					s.readLegacyJobAuthor(r, j)
				}
			}
		}
	}
}

func (s *dailyState) readLegacyJobAuthor(r *dailyRecord, j *dailyJob) {
	if j.ID != "" && j.Text != "" {
		s.rememberReplyAuthor(r, j, importedID("reply:"+j.ID), false)
		s.rememberReplyAuthor(r, j, importedID("recover:"+j.ID), true)
	}
}

func (s *dailyState) currentHandle(author replyAuthor) string {
	if p, ok := s.agentProfileByID(author.ProfileID); ok {
		return p.Handle
	}
	return author.Handle
}

func (author replyAuthor) prefix(handle string) string {
	if !agentHandle.MatchString(handle) {
		return pick(author.Recovered, "Recovered draft: ", "Agent reply: ")
	}
	if author.Recovered {
		return "Recovered draft from @" + handle + ": "
	}
	return "@" + handle + ": "
}

func (author replyAuthor) legacyPrefix() string {
	if author.LegacyLabel == "" {
		return ""
	}
	if author.Recovered {
		return "Recovered " + author.LegacyLabel + " draft: "
	}
	return author.LegacyLabel + ": "
}

func (author replyAuthor) sourcePrefix(content string) string {
	for _, prefix := range []string{author.prefix(author.Handle), author.legacyPrefix()} {
		if prefix != "" && strings.HasPrefix(content, prefix) {
			return prefix
		}
	}
	return ""
}

func (a *app) agentTurn(b *core.Block) bool {
	if a.daily == nil {
		return false
	}
	if author, ok := a.daily.ReplyAuthors[b.ID]; ok && author.sourcePrefix(b.Content) != "" {
		return true
	}
	return a.requestHandle(b.Content) != ""
}

func (a *app) requestHandle(content string) string {
	if !strings.HasPrefix(content, "@") {
		return ""
	}
	handle, _ := agentMention(content)
	if _, ok := a.daily.agentByHandle(handle); ok {
		return handle
	}
	return ""
}

// Render the current handle while editing and saving the original text.
// Body run offsets still point into that text, even after a handle rename.
func (a *app) attributedReplyRuns(id, content string) []run {
	author, ok := a.daily.ReplyAuthors[id]
	if !ok {
		return nil
	}
	handle := a.daily.currentHandle(author)
	if !agentHandle.MatchString(handle) {
		return nil
	}
	prefix := author.prefix(handle)
	if old := author.sourcePrefix(content); old != "" {
		body := content[len(old):]
		start := len(prefix) // display prefixes are ASCII
		oldEnd := runeLen(old)
		runs := restRuns(prefix+body, a.th, a.g.resolve, a.g.supertagChip)
		out := []run{{span: ui.Span{Text: prefix, Color: a.th.link, Weight: 500}, src1: oldEnd}}
		for _, r := range runs {
			if r.src1 <= start {
				continue
			}
			if r.src0 < start {
				r.span.Text = string([]rune(r.span.Text)[start-r.src0:])
				r.src0 = start
			}
			r.src0 += oldEnd - start
			r.src1 += oldEnd - start
			out = append(out, r)
		}
		return out
	}
	return nil // respect a changed author prefix
}
