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
	if s.action != nil {
		fn := s.action
		s.action = nil
		fn()
	}
	if s.picking != nil {
		select {
		case path := <-s.picking:
			s.picking = nil
			if path != "" {
				a.setDailyFeed(path)
			}
		default:
		}
	}
	if s.login != nil {
		select {
		case err := <-s.login:
			s.login = nil
			if err != nil {
				a.notice = err.Error()
			} else {
				a.notice = "Codex sign-in finished"
			}
		default:
		}
	}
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
	if s.finished != nil || s.picking != nil || s.login != nil || s.planning != nil {
		c.After(100 * time.Millisecond)
	}
	day := a.clock().Format(dayLayout)
	a.refreshDaily(day, poll)
	if poll || s.recover {
		s.recover = false
		a.recoverDailyReplies()
	}
	if s.active == "" && s.planning == nil && len(s.queue) > 0 {
		next := s.queue[0]
		s.queue = s.queue[1:]
		a.startDaily(next.Parent, next.Text, next.Child)
		if s.finished != nil || len(s.queue) > 0 {
			c.After(100 * time.Millisecond)
		}
	}
}

func (a *app) setDailyFeed(path string) {
	s := a.daily
	if path != "" {
		if _, err := readTaskFeed(path); err != nil {
			a.notice = "Choose a readable version 1 JSON task feed."
			return
		}
	}
	previous := s.Feed
	s.Feed = path
	if err := s.persist(); err != nil {
		s.Feed = previous
		a.notice = err.Error()
		return
	}
	s.force = true
	s.loadedFeed = ""
	s.feedError = ""
}

func (a *app) dailySettings(c *ui.Context) {
	s := a.daily
	if s == nil {
		return
	}
	tsCaption.on(ui.Text(c, "Daily actions")).TextColor(a.th.text2).Padding(10, 0, 2, 0)
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		if a.button(c, "daily feed", pick(s.Feed == "", "Choose task feed…", "Change task feed…"), false).Clicked() && a.pickFeed != nil && s.picking == nil {
			s.picking = make(chan string, 1)
			ch := s.picking
			go func() { ch <- a.pickFeed() }()
			c.Invalidate()
		}
		if s.Feed != "" && a.button(c, "daily feed off", "Remove feed", false).Clicked() {
			a.queueDaily(c, func() { a.setDailyFeed("") })
		}
	})
	if s.Feed != "" {
		tsUI.on(ui.Text(c, filepath.Base(s.Feed))).TextColor(a.th.text2).SingleLine()
	}
	if s.feedError != "" {
		tsUI.on(ui.Text(c, s.feedError)).TextColor(a.th.canceledText)
	}
	if s.path == "" {
		tsUI.on(ui.Text(c, "Daily action storage is unavailable")).TextColor(a.th.canceledText)
		return
	}
	tsUI.on(ui.Text(c, "Only the selected task and its notes are sent to Codex.")).TextColor(a.th.text2)
	ui.Row(c).Gap(6).Children(func() {

		if a.button(c, "daily sign in", pick(s.login == nil, "Sign in to Codex…", "Signing in…"), false).Clicked() && s.login == nil {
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
		return
	}
	if err := a.open(p); err != nil {
		a.notice = "Could not open the source task."
		return
	}
	p, b = a.g.block(id)
	if b == nil || !taskOpen(b) {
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
	if r.Job != nil && (r.Job.State == "Failed" || r.Job.Text != "" && !r.Job.Delivered) {
		a.notice = "Resolve the earlier Codex result first."
		return
	}
	replyHash := fmt.Sprintf("%x", sha256.Sum256([]byte(childID+"\x00"+text)))
	if r.Replies[replyHash] {
		return
	}
	if err := a.dailySave(p); err != nil {
		a.notice = "Could not save the source task before starting Codex."
		return
	}
	task := taskContext(b)
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(task)))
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
	j := &dailyJob{
		ID: newUUID(), Parent: id, Child: childID, Input: instruction + "\n\nTask context:\n" + task,
		ReviewRequired: actionNeedsReview(prompt) || actionNeedsReview(taskTitle(b)),
	}
	oldJob, oldStarted := r.Job, r.Started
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
		r.Job, r.Started = oldJob, oldStarted
		a.notice = err.Error()
	}
}

func (a *app) launchDaily(r *dailyRecord) error {
	s := a.daily
	if s.active != "" || s.planning != nil || r.Job == nil || r.Job.Text != "" {
		return errors.New("There is already a Codex run or a saved result")
	}
	j := r.Job
	j.State, j.Error = "Running", ""
	if err := s.persist(); err != nil {
		j.State, j.Error = "Failed", err.Error()
		return err
	}
	a.version++
	bridge, err := s.buildBridge()
	if err != nil {
		j.State, j.Error = "Failed", err.Error()
		a.updateDailyInstructionStatus(j)
		return s.persist()
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.active, s.cancel, s.finished = j.Parent, cancel, make(chan codexResult, 1)
	ch, job, thread, checkpoint := s.finished, *j, r.Thread, s.checkpoint(j.ID)
	a.updateDailyInstructionStatus(j)
	go func() { ch <- bridge.run(ctx, job, thread, checkpoint) }()
	return nil
}

func (a *app) finishDaily(result codexResult) {
	s := a.daily
	r := s.Records[s.active]
	s.cancel()
	s.active, s.cancel, s.finished = "", nil, nil
	if result.Thread != "" {
		r.Thread = result.Thread
	}
	j := r.Job
	if result.Err != nil {
		j.State, j.Error = "Failed", result.Err.Error()
	} else {
		j.State, j.Text = result.State, result.Text
		if j.ReviewRequired && j.State == "Ready" {
			// External actions remain reviewable drafts.
			j.State = "Needs your review"
		}
	}
	if err := s.persist(); err != nil {
		a.notice = "Could not save the Codex result locally: " + err.Error()
	} else {
		if j.Text != "" {
			a.deliverDaily(j)
		}
		a.updateDailyInstructionStatus(j)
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
		if j.State == "Running" && s.active != id {
			j.State, j.Error = "Failed", "Grove closed during the Codex turn. Retry checks its saved status first."
			a.updateDailyInstructionStatus(j)
			if err := s.persist(); err != nil {
				a.notice = err.Error()
			}
			a.version++
		}
		if j.Text != "" && !j.Delivered {
			a.deliverDaily(j)
		}
	}
}

func (a *app) deliverDaily(j *dailyJob) {
	s := a.daily
	// Store the provider result before touching Markdown. A stable Grove
	// block ID makes the insertion idempotent if the process stops here.
	p, b := a.g.block(j.Parent)
	if b == nil {
		const message = "Task was deleted. The result is saved locally."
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
	if _, reply := a.g.block(id); reply == nil {
		parent := b
		if childPage, child := a.g.block(j.Child); childPage == p && child != nil && withinBlock(p, b, child) {
			parent = child
		}
		appendDraft(p, parent, id, "Codex: ", j.Text)
		a.dailyEdit(p)
	}
	if err := a.dailySave(p); err != nil {
		j.Error = "Could not save the reply to the task."
		return
	}
	j.Error, j.Delivered = "", true
	if err := s.persist(); err != nil {
		a.notice = err.Error()
	}
	a.version++
}

func (a *app) dailyVisible(p *pageState) bool {
	s := a.daily
	return s != nil && a.sheet == &a.note && p.date() != "" && p.date() == s.today && (len(s.items) > 0 || len(s.statusIDs()) > 0 || s.feedError != "")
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
		if s.Records[id].Job.State == "Needs your review" {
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

func (a *app) recoverDeletedDaily(j *dailyJob) {
	p := a.g.page(a.g.dayName(a.daily.today))
	if err := a.open(p); err != nil {
		a.notice = "Could not open Today for recovery."
		return
	}
	id := importedID("recover:" + j.ID)
	if _, b := a.g.block(id); b == nil {
		appendDraft(p, nil, id, "Recovered Codex draft: ", j.Text)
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
	a.daily.recover = true
}

func (a *app) stopDailyFeature() {
	if a.daily == nil {
		return
	}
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
	reply := core.AppendBlock(p.doc, parent, prefix+head, [2]string{"id", id})
	for _, line := range strings.Split(rest, "\n") {
		if strings.TrimSpace(line) != "" {
			core.AppendBlock(p.doc, reply, line)
		}
	}
}
