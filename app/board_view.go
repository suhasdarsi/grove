package main

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

const taskReopened = "grove-task-reopened"

type taskBoardView struct {
	search, status, agent, source, selected string
	reason, dependencySearch                string
	newTitle, newPage                       string
	creating, needsYou                      bool
	lanes                                   [len(boardLaneNames)]ui.ListState
	scroll                                  ui.ScrollState
	review                                  ui.ListState
}

var boardLaneNames = [...]string{"To do", "In progress", "Needs attention", "Done"}

func boardLane(state boardState) int {
	switch state {
	case boardClaimed:
		return 1
	case boardBlocked, boardFailed:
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
	var selected *boardTask
	var needsReview []boardTask
	var sources []string
	seen := map[string]bool{}
	search := strings.ToLower(strings.TrimSpace(board.search))
	for i := range all {
		task := &all[i]
		if board.selected != "" && task.block.ID == board.selected {
			selected = task
		}
		if task.state == boardFailed || task.state == boardBlocked && property(task.block, taskHold) == "" {
			needsReview = append(needsReview, *task)
		}
		if !seen[task.page.name] {
			seen[task.page.name] = true
			sources = append(sources, task.page.name)
		}
		if board.source != "" && board.source != task.page.name ||
			board.status != "" && board.status != string(task.state) ||
			board.agent != "" && board.agent != task.assignee && board.agent != task.actor {
			continue
		}
		haystack := strings.ToLower(strings.Join([]string{objectiveTitle(task.block), task.page.name, task.assignee, task.actor, strings.Join(task.labels, " ")}, " "))
		if strings.Contains(haystack, search) {
			lane := boardLane(task.state)
			lanes[lane] = append(lanes[lane], *task)
		}
	}
	slices.Sort(sources)
	width, _ := c.Size()
	if !a.sideHidden {
		width -= sidebarW
	}
	if len(a.pane) > 0 {
		width -= a.paneW
	}
	const inspectorWidth = 330
	compact := selected != nil && width < 670
	ui.Row(c.Key("task board")).Grow(1).MinWidth(0).AlignItems(ui.Stretch).Children(func() {
		if !compact {
			boardWidth := width
			if selected != nil {
				boardWidth -= inspectorWidth
			}
			clear := board.needsYou && len(needsReview) == 0
			ui.Column(c.Key("board main")).Grow(1).MinWidth(0).Padding(14, 16, 12, 16).Gap(10).Children(func() {
				ui.Row(c.Key("board heading")).AlignItems(ui.Center).Gap(8).Children(func() {
					tsTitle.on(ui.Text(c, "Board")).TextColor(th.text).Grow(1)
					if !clear {
						a.boardNewTaskButton(c)
					}
				})
				a.boardViewTabs(c, len(needsReview))
				if board.creating && !clear {
					a.boardCreateView(c)
				}
				if board.needsYou {
					a.boardReviewView(c, needsReview)
					return
				}
				a.boardFilters(c, sources)
				if len(all) == 0 {
					tsUI.on(ui.Text(c, "Tasks from your outlines will appear here.")).TextColor(th.text2)
				}
				laneWidth := max(168, (boardWidth-32-10*float32(len(lanes)-1))/float32(len(lanes)))
				ui.ScrollHorizontal(c.Key("board lanes")).Grow(1).MinWidth(0).Gap(10).Padding(0, 0, 10, 0).
					AlignItems(ui.Stretch).TrackScroll(&board.scroll).Children(func() {
					for i, tasks := range lanes {
						a.boardLaneView(c.Key(boardLaneNames[i]), i, laneWidth, tasks)
					}
				})
			})
		}
		if selected != nil {
			details := ui.Column(c.Key("board inspector")).MinWidth(0).Background(th.raised)
			if compact {
				details.Grow(1)
			} else {
				details.Width(inspectorWidth).Shrink(0).BorderWidth(0, 0, 0, 1).BorderColor(th.divider)
			}
			details.Children(func() { a.boardTaskDetails(c, *selected, all) })
		}
	})
}

func (a *app) boardViewTabs(c *ui.Context, waiting int) {
	board, th := &a.taskBoard, a.th
	ui.Row(c.Key("board views")).Role(ui.RoleTabList).Gap(14).BorderWidth(0, 0, 1, 0).BorderColor(th.divider).
		Children(func() {
			tab := func(label string, review bool) {
				active := board.needsYou == review
				item := ui.Column(c.Key(label)).Gap(4).Cursor(ui.CursorPointer).Focusable().Role(ui.RoleTab).
					Label(label).AccessSelected(active)
				item.Children(func() {
					ui.Row(c.Key("tab label")).Padding(4, 3, 3, 3).Gap(7).AlignItems(ui.Center).Children(func() {
						tsUI.w(pick(active, 600, 400)).on(ui.Text(c, label)).TextColor(pick(active, th.text, th.text2))
						if review && waiting != 0 {
							tsCaption.on(ui.Text(c, strconv.Itoa(waiting))).TextColor(th.text2).Padding(1, 5).Radius(4).Background(th.hover)
						}
					})
					ui.Box(c).Height(2).Background(pick(active, th.accent, th.surface.Alpha(0)))
				})
				if (item.Clicked() || item.Shortcut(0, ui.KeyEnter) || item.Shortcut(0, ui.KeySpace)) && !active {
					board.needsYou = review
					board.selected = ""
					board.creating = false
					c.Invalidate()
				}
			}
			tab("All tasks", false)
			tab("Needs you", true)
		})
}

func (a *app) boardReviewView(c *ui.Context, tasks []boardTask) {
	board, th := &a.taskBoard, a.th
	ui.Column(c.Key("review queue")).Grow(1).MinWidth(0).Radius(8).Border(1, th.divider).Background(th.raised).Children(func() {
		if len(tasks) == 0 {
			ui.Column(c.Key("review clear")).Grow(1).AlignItems(ui.Center).Justify(ui.Center).Gap(12).Padding(16).
				Children(func() {
					ui.Row(c.Key("review clear icon")).Size(40, 40).Radius(10).Background(th.tag.Alpha(0.08)).
						AlignItems(ui.Center).Justify(ui.Center).Children(func() { iconEl(c, "square-check-big", th.tag) })
					tsH2.on(ui.Text(c, "Nothing needs your review")).TextColor(th.text)
					if board.creating {
						ui.Column(c.Key("create from review")).Width(450).MaxWidthPercent(100).Children(func() { a.boardCreateView(c) })
					} else {
						a.boardNewTaskButton(c)
					}
				})
			return
		}
		board.review.Key = func(i int) any { return tasks[i].block }
		ui.List(c.Key("tasks needing review"), &board.review, len(tasks), func(i int) {
			task := tasks[i]
			title := objectiveTitle(task.block)
			row := ui.Row(c.Key("review task")).Padding(10, 14, 10, 14).Gap(10).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(th.divider).Cursor(ui.CursorPointer).Focusable().Role(ui.RoleButton).Label("Manage " + title)
			if row.Hovered() || board.selected != "" && board.selected == task.block.ID {
				row.Background(th.hover)
			}
			row.Children(func() {
				color := a.boardStatusColor(task.state)
				ui.Box(c).Size(6, 6).Radius(3).Shrink(0).Background(color)
				ui.Column(c.Key("review caption")).Grow(1).MinWidth(0).Gap(3).Children(func() {
					tsUI.w(600).on(ui.Text(c, title)).TextColor(th.text).SingleLine().MinWidth(0)
					source := task.page.name
					if task.actor != "" {
						source += " · " + task.actor
					}
					tsCaption.on(ui.Text(c, source)).TextColor(th.text2).SingleLine().MinWidth(0)
				})
				status := pick(task.state == boardFailed, "Run failed", "Ready for review")
				tsCaption.on(ui.Text(c, status)).TextColor(color).SingleLine()
			})
			a.selectBoardTask(c, row, task)
		}).Grow(1)
	})
}

func (a *app) boardFilters(c *ui.Context, sources []string) {
	board, th := &a.taskBoard, a.th
	reset := func() {
		for i := range board.lanes {
			board.lanes[i].ScrollTo(0, ui.Start)
		}
		board.scroll.X = 0
	}
	ui.Row(c.Key("task filters")).AlignItems(ui.Center).Wrap().Gap(6).Children(func() {
		ui.Row(c.Key("board search")).Height(34).PaddingX(8).Gap(6).AlignItems(ui.Center).Background(th.raised).
			Radius(6).Border(1, th.divider).Grow(1).MinWidth(130).Children(func() {
			iconEl(c, "search", th.text2)
			ui.TextInputBase(c, &board.search).Label("Find tasks").Placeholder("Find tasks").TextColor(th.text).
				PlaceholderColor(th.text2).Grow(1).MinWidth(0)
		})
		if len(sources) > 1 || board.source != "" {
			ui.MenuButton(c.Key("page filter"), pick(board.source == "", "All pages", trimRunes(board.source, 16)), func(m *ui.Menu) {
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
		ui.MenuButton(c.Key("status filter"), pick(board.status == "", "All statuses", board.status), func(m *ui.Menu) {
			if m.Item("All statuses").Chosen() {
				board.status = ""
				reset()
			}
			for _, state := range boardStates {
				if m.Item(string(state)).Chosen() {
					board.status = string(state)
					reset()
				}
			}
		})
		if a.daily != nil {
			ui.MenuButton(c.Key("agent filter"), pick(board.agent == "", "All agents", board.agent), func(m *ui.Menu) {
				if m.Item("All agents").Chosen() {
					board.agent = ""
					reset()
				}
				for _, profile := range append([]agentProfile{defaultAgent()}, a.daily.agentProfiles()...) {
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

func (a *app) boardNewTaskButton(c *ui.Context) {
	board := &a.taskBoard
	if a.daily != nil && a.daily.path != "" && a.settingsPrimary(c, "new task", "New task", true).Clicked() {
		board.creating = !board.creating
		if board.newPage == "" && a.shown != nil {
			board.newPage = a.shown.name
		}
	}
}

func (a *app) boardCreateView(c *ui.Context) {
	board, th := &a.taskBoard, a.th
	ui.Column(c.Key("new board task")).Gap(6).Padding(8).Background(th.raised).Radius(6).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			field := ui.TextInputBase(c.Key("task title"), &board.newTitle).Label("Task title").Placeholder("Task title").
				Padding(7).TextColor(th.text).PlaceholderColor(th.text2).Border(1, th.taskRim).Radius(6).Grow(1).MinWidth(0)
			if a.settingsPrimary(c, "create task", "Create task", strings.TrimSpace(board.newTitle) != "").Clicked() || field.Shortcut(0, ui.KeyEnter) {
				title := firstLine(strings.TrimSpace(board.newTitle))
				if title == "" {
					return
				}
				name := strings.TrimSpace(board.newPage)
				if name == "" {
					name = a.g.dayName(a.clock().Format(dayLayout))
				}
				p := a.g.page(name)
				if err := a.open(p); err != nil {
					a.notice = err.Error()
					return
				}
				if agentNoteID(p) != "" {
					a.notice = "Choose a source page outside the Agents directory."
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
				board.selected = b.ID
				board.needsYou = false
				board.search, board.status, board.agent, board.source = "", "", "", ""
			}
		})
		ui.TextInputBase(c.Key("task page"), &board.newPage).Label("Source page").Placeholder("Page name (defaults to Today)").
			Padding(7).TextColor(th.text).PlaceholderColor(th.text2).Border(1, th.taskRim).Radius(6)
	})
}

func (a *app) boardStatusColor(state boardState) ui.Color {
	switch state {
	case boardClaimed, boardBlocked:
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
		tsCaption.on(ui.Text(c, task.page.name)).TextColor(th.text2).SingleLine().MinWidth(0)
		ui.Row(c.Key("card metadata")).Gap(6).Wrap().Children(func() {
			color := a.boardStatusColor(task.state)
			tsCaption.on(ui.Text(c, string(task.state))).TextColor(color).Padding(2, 5).Background(color.Alpha(0.09)).Radius(4)
			if handle := pick(task.assignee != "", task.assignee, task.actor); handle != "" {
				tsCaption.on(ui.Text(c, handle)).TextColor(th.text2).SingleLine().MinWidth(0)
			}
		})
		if task.reason != "" && task.reason != string(task.state) && task.reason != "Running" {
			tsCaption.on(ui.Text(c, task.reason)).TextColor(th.text2).MaxLines(2).MinWidth(0)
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
			a.taskBoard.selected = id
			a.taskBoard.reason = ""
			a.taskBoard.dependencySearch = ""
			c.Invalidate()
		}
	}
}

func (a *app) boardTaskDetails(c *ui.Context, task boardTask, all []boardTask) {
	th, board := a.th, &a.taskBoard
	p, b := task.page, task.block
	ui.Scroll(c.Key("task details scroll")).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c.Key("task details")).Gap(10).Padding(14).Children(func() {
			ui.Row(c.Key("task detail title")).Gap(8).AlignItems(ui.Center).Children(func() {
				tsH3.on(ui.Text(c, objectiveTitle(b))).TextColor(th.text).MaxLines(3).Grow(1).MinWidth(0)
				if a.iconButton(c, "close task details", "x", "Close task details", true).Clicked() {
					board.selected = ""
				}
			})
			tsCaption.on(ui.Text(c, task.page.name+" · "+string(task.state))).TextColor(th.text2)
			if a.button(c, "open outline", "Open in outline", false).Clicked() {
				a.navigate(place{p: p, zoom: p.doc.PathOf(b)})
			}
			ui.Row(c.Key("task actions")).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
				if work, _ := a.g.block(workRecordID(b.ID)); b.ID != "" && work != nil {
					if a.button(c, "work note", "Open work note", false).Clicked() {
						a.navigate(place{p: work})
					}
				}
				if task.state == boardCompleted || task.state == boardFailed || task.state == boardCanceled {
					if a.button(c, "reopen task", "Reopen task", false).Clicked() {
						a.reopenBoardTask(task)
					}
				}
				active := task.state == boardClaimed && task.actor != ""
				if active && task.reason == "Running" && a.button(c, "release claim", "Release claim", false).Clicked() {
					a.releaseBoardClaim(task)
				}
				pending := a.boardTaskHasPending(b)
				terminal := boardTaskDone(b) || boardTaskCanceled(b)
				if !terminal && !active && !pending && a.daily != nil && a.daily.path != "" {
					ui.MenuButton(c.Key("assignee"), pick(task.assignee == "", "Assign agent", task.assignee), func(m *ui.Menu) {
						if m.Item("Unassigned").Chosen() {
							a.setBoardProperty(p, b, taskAssignee, "")
						}
						for _, profile := range append([]agentProfile{defaultAgent()}, a.daily.agentProfiles()...) {
							if !profile.Archived && m.Item("@"+profile.Handle).Chosen() {
								a.setBoardProperty(p, b, taskAssignee, profile.ID)
							}
						}
					})
				}
				if !terminal && !active && !pending && a.daily != nil && a.daily.path != "" {
					if a.button(c, "start task", pick(task.state == boardWaiting || property(b, taskHold) != "", "Queue task", "Start task"), false).Clicked() {
						if err := a.startBoardTask(task); err != nil {
							a.notice = err.Error()
						}
					}
					if a.boardTaskGate(b) == "" && a.button(c, "complete task", "Complete task", false).Clicked() {
						a.boardDone(task)
					}
				}
			})
			if !boardTaskDone(b) && !boardTaskCanceled(b) && a.daily != nil && a.daily.path != "" {
				a.boardTaskControls(c, task, all)
			}
			a.boardOutlinePreview(c, task)
		})
	})
}

func (a *app) boardOutlinePreview(c *ui.Context, task boardTask) {
	th := a.th
	root := task.block
	if _, work := a.g.block(workRecordID(root.ID)); work != nil {
		root = work
	}
	ui.Box(c).Height(1).Background(th.divider)
	tsCaption.w(600).on(ui.Text(c, "Outline")).TextColor(th.text2)
	if len(root.Children) == 0 {
		tsCaption.on(ui.Text(c, "No child blocks")).TextColor(th.text2)
		return
	}
	var render func([]*core.Block, int)
	shown := 0
	render = func(blocks []*core.Block, depth int) {
		for _, b := range blocks {
			if shown == 12 {
				return
			}
			body := strings.TrimSpace(b.Content)
			if strings.HasPrefix(body, "Grove status: ") || b.ID == workSummaryID(task.block.ID) {
				continue
			}
			if body == "" {
				render(b.Children, depth)
				continue
			}
			shown++
			label, color := "•", th.text3
			if a.daily != nil {
				if author, ok := a.daily.ReplyAuthors[b.ID]; ok && author.sourcePrefix(body) != "" {
					label, color = "Reply · @"+a.daily.currentHandle(author), th.tagTeal
					body = strings.TrimSpace(strings.TrimPrefix(body, author.sourcePrefix(body)))
				} else if handle := a.requestHandle(body); handle != "" {
					label, color = "To @"+handle, th.text2
					_, body = agentMention(body)
				}
			}
			ui.Row(c.Key(b)).Gap(6).Padding(0, 0, 0, float32(min(depth, 3)*11)).Children(func() {
				tsCaption.w(600).on(ui.Text(c, label)).TextColor(color).Shrink(0)
				tsCaption.on(ui.Text(c, body)).TextColor(th.text).Grow(1).MinWidth(0).MaxLines(4)
			})
			render(b.Children, depth+1)
		}
	}
	render(root.Children, 0)
	if shown == 12 {
		tsCaption.on(ui.Text(c, "Open the outline to see more")).TextColor(th.text2)
	}
}

func (a *app) boardTaskControls(c *ui.Context, task boardTask, all []boardTask) {
	p, b, board := task.page, task.block, &a.taskBoard
	th := a.th
	active := task.state == boardClaimed && task.actor != ""
	ui.Row(c.Key("hold controls")).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
		ui.TextInputBase(c.Key("task reason"), &board.reason).Label("Reason for hold or cancellation").Placeholder("Optional reason").
			Padding(6).TextColor(th.text).PlaceholderColor(th.text2).Border(1, th.taskRim).Radius(6).Grow(1).MinWidth(150)
		if property(b, taskHold) != "" {
			if a.button(c, "unblock task", "Unblock", false).Clicked() {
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
			ui.TextInputBase(c.Key("find prerequisite"), &board.dependencySearch).Label("Find a prerequisite").Placeholder("Filter tasks").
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
