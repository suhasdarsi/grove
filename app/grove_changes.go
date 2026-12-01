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
		return nil, errors.New("There’s no saved Grove commit to show.")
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
		return errors.New("Grove’s current commit moved. The unfinished change was kept.")
	}
	if _, err := g.git(ctx, dir, "restore", "--source="+base, "--staged", "--worktree", "--", "."); err != nil {
		return errors.New("Couldn’t restore the tracked files in Grove’s checkout.")
	}
	if head, err = g.sourceHead(ctx, dir); err != nil || head != base {
		return errors.New("Grove’s current commit moved during discard.")
	}
	if _, err := g.git(ctx, dir, "clean", "-fd", "--", "."); err != nil {
		return errors.New("Couldn’t remove the untracked files in Grove’s checkout.")
	}
	if head, err := g.cleanHead(ctx, dir); err != nil || head != base {
		return errors.New("Grove’s checkout still has changes Git couldn’t discard.")
	}
	return nil
}

func (g groveTools) revertChange(ctx context.Context, dir, commit string) (string, error) {
	if !gitObjectID(commit) {
		return "", errors.New("There’s no saved Grove commit to remove.")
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
		return "", errors.New("Couldn’t read Grove’s origin/main.")
	}
	_, err = g.git(ctx, dir, "merge-base", "--is-ancestor", commit, origin)
	if err == nil {
		return "", errors.New("This change is already in origin/main.")
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 {
		return "", errors.New("Couldn’t verify whether this change was published.")
	}
	if current, err := g.cleanHead(ctx, dir); err != nil || current != head {
		return "", errors.New("The Grove checkout changed before removal.")
	}
	if _, err := g.git(ctx, dir, "merge-base", "--is-ancestor", commit, head); err != nil {
		return "", errors.New("This change isn’t in the current Grove branch.")
	}
	for _, name := range []string{"sequencer", "REVERT_HEAD", "CHERRY_PICK_HEAD", "MERGE_HEAD", "rebase-merge", "rebase-apply"} {
		path, err := g.git(ctx, dir, "rev-parse", "--path-format=absolute", "--git-path", name)
		if err != nil || !filepath.IsAbs(path) {
			return "", errors.New("Couldn’t check Grove’s Git operation state.")
		}
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			return "", errors.New("Finish the current Git operation before removing a Grove change.")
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
			return "", errors.New("Couldn’t finish or clean up the Grove revert. Review the checkout.")
		}
		return "", errors.New("Couldn’t remove the change. Git could not apply the revert cleanly.")
	}
	return g.sourceHead(ctx, dir)
}

func (a *app) changeGroveJob(j *dailyJob, remove bool) {
	if a.groveBusy() || a.daily.active != "" || a.daily.planning != nil {
		a.notice = "Wait for Grove’s current source operation to finish."
		return
	}
	if remove && (j.Grove.Commit == "" || j.Grove.Revert != "" || j.Grove.ReleaseURL != "") ||
		!remove && (!unfinishedGrove(j) || a.daily.unfinishedGroveIn(j.Agent.Project) != j) {
		return
	}
	tools, source, graph, daily := a.sourceTools(), a.prefs.GroveSource, a.dir, a.groveDailyDir()
	if j.Agent.Project != source {
		a.notice = "Select this change’s Grove checkout before continuing."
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
		a.groveDiff = result.details
	})
}

func (a *app) groveChangeView(c *ui.Context) {
	d := a.groveDiff
	if d == nil {
		return
	}
	w, h := c.Size()
	width := min(w-32, 780)
	ui.Overlay(c, func() {
		scrim := ui.Box(c.Key("grove diff scrim")).Absolute().Size(w, h).Background(ui.Hex("#000000").Alpha(.3))
		if scrim.Clicked() {
			a.groveDiff = nil
			c.Invalidate()
		}
		ui.Column(c.Key("grove diff")).Absolute().Left((w - width) / 2).Top(24).Width(width).Height(h - 48).Padding(16).
			Gap(8).Background(a.th.raised).Children(func() {
			ui.Row(c).Children(func() {
				tsH3.on(ui.Text(c, "Grove change "+d.Commit[:12])).TextColor(a.th.text).Grow(1)
				if a.button(c, "close diff", "Close", false).Clicked() {
					a.groveDiff = nil
					c.Invalidate()
				}
			})
			ui.Scroll(c.Key("grove diff contents")).Grow(1).Children(func() {
				ui.Column(c).Gap(8).Children(func() {
					for _, file := range d.Files {
						tsUI.on(ui.Text(c, file)).TextColor(a.th.text2)
					}
					for line := range strings.SplitSeq(d.Diff, "\n") {
						tsCaption.on(ui.Text(c, line)).TextColor(a.th.text)
					}
					if d.Truncated {
						tsUI.on(ui.Text(c, "Diff truncated.")).TextColor(a.th.text2)
					}
				})
			})
		})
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
				if m.Item("Retry Grove change").Chosen() {
					a.queueThreadAction(c, func() {
						for _, r := range a.daily.Records {
							if r.Job == j {
								a.retryDailyRun(r)
								return
							}
						}
					})
				}
				a.groveDestructiveItem(c, m, j, false)
			}
			if publish && m.Item("Publish new version").Chosen() {
				a.queueThreadAction(c, func() { a.requestGroveRelease(j) })
			}
			if show && m.Item("Show what changed").Chosen() {
				a.queueThreadAction(c, func() { a.showGroveChange(j) })
			}
			if remove {
				a.groveDestructiveItem(c, m, j, true)
			}
		}
	}
	var trailing func()
	if run.ReleaseLine != "" || run.Revert != "" || run.Discarded || run.BlockedBy != "" {
		trailing = func() {
			a.groveReleaseLine(c, j)
			if run.Revert != "" || run.Discarded {
				tsCaption.on(ui.Text(c, pick(run.Revert != "", "Removed from Grove’s code", "Discarded Grove change"))).TextColor(a.th.text2)
			}
			if run.BlockedBy != "" {
				link := tsCaption.on(ui.Text(c, "Open unfinished Grove change")).TextColor(a.th.link).Cursor(ui.CursorPointer)
				if link.Clicked() {
					a.queueThreadAction(c, func() { a.focusDaily(run.BlockedBy) })
				}
			}
		}
	}
	return menu, trailing
}

func (a *app) groveDestructiveItem(c *ui.Context, m *ui.Menu, j *dailyJob, remove bool) {
	label := pick(remove, "Remove from Grove’s code", "Discard Grove change")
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
