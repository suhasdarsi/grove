package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type groveChangeDetails struct {
	Commit    string
	Files     []string
	Diff      string
	Truncated bool
}

func (g groveTools) changeDetails(ctx context.Context, dir, commit string) (*groveChangeDetails, error) {
	if !gitObjectID(commit) {
		return nil, errors.New("There’s no saved change to show.")
	}
	args := []string{"show", "--format=", "--no-ext-diff", "--no-textconv"}
	files, err := g.git(ctx, dir, append(append([]string{}, args...), "--name-status", commit, "--")...)
	if err != nil {
		return nil, errors.New("Couldn’t read the files in this Grove change.")
	}
	diff, err := g.git(ctx, dir, append(args, "--patch", commit, "--")...)
	if err != nil {
		return nil, errors.New("Couldn’t read the diff for this Grove change.")
	}
	const limit = 48000
	capped := trimRunes(diff, limit)
	return &groveChangeDetails{Commit: commit, Files: strings.Split(files, "\n"), Diff: capped, Truncated: len(capped) < len(diff)}, nil
}

func (g groveTools) discardChange(ctx context.Context, dir, base string) error {
	head, err := g.sourceHead(ctx, dir)
	if err != nil || head != base || !gitObjectID(base) {
		return errors.New("Grove’s code changed since this run started. The unfinished change was kept.")
	}
	if _, err := g.git(ctx, dir, "restore", "--source="+base, "--staged", "--worktree", "--", "."); err != nil {
		return errors.New("Couldn’t put back the files this change edited.")
	}
	if head, err = g.sourceHead(ctx, dir); err != nil || head != base {
		return errors.New("Grove’s code changed while discarding.")
	}
	if _, err := g.git(ctx, dir, "clean", "-fd", "--", "."); err != nil {
		return errors.New("Couldn’t remove the files this change added.")
	}
	if head, err := g.cleanHead(ctx, dir); err != nil || head != base {
		return errors.New("Some edits in Grove’s code couldn’t be discarded.")
	}
	return nil
}

func (g groveTools) revertChange(ctx context.Context, dir, commit string) (string, error) {
	if !gitObjectID(commit) {
		return "", errors.New("There’s no saved change to remove.")
	}
	head, err := g.cleanHead(ctx, dir)
	if err != nil {
		return "", err
	}
	if err := g.fetchGroveMain(ctx, dir); err != nil {
		return "", err
	}
	origin, err := g.git(ctx, dir, "rev-parse", "--verify", "refs/remotes/origin/main")
	if err != nil || !gitObjectID(origin) {
		return "", errors.New("Couldn’t read what is already on GitHub.")
	}
	_, err = g.git(ctx, dir, "merge-base", "--is-ancestor", commit, origin)
	if err == nil {
		return "", errors.New("This change is already published.")
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 {
		return "", errors.New("Couldn’t verify whether this change was published.")
	}
	if current, err := g.cleanHead(ctx, dir); err != nil || current != head {
		return "", errors.New("Grove’s code changed before removal.")
	}
	if _, err := g.git(ctx, dir, "merge-base", "--is-ancestor", commit, head); err != nil {
		return "", errors.New("This change isn’t in Grove’s code on this Mac.")
	}
	for _, name := range []string{"sequencer", "REVERT_HEAD", "CHERRY_PICK_HEAD", "MERGE_HEAD", "rebase-merge", "rebase-apply"} {
		path, err := g.git(ctx, dir, "rev-parse", "--path-format=absolute", "--git-path", name)
		if err != nil || !filepath.IsAbs(path) {
			return "", errors.New("Couldn’t check whether Grove’s code is in the middle of another change.")
		}
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			return "", errors.New("Grove’s code is in the middle of another change. Finish it before removing this one.")
		}
	}
	args := []string{"revert", "--no-edit", commit}
	if _, err := g.git(ctx, dir, "var", "GIT_AUTHOR_IDENT"); err != nil {
		args = append([]string{"-c", "user.name=Grove", "-c", "user.email=grove@localhost"}, args...)
	}
	if _, err := g.git(ctx, dir, args...); err != nil {
		cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, _ = g.git(cleanup, dir, "revert", "--abort")
		if current, stateErr := g.cleanHead(cleanup, dir); stateErr != nil || current != head {
			return "", errors.New("Couldn’t finish removing the change from Grove’s code.")
		}
		return "", errors.New("Couldn’t remove the change: later changes touch the same code.")
	}
	return g.sourceHead(ctx, dir)
}

func (a *app) changeGroveJob(j *dailyJob, remove bool) {
	if a.groveBusy() || a.daily.active != "" || a.daily.planning != nil {
		a.notice = "Wait for the current change to Grove’s code to finish."
		return
	}
	if remove && (j.Grove.Commit == "" || j.Grove.Revert != "" || j.Grove.ReleaseURL != "") ||
		!remove && (!unfinishedGrove(j) || a.daily.unfinishedGroveIn(j.Agent.Project) != j) {
		return
	}
	tools, source, graph, daily := a.sourceTools(), a.prefs.GroveSource, a.dir, a.groveDailyDir()
	if j.Agent.Project != source {
		a.notice = "This change was made in a different copy of Grove’s code. Choose that folder in Settings first."
		return
	}
	id := pick(remove, j.Grove.Commit, j.Grove.Base)
	a.runGroveOperation(2*time.Minute, func(ctx context.Context) groveResult {
		if remove {
			folder, err := groveCheckout(source, graph, daily)
			if err != nil {
				return groveResult{err: err}
			}
			commit, err := tools.revertChange(ctx, folder, id)
			return groveResult{commit: commit, err: err}
		}
		folder, err := tools.recoveryCheckout(ctx, source, graph, daily, id)
		if err != nil {
			return groveResult{err: err}
		}
		return groveResult{err: tools.discardChange(ctx, folder, id)}
	}, func(result groveResult) {
		if result.err != nil {
			a.notice = result.err.Error()
			return
		}
		if remove {
			j.Grove.Revert = result.commit
			a.groveJobState(j, "Removed", "")
		} else {
			j.Grove.Discarded = true
			j.Grove.Failure = nil
			a.groveJobState(j, "Discarded", "")
		}
	})
}

func (a *app) showGroveChange(j *dailyJob) {
	if a.groveBusy() {
		return
	}
	tools, project, graph, daily := a.sourceTools(), j.Agent.Project, a.dir, a.groveDailyDir()
	commit := j.Grove.Commit
	a.runGroveOperation(30*time.Second, func(ctx context.Context) groveResult {
		source, err := groveCheckout(project, graph, daily)
		if err != nil {
			return groveResult{err: err}
		}
		details, err := tools.changeDetails(ctx, source, commit)
		return groveResult{details: details, err: err}
	}, func(result groveResult) {
		if result.err != nil {
			a.notice = result.err.Error()
			return
		}
		a.groveDiff, a.groveDiffJob, a.groveDiffOpen = result.details, j, false
	})
}

func (a *app) groveChangeControls(c *ui.Context, j *dailyJob) (func(*ui.Menu), func()) {
	if j == nil {
		return nil, nil
	}
	run := j.Grove
	retry := unfinishedGrove(j)
	show := run.Commit != ""
	publish := j.State == "Ready" && !run.Publish && run.Revert == "" && run.ReleaseURL == "" ||
		j.State == "Failed" && run.Publish && j.Agent.Project != ""
	remove := j.State == "Ready" && show && run.Revert == "" && run.ReleaseURL == ""
	var menu func(*ui.Menu)
	if retry || show || publish {
		menu = func(m *ui.Menu) {
			if retry {
				if m.Item("Try again").Chosen() {
					a.queueThreadAction(c, func() { a.retryGroveJob(j) })
				}
				a.groveDestructiveItem(c, m, j, false)
			}
			if publish && m.Item("Publish new version…").Chosen() {
				a.queueThreadAction(c, func() { a.requestGroveRelease(j) })
			}
			if show && m.Item("Show what changed").Chosen() {
				a.queueThreadAction(c, func() { a.showGroveChange(j) })
			}
			if remove {
				m.Separator()
				a.groveDestructiveItem(c, m, j, true)
			}
		}
	}
	// The result line, the publish frames and Show what changed sit under
	// the row (groveBelowRow); only the blocked-by link stays beside it.
	var trailing func()
	if run.BlockedBy != "" {
		trailing = func() {
			link := tsCaption.on(ui.Text(c, "Go to the unfinished change")).TextColor(a.th.link).Cursor(ui.CursorPointer)
			if link.Clicked() {
				a.queueThreadAction(c, func() { a.focusDaily(run.BlockedBy) })
			}
		}
	}
	return menu, trailing
}

// retryGroveJob runs the record holding j again, as the menu's Try again.
func (a *app) retryGroveJob(j *dailyJob) {
	for _, r := range a.daily.Records {
		if r.Job == j {
			a.retryDailyRun(r)
			return
		}
	}
}

func (a *app) groveDestructiveItem(c *ui.Context, m *ui.Menu, j *dailyJob, remove bool) {
	label := pick(remove, "Remove from Grove’s code", "Discard this change")
	key := j.ID + label
	if a.groveRemoveArmed == key {
		label = pick(remove, "Click again to remove", "Click again to discard")
	}
	if m.Item(label).Chosen() {
		a.queueThreadAction(c, func() {
			if a.groveRemoveArmed != key {
				a.groveRemoveArmed = key
				return
			}
			a.groveRemoveArmed = ""
			a.changeGroveJob(j, remove)
		})
	}
}
