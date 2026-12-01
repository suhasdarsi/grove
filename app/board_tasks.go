package main

import (
	"errors"
	"slices"
	"strings"
	"time"

	"grove/core"
)

const (
	taskAssignee         = "grove-task-for"
	taskNeeds            = "grove-task-needs"
	taskHold             = "grove-task-hold"
	taskCanceled         = "grove-task-canceled"
	maxTaskPrerequisites = 20
)

type boardState string

const (
	boardNeedsAnswer boardState = agentWaiting
	boardWaiting     boardState = "Waiting"
	boardReady       boardState = "Ready"
	boardClaimed     boardState = "Claimed"
	boardBlocked     boardState = "Blocked"
	boardCompleted   boardState = "Completed"
	boardFailed      boardState = "Failed"
	boardCanceled    boardState = "Canceled"
)

type boardTask struct {
	page                    *pageState
	block                   *core.Block
	state                   boardState
	reason, assignee, actor string
	labels                  []string
	question                *dailyJob
}

type taskActivity struct {
	job    *dailyJob
	handle string
	at     time.Time
	queued bool
}

func isBoardTask(b *core.Block) bool {
	return b != nil && !b.Pre && (property(b, objectiveProperty) != "" || marker(b.Content) != "")
}

func boardTaskDone(b *core.Block) bool {
	return b != nil && (property(b, objectiveProperty) == objectiveDone || property(b, objectiveProperty) == "" && marker(b.Content) == "DONE")
}

func boardTaskCanceled(b *core.Block) bool {
	return b != nil && (property(b, taskCanceled) != "" || property(b, objectiveProperty) == "" && marker(b.Content) == "CANCELED")
}

func (a *app) boardTaskFor(p *pageState, b *core.Block) (*pageState, *core.Block) {
	if p == nil || b == nil {
		return nil, nil
	}
	path := p.doc.PathOf(b)
	for n := len(path); n > 0; n-- {
		if found := p.doc.At(path[:n]); isBoardTask(found) {
			return p, found
		}
	}
	return a.workOrigin(p)
}

func (a *app) jobBoardTask(j *dailyJob) (*pageState, *core.Block) {
	if j == nil {
		return nil, nil
	}
	if j.Agent != nil && j.Agent.Objective != "" {
		if p, b := a.g.block(j.Agent.Objective); b != nil {
			return p, b
		}
	}
	p, b := a.g.block(j.Parent)
	return a.boardTaskFor(p, b)
}

func (a *app) unmetTaskNeeds(b *core.Block) []string {
	var unmet []string
	for _, id := range strings.Fields(property(b, taskNeeds)) {
		if _, need := a.g.block(id); !boardTaskDone(need) || boardTaskCanceled(need) {
			unmet = append(unmet, id)
		}
	}
	return unmet
}

func (a *app) boardTaskGate(b *core.Block) string {
	if b == nil {
		return ""
	}
	switch {
	case boardTaskCanceled(b):
		return "Reopen this canceled task before sending work."
	case property(b, taskHold) != "":
		return "Unblock this task on the Board before starting work."
	case len(a.unmetTaskNeeds(b)) != 0:
		return "This task is waiting for its prerequisites."
	}
	return ""
}

func (a *app) boardJobMayStart(j *dailyJob) bool {
	_, task := a.jobBoardTask(j)
	return a.boardTaskGate(task) == ""
}

func (a *app) nextDailySubmissionIndex() int {
	for i, entry := range a.daily.queue {
		p, b := a.g.block(entry.Parent)
		_, task := a.boardTaskFor(p, b)
		if a.boardTaskGate(task) == "" {
			return i
		}
	}
	return -1
}

func (a *app) boardTaskActivity() map[*core.Block]taskActivity {
	activity := map[*core.Block]taskActivity{}
	if a.daily == nil {
		return activity
	}
	for _, record := range a.daily.Records {
		j := record.Job
		_, task := a.jobBoardTask(j)
		if task == nil {
			continue
		}
		handle := a.daily.currentHandle(authorOfReply(record, j))
		if handle != "" {
			handle = "@" + handle
		}
		at := j.StartedAt
		if at.IsZero() && j.Agent != nil {
			at = j.Agent.QueuedAt
		}
		old := activity[task]
		if old.job == nil || activityPriority(j) > activityPriority(old.job) ||
			activityPriority(j) == activityPriority(old.job) && (at.After(old.at) || at.Equal(old.at) && j.ID > old.job.ID) {
			activity[task] = taskActivity{job: j, handle: handle, at: at, queued: old.queued}
		}
	}
	for _, req := range a.daily.queue {
		p, b := a.g.block(req.Parent)
		if _, task := a.boardTaskFor(p, b); task != nil {
			entry := activity[task]
			entry.queued = true
			if entry.handle == "" {
				entry.handle = "@agent"
			}
			activity[task] = entry
		}
	}
	return activity
}

func activityPriority(job *dailyJob) int {
	switch job.State {
	case agentWaiting:
		return 3
	case "Running", "Canceling":
		return 2
	case "Queued":
		return 1
	}
	return 0
}

func (a *app) boardProjection() []boardTask {
	_, tasks := a.boardProjectionActivity()
	return tasks
}

// boardProjectionActivity is boardProjection with the activity it was
// built from, for callers that need both without computing it twice.
func (a *app) boardProjectionActivity() (map[*core.Block]taskActivity, []boardTask) {
	var tasks []boardTask
	activity := a.boardTaskActivity()
	for _, p := range a.fileList() {
		if agentNoteID(p) != "" {
			continue
		}
		walk(p.doc.Blocks, func(b *core.Block) {
			if !isBoardTask(b) {
				return
			}
			tasks = append(tasks, a.describeBoardTask(p, b, activity[b]))
		})
	}
	return activity, tasks
}

func (a *app) describeBoardTask(p *pageState, b *core.Block, activity taskActivity) boardTask {
	task := boardTask{page: p, block: b}
	if id := property(b, taskAssignee); id != "" && a.daily != nil {
		if profile, ok := a.daily.agentProfileByID(id); ok {
			task.assignee = "@" + profile.Handle
		} else {
			task.assignee = "Unavailable agent"
		}
	}
	blockSupertagNames(b, func(tag string) {
		if !slices.Contains(task.labels, tag) {
			task.labels = append(task.labels, tag)
		}
	})
	task.state, task.reason, task.actor = a.boardStatus(b, activity)
	if task.state == boardNeedsAnswer {
		task.question = activity.job
	}
	return task
}

func (a *app) boardStatus(b *core.Block, activity taskActivity) (boardState, string, string) {
	needs := a.unmetTaskNeeds(b)
	switch {
	case boardTaskDone(b):
		for _, child := range b.Children {
			if child.ID != "" && child.ID == workSummaryID(b.ID) {
				summary, _, _ := strings.Cut(child.Content, " [[")
				return boardCompleted, summary, ""
			}
		}
		return boardCompleted, "", ""
	case boardTaskCanceled(b):
		return boardCanceled, property(b, taskCanceled), ""
	case property(b, taskHold) != "":
		return boardBlocked, property(b, taskHold), ""
	case len(needs) != 0:
		id := needs[0]
		if _, need := a.g.block(id); need != nil {
			return boardWaiting, "Needs " + objectiveTitle(need), ""
		}
		return boardWaiting, "Missing prerequisite", ""
	case activity.queued:
		if activity.job == nil || activityPriority(activity.job) < 2 {
			return boardReady, "Queued", activity.handle
		}
	}
	j := activity.job
	if reopened, err := time.Parse(time.RFC3339Nano, property(b, taskReopened)); err == nil &&
		j != nil && activityPriority(j) == 0 && reopened.After(activity.at) {
		j = nil
	}
	if j != nil {
		switch j.State {
		case agentWaiting:
			return boardNeedsAnswer, questionPreview(j), activity.handle
		case "Queued":
			return boardReady, "Queued", activity.handle
		case "Running":
			return boardClaimed, "Running", activity.handle
		case "Canceling":
			return boardClaimed, "Canceling", activity.handle
		case "Failed":
			return boardFailed, j.Error, activity.handle
		case "Canceled":
			return boardCanceled, "Run canceled", activity.handle
		case "Ready", "Needs your review":
			return boardBlocked, "Ready for review", activity.handle
		}
	}
	switch marker(b.Content) {
	case "WAITING":
		return boardWaiting, "", ""
	case "DOING":
		return boardClaimed, "In progress", ""
	}
	return boardReady, "", ""
}

func (a *app) allowBoardDependency(taskID, dependencyID string) bool {
	visited := map[string]bool{}
	var reaches func(string) bool
	reaches = func(id string) bool {
		if id == taskID {
			return true
		}
		if visited[id] {
			return false
		}
		visited[id] = true
		_, b := a.g.block(id)
		if b != nil {
			for _, need := range strings.Fields(property(b, taskNeeds)) {
				if reaches(need) {
					return true
				}
			}
		}
		return false
	}
	return taskID != "" && dependencyID != "" && !reaches(dependencyID)
}

func (a *app) setBoardProperty(p *pageState, b *core.Block, key, value string) bool {
	if a.open(p) != nil || p.doc.PathOf(b) == nil {
		a.notice = "The outline changed. Open the task and try again."
		return false
	}
	before := p.doc.Clone()
	at := len(b.Properties)
	for i, prop := range b.Properties {
		if prop[0] == key {
			at = i
			break
		}
	}
	if at == len(b.Properties) && value == "" {
		return true
	}
	line := ""
	if value != "" {
		line = key + ":: " + value
	}
	if err := core.ApplyOps(p.doc, []core.Op{{Op: "set_property", At: p.doc.PathOf(b), Offset: at, Content: line}}); err != nil {
		a.notice = err.Error()
		return false
	}
	a.dailyEdit(p)
	if err := a.dailySave(p); err != nil {
		a.replaceDoc(p, before)
		a.dailyEdit(p)
		a.notice = "Could not save the task."
		return false
	}
	return true
}

func (a *app) boardDependency(p *pageState, b *core.Block, dep boardTask, remove bool) {
	taskID := a.blockID(acItem{p: p, b: b})
	needID := a.blockID(acItem{p: dep.page, b: dep.block})
	if taskID == "" || needID == "" {
		return
	}
	needs := strings.Fields(property(b, taskNeeds))
	if remove {
		needs = slices.DeleteFunc(needs, func(id string) bool { return id == needID })
	} else {
		if slices.Contains(needs, needID) {
			return
		}
		if len(needs) >= maxTaskPrerequisites {
			a.notice = "A task can have up to 20 prerequisites."
			return
		}
		if !a.allowBoardDependency(taskID, needID) {
			a.notice = "This prerequisite would create a dependency cycle."
			return
		}
		needs = append(needs, needID)
		if err := a.dailySave(dep.page); err != nil {
			a.notice = "Could not save the prerequisite."
			return
		}
	}
	a.setBoardProperty(p, b, taskNeeds, strings.Join(needs, " "))
}

func (a *app) boardDone(task boardTask) {
	p, b := task.page, task.block
	if reason := a.boardTaskGate(b); reason != "" {
		a.notice = reason
		return
	}
	if a.boardTaskHasPending(b) {
		a.notice = "Wait for the task’s agent work to finish."
		return
	}
	if property(b, objectiveProperty) != "" {
		a.toggleObjective(p, b)
		return
	}
	a.boardMarker(p, b, "DONE")
}

func (a *app) boardMarker(p *pageState, b *core.Block, next string) {
	if a.open(p) != nil || p.doc.PathOf(b) == nil {
		return
	}
	before := p.doc.Clone()
	previous := marker(b.Content)
	text := next + " " + strings.TrimSpace(strings.TrimPrefix(b.Content, previous))
	if err := core.ApplyOps(p.doc, []core.Op{{Op: "set_content", At: p.doc.PathOf(b), Content: text}}); err != nil {
		a.notice = err.Error()
		return
	}
	a.dailyEdit(p)
	if err := a.dailySave(p); err != nil {
		a.replaceDoc(p, before)
		a.dailyEdit(p)
		a.notice = "Could not save the task."
	}
}

func (a *app) boardTaskHasPending(b *core.Block) bool {
	return b.ID != "" && a.daily != nil && a.objectiveBusy(b.ID)
}

func (a *app) cancelBoardTask(task boardTask, reason string) {
	if reason = strings.TrimSpace(reason); reason == "" {
		reason = "Canceled by the user"
	}
	if !a.setBoardProperty(task.page, task.block, taskCanceled, trimRunes(reason, 300)) {
		return
	}
	s := a.daily
	s.queue = slices.DeleteFunc(s.queue, func(req dailySubmission) bool {
		p, b := a.g.block(req.Parent)
		_, owner := a.boardTaskFor(p, b)
		return owner == task.block
	})
	for _, record := range s.Records {
		j := record.Job
		_, owner := a.jobBoardTask(j)
		if owner != task.block {
			continue
		}
		if record.Agent != nil {
			a.cancelAgent(record)
		} else {
			a.cancelActiveBoardRun(record)
		}
	}
}

func (a *app) cancelActiveBoardRun(record *dailyRecord) {
	s, j := a.daily, record.Job
	if j == nil || j.State != "Running" || s.active != record.key() {
		return
	}
	if record.Agent != nil {
		a.cancelAgent(record)
		return
	}
	j.State = "Canceling"
	if err := s.persist(); err != nil {
		j.State = "Running"
		a.notice = err.Error()
		return
	}
	s.cancel()
}

func (a *app) releaseBoardClaim(task boardTask) {
	record := a.daily.Records[a.daily.active]
	if record == nil || record.Job == nil || record.Job.State != "Running" {
		return
	}
	_, current := a.jobBoardTask(record.Job)
	if current != task.block {
		return
	}
	if a.setBoardProperty(task.page, task.block, taskReopened, time.Now().UTC().Format(time.RFC3339Nano)) {
		a.cancelActiveBoardRun(record)
	}
}

func (a *app) startBoardTask(task boardTask) error {
	p, b := task.page, task.block
	if boardTaskCanceled(b) || boardTaskDone(b) {
		return errors.New("Reopen the task before starting work.")
	}
	id := property(b, taskAssignee)
	profile := a.daily.builtInAgent()
	if id != "" {
		var ok bool
		profile, ok = a.daily.agentProfileByID(id)
		if !ok || profile.Archived {
			return errors.New("Assign an available agent first.")
		}
	}
	if err := a.open(p); err != nil {
		return err
	}
	if p.doc.PathOf(b) == nil {
		return errors.New("The source task moved. Open it and try again.")
	}
	if property(b, objectiveProperty) == "" && !a.setBoardProperty(p, b, objectiveProperty, objectiveDoing) {
		return errors.New("Could not save the task before starting work.")
	}
	root, document := b, p
	if work, anchor := a.g.block(workRecordID(b.ID)); anchor != nil {
		root, document = anchor, work
	}
	text := "@" + profile.Handle + " Work on this objective and report the result."
	child := core.AppendBlock(document.doc, root, text)
	a.dailyEdit(document)
	if err := a.dailySave(document); err != nil {
		return err
	}
	a.sendSavedAgentMention(document, child, text, true)
	if _, sent := a.daily.mentionSubmission(child.ID); !sent {
		return errors.New(pick(a.notice != "", a.notice, "The request could not be queued."))
	}
	return nil
}

func questionPreview(j *dailyJob) string {
	if j == nil || j.Question == nil || len(j.Question.Prompts) == 0 {
		return ""
	}
	return strings.TrimSpace(j.Question.Prompts[0].Question)
}

// Some agent questions originate in prose (including agent notes), with
// no Board task to represent them.
func (a *app) unlistedAgentQuestions(tasks []boardTask) []boardTask {
	if a.daily == nil {
		return nil
	}
	seen := make(map[*dailyJob]bool)
	for _, task := range tasks {
		seen[task.question] = true
	}
	var waiting []boardTask
	for _, id := range a.daily.statusIDs() {
		r := a.daily.Records[id]
		j := r.Job
		if j.State != agentWaiting || j.Question == nil || seen[j] {
			continue
		}
		if p, request := a.g.block(j.Child); request != nil {
			handle := a.daily.currentHandle(authorOfReply(r, j))
			waiting = append(waiting, boardTask{page: p, block: request, state: boardNeedsAnswer,
				question: j, reason: questionPreview(j), actor: "@" + handle})
		}
	}
	return waiting
}
