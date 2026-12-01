package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// groveCatchUpMessage names the merge that brings GitHub's version into a
// copy with saved local changes. outgoingChanges leaves merges out, so it
// never shows as a change he made.
const groveCatchUpMessage = "Bring in Grove’s code from GitHub"

// groveCatchUpClash is a catch-up that would mix GitHub's version with a
// saved local change editing the same lines. The tree is left as it was.
type groveCatchUpClash struct{ Request string }

func (e *groveCatchUpClash) Error() string {
	if e.Request != "" {
		return "GitHub has changes that clash with the change “" + trimRunes(e.Request, 100) +
			"” saved here. Remove that change from Grove’s code, then try again."
	}
	return "GitHub has changes that clash with a change saved here. Remove that change from Grove’s code, then try again."
}

// catchUp brings the checked-out main up to the fetched GitHub main. head
// is the clean starting point the caller just read. With no local changes
// it fast-forwards; with local changes it makes a merge commit, so the
// commit ids saved on blocks stay valid. A clash aborts and leaves head.
// It does nothing while a publish or another git operation is in progress.
func (g groveTools) catchUp(ctx context.Context, dir, head string) (string, error) {
	if !gitObjectID(head) {
		return head, errors.New("Couldn’t read Grove’s code folder.")
	}
	if _, err := g.git(ctx, dir, "symbolic-ref", "--quiet", "HEAD"); err != nil {
		return head, nil // not on main; leave it alone
	}
	gitDir, err := g.git(ctx, dir, "rev-parse", "--absolute-git-dir")
	if err != nil || !filepath.IsAbs(gitDir) {
		return head, errors.New("Couldn’t read Grove’s code folder.")
	}
	store := filepath.Join(gitDir, "grove-publish")
	if _, err := os.Lstat(filepath.Join(store, "pending.json")); !os.IsNotExist(err) {
		return head, nil // a prepared release is waiting to finish
	}
	lock, err := os.OpenFile(store+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return head, nil
	}
	defer lock.Close()
	if unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB) != nil {
		return head, nil // publishing right now
	}
	for _, name := range []string{"MERGE_HEAD", "REVERT_HEAD", "CHERRY_PICK_HEAD", "sequencer", "rebase-merge", "rebase-apply"} {
		if _, err := os.Lstat(filepath.Join(gitDir, name)); !os.IsNotExist(err) {
			return head, nil
		}
	}
	origin, err := g.git(ctx, dir, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/main")
	if err != nil || !gitObjectID(origin) {
		return head, nil // nothing fetched yet
	}
	if _, err := g.git(ctx, dir, "merge-base", "--is-ancestor", origin, head); err == nil {
		return head, nil // already has everything on GitHub
	}
	if current, err := g.cleanHead(ctx, dir); err != nil || current != head {
		return head, nil
	}
	if _, err := g.git(ctx, dir, "merge-base", "--is-ancestor", head, origin); err == nil {
		if _, err := g.git(ctx, dir, "merge", "--ff-only", "--no-stat", origin); err != nil {
			return g.restoreAfterCatchUp(dir, head, nil)
		}
	} else {
		args := []string{"merge", "--no-ff", "--no-edit", "--no-stat", "--no-rerere-autoupdate", "-m", groveCatchUpMessage, origin}
		if _, err := g.git(ctx, dir, "var", "GIT_AUTHOR_IDENT"); err != nil {
			args = append([]string{"-c", "user.name=Grove", "-c", "user.email=grove@localhost"}, args...)
		}
		if _, err := g.git(ctx, dir, args...); err != nil {
			clash := &groveCatchUpClash{Request: g.clashingRequest(ctx, dir, origin, head)}
			return g.restoreAfterCatchUp(dir, head, clash)
		}
	}
	merged, err := g.cleanHead(ctx, dir)
	if err != nil {
		return g.restoreAfterCatchUp(dir, head, nil)
	}
	if _, err := g.git(ctx, dir, "merge-base", "--is-ancestor", origin, merged); err != nil {
		return merged, errors.New("Couldn’t bring in Grove’s code from GitHub.")
	}
	return merged, nil
}

// clashingRequest names the newest saved change that edits a file in
// conflict, read while the failed merge is still in place.
func (g groveTools) clashingRequest(ctx context.Context, dir, origin, head string) string {
	files, err := g.git(ctx, dir, "diff", "--name-only", "--diff-filter=U", "-z")
	if err != nil || files == "" {
		return ""
	}
	args := []string{"log", "-1", "--no-merges", "--format=%s", origin + ".." + head, "--"}
	for file := range strings.SplitSeq(strings.Trim(files, "\x00"), "\x00") {
		if file != "" {
			args = append(args, ":(literal)"+file)
		}
	}
	subject, err := g.git(ctx, dir, args...)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(subject)
}

// restoreAfterCatchUp puts the folder back exactly at head after a failed
// catch-up. It uses its own context so a timed-out run still cleans up.
func (g groveTools) restoreAfterCatchUp(dir, head string, cause error) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if gitDir, err := g.git(ctx, dir, "rev-parse", "--absolute-git-dir"); err == nil && filepath.IsAbs(gitDir) {
		if _, err := os.Lstat(filepath.Join(gitDir, "MERGE_HEAD")); err == nil {
			_, _ = g.git(ctx, dir, "merge", "--abort")
		}
	}
	if current, err := g.cleanHead(ctx, dir); err != nil || current != head {
		return head, errors.New("Couldn’t put Grove’s code back after getting GitHub’s changes.")
	}
	if cause == nil {
		cause = errors.New("Couldn’t bring in Grove’s code from GitHub.")
	}
	return head, cause
}

// changeStart is the clean starting point for a change run. It tries to
// catch up with GitHub first; being offline or a clash leaves the code
// already here, and the run goes ahead on it.
func (g groveTools) changeStart(ctx context.Context, dir string, catchUp bool) (string, error) {
	head, err := g.cleanHead(ctx, dir)
	if err != nil || !catchUp {
		return head, err
	}
	fetch, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if g.fetchGroveMain(fetch, dir) == nil {
		_, _ = g.catchUp(ctx, dir, head) // a clash keeps the code already here
	}
	return g.cleanHead(ctx, dir)
}
