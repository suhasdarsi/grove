package main

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"grove/core"

	"github.com/egoist/mygo/ui"
)

const taskReopened = "grove-task-reopened"

type taskBoardView struct {
	search, status, agent, source, selected string
	reason, dependencySearch                string
	newTitle                                string
	creating, allTasks, taskSettings        bool // the zero Board opens on Needs you
	lanes                                   [len(boardLaneNames)]ui.ListState
	scroll                                  ui.ScrollState
	review                                  ui.ListState
	read                                    map[string]bool // Needs you rows opened this session
}

var boardLaneNames = [...]string{"To do", "In progress", "Needs attention", "Done"}

func boardLane(state boardState) int {
	switch state {
	case boardClaimed:
		return 1
	case boardBlocked, boardFailed, boardNeedsAnswer:
		return 2
	case boardCompleted, boardCanceled:
		return 3
	default:
		return 0
	}
}

func (a *app) taskBoardScreen(c *ui.Context) {
	board, th := &a.taskBoard, a.th
	all := a.boardProjection()
	var lanes [len(boardLaneNames)][]boardTask
	needsReview := a.unlistedAgentQuestions(all)
	var sources []string
	seen := map[string]bool{}
	search := strings.ToLower(strings.TrimSpace(board.search))
	for i := range all {
		task := &all[i]
		if needsYouRank(*task) < 3 {
			needsReview = append(needsReview, *task)
		}
		if !seen[task.page.name] {
			seen[task.page.name] = true
			sources = append(sources, task.page.name)
		}
		if board.source != "" && board.source != task.page.name ||
			board.status != "" && board.status != taskStatus(*task) ||
			board.agent != "" && board.agent != task.assignee && board.agent != task.actor {
			continue
		}
		haystack := strings.ToLower(strings.Join([]string{objectiveTitle(task.block), task.page.name, task.assignee, task.actor, strings.Join(task.labels, " ")}, " "))
		if strings.Contains(haystack, search) {
			lane := boardLane(task.state)
			lanes[lane] = append(lanes[lane], *task)
		}
	}
	slices.SortStableFunc(needsReview, func(x, y boardTask) int {
		return needsYouRank(x) - needsYouRank(y)
	})
	slices.Sort(sources)
	width, _ := c.Size()
	if !a.sideHidden {
		width -= sidebarW
	}
	if len(a.pane) > 0 {
		width -= a.paneW
	}
	clear := !board.allTasks && len(needsReview) == 0
	ui.Column(c.Key("board main")).Grow(1).MinWidth(0).Padding(14, 16, 12, 16).Gap(10).Children(func() {
		ui.Row(c.Key("board heading")).AlignItems(ui.Center).Gap(8).Children(func() {
			tsTitle.on(ui.Text(c, "Board")).TextColor(th.text).Grow(1)
			if !clear {
				a.boardNewTaskButton(c)
			}
		})
		a.boardViewTabs(c, len(needsReview), len(all), sources)
		if board.creating && !clear {
			a.boardCreateView(c)
		}
		if !board.allTasks {
			a.boardReviewView(c, needsReview)
			return
		}
		if len(all) == 0 {
			tsUI.on(ui.Text(c, "Tasks from your outlines will appear here.")).TextColor(th.text2)
		}
		// Lanes keep a readable card width; narrower windows scroll them.
		laneWidth := max(boardLaneMin, (width-32-10*float32(len(lanes)-1))/float32(len(lanes)))
		ui.ScrollHorizontal(c.Key("board lanes")).Grow(1).MinWidth(0).Gap(10).Padding(0, 0, 10, 0).
			AlignItems(ui.Stretch).TrackScroll(&board.scroll).Children(func() {
			for i, tasks := range lanes {
				a.boardLaneView(c.Key(boardLaneNames[i]), i, laneWidth, tasks)
			}
		})
	})
}

// boardLaneMin keeps a card's title, status and handle on readable lines.
const boardLaneMin = 216

// boardViewTabs is the tab row: the two views with their counts on the
// left, the current view's filters at its right end.
func (a *app) boardViewTabs(c *ui.Context, waiting, total int, sources []string) {
	board, th := &a.taskBoard, a.th
	// With the task pane open the Board is too narrow for the filters beside
	// the tabs, so they move to their own line under them.
	below := board.allTasks && board.selected != ""
	ui.Row(c.Key("board views")).Height(42).AlignItems(ui.End).Gap(14).BorderWidth(0, 0, 1, 0).BorderColor(th.divider).
		Children(func() {
			ui.Row(c.Key("board tabs")).Role(ui.RoleTabList).Gap(14).Shrink(0).Children(func() {
				tab := func(label string, review bool, count int) {
					active := board.allTasks != review
					item := ui.Column(c.Key(label)).Gap(4).Cursor(ui.CursorPointer).Focusable().Role(ui.RoleTab).
						Label(label).AccessSelected(active)
					item.Children(func() {
						ui.Row(c.Key("tab label")).Padding(4, 3, 3, 3).Gap(6).AlignItems(ui.Baseline).Children(func() {
							tsUI.w(pick(active, 600, 400)).on(ui.Text(c, label)).TextColor(pick(active, th.text, th.text2))
							if count != 0 {
								tsCaption.on(ui.Text(c, strconv.Itoa(count))).TextColor(th.text2)
							}
						})
						ui.Box(c).Height(2).Background(pick(active, th.accent, th.surface.Alpha(0)))
					})
					if (item.Clicked() || item.Shortcut(0, ui.KeyEnter) || item.Shortcut(0, ui.KeySpace)) && !active {
						board.allTasks = !review
						board.selected = ""
						board.creating = false
						c.Invalidate()
					}
				}
				tab("Needs you", true, waiting)
				tab("All tasks", false, total)
			})
			ui.Box(c).Grow(1)
			if board.allTasks && !below {
				a.boardFilters(c, sources)
			}
		})
	if below {
		ui.Row(c.Key("board filters below")).PaddingY(8).Children(func() { a.boardFilters(c, sources) })
	}
}

// boardReviewView is Needs you: a flat, ranked inbox on the page surface.
// Each row is an unread dot, the source, the bold title with a muted
// preview, and the status word in a trailing column.
func (a *app) boardReviewView(c *ui.Context, tasks []boardTask) {
	board, th := &a.taskBoard, a.th
	if len(tasks) == 0 {
		ui.Column(c.Key("review clear")).Gap(10).Padding(6, 0, 0, 0).Children(func() {
			tsUI.on(ui.Text(c, "Nothing needs you")).TextColor(th.text2)
			a.boardCreateView(c)
		})
		return
	}
	width, _ := c.Size()
	sourceW := float32(pick(width < 760, 0, 150))
	board.review.Key = func(i int) any { return tasks[i].block }
	ui.List(c.Key("tasks needing review"), &board.review, len(tasks), func(i int) {
		task := tasks[i]
		title := objectiveTitle(task.block)
		if task.question != nil {
			if _, request := a.g.block(task.question.Child); request != nil {
				title = request.Content
			}
		}
		status := taskStatus(task)
		row := ui.Row(c.Key("review task")).Height(40).PaddingX(8).Gap(10).AlignItems(ui.Center).Radius(6).
			BorderWidth(0, 0, 1, 0).BorderColor(th.divider).Cursor(ui.CursorPointer).Focusable().Role(ui.RoleButton).
			Label("Manage " + title).Transition(hoverMotion)
		if row.Hovered() || board.selected != "" && board.selected == task.block.ID {
			row.Background(th.hover)
		}
		row.Children(func() {
			unread := !board.read[task.block.ID]
			dot := ui.Box(c).Size(6, 6).Radius(3).Shrink(0).Background(pick(unread, th.accent, th.surface.Alpha(0)))
			if unread {
				dot.Label("Unread")
			}
			source := task.page.name
			if task.actor != "" {
				source += " · " + task.actor
			}
			preview := a.boardPreview(task)
			if sourceW > 0 {
				tsUI.on(ui.Text(c, source)).TextColor(th.text2).SingleLine().Width(sourceW).Shrink(0)
			} else if preview == "" {
				preview = source
			}
			ui.Row(c.Key("review line")).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Baseline).Children(func() {
				tsUI.w(600).on(ui.Text(c, title)).TextColor(th.text).SingleLine().Shrink(0).MaxWidthPercent(70).Tooltip(title)
				if preview != "" {
					tsUI.on(ui.Text(c, preview)).TextColor(th.text2).SingleLine().Grow(1).MinWidth(0)
				}
			})
			tsCaption.on(ui.Text(c, status)).TextColor(a.boardStatusColor(task.state)).SingleLine().Shrink(0)
		})
		a.selectBoardTask(c, row, task)
	}).Grow(1)
}

// boardPreview is the line after a Needs you title: the agent's latest
// reply, or why the run failed.
func (a *app) boardPreview(task boardTask) string {
	if detail := taskDetail(task); detail != "" {
		return firstLine(detail)
	}
	if a.daily == nil {
		return ""
	}
	var latest string
	var walk func(b *core.Block, depth int)
	walk = func(b *core.Block, depth int) {
		for _, child := range b.Children {
			if author, ok := a.daily.ReplyAuthors[child.ID]; ok {
				if prefix := author.sourcePrefix(child.Content); prefix != "" {
					latest = child.Content[len(prefix):]
				}
			}
			if depth < 2 {
				walk(child, depth+1)
			}
		}
	}
	walk(task.block, 0)
	return firstLine(strings.TrimSpace(latest))
}

func (a *app) boardFilters(c *ui.Context, sources []string) {
	board, th := &a.taskBoard, a.th
	reset := func() {
		for i := range board.lanes {
			board.lanes[i].ScrollTo(0, ui.Start)
		}
		board.scroll.X = 0
	}
	ui.Row(c.Key("task filters")).AlignItems(ui.Center).Gap(6).Padding(0, 0, 6, 0).MinWidth(0).Children(func() {
		ui.Row(c.Key("board search")).Height(28).PaddingX(8).Gap(6).AlignItems(ui.Center).
			Radius(14).Border(1, th.divider).Width(180).MinWidth(90).Shrink(1).Children(func() {
			iconEl(c, "search", th.text2)
			ui.TextInputBase(c, &board.search).Label("Find tasks").Placeholder("Find tasks").TextColor(th.text).
				PlaceholderColor(th.text2).Grow(1).MinWidth(0)
		})
		chip := func(key, label string, build func(m *ui.Menu)) {
			ui.MenuButton(c.Key(key), label, build)
		}
		if len(sources) > 1 || board.source != "" {
			chip("page filter", pick(board.source == "", "All pages", trimRunes(board.source, 16)), func(m *ui.Menu) {
				if m.Item("All pages").Chosen() {
					board.source = ""
					reset()
				}
				for _, source := range sources {
					if m.Item(source).Chosen() {
						board.source = source
						reset()
					}
				}
			})
		}
		chip("status filter", pick(board.status == "", "All statuses", board.status), func(m *ui.Menu) {
			if m.Item("All statuses").Chosen() {
				board.status = ""
				reset()
			}
			for _, status := range taskStatuses {
				if m.Item(status).Chosen() {
					board.status = status
					reset()
				}
			}
		})
		if a.daily != nil {
			chip("agent filter", pick(board.agent == "", "All agents", board.agent), func(m *ui.Menu) {
				if m.Item("All agents").Chosen() {
					board.agent = ""
					reset()
				}
				for _, profile := range append([]agentProfile{a.daily.builtInAgent()}, a.daily.agentProfiles()...) {
					handle := "@" + profile.Handle
					if m.Item(handle).Chosen() {
						board.agent = handle
						reset()
					}
				}
			})
		}
	})
}

func (a *app) boardLaneView(c *ui.Context, lane int, width float32, tasks []boardTask) {
	th := a.th
	label := boardLaneNames[lane]
	color := [...]ui.Color{th.text2, th.doing, th.canceledText, th.tag}[lane]
	ui.Column(c).Width(width).Shrink(0).Padding(8).Gap(8).Radius(8).Background(th.hover).Children(func() {
		ui.Row(c.Key("lane heading")).Height(26).AlignItems(ui.Center).Gap(7).Children(func() {
			ui.Box(c).Size(7, 7).Shrink(0).Background(color).Radius(4)
			tsUI.w(600).on(ui.Text(c, label)).SingleLine().TextColor(th.text).Grow(1).MinWidth(0)
			tsCaption.on(ui.Text(c, strconv.Itoa(len(tasks)))).TextColor(th.text2)
		})
		if len(tasks) == 0 {
			tsCaption.on(ui.Text(c, "No tasks")).TextColor(th.text2).Padding(8, 0, 0, 0)
			return
		}
		list := &a.taskBoard.lanes[lane]
		list.Key = func(i int) any { return tasks[i].block }
		ui.List(c.Key("lane tasks"), list, len(tasks), func(i int) {
			ui.Column(c).Padding(0, 0, 7, 0).Children(func() { a.boardTaskCard(c, tasks[i]) })
		}).Grow(1).MinWidth(0)
	})
}

// boardNewTaskButton is the quiet outlined New task control at the top
// right; it opens the one-line entry below the tabs.
func (a *app) boardNewTaskButton(c *ui.Context) {
	board, th := &a.taskBoard, a.th
	if a.daily == nil || a.daily.path == "" {
		return
	}
	item := ui.Row(c.Key("new task")).Height(30).PaddingX(10).Gap(6).AlignItems(ui.Center).Radius(6).
		Border(1, th.taskRim).Cursor(ui.CursorPointer).Focusable().Role(ui.RoleButton).Label("New task").Transition(hoverMotion)
	if item.Hovered() || board.creating {
		item.Background(th.hover)
	}
	item.Children(func() {
		iconEl(c, "plus", th.text2)
		tsUI.w(500).on(ui.Text(c, "New task")).TextColor(th.text).SingleLine()
	})
	if item.Clicked() || item.Shortcut(0, ui.KeyEnter) || item.Shortcut(0, ui.KeySpace) {
		board.creating = !board.creating
		c.Invalidate()
	}
}

// boardQuietButton is the Board's one button style: a 1pt outline that
// washes on hover, like New task. Nothing on the Board is a solid button.
func (a *app) boardQuietButton(c *ui.Context, key, label string) ui.Element {
	th := a.th
	item := ui.ButtonBase(c.Key(key)).Label(label).Height(30).PaddingX(12).Radius(6).Center().
		Border(1, th.taskRim).Cursor(ui.CursorPointer).Transition(hoverMotion)
	if item.Hovered() {
		item.Background(th.hover)
	}
	item.Children(func() { tsUI.w(500).on(ui.Text(c, label)).TextColor(th.text).SingleLine() })
	return item
}

// boardCreateView is new-task entry: one line you type into and press
// Enter; Escape puts it away.
func (a *app) boardCreateView(c *ui.Context) {
	board, th := &a.taskBoard, a.th
	if a.daily == nil || a.daily.path == "" {
		return
	}
	ui.Row(c.Key("new board task")).Height(36).Gap(8).PaddingX(8).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(th.divider).Children(func() {
		iconEl(c, "plus", th.text2)
		field := ui.TextInputBase(c.Key("task title"), &board.newTitle).Label("New task title").
			Placeholder("New task — type a title and press Enter").TextColor(th.text).PlaceholderColor(th.text2).Grow(1).MinWidth(0)
		if board.creating && field.Shortcut(0, ui.KeyEscape) {
			board.creating = false
			board.newTitle = ""
			c.Invalidate()
		}
		if !field.Submitted() && !field.Shortcut(0, ui.KeyEnter) {
			return
		}
		title := firstLine(strings.TrimSpace(board.newTitle))
		if title == "" {
			return
		}
		p := a.g.page(a.dayName(a.clock()))
		if err := a.open(p); err != nil {
			a.notice = err.Error()
			return
		}
		before := p.doc.Clone()
		b, err := appendSupertagRoot(p, trimRunes(title, 300), [2]string{"id", newUUID()}, [2]string{objectiveProperty, objectiveDoing})
		if err != nil {
			a.notice = err.Error()
			return
		}
		reorderObjective(p.doc, b, false)
		a.dailyEdit(p)
		if err := a.dailySave(p); err != nil {
			a.replaceDoc(p, before)
			a.dailyEdit(p)
			a.notice = "Could not save the new task."
			return
		}
		board.creating = false
		board.newTitle = ""
		a.setBoardSelection(b.ID)
		board.allTasks = true
		c.Invalidate()
		board.search, board.status, board.agent, board.source = "", "", "", ""
	})
}

func (a *app) boardStatusColor(state boardState) ui.Color {
	switch state {
	case boardClaimed, boardBlocked, boardNeedsAnswer:
		return a.th.doing
	case boardFailed:
		return a.th.canceledText
	case boardCompleted:
		return a.th.tag
	default:
		return a.th.text2
	}
}

func (a *app) boardTaskCard(c *ui.Context, task boardTask) {
	th, board := a.th, &a.taskBoard
	title := objectiveTitle(task.block)
	card := ui.Column(c.Key("task card")).Padding(9).Gap(5).Radius(6).Background(th.raised).
		Border(1, th.divider).MinWidth(0).Cursor(ui.CursorPointer).Focusable().Role(ui.RoleButton).Label("Manage " + title)
	if board.selected != "" && board.selected == task.block.ID {
		card.Border(1, th.accent)
	} else if card.Hovered() {
		card.Border(1, th.taskRim)
	}
	card.Children(func() {
		tsUI.w(600).on(ui.Text(c, title)).TextColor(th.text).MaxLines(3).MinWidth(0).Tooltip(title)
		source := task.page.name
		if handle := agentAuthorHandle(task.block); handle != "" {
			source = "from " + source + " · by @" + a.daily.currentHandle(replyAuthor{ProfileID: authorProfile(task.block), Handle: handle})
		}
		tsCaption.on(ui.Text(c, source)).TextColor(th.text2).SingleLine().MinWidth(0).Tooltip(source)
		ui.Row(c.Key("card metadata")).Gap(6).Wrap().Children(func() {
			color := a.boardStatusColor(task.state)
			tsCaption.on(ui.Text(c, taskStatus(task))).TextColor(color).Padding(2, 5).Background(color.Alpha(0.09)).Radius(4)
			if handle := pick(task.assignee != "", task.assignee, task.actor); handle != "" {
				tsCaption.on(ui.Text(c, handle)).TextColor(th.text2).SingleLine().MinWidth(0)
			}
		})
		if detail := taskDetail(task); detail != "" {
			tsCaption.on(ui.Text(c, detail)).TextColor(th.text2).MaxLines(2).MinWidth(0)
		}
		if len(task.labels) > 0 {
			tsCaption.on(ui.Text(c, "#"+strings.Join(task.labels, " #"))).TextColor(th.tag).SingleLine().MinWidth(0)
		}
	})
	a.selectBoardTask(c, card, task)
}

func (a *app) selectBoardTask(c *ui.Context, item ui.Element, task boardTask) {
	if item.Clicked() || item.Shortcut(0, ui.KeyEnter) || item.Shortcut(0, ui.KeySpace) {
		if id := a.blockID(acItem{p: task.page, b: task.block}); id != "" {
			if a.taskBoard.read == nil {
				a.taskBoard.read = map[string]bool{}
			}
			a.taskBoard.read[id] = true
			a.setBoardSelection(id)
			c.Invalidate()
		}
	}
}

func (a *app) setBoardSelection(id string) {
	board := &a.taskBoard
	if board.selected != id {
		board.selected = id
		board.reason = ""
		board.dependencySearch = ""
		board.taskSettings = false
	}
}

// The pane uses the same zoomed outline and editor as a block opened beside a
// note. Follow the stable task ID when completion moves its work to an archive.
func (a *app) syncBoardTaskPane() {
	id := a.taskBoard.selected
	if !a.boardView {
		id = ""
		a.taskBoard.selected = ""
	}
	source, task := a.g.block(id)
	target, root := source, task
	if task != nil {
		if work, anchor := a.g.block(workRecordID(id)); anchor != nil {
			target, root = work, anchor
		}
	}
	for _, entry := range a.pane {
		if entry.boardTask == "" {
			continue
		}
		if entry.boardTask == id && root != nil && entry.p == target {
			if entry.s.zoom != root && !withinBlock(target, root, entry.s.zoom) {
				entry.s.zoom = root
				entry.s.rowsVersion = -1
			}
			return
		}
		a.paneShut = entry.s
		a.closePane()
		break
	}
	if root == nil {
		a.taskBoard.selected = ""
		return
	}
	if err := a.open(target); err != nil {
		a.notice = err.Error()
		a.taskBoard.selected = ""
		return
	}
	if page, current := a.g.block(root.ID); page == target && current != nil {
		// Closing the previous pane may have cleared the selection for this task.
		a.taskBoard.selected = id
		a.pushPane(paneEntry{p: target, path: target.doc.PathOf(current), boardTask: id})
		a.paneList.ScrollTo(0, ui.Start)
	} else {
		a.taskBoard.selected = ""
	}
}

// boardTaskPaneHeader heads a Board task beside the Board: a plain caption,
// one primary action, a ··· menu for the rest and the pane's one close
// control. Task settings open as a compact section under it.
func (a *app) boardTaskPaneHeader(c *ui.Context, entry *paneEntry) {
	th, board := a.th, &a.taskBoard
	p, b := a.g.block(entry.boardTask)
	if b == nil {
		return
	}
	task := a.describeBoardTask(p, b, a.boardTaskActivity()[b])
	hasAgent := a.daily != nil && a.daily.path != ""
	terminal := boardTaskDone(b) || boardTaskCanceled(b)
	active := task.state == boardClaimed && task.actor != ""
	pending := a.boardTaskHasPending(b)
	work, _ := a.g.block(workRecordID(b.ID))
	var primary string
	var act func()
	if hasAgent {
		switch {
		case task.state == boardNeedsAnswer:
			// the question, its choices and "Answer in the note" are links below
		case task.state == boardCompleted || task.state == boardFailed || task.state == boardCanceled:
			primary, act = "Reopen task", func() { a.reopenBoardTask(task) }
		case active && task.reason == "Running":
			primary, act = "Release claim", func() { a.releaseBoardClaim(task) }
		case !active && !pending && a.boardTaskGate(b) == "":
			primary, act = "Complete task", func() { a.boardDone(task) }
		}
	}
	ui.Column(c.Key("task controls")).Padding(8, paneGut, 12, paneGut).Gap(10).Children(func() {
		ui.Row(c.Key("task detail title")).Gap(6).AlignItems(ui.Center).Children(func() {
			tsCaption.on(ui.Text(c, taskStatus(task)+" · from "+p.name)).TextColor(th.text2).Grow(1).MinWidth(0).MaxLines(2)
			more := a.iconButton(c, "more task actions", "ellipsis", "More task actions", true).Focusable()
			more.Menu(func(m *ui.Menu) {
				if m.Item("Open in outline").Chosen() {
					a.goTo = &place{p: p, zoom: p.doc.PathOf(b)}
				}
				if work != nil && m.Item("Open work note").Chosen() {
					a.goTo = &place{p: work}
				}
				if hasAgent && !terminal {
					m.Separator()
					if m.Item("Task settings").Checked(board.taskSettings).Chosen() {
						board.taskSettings = !board.taskSettings
					}
				}
			})
			close := a.iconButton(c, "close task details", "x", "Close task details", true).Focusable()
			if close.Clicked() || close.Shortcut(0, ui.KeyEnter) {
				a.paneShut = entry.s
				c.Invalidate()
			}
		})
		if task.question != nil {
			a.paneQuestion(c, task.question)
		}
		if primary != "" {
			ui.Row(c.Key("task primary row")).Children(func() {
				if a.boardQuietButton(c, "task primary", primary).Clicked() {
					act()
					c.Invalidate()
				}
			})
		}
		if !hasAgent || terminal || !board.taskSettings {
			return
		}
		ui.Column(c.Key("task settings")).Gap(8).Padding(10).Radius(6).Border(1, th.divider).Children(func() {
			ui.Row(c.Key("task settings heading")).AlignItems(ui.Center).Children(func() {
				tsCaption.on(ui.Text(c, "Task settings")).TextColor(th.text).Grow(1)
				if a.iconButton(c, "close task settings", "x", "Close task settings", true).Clicked() {
					board.taskSettings = false
					c.Invalidate()
				}
			})
			if !active && !pending {
				ui.Row(c.Key("dispatch")).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
					tsCaption.on(ui.Text(c, "Agent")).TextColor(th.text2).Width(84)
					ui.MenuButton(c.Key("assignee"), pick(task.assignee == "", "Unassigned", task.assignee), func(m *ui.Menu) {
						if m.Item("Unassigned").Chosen() {
							a.setBoardProperty(p, b, taskAssignee, "")
						}
						for _, profile := range append([]agentProfile{a.daily.builtInAgent()}, a.daily.agentProfiles()...) {
							if !profile.Archived && m.Item("@"+profile.Handle).Chosen() {
								a.setBoardProperty(p, b, taskAssignee, profile.ID)
							}
						}
					})
					if a.button(c, "start task", pick(task.state == boardWaiting || property(b, taskHold) != "", "Queue task", "Start task"), false).Clicked() {
						if err := a.startBoardTask(task); err != nil {
							a.notice = err.Error()
						}
					}
				})
			}
			a.boardTaskControls(c, task, a.boardProjection())
		})
	})
}

func (a *app) boardTaskControls(c *ui.Context, task boardTask, all []boardTask) {
	p, b, board := task.page, task.block, &a.taskBoard
	th := a.th
	active := task.state == boardClaimed && task.actor != ""
	ui.Row(c.Key("hold controls")).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
		ui.TextInputBase(c.Key("task reason"), &board.reason).Label("Reason for hold or cancellation").Placeholder("Reason (optional)").
			Padding(6).TextColor(th.text).PlaceholderColor(th.text2).Border(1, th.taskRim).Radius(6).Grow(1).MinWidth(150)
		if property(b, taskHold) != "" {
			if a.button(c, "unblock task", "Release hold", false).Clicked() {
				a.setBoardProperty(p, b, taskHold, "")
			}
		} else if !active && a.button(c, "block task", "Hold task", false).Clicked() {
			reason := strings.TrimSpace(board.reason)
			a.setBoardProperty(p, b, taskHold, pick(reason == "", "Held for review", trimRunes(firstLine(reason), 300)))
			board.reason = ""
		}
		if a.button(c, "cancel task", "Cancel task", false).Clicked() {
			a.cancelBoardTask(task, firstLine(board.reason))
			board.reason = ""
		}
	})
	if active {
		return
	}
	dependencies := strings.Fields(property(b, taskNeeds))
	for _, id := range dependencies {
		needPage, need := a.g.block(id)
		ui.Row(c.Key(id)).Gap(6).AlignItems(ui.Center).Children(func() {
			title := "Missing prerequisite"
			if need != nil {
				title = objectiveTitle(need)
			}
			tsCaption.on(ui.Text(c, "Needs "+title)).TextColor(th.text2).Grow(1).SingleLine()
			if a.iconButton(c, "remove prerequisite", "x", "Remove prerequisite "+title, true).Clicked() {
				if need == nil {
					a.setBoardProperty(p, b, taskNeeds, strings.Join(slices.DeleteFunc(dependencies, func(key string) bool { return key == id }), " "))
				} else {
					a.boardDependency(p, b, boardTask{page: needPage, block: need}, true)
				}
			}
		})
	}
	if len(all) > 1 {
		ui.Row(c.Key("prerequisite choices")).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
			ui.TextInputBase(c.Key("find prerequisite"), &board.dependencySearch).Label("Find a prerequisite").Placeholder("Find a task").
				Padding(6).TextColor(th.text).PlaceholderColor(th.text2).Border(1, th.taskRim).Radius(6).Grow(1).MinWidth(0)
			ui.MenuButton(c.Key("add prerequisite"), "Add prerequisite", func(m *ui.Menu) {
				found := 0
				query := strings.ToLower(strings.TrimSpace(board.dependencySearch))
				for _, candidate := range all {
					if candidate.block == b || candidate.block.ID != "" && slices.Contains(dependencies, candidate.block.ID) {
						continue
					}
					label := objectiveTitle(candidate.block) + " · " + candidate.page.name
					if !strings.Contains(strings.ToLower(label), query) {
						continue
					}
					if m.Item(label).Chosen() {
						a.boardDependency(p, b, candidate, false)
						board.dependencySearch = ""
					}
					found++
					if found == 16 {
						break
					}
				}
				if found == 0 {
					m.Item("No matching tasks").Disabled(true)
				}
			})
		})
	}
}

func (a *app) reopenBoardTask(task boardTask) {
	p, b := task.page, task.block
	if boardTaskDone(b) {
		if property(b, objectiveProperty) == objectiveDone {
			if !a.reopenObjective(p, b) {
				return
			}
		} else {
			a.boardMarker(p, b, "TODO")
		}
	}
	if property(b, taskCanceled) != "" {
		if !a.setBoardProperty(p, b, taskCanceled, "") {
			return
		}
	}
	if property(b, objectiveProperty) == "" && marker(b.Content) == "CANCELED" {
		a.boardMarker(p, b, "TODO")
	}
	a.setBoardProperty(p, b, taskReopened, time.Now().UTC().Format(time.RFC3339Nano))
}
