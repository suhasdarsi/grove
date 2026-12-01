package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestGroveRetriesTheSameChangesWithDiagnostics(t *testing.T) {
	for _, kind := range []string{"partial", "checked"} {
		t.Run(kind, func(t *testing.T) {
			h := dailyHarness(t, map[string]string{"pages/Design.md": "- Grove changes\n  id:: " + agentTestAnchor + "\n"})
			fakeCodex(t, h)
			a := h.a
			dir, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if err := fixtureGrove(dir); err != nil {
				t.Fatal(err)
			}
			fail := kind == "checked"
			a.prefs.GroveSource = dir
			a.groveTools = &groveTools{command: func(ctx context.Context, dir string, env []string, name string, args ...string) (string, error) {
				if name == "git" && slices.Contains(args, "fetch") {
					return "", errors.New("offline fixture") // no network in tests
				}
				if name == "go" {
					if fail {
						fail = false
						return strings.Repeat("é", 4500) + " fixture check tail", errors.New("check failed")
					}
					return "", nil
				}
				return runGroveCommand(ctx, dir, env, name, args...)
			}}
			child := submitTestInstruction(t, h, agentTestAnchor, "@grove Retry Grove fixture "+kind)
			waitGroveFixture(t, h, func() bool { return a.daily.finished != nil })
			finishFakeDaily(t, h)
			r := a.daily.agentThreadAt(child.ID)
			waitGroveFixture(t, h, func() bool { return unfinishedGrove(r.Job) })
			if kind == "checked" {
				got := r.Job.Grove.Failure
				if got == nil || got.Step != "go vet" || len([]rune(got.Tail)) != 4000 || strings.Contains(r.Job.Error, "fixture check tail") {
					t.Fatalf("incorrect check diagnostics: %+v", got)
				}
			}
			blocked := submitTestInstruction(t, h, agentTestAnchor, "@grove Another Grove change")
			waitGroveFixture(t, h, func() bool {
				j := a.daily.groveJobAt(blocked.ID)
				return j != nil && j.State == "Failed"
			})
			if j := a.daily.groveJobAt(blocked.ID); j.Grove.BlockedBy != child.ID || !strings.Contains(j.Error, "Retry Grove fixture") {
				t.Fatalf("the unfinished block was not identified: %+v", j.Grove)
			}
			a.retryDailyRun(r)
			waitGroveFixture(t, h, func() bool { return a.daily.finished != nil })
			finishFakeDaily(t, h)
			waitGroveFixture(t, h, func() bool { return r.Job.Delivered && r.Job.State == "Ready" })
			if r.Job.Grove.Attempt != 1 || !gitObjectID(r.Job.Grove.Commit) {
				t.Fatalf("retry was not committed on the same job: %+v", r.Job.Grove)
			}
			_, reply := a.g.block(importedID("reply:" + r.Job.ID))
			if reply == nil || !strings.Contains(reply.Content, "Finished the original Grove edit") {
				t.Fatalf("the original reply was not updated: %+v", reply)
			}
			details, err := a.sourceTools().changeDetails(t.Context(), dir, r.Job.Grove.Commit)
			if err != nil || len(details.Files) != 1 || !strings.Contains(details.Files[0], "retry-change.txt") || !strings.Contains(details.Diff, "+fixed edit") {
				t.Fatalf("wrong diff: %+v, %v", details, err)
			}
		})
	}
}

func TestGroveDiscardRestoresOnlyAtBase(t *testing.T) {
	f := newGroveReleaseFixture(t)
	added := filepath.Join(f.source, "new")
	tracked := filepath.Join(f.source, "first")
	for path, contents := range map[string]string{added: "new", tracked: "edited"} {
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.tools.git(t.Context(), f.source, "add", "first"); err != nil {
		t.Fatal(err)
	}
	if err := f.tools.discardChange(t.Context(), f.source, f.origin); err == nil {
		t.Fatal("discard accepted a moved HEAD")
	}
	if _, err := os.Stat(added); err != nil {
		t.Fatalf("refused discard removed an untracked file: %v", err)
	}
	if err := f.tools.discardChange(t.Context(), f.source, f.localHead); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(tracked)
	if err != nil || string(data) != "first" {
		t.Fatalf("tracked file was not restored: %q %v", data, err)
	}
	if _, err := os.Stat(added); !os.IsNotExist(err) {
		t.Fatalf("discard left an untracked file: %v", err)
	}
}

func TestGroveRemoveRevertsAndPreservesLaterCommits(t *testing.T) {
	f := newGroveReleaseFixture(t)
	first, err := f.tools.git(t.Context(), f.source, "rev-parse", "HEAD~1")
	if err != nil {
		t.Fatal(err)
	}
	revert, err := f.tools.revertChange(t.Context(), f.source, first)
	if err != nil || !gitObjectID(revert) {
		t.Fatalf("remove did not create a revert commit: %s %v", revert, err)
	}
	if _, err := f.tools.git(t.Context(), f.source, "merge-base", "--is-ancestor", f.localHead, revert); err != nil {
		t.Fatal("remove rewrote the existing history")
	}
	if _, err := os.Stat(filepath.Join(f.source, "first")); !os.IsNotExist(err) {
		t.Fatal("removed change is still present")
	}
	if _, err := os.Stat(filepath.Join(f.source, "second")); err != nil {
		t.Fatal("remove lost a later change")
	}
	f.remoteMain = f.localHead
	if _, err := f.tools.revertChange(t.Context(), f.source, first); err == nil || !strings.Contains(err.Error(), "already published") {
		t.Fatalf("a published commit could be removed: %v", err)
	}
}

func TestGroveRemoveAbortsConflictingRevert(t *testing.T) {
	f := newGroveReleaseFixture(t)
	first, err := f.tools.git(t.Context(), f.source, "rev-parse", "HEAD~1")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.source, "first"), []byte("later edit"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.tools.git(t.Context(), f.source, "commit", "-am", "Later edit"); err != nil {
		t.Fatal(err)
	}
	head, err := f.tools.cleanHead(t.Context(), f.source)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.tools.revertChange(t.Context(), f.source, first); err == nil || !strings.Contains(err.Error(), "later changes touch the same code") {
		t.Fatalf("unexpected conflicting revert result: %v", err)
	}
	if current, err := f.tools.cleanHead(t.Context(), f.source); current != head || err != nil {
		t.Fatalf("conflicting revert did not leave the previous clean HEAD: %s %v", current, err)
	}
}

func TestGroveDiscardRecoversABrokenBundleConfig(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/Design.md": "- Grove changes\n  id:: " + agentTestAnchor + "\n"})
	f := newGroveReleaseFixture(t)
	a := h.a
	a.groveTools, a.prefs.GroveSource = &f.tools, f.source
	config := filepath.Join(f.source, "app", "mygo.json")
	if err := os.WriteFile(config, []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	j := &dailyJob{ID: newUUID(), State: "Failed", Child: agentTestAnchor,
		Agent: &agentRun{Project: f.source}, Grove: &groveRun{Base: f.localHead}}
	a.daily.Records["fixture"] = &dailyRecord{Job: j}
	a.changeGroveJob(j, false)
	waitGroveFixture(t, h, func() bool { return a.groveOperation == nil })
	data, err := os.ReadFile(config)
	if err != nil || string(data) != groveFixtureConfig || !j.Grove.Discarded || j.State != "Discarded" {
		t.Fatalf("Grove could not discard the broken config: %+v, %q, %v", j, data, err)
	}
}
