package main

import (
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const taskReopened = "grove-task-reopened"

type taskBoardView struct {
	search, status, agent, selected string
	reason, dependencySearch        string
	newTitle, newPage               string
	creating                        bool
	list                            ui.ListState
}

func (a *app) taskBoardScreen(c *ui.Context) {
	board, th := &a.taskBoard, a.th
	all := a.boardProjection()
	visible := make([]boardTask, 0, len(all))
	var selected *boardTask
	search := strings.ToLower(strings.TrimSpace(board.search))
	for i := range all {
		task := &all[i]
		if board.selected != "" && task.block.ID == board.selected {
			selected = task
		}
		if board.status != "" && board.status != string(task.state) {
			continue
		}
		if board.agent != "" && board.agent != task.assignee && board.agent != task.actor {
			continue
		}
		haystack := strings.ToLower(strings.Join([]string{objectiveTitle(task.block), task.page.name, task.assignee, task.actor, strings.Join(task.labels, " ")}, " "))
		if search == "" || strings.Contains(haystack, search) {
			visible = append(visible, *task)
		}
	}
	ui.Column(c.Key("task board")).Grow(1).MinWidth(0).Width(itemMaxW).MaxWidthPercent(100).
		AlignSelf(ui.Center).Padding(16, a.gut, 16, a.gut).Gap(10).Children(func() {
		ui.Row(c.Key("board heading")).AlignItems(ui.Center).Gap(8).Children(func() {
			tsTitle.on(ui.Text(c, "Board")).TextColor(th.text).Grow(1)
			if a.daily != nil && a.daily.path != "" && a.settingsPrimary(c, "new task", "New task", true).Clicked() {
				board.creating = !board.creating
				if board.newPage == "" && a.shown != nil {
					board.newPage = a.shown.name
				}
			}
		})
		if board.creating {
			a.boardCreateView(c)
		}
		ui.Row(c.Key("task filters")).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Row(c.Key("board search")).Height(34).PaddingX(10).Gap(8).AlignItems(ui.Center).Background(th.raised).
				Radius(6).Border(1, th.taskRim).Grow(1).MinWidth(0).Children(func() {
				iconEl(c, "search", th.text2)
				ui.TextInputBase(c, &board.search).Label("Find tasks").Placeholder("Find tasks").TextColor(th.text).
					PlaceholderColor(th.text2).Grow(1).MinWidth(0)
			})
			ui.MenuButton(c.Key("status filter"), pick(board.status == "", "All statuses", board.status), func(m *ui.Menu) {
				if m.Item("All statuses").Chosen() {
					board.status = ""
					board.list.ScrollTo(0, ui.Start)
				}
				for _, state := range boardStates {
					if m.Item(string(state)).Chosen() {
						board.status = string(state)
						board.list.ScrollTo(0, ui.Start)
					}
				}
			})
			if a.daily != nil {
				ui.MenuButton(c.Key("agent filter"), pick(board.agent == "", "All agents", board.agent), func(m *ui.Menu) {
					if m.Item("All agents").Chosen() {
						board.agent = ""
						board.list.ScrollTo(0, ui.Start)
					}
					for _, profile := range append([]agentProfile{defaultAgent()}, a.daily.agentProfiles()...) {
						handle := "@" + profile.Handle
						if m.Item(handle).Chosen() {
							board.agent = handle
							board.list.ScrollTo(0, ui.Start)
						}
					}
				})
			}
		})
		if selected != nil {
			a.boardTaskDetails(c, *selected, all)
		}
		if len(visible) == 0 {
			tsUI.on(ui.Text(c, pick(len(all) == 0, "Tasks from your outlines will appear here.", "No matching tasks."))).TextColor(th.text2).Padding(8, 0, 0, 0)
			return
		}
		ui.Row(c.Key("board columns")).Padding(4, 8, 4, 8).Gap(10).Children(func() {
			tsCaption.on(ui.Text(c, "Status")).Width(91).TextColor(th.text2)
			tsCaption.on(ui.Text(c, "Task")).Grow(1).TextColor(th.text2)
			tsCaption.on(ui.Text(c, "Agent")).Width(80).TextColor(th.text2)
			ui.Box(c).Width(28)
		})
		board.list.Key = func(i int) any { return visible[i].block }
		ui.List(c.Key("board tasks"), &board.list, len(visible), func(i int) {
			a.boardTaskRow(c, visible[i])
		}).Grow(1)
	})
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
				board.search, board.status, board.agent = "", "", ""
			}
		})
		ui.TextInputBase(c.Key("task page"), &board.newPage).Label("Source page").Placeholder("Page name (defaults to Today)").
			Padding(7).TextColor(th.text).PlaceholderColor(th.text2).Border(1, th.taskRim).Radius(6)
	})
}

func (a *app) boardTaskRow(c *ui.Context, task boardTask) {
	th := a.th
	title := objectiveTitle(task.block)
	label := pick(task.assignee != "", task.assignee, task.actor)
	if label == "" {
		label = "—"
	}
	row := ui.Row(c.Key("task")).Gap(10).Padding(6, 8, 6, 8).AlignItems(ui.Center).Radius(6)
	if row.Hovered() || a.taskBoard.selected != "" && a.taskBoard.selected == task.block.ID {
		row.Background(th.hover)
	}
	row.Children(func() {
		color := th.text2
		switch task.state {
		case boardClaimed:
			color = th.doing
		case boardFailed:
			color = th.canceledText
		case boardCompleted:
			color = th.tag
		}
		tsCaption.on(ui.Text(c, string(task.state))).TextColor(color).Width(91).SingleLine()
		open := ui.Column(c.Key("open task")).Grow(1).MinWidth(0).Gap(1).Cursor(ui.CursorPointer).
			Focusable().Role(ui.RoleButton).Label("Open " + title)
		open.Children(func() {
			tsUI.w(500).on(ui.Text(c, title)).TextColor(th.text).SingleLine().MinWidth(0)
			detail := task.page.name
			if task.reason != "" {
				detail += " · " + task.reason
			}
			if len(task.labels) > 0 {
				detail += " · #" + strings.Join(task.labels, " #")
			}
			tsCaption.on(ui.Text(c, detail)).TextColor(th.text2).SingleLine().MinWidth(0).Tooltip(detail)
		})
		if open.Clicked() || open.Shortcut(0, ui.KeyEnter) {
			a.navigate(place{p: task.page, zoom: task.page.doc.PathOf(task.block)})
		}
		tsCaption.on(ui.Text(c, label)).TextColor(th.text2).Width(80).SingleLine().Tooltip(label)
		if a.iconButton(c, "manage", "ellipsis", "Manage "+title, a.daily != nil && a.daily.path != "").Clicked() && a.daily != nil && a.daily.path != "" {
			id := a.blockID(acItem{p: task.page, b: task.block})
			if id != "" {
				a.taskBoard.selected = id
				a.taskBoard.reason = ""
				a.taskBoard.dependencySearch = ""
				c.Invalidate()
			}
		}
	})
}

func (a *app) boardTaskDetails(c *ui.Context, task boardTask, all []boardTask) {
	th, board := a.th, &a.taskBoard
	p, b := task.page, task.block
	ui.Scroll(c.Key("task details scroll")).MaxHeight(275).Shrink(0).Children(func() {
		ui.Column(c.Key("task details")).Gap(7).Padding(10).Background(th.raised).Radius(6).Children(func() {
			ui.Row(c.Key("task detail title")).Gap(8).AlignItems(ui.Center).Children(func() {
				tsH3.on(ui.Text(c, objectiveTitle(b))).TextColor(th.text).SingleLine().Grow(1).MinWidth(0)
				if a.iconButton(c, "close task details", "x", "Close task details", true).Clicked() {
					board.selected = ""
				}
			})
			ui.Row(c.Key("task actions")).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
				if work, _ := a.g.block(workRecordID(b.ID)); work != nil {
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
				if !terminal && !active && !pending {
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
				if !terminal && !active && !pending {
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
			if !boardTaskDone(b) && !boardTaskCanceled(b) {
				a.boardTaskControls(c, task, all)
			}
		})
	})
}

func (a *app) boardTaskControls(c *ui.Context, task boardTask, all []boardTask) {
	p, b, board := task.page, task.block, &a.taskBoard
	th := a.th
	active := task.state == boardClaimed && task.actor != ""
	ui.Row(c.Key("hold controls")).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
		ui.TextInputBase(c.Key("task reason"), &board.reason).Label("Reason for hold or cancellation").Placeholder("Reason for hold or cancellation").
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
		ui.Row(c.Key("prerequisite choices")).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.TextInputBase(c.Key("find prerequisite"), &board.dependencySearch).Label("Find a prerequisite").Placeholder("Find a prerequisite").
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
