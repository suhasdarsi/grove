package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/url"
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
	if s.finished != nil || s.picking != nil || s.login != nil {
		c.After(100 * time.Millisecond)
	}
	day := a.clock().Format(dayLayout)
	a.refreshDaily(day, poll)
	if poll || s.recover {
		s.recover = false
		a.recoverDailyReplies()
	}
	if s.Auto && s.active == "" && s.path != "" {
		for _, t := range s.suggestions() {
			if t.Group == "agent" && !t.Imported {
				a.startDaily(t.ID, "", "")
				break
			}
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
		if a.button(c, "daily auto", pick(s.Auto, "Automatic preparation on", "Automatic preparation off"), s.Auto).Clicked() {
			a.queueDaily(c, func() {
				s.Auto = !s.Auto
				if err := s.persist(); err != nil {
					s.Auto = !s.Auto
					a.notice = err.Error()
				}
			})
		}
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

func (a *app) startDaily(id, prompt, childID string) {
	explicit := childID != ""
	s := a.daily
	if s.path == "" || s.active != "" {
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
	if explicit {
		childPage, child := a.g.block(childID)
		if child == nil || childPage != p || !withinBlock(p, b, child) {
			return
		}
	}
	r := s.record(id)
	if r.Job != nil && (r.Job.State == "Failed" || r.Job.Text != "" && !r.Job.Delivered) {
		a.notice = "Resolve the earlier Codex result first."
		return
	}
	var replyHash string
	if explicit {
		replyHash = fmt.Sprintf("%x", sha256.Sum256([]byte(childID+"\x00"+prompt)))
		if r.Replies[replyHash] {
			return
		}
	}
	if a.editing == b || a.editing != nil && withinBlock(p, b, a.editing) {
		a.syncText(a.text)
	}
	context := taskContext(b)
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(context)))
	if !explicit {
		eligible := slices.ContainsFunc(s.items, func(t dailyTask) bool {
			return t.ID == id && t.Hash == hash && t.Group == "agent"
		})
		group, _ := classifyTask(taskTitle(b), s.Imported[id] || property(b, "grove-source-id") != "")
		if !eligible || group != "agent" || r.Started == hash || r.Dismissed == hash {
			return
		}
	}

	if err := a.dailySave(p); err != nil {
		a.notice = "Could not save the source task before starting Codex."
		return
	}
	// Capture only the chosen task's text and (when explicit) the chosen
	// nested instruction. URLs and other text are never granted as tools.
	instruction := "Prepare this next step from the task context."
	if explicit {
		instruction = "User instruction: " + trimRunes(prompt, 4000)
	}
	j := &dailyJob{ID: newUUID(), Parent: id, Child: childID, Input: instruction + "\n\nTask context:\n" + context, Explicit: explicit}
	oldJob, oldStarted := r.Job, r.Started
	r.Job, r.Started = j, hash
	if explicit {
		if r.Replies == nil {
			r.Replies = map[string]bool{}
		}
		r.Replies[replyHash] = true
	}
	if err := a.launchDaily(r); err != nil {
		delete(r.Replies, replyHash)
		r.Job, r.Started = oldJob, oldStarted
		a.notice = err.Error()
	}
}

func (a *app) launchDaily(r *dailyRecord) error {
	s := a.daily
	if s.active != "" || r.Job == nil || r.Job.Text != "" {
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
		return s.persist()
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.active, s.cancel, s.finished = j.Parent, cancel, make(chan codexResult, 1)
	ch, job, thread, checkpoint := s.finished, *j, r.Thread, s.checkpoint(j.ID)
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
		if j.Explicit && j.State == "Ready" {
			// A human-started reply is still a draft under the task.
			j.State = "Needs your review"
		}
	}
	if err := s.persist(); err != nil {
		a.notice = "Could not save the Codex result locally: " + err.Error()
	} else if j.Text != "" {
		a.deliverDaily(j)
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

func (a *app) actionButton(c *ui.Context, key, label string, fn func()) {
	if a.button(c, key, label, false).Role(ui.RoleButton).Clicked() {
		a.queueDaily(c, fn)
	}
}

func (a *app) dailyView(c *ui.Context, p *pageState) {
	s, th := a.daily, a.th
	ui.Column(c).Padding(4, a.gut, 12, a.gut).Gap(5).Children(func() {
		tsH2.on(ui.Text(c, "Action items")).TextColor(th.text)
		if s.feedError != "" {
			tsUI.on(ui.Text(c, s.feedError)).TextColor(th.canceledText)
		}
		suggestions := s.suggestions()
		for _, grp := range []struct{ Key, Label string }{{"agent", "Agent can handle"}, {"review", "Needs your review"}} {
			has := slices.ContainsFunc(suggestions, func(t dailyTask) bool { return t.Group == grp.Key })
			if grp.Key == "review" {
				has = has || len(s.reviewIDs()) > 0
			}
			if !has {
				continue
			}
			if grp.Key == "review" && len(s.reviewIDs()) > 0 {
				count := len(s.reviewIDs())
				a.actionButton(c, "review toggle", fmt.Sprintf("Needs your review (%d pending)", count), func() {
					s.ReviewClosed = !s.ReviewClosed
					if err := s.persist(); err != nil {
						a.notice = err.Error()
					}
				})
			} else {
				tsCaption.on(ui.Text(c, grp.Label)).TextColor(th.text2)
			}
			for _, t := range suggestions {
				if t.Group != grp.Key {
					continue
				}
				ui.Column(c.Key(t.ID)).Gap(2).Children(func() {
					author, _ := a.g.block(t.ID)
					if author != p {
						a.dailyReference(c, t)
					}
					tsUI.on(ui.Text(c, t.Plan)).TextColor(th.text2)
					ui.Row(c).Gap(6).Children(func() {
						if t.Group == "agent" && s.active == "" {
							a.actionButton(c, "run", "Run", func() { a.startDaily(t.ID, "", "") })
						}
						if t.Group == "review" || author == p {
							a.actionButton(c, "open", "Open task", func() { a.focusDaily(t.ID) })
						}
						a.actionButton(c, "dismiss", "Dismiss", func() {
							s.record(t.ID).Dismissed = t.Hash
							s.force = true
							if err := s.persist(); err != nil {
								a.notice = err.Error()
							}
						})
					})
				})
			}
			if grp.Key == "review" && !s.ReviewClosed {
				for _, id := range s.reviewIDs() {
					a.dailyStatus(c.Key(id), id)
				}
			}
		}
		for _, id := range s.statusIDs() {
			if s.Records[id].Job.State != "Needs your review" {
				a.dailyStatus(c.Key(id), id)
			}
		}
		for _, t := range s.items {
			if slices.ContainsFunc(suggestions, func(other dailyTask) bool { return t.ID == other.ID }) {
				continue
			}
			author, _ := a.g.block(t.ID)
			if author != p && !slices.Contains(s.statusIDs(), t.ID) {
				a.dailyReference(c, t)
			}
		}
	})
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

func (a *app) dailyReference(c *ui.Context, t dailyTask) {
	runs := []run{{
		span: ui.Span{Text: t.Title, Color: a.th.link, Weight: 500},
		src1: runeLen(t.Title), target: t.ID, kind: tokBlockRef,
	}}
	el, _, clicked := a.linkText(c, t.ID, t.ID, runs, tsBody.size, tsBody.lh())
	el.Role(ui.RoleButton)
	if clicked {
		a.queueDaily(c, func() { a.focusDaily(t.ID) })
	}
}

func (a *app) dailyLink(c *ui.Context, id, title string) {
	t := tsBody.on(ui.Text(c, title)).TextColor(a.th.link).Cursor(ui.CursorPointer)
	if t.Clicked() {
		a.queueDaily(c, func() { a.focusDaily(id) })
	}
}

func (a *app) focusDaily(id string) {
	if p, b := a.g.block(id); b != nil {
		a.navigate(place{p: p, zoom: p.doc.PathOf(b)})
	}
}

func (a *app) dailyStatus(c *ui.Context, id string) {
	s := a.daily
	r := s.Records[id]
	j := r.Job
	_, b := a.g.block(id)
	title := "Deleted task"
	if b != nil {
		title = taskTitle(b)
	}
	ui.Column(c).Gap(3).Children(func() {
		tsUI.on(ui.Text(c, j.State)).TextColor(a.th.text2)
		if b != nil {
			a.dailyLink(c, id, title)
		} else {
			tsUI.on(ui.Text(c, title)).TextColor(a.th.text)
		}
		if j.Error != "" {
			tsUI.on(ui.Text(c, j.Error)).TextColor(a.th.canceledText)
		}
		if j.Text != "" && (j.State == "Needs your review" || b == nil) {
			tsUI.on(ui.Text(c, trimRunes(j.Text, 500))).TextColor(a.th.text)
		}
		ui.Row(c).Gap(6).Children(func() {
			switch {
			case j.State == "Running" && s.active == id:
				a.actionButton(c, "cancel", "Cancel", func() {
					if s.cancel != nil {
						s.cancel()
					}
				})
			case j.State == "Failed" && s.active == "":
				a.actionButton(c, "retry", "Retry", func() {
					if err := a.launchDaily(r); err != nil {
						a.notice = err.Error()
					}
				})
			case b == nil && j.Text != "":
				a.actionButton(c, "recover", "Recover to Today", func() { a.recoverDeletedDaily(j) })
			case j.Text != "":
				a.actionButton(c, "ack", "Dismiss result", func() {
					j.Acknowledged = true
					if err := s.persist(); err != nil {
						a.notice = err.Error()
					}
					a.version++
				})
			}
		})
	})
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

// The focused task uses ordinary child blocks for conversation. The
// button is an explicit action on a selected or currently edited child.
func (a *app) dailyReplyHeader(c *ui.Context) {
	s := a.daily
	if s == nil || s.path == "" || a.zoom == nil || !taskOpen(a.zoom) {
		return
	}
	if source := property(a.zoom, "source"); source != "" && a.openDailyURL != nil {
		u, err := url.Parse(source)
		if err == nil && u.Host != "" && u.User == nil && (u.Scheme == "https" || u.Scheme == "http") {
			a.actionButton(c, "source", "Open source", func() { a.openDailyURL(source) })
		}
	}
	if r := s.Records[a.zoom.ID]; r != nil && r.Job != nil {
		a.dailyStatus(c.Key("task status"), a.zoom.ID)
	}
	b := a.selHead
	if a.editing != nil && a.editIn == a.sheet {
		b = a.editing
	}
	root := a.zoom
	if b == nil || !withinBlock(a.shown, root, b) || s.active != "" {
		return
	}
	content := strings.TrimSpace(b.Content)
	if content == "" || strings.HasPrefix(content, "Grove suggestion: ") || strings.HasPrefix(content, "Codex: ") {
		return
	}
	a.actionButton(c, "reply codex", "Send instruction to Codex", func() {
		p := a.note.shown
		if a.editing == b {
			a.syncText(a.text)
		}
		id := a.blockID(acItem{p: p, b: root})
		if !withinBlock(p, root, b) {
			return
		}
		if childID := a.blockID(acItem{p: p, b: b}); id != "" && childID != "" {
			a.startDaily(id, strings.TrimSpace(b.Content), childID)
		}
	})
}

func (a *app) startDailyFeature() {
	a.daily = newDaily(a.dir)
	a.daily.recover = true
}

func (a *app) stopDailyFeature() {
	if a.daily != nil && a.daily.cancel != nil {
		a.daily.cancel()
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
