package main

// The Board's one user-facing status vocabulary. Lanes, cards, the Needs
// you rows, the task pane caption and the status filter all read a task's
// status through taskStatus, so the same task never reads two ways.
const (
	statusToDo          = "To do"
	statusQueued        = "Queued"
	statusWaiting       = "Waiting"
	statusRunning       = "Running"
	statusDoing         = "In progress"
	statusOnHold        = "On hold"
	statusReview        = "Ready for review"
	statusWaitingForYou = agentWaiting
	statusRunFailed     = "Run failed"
	statusDone          = "Done"
	statusCanceled      = "Canceled"
)

// taskStatuses is the status filter's order: the way work moves.
var taskStatuses = []string{statusToDo, statusQueued, statusWaiting, statusRunning, statusDoing,
	statusOnHold, statusWaitingForYou, statusRunFailed, statusReview, statusDone, statusCanceled}

func taskStatus(task boardTask) string {
	switch task.state {
	case boardNeedsAnswer:
		return statusWaitingForYou
	case boardWaiting:
		return statusWaiting
	case boardReady:
		return pick(task.reason == "Queued", statusQueued, statusToDo)
	case boardClaimed:
		return pick(task.reason == "In progress", statusDoing, statusRunning)
	case boardBlocked:
		return pick(task.reason == "Ready for review", statusReview, statusOnHold)
	case boardFailed:
		return statusRunFailed
	case boardCompleted:
		return statusDone
	case boardCanceled:
		return statusCanceled
	}
	return statusToDo
}

// taskDetail is the reason worth adding under the status word, if any.
func taskDetail(task boardTask) string {
	switch task.reason {
	case "", "Queued", "Running", "In progress", "Ready for review":
		return ""
	}
	return task.reason
}

func needsYouRank(task boardTask) int {
	switch taskStatus(task) {
	case statusWaitingForYou:
		return 0
	case statusRunFailed:
		return 1
	case statusReview:
		return 2
	}
	return 3
}
