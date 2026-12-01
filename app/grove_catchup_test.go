package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// githubCommit makes a commit on top of base that only "GitHub" has, in a
// separate temporary worktree, and points the fixture's GitHub main at it.
func (f *groveReleaseFixture) githubCommit(t *testing.T, base, file, content, message string) string {
	t.Helper()
	ctx := t.Context()
	other := filepath.Join(t.TempDir(), "github")
	if _, err := f.tools.git(ctx, f.source, "worktree", "add", "--detach", other, base); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, file), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.tools.git(ctx, other, "add", "--all"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.tools.git(ctx, other, "commit", "-m", message); err != nil {
		t.Fatal(err)
	}
	commit, err := f.tools.git(ctx, other, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.tools.git(ctx, f.source, "worktree", "remove", "--force", other); err != nil {
		t.Fatal(err)
	}
	f.remoteMain = commit
	return commit
}

func (f *groveReleaseFixture) contains(t *testing.T, ancestor, head string) bool {
	t.Helper()
	_, err := f.tools.git(t.Context(), f.source, "merge-base", "--is-ancestor", ancestor, head)
	return err == nil
}

func TestGroveCatchUpFastForwardsWithoutLocalChanges(t *testing.T) {
	f := newGroveReleaseFixture(t)
	if _, err := f.tools.git(t.Context(), f.source, "reset", "--hard", f.origin); err != nil {
		t.Fatal(err)
	}
	github := f.githubCommit(t, f.origin, "remote", "from github", "Change made on GitHub")
	head, err := f.tools.changeStart(t.Context(), f.source, true)
	if err != nil || head != github || f.fetches != 1 {
		t.Fatalf("a copy with no saved changes was not brought up to GitHub: %q %v fetches=%d", head, err, f.fetches)
	}
	if parents, _ := f.tools.git(t.Context(), f.source, "rev-list", "--parents", "-n", "1", head); len(strings.Fields(parents)) != 2 {
		t.Fatalf("fast-forward made a new commit: %q", parents)
	}
}

func TestGroveCatchUpMergesAroundSavedChanges(t *testing.T) {
	f := newGroveReleaseFixture(t)
	first, err := f.tools.git(t.Context(), f.source, "rev-parse", "HEAD~1")
	if err != nil {
		t.Fatal(err)
	}
	github := f.githubCommit(t, f.origin, "remote", "from github", "Change made on GitHub")
	head, err := f.tools.changeStart(t.Context(), f.source, true)
	if err != nil || head == f.localHead || head == github {
		t.Fatalf("saved changes were not merged with GitHub: %q %v", head, err)
	}
	parents, _ := f.tools.git(t.Context(), f.source, "rev-list", "--parents", "-n", "1", head)
	subject, _ := f.tools.git(t.Context(), f.source, "log", "-1", "--format=%s", head)
	if fields := strings.Fields(parents); len(fields) != 3 || fields[1] != f.localHead || fields[2] != github || subject != groveCatchUpMessage {
		t.Fatalf("expected a real merge of local main and GitHub main: %q %q", parents, subject)
	}
	for _, id := range []string{first, f.localHead, github} {
		if !f.contains(t, id, head) {
			t.Fatalf("saved commit %s is no longer in Grove’s code", id)
		}
	}
	if details, err := f.tools.changeDetails(t.Context(), f.source, first); err != nil || !strings.Contains(details.Diff, "first") {
		t.Fatalf("Show what changed broke after the catch-up: %+v %v", details, err)
	}

	plan, err := f.tools.planRelease(t.Context(), f.source)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Head != head || plan.Origin != github || len(plan.Changes) != 2 ||
		plan.Changes[0].Subject != "Change second" || plan.Changes[1].Subject != "Change first" {
		t.Fatalf("the publish list includes the catch-up or lost a change: %+v", plan.Changes)
	}
	plan.Line = "Two changes"
	if _, _, err := f.tools.publishRelease(t.Context(), plan); err != nil {
		t.Fatal(err)
	}
	if f.pushes != 1 || !f.contains(t, github, f.remoteMain) || !f.contains(t, head, f.remoteMain) {
		t.Fatalf("the pushed head lacks GitHub’s main or the saved changes: %+v", f)
	}
}

func TestGroveCatchUpKeepsRemoveWorking(t *testing.T) {
	f := newGroveReleaseFixture(t)
	first, err := f.tools.git(t.Context(), f.source, "rev-parse", "HEAD~1")
	if err != nil {
		t.Fatal(err)
	}
	f.githubCommit(t, f.origin, "remote", "from github", "Change made on GitHub")
	if _, err := f.tools.changeStart(t.Context(), f.source, true); err != nil {
		t.Fatal(err)
	}
	revert, err := f.tools.revertChange(t.Context(), f.source, first)
	if err != nil || !gitObjectID(revert) {
		t.Fatalf("Remove from Grove’s code failed after the catch-up: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.source, "first")); !os.IsNotExist(err) {
		t.Fatal("the removed change is still there")
	}
	for _, kept := range []string{"second", "remote"} {
		if _, err := os.Stat(filepath.Join(f.source, kept)); err != nil {
			t.Fatalf("removing one change lost %s", kept)
		}
	}
	plan, err := f.tools.planRelease(t.Context(), f.source)
	if err != nil || len(plan.Changes) != 3 {
		t.Fatalf("publish list after remove: %+v %v", plan, err)
	}
}

func TestGroveCatchUpClashLeavesTheCodeAsItWas(t *testing.T) {
	f := newGroveReleaseFixture(t)
	f.githubCommit(t, f.origin, "first", "github edits the same file", "Change made on GitHub")
	head, err := f.tools.changeStart(t.Context(), f.source, true)
	if err != nil || head != f.localHead {
		t.Fatalf("a clash stopped the change run or moved Grove’s code: %q %v", head, err)
	}
	gitDir, _ := f.tools.git(t.Context(), f.source, "rev-parse", "--absolute-git-dir")
	if _, err := os.Stat(filepath.Join(gitDir, "MERGE_HEAD")); !os.IsNotExist(err) {
		t.Fatal("the clash was left half done")
	}
	if data, _ := os.ReadFile(filepath.Join(f.source, "first")); string(data) != "first" {
		t.Fatalf("the clash changed a file: %q", data)
	}

	_, err = f.tools.planRelease(t.Context(), f.source)
	failure := groveErrorDetails(err)
	want := "GitHub has changes that clash with the change “Change first” saved here. Remove that change from Grove’s code, then try again."
	if failure.Kind != groveRemoteAhead || failure.Message != want || f.pushes != 0 {
		t.Fatalf("clash at publish: %+v", failure)
	}
	for _, word := range []string{"commit", "checkout", "branch", "origin", "merge", "rebase", "fetch"} {
		if strings.Contains(strings.ToLower(failure.Message), word) {
			t.Fatalf("the clash message uses %q: %s", word, failure.Message)
		}
	}
	if current, err := f.tools.cleanHead(t.Context(), f.source); err != nil || current != f.localHead {
		t.Fatalf("publish planning moved Grove’s code on a clash: %q %v", current, err)
	}

	const child = "6f1f0a8e-0000-4000-8000-0000000000c1"
	h := dailyHarness(t, map[string]string{"pages/Design.md": "- Grove work\n  id:: " + agentTestAnchor + "\n  - @grove publish\n    id:: " + child + "\n"})
	a := h.a
	a.prefs.GroveSource = f.source
	p := a.g.find("Design")
	j := &dailyJob{ID: "publish", Parent: agentTestAnchor, Child: child, State: "Failed",
		Agent: &agentRun{Handle: "grove", Label: "Grove", Engine: codexAgent, Project: f.source, Mention: "@grove publish"},
		Grove: &groveRun{Publish: true, ReleaseFailure: failure}}
	a.daily.GroveHistory = map[string]*dailyJob{"publish": j}
	a.show(place{p: p})
	a.groveJobState(j, "Failed", failure.Message)
	h.tt.Frame()
	h.tt.Advance(300 * time.Millisecond)
	h.tt.Frame()
	h.shown("Not published", "Try again")
}

func TestGroveCatchUpGoesAheadOffline(t *testing.T) {
	f := newGroveReleaseFixture(t)
	f.githubCommit(t, f.origin, "remote", "from github", "Change made on GitHub")
	f.fetchFail = true
	if err := os.Remove(filepath.Join(f.source, ".git", "refs", "remotes", "origin", "main")); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	head, err := f.tools.changeStart(t.Context(), f.source, true)
	if err != nil || head != f.localHead || f.fetches != 1 {
		t.Fatalf("an offline change run did not go ahead on the code here: %q %v", head, err)
	}
}

func TestGroveCatchUpRepairsAPublishThatDidNotMoveForward(t *testing.T) {
	f := newGroveReleaseFixture(t)
	// GitHub got the release on top of these changes, but this copy
	// stayed behind (the last step of a publish did not finish).
	release := f.githubCommit(t, f.localHead, "app/mygo.json", strings.Replace(groveFixtureConfig, "0.10.3", "0.10.4", 1), "Release Grove 0.10.4")
	head, err := f.tools.changeStart(t.Context(), f.source, true)
	if err != nil || head != release {
		t.Fatalf("the next change run did not bring in the published version: %q %v", head, err)
	}
	if _, err := f.tools.planRelease(t.Context(), f.source); err == nil || err.Error() != "Nothing new to publish." {
		t.Fatalf("after catching up there should be nothing to publish: %v", err)
	}
}

func TestGroveCatchUpSkipsAnUnfinishedChangeOrPublish(t *testing.T) {
	t.Run("unsaved edits", func(t *testing.T) {
		f := newGroveReleaseFixture(t)
		f.githubCommit(t, f.origin, "remote", "from github", "Change made on GitHub")
		if err := os.WriteFile(filepath.Join(f.source, "edit"), []byte("unfinished"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := f.tools.changeStart(t.Context(), f.source, true); err == nil || f.fetches != 0 {
			t.Fatalf("a dirty tree was touched: %v fetches=%d", err, f.fetches)
		}
		if head, _ := f.tools.sourceHead(t.Context(), f.source); head != f.localHead {
			t.Fatal("a dirty tree moved")
		}
	})
	t.Run("unfinished change owns the folder", func(t *testing.T) {
		f := newGroveReleaseFixture(t)
		f.githubCommit(t, f.origin, "remote", "from github", "Change made on GitHub")
		if head, err := f.tools.changeStart(t.Context(), f.source, false); err != nil || head != f.localHead || f.fetches != 0 {
			t.Fatalf("caught up under an unfinished change: %q %v", head, err)
		}
	})
	t.Run("prepared release", func(t *testing.T) {
		f := newGroveReleaseFixture(t)
		f.githubCommit(t, f.origin, "remote", "from github", "Change made on GitHub")
		gitDir, _ := f.tools.git(t.Context(), f.source, "rev-parse", "--absolute-git-dir")
		store := filepath.Join(gitDir, "grove-publish")
		if err := os.MkdirAll(store, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(store, "pending.json"), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		if head, err := f.tools.changeStart(t.Context(), f.source, true); err != nil || head != f.localHead {
			t.Fatalf("caught up while a release was waiting: %q %v", head, err)
		}
	})
}
