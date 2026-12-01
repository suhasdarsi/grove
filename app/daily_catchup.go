package main

import (
	"hash/fnv"
	"strconv"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// catchUpLimit is how many rows the catch-up shows before "N more on Board".
const catchUpLimit = 5

// catchUpRow is one line of Today's catch-up: a reference to a real block,
// never a copy of it. Nothing here is written to the day's Markdown.
type catchUpRow struct {
	lead   string     // the bold lead-in: a status word or a due phrase
	state  boardState // its Board state, for the lead-in's colour; due rows are ink
	due    bool
	page   *pageState
	block  *core.Block
	detail string // where it lives, or the agent's latest line
	review bool   // also listed under the Board's Needs you
}

// catchUp ranks what Today should open on, from what Grove already holds:
// the Board's Needs you (Run failed, then Ready for review), then open tasks
// due today or overdue in the order Today already carries them, then agent
// work finished and not yet opened or dismissed. No model call, no network.
// The list is built once per change of what it reads (catchUpKey) and
// reused on every other frame: building it walks every page.
func (a *app) catchUp(day string) []catchUpRow {
	key := a.catchUpKey(day)
	if a.catchUpCache.rows != nil && key == a.catchUpCache.key {
		return a.catchUpCache.rows
	}
	a.catchUpCache.key, a.catchUpCache.builds = key, a.catchUpCache.builds+1
	a.catchUpCache.rows = a.buildCatchUp(day)
	if a.catchUpCache.rows == nil {
		a.catchUpCache.rows = []catchUpRow{}
	}
	return a.catchUpCache.rows
}

// catchUpCache holds the last list built and what it was built from.
type catchUpCache struct {
	key    catchUpKey
	rows   []catchUpRow
	builds int // how many times the list was built, for tests
}

// catchUpKey is everything the list reads: the day, the graph's index
// (bumped on every save, reload and new page), the outline's structure,
// the rows opened this session, and a fingerprint of the agents' jobs,
// which change in place and have no counter of their own.
type catchUpKey struct {
	day                  string
	gen, version         int
	read, queue, replies int
	jobs                 uint64
}

func (a *app) catchUpKey(day string) catchUpKey {
	key := catchUpKey{day: day, gen: a.g.gen, version: a.version, read: len(a.taskBoard.read)}
	if s := a.daily; s != nil {
		key.queue, key.replies = len(s.queue), len(s.ReplyAuthors)
		for id, r := range s.Records {
			h := fnv.New64a()
			h.Write([]byte(id))
			if j := r.Job; j != nil {
				h.Write([]byte{0, pick[byte](j.Delivered, 1, 0), pick[byte](j.Acknowledged, 1, 0)})
				for _, f := range []string{j.ID, j.Parent, j.Child, j.State, j.Error} {
					h.Write([]byte(f))
					h.Write([]byte{0})
				}
			}
			key.jobs += h.Sum64() // order-free: map iteration order varies
		}
	}
	return key
}

func (a *app) buildCatchUp(day string) []catchUpRow {
	var waiting, failed, review, due, finished []catchUpRow
	seen := map[*core.Block]bool{}
	activity, tasks := a.boardProjectionActivity()
	for _, task := range append(tasks, a.unlistedAgentQuestions(tasks)...) {
		status := taskStatus(task)
		row := catchUpRow{lead: status, state: task.state, page: task.page, block: task.block}
		switch {
		case status == statusWaitingForYou:
			row.review, row.detail = true, questionPreview(task.question)
			if p, request := a.g.block(task.question.Child); request != nil {
				row.page, row.block = p, request
			}
		case status == statusRunFailed || status == statusReview:
			row.review = true
			row.detail = a.boardPreview(task)
		case status == statusDone && a.catchUpFinished(task, activity[task.block]):
			row.detail = task.reason
		default:
			continue
		}
		if row.detail == "" {
			row.detail = catchUpSource(task)
		}
		seen[task.block] = true
		switch status {
		case statusWaitingForYou:
			waiting = append(waiting, row)
		case statusRunFailed:
			failed = append(failed, row)
		case statusReview:
			review = append(review, row)
		default:
			finished = append(finished, row)
		}
	}
	if a.daily != nil {
		for _, item := range a.daily.items {
			if !validDate(item.Due) || item.Due > day {
				continue
			}
			p, b := a.g.block(item.ID)
			if b == nil || seen[b] || !taskOpen(b) {
				continue
			}
			seen[b] = true
			due = append(due, catchUpRow{lead: pick(item.Due < day, "Overdue", "Due today"),
				due: true, page: p, block: b, detail: p.name})
		}
	}
	return append(append(append(append(waiting, failed...), review...), due...), finished...)
}

// catchUpFinished: an agent completed the task, its result is delivered,
// and the person has neither dismissed it nor opened it this session.
func (a *app) catchUpFinished(task boardTask, act taskActivity) bool {
	j := act.job
	return j != nil && j.Delivered && !j.Acknowledged && task.reason != "" && !a.taskBoard.read[task.block.ID]
}

func catchUpSource(task boardTask) string {
	if task.actor != "" {
		return task.page.name + " · " + task.actor
	}
	return task.page.name
}

// catchUpDay is the day whose top gets the catch-up: today, and only today.
func (a *app) catchUpDay(p *pageState) bool {
	return p != nil && a.sheet == &a.note && a.zoom == nil && p.date() == a.clock().Format(dayLayout)
}

// catchUpView draws the catch-up at the top of Today: an outline parent
// ("Catch up") with ordinary bullet rows under it, in a quiet frame so it
// reads as generated. Collapsing it is the parent's arrow, as anywhere.
func (a *app) catchUpView(c *ui.Context, p *pageState) {
	th := a.th
	day := p.date()
	rows := a.catchUp(day)
	lh := tsBody.line
	if len(rows) == 0 {
		// One quiet line; no frame announcing zero.
		ui.Row(c.Key("catch up clear")).Padding(2, a.gut, 14, a.gut+bulletW+bulletGap).Children(func() {
			tsUI.on(ui.Text(c, "Nothing needs you today")).TextColor(th.text2)
		})
		return
	}
	shown := rows[:min(len(rows), catchUpLimit)]
	more := len(rows) - len(shown)
	needs := 0
	for _, r := range rows {
		if r.review {
			needs++
		}
	}
	open := !a.catchUpClosed
	ui.Column(c.Key("catch up")).Padding(2, a.gut-12, 18, a.gut-arrowW-4).Children(func() {
		frame := ui.Column(c.Key("catch up frame")).Padding(8, 12, pick(open, float32(10), 8), 4).Radius(8).
			Border(1, th.divider).Role(ui.RoleGroup).Label("Catch up")
		frame.Children(func() {
			head := ui.Row(c.Key("catch up head")).AlignItems(ui.Start).Cursor(ui.CursorPointer).Focusable().
				Role(ui.RoleDisclosure).Label("Catch up").Expanded(open)
			if open { // the guide starts under the parent's bullet, as in the outline
				head.Padding(0, 0, rowGap, 0).Draw(func(pt *ui.Painter, rc ui.Rect) {
					x, top := rc.X+arrowW+bulletW/2, rc.Y+lh/2+6
					pt.Fill(ui.Rect{X: x - 0.5, Y: top, W: 1, H: rc.Y + rc.H - top}, th.divider.Alpha(0.4), 0)
				})
			}
			hovered := head.Hovered()
			head.Children(func() {
				ui.Box(c.Key("arrow")).Size(arrowW, lh).Shrink(0).Draw(func(pt *ui.Painter, rc ui.Rect) {
					if !open || hovered {
						drawIcon(pt, rc, pick(open, "chevron-down", "chevron-right"), 14, pick(hovered, th.text2, th.text3))
					}
				})
				ui.Box(c.Key("bullet")).Size(bulletW, lh).Shrink(0).Draw(func(pt *ui.Painter, rc ui.Rect) {
					cx, cy := rc.X+bulletW/2, rc.Y+lh/2
					if !open {
						pt.Fill(ui.Rect{X: cx - 4.5, Y: cy - 4.5, W: 9, H: 9}, th.divider, 4.5)
					}
					pt.Fill(ui.Rect{X: cx - 3, Y: cy - 3, W: 6, H: 6}, pick(hovered, th.text2, th.text3), 3)
				})
				ui.Box(c).Width(bulletGap).Shrink(0)
				ui.Row(c.Key("head text")).Grow(1).Gap(8).AlignItems(ui.Baseline).MinHeight(lh).Children(func() {
					tsBody.w(600).on(ui.Text(c, "Catch up")).TextColor(th.text)
					count := strconv.Itoa(len(rows))
					if needs > 0 {
						count = strconv.Itoa(needs) + " need you · " + count + " in all"
					}
					tsCaption.on(ui.Text(c, count)).TextColor(th.text2)
				})
			})
			if head.Clicked() || head.Shortcut(0, ui.KeyEnter) || head.Shortcut(0, ui.KeySpace) {
				a.catchUpClosed = !a.catchUpClosed
				c.Invalidate()
			}
			if !open {
				return
			}
			for i, r := range shown {
				a.catchUpLine(c.Key(r.block), r, i == len(shown)-1 && more == 0)
			}
			if more > 0 {
				a.catchUpMore(c, more, rows[len(shown):])
			}
		})
	})
}

// catchUpGuide draws the parent's 1px guide down through a child row,
// including its bottom gap, so the line is continuous; on the last child
// it stops at the bullet, as in the outline.
func (a *app) catchUpGuide(el ui.Element, lh float32, last bool) ui.Element {
	guide := a.th.divider.Alpha(0.4)
	return el.Draw(func(pt *ui.Painter, rc ui.Rect) {
		x := rc.X + arrowW + bulletW/2
		h := rc.H
		if last {
			h = lh/2 - 5
		}
		pt.Fill(ui.Rect{X: x - 0.5, Y: rc.Y, W: 1, H: h}, guide, 0)
	})
}

// catchUpLine is one child row: bullet, the task's own box (it checks the
// real task off), the bold lead-in, the title and where it lives. The text
// opens the real block, zoomed, where replies and @mentions are typed.
func (a *app) catchUpLine(c *ui.Context, r catchUpRow, last bool) {
	th := a.th
	lh := tsBody.line
	title := objectiveTitle(r.block)
	a.catchUpGuide(ui.Row(c).AlignItems(ui.Start).Padding(0, 0, rowGap, 0), lh, last).Children(func() {
		ui.Box(c).Width(arrowW + 24).Shrink(0)
		ui.Box(c.Key("bullet")).Size(bulletW, lh).Shrink(0).Draw(func(pt *ui.Painter, rc ui.Rect) {
			cx, cy := rc.X+bulletW/2, rc.Y+lh/2
			pt.Fill(ui.Rect{X: cx - 3, Y: cy - 3, W: 6, H: 6}, th.text3, 3)
		})
		ui.Box(c).Width(bulletGap).Shrink(0)
		ref := row{b: r.block, p: r.page, ref: true, projected: true}
		if m := a.objectiveMarker(r.page, r.block); m != "" {
			a.objectiveCheckbox(c, ref, m, lh)
		} else if m := marker(r.block.Content); m != "" {
			a.checkbox(c, ref, m, lh)
		}
		text := ui.Row(c.Key("catch up text")).Grow(1).MinWidth(0).Gap(10).AlignItems(ui.Baseline).Radius(4).
			Cursor(ui.CursorPointer).Focusable().Role(ui.RoleLink).Label(r.lead + ": " + title).Tooltip("Open " + title).
			Transition(hoverMotion)
		if text.Hovered() {
			text.Background(th.hover)
		}
		text.Children(func() {
			ink := th.text
			if !r.due {
				ink = a.boardStatusColor(r.state)
			}
			tsBody.w(600).on(ui.Text(c, r.lead+":")).TextColor(ink).SingleLine().Shrink(0)
			tsBody.on(ui.Text(c, title)).TextColor(th.text).SingleLine().Shrink(1).MinWidth(0)
			if r.detail != "" {
				tsUI.on(ui.Text(c, firstLine(r.detail))).TextColor(th.text2).SingleLine().Grow(1).MinWidth(0)
			}
		})
		if text.Clicked() || text.Shortcut(0, ui.KeyEnter) {
			a.openCatchUp(r)
			c.Invalidate()
		}
	})
}

// openCatchUp opens the real block, zoomed, as a carried row does, and
// counts it as opened, as the Board's Needs you does.
func (a *app) openCatchUp(r catchUpRow) {
	if r.block.ID != "" {
		if a.taskBoard.read == nil {
			a.taskBoard.read = map[string]bool{}
		}
		a.taskBoard.read[r.block.ID] = true
	}
	if r.state == boardNeedsAnswer && a.daily != nil {
		a.daily.focusQuestion = r.block.ID
	}
	a.goTo = &place{p: r.page, zoom: r.page.doc.PathOf(r.block)}
}

// catchUpMore is the last child: "N more on Board". It opens the Board on
// Needs you when any hidden row is there, else on All tasks.
func (a *app) catchUpMore(c *ui.Context, n int, rest []catchUpRow) {
	th := a.th
	lh := tsBody.line
	review := false
	for _, r := range rest {
		review = review || r.review
	}
	a.catchUpGuide(ui.Row(c.Key("catch up more")).AlignItems(ui.Start), lh, true).Children(func() {
		ui.Box(c).Width(arrowW + 24 + bulletW + bulletGap).Shrink(0)
		label := strconv.Itoa(n) + " more on Board"
		link := tsBody.w(500).on(ui.Text(c, label)).TextColor(th.link).
			Cursor(ui.CursorPointer).Focusable().Role(ui.RoleLink).Label(label)
		if link.Hovered() {
			link.TextColor(th.linkHover)
		}
		if link.Clicked() || link.Shortcut(0, ui.KeyEnter) {
			a.taskBoard.allTasks = !review
			a.taskBoard.selected = ""
			a.goTo = &place{board: true}
			c.Invalidate()
		}
	})
}
