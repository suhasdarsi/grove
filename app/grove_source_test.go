package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

const groveFixtureConfig = "{\"name\":\"Grove\",\"identifier\":\"run.superalign.grove\",\"version\":\"0.10.3\"}\n"

func fixtureGrove(dir string) error {
	for path, content := range map[string]string{
		"app/mygo.json": groveFixtureConfig, "CHANGELOG.md": "# Changelog\n\n## Unreleased\n",
	} {
		path := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			return err
		}
	}
	g := groveTools{command: runGroveCommand}
	for _, args := range [][]string{
		{"init", "-b", "main"}, {"config", "user.name", "Grove Fixture"},
		{"config", "user.email", "grove@example.invalid"}, {"add", "--all"},
		{"commit", "-m", "Initial version"}, {"remote", "add", "origin", groveRemote + ".git"},
	} {
		if _, err := g.git(context.Background(), dir, args...); err != nil {
			return err
		}
	}
	return nil
}

func TestGroveSourceHandoffClonesAndCommitsOnOriginalBlock(t *testing.T) {
	for _, handle := range []string{"agent", "editor", "grove"} {
		t.Run(handle, func(t *testing.T) {
			h := dailyHarness(t, map[string]string{"pages/Design.md": "- TODO Tables in Grove\n  id:: " + agentTestAnchor + "\n"})
			fakeCodex(t, h)
			a, s := h.a, h.a.daily
			if handle == "editor" {
				addTestAgent(t, s, handle, "")
				unrelated := t.TempDir()
				if err := fixtureGrove(unrelated); err != nil {
					t.Fatal(err)
				}
				unrelated, err := projectCheckout(unrelated, a.dir, a.groveDailyDir())
				if err != nil {
					t.Fatal(err)
				}
				a.setProjectFolder(a.g.find("Design").rel, unrelated)
			}
			managed := filepath.Join(t.TempDir(), "source")
			a.settingsFile = filepath.Join(t.TempDir(), "settings.json")
			var seen []string
			a.groveTools = &groveTools{managed: managed, command: func(ctx context.Context, dir string, env []string, name string, args ...string) (string, error) {
				switch {
				case name == "git" && slices.Contains(args, "clone"):
					if args[len(args)-2] != groveRemote+".git" {
						return "", errors.New("wrong clone target")
					}
					seen = append(seen, "clone")
					return "", fixtureGrove(args[len(args)-1])
				case name == "git" && slices.Contains(args, "fetch"):
					// Offline: the change run still goes ahead on the code here.
					seen = append(seen, "fetch")
					return "", errors.New("fatal: unable to access: Could not resolve host: github.com")
				case name == "go":
					if !headlessFixture(env) {
						return "", errors.New("unsafe headless environment")
					}
					seen = append(seen, args[0])
					return "", nil
				default:
					return runGroveCommand(ctx, dir, env, name, args...)
				}
			}}
			child := submitTestInstruction(t, h, agentTestAnchor, "@"+handle+" Change Grove’s table rendering.")
			if handle != "grove" {
				finishFakeDaily(t, h)
			}
			waitGroveFixture(t, h, func() bool { return s.finished != nil })
			job := s.groveJobAt(child.ID)
			if job == nil || job.Agent.Project == "" || job.State != "Running" || job.Text != "" {
				t.Fatalf("the same request did not start in Grove’s source: %+v", job)
			}
			finishFakeDaily(t, h)
			waitGroveFixture(t, h, func() bool { return job.Delivered })
			if job.State != "Ready" || !gitObjectID(job.Grove.Commit) || !strings.Contains(job.Text, "Saved in Grove’s code") ||
				!slices.Equal(seen, []string{"clone", "fetch", "vet", "test"}) || loadSettings(a.settingsFile).GroveSource != job.Agent.Project {
				t.Fatalf("unexpected Grove result: %+v, %+v, %v", job, job.Grove, seen)
			}
			_, reply := a.g.block(importedID("reply:" + job.ID))
			if reply == nil || !strings.HasPrefix(reply.Content, "@grove: Changed the table renderer.") || !slices.Contains(child.Children, reply) {
				t.Fatalf("the reply did not land under the original request: %+v", reply)
			}
			head, err := a.sourceTools().cleanHead(context.Background(), job.Agent.Project)
			if err != nil || head != job.Grove.Commit {
				t.Fatalf("source tree after commit: %s %v", head, err)
			}
		})
	}
}

func waitGroveFixture(t *testing.T, h *harness, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for !done() && time.Now().Before(deadline) {
		time.Sleep(2 * time.Millisecond)
		h.tt.Advance(100 * time.Millisecond)
	}
	if !done() {
		t.Fatalf("Grove operation did not finish: notice=%q, records=%+v", h.a.notice, h.a.daily.Records)
	}
}

func headlessFixture(env []string) bool {
	var home, graph string
	for _, pair := range env {
		if value, ok := strings.CutPrefix(pair, "HOME="); ok {
			home = value
		}
		if value, ok := strings.CutPrefix(pair, "GROVE_GRAPH="); ok {
			graph = value
		}
	}
	return filepath.IsAbs(home) && filepath.IsAbs(graph) && filepath.Dir(home) == filepath.Dir(graph) &&
		home != os.Getenv("HOME") && graph != os.Getenv("GROVE_GRAPH")
}

func TestGroveSourceCloneAndChecksFailClosed(t *testing.T) {
	tools := groveTools{managed: filepath.Join(t.TempDir(), "source"), command: func(context.Context, string, []string, string, ...string) (string, error) {
		return "", exec.ErrNotFound
	}}
	if _, err := tools.source(context.Background(), "", t.TempDir(), ""); err == nil || !strings.Contains(err.Error(), "Install Git") {
		t.Fatalf("missing git: %v", err)
	}
	if _, err := os.Stat(tools.managed); !os.IsNotExist(err) {
		t.Fatalf("failed clone left a checkout: %v", err)
	}
	checkout, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := fixtureGrove(checkout); err != nil {
		t.Fatal(err)
	}
	tools.command = func(ctx context.Context, dir string, env []string, name string, args ...string) (string, error) {
		if name == "go" {
			return "", errors.New("private upstream error")
		}
		return runGroveCommand(ctx, dir, env, name, args...)
	}
	base, err := tools.cleanHead(context.Background(), checkout)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(checkout, "local-change"), []byte("review this"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := tools.checkAndCommit(context.Background(), checkout, base, "No commit"); err == nil || err.Error() != "A check fails: go vet." {
		t.Fatalf("unsanitized check error: %v", err)
	}
	head, err := tools.git(context.Background(), checkout, "rev-parse", "HEAD")
	if err != nil || head != base {
		t.Fatalf("a failed check committed: %s %v", head, err)
	}
}

func TestGroveExplicitReleaseWaitsForConfirmation(t *testing.T) {
	h := dailyHarness(t, map[string]string{"pages/Design.md": "- Grove release\n  id:: " + agentTestAnchor + "\n"})
	f := newGroveReleaseFixture(t)
	a := h.a
	a.groveTools, a.prefs.GroveSource = &f.tools, f.source
	a.daily.GroveHistory = map[string]*dailyJob{agentTestAnchor: {
		Child: agentTestAnchor, Agent: &agentRun{Project: f.source}, Grove: &groveRun{Commit: f.localHead},
	}}
	child := submitTestInstruction(t, h, agentTestAnchor, "@grove push to prod")
	waitGroveFixture(t, h, func() bool { return a.groveRelease != nil })
	job := a.daily.groveJobAt(child.ID)
	field, ok := h.tt.AccessByRole(ui.RoleTextField, "Change note")
	if !ok || field.Bounds.W <= 0 || job.State != groveReleaseReady || a.groveRelease.plan.Version != "0.10.4" {
		t.Fatalf("missing release preview: %+v", job)
	}
	if f.pushes != 0 || len(f.checks) != 0 {
		t.Fatal("release ran before confirmation")
	}
	changes := a.groveRelease.plan.Changes
	if len(changes) != 2 || changes[0].Block != agentTestAnchor || changes[1].Block != "" {
		t.Fatalf("outgoing commits were not matched to their blocks: %+v", changes)
	}
	h.click("Use 0.11.0 instead")
	if a.groveRelease.version != "0.11.0" {
		t.Fatal("the preview did not switch to the next minor version")
	}
	a.closeGroveRelease()
	h.tt.Frame()
	if f.pushes != 0 || job.State != "Canceled" {
		t.Fatal("canceling the preview published Grove")
	}
	next := submitTestInstruction(t, h, agentTestAnchor, "@grove release this")
	waitGroveFixture(t, h, func() bool { return a.groveRelease != nil })
	h.click("Publish Grove 0.10.4 to GitHub, can’t be undone")
	h.tt.Frame()
	nextJob := a.daily.groveJobAt(next.ID)
	waitGroveFixture(t, h, func() bool { return nextJob.Grove.ReleaseURL != "" })
	if f.pushes != 1 || f.published != 1 || nextJob.State != "Ready" || a.daily.GroveHistory[agentTestAnchor].Grove.ReleaseVersion != "0.10.4" {
		t.Fatalf("confirmation did not publish the fake release once: %+v", nextJob)
	}
}

func TestGroveDoesNotCommitChangesMadeDuringChecks(t *testing.T) {
	checkout, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := fixtureGrove(checkout); err != nil {
		t.Fatal(err)
	}
	tools := groveTools{command: func(ctx context.Context, dir string, env []string, name string, args ...string) (string, error) {
		if name == "go" {
			return "", os.WriteFile(filepath.Join(dir, "unrelated"), []byte("changed during checks"), 0o600)
		}
		return runGroveCommand(ctx, dir, env, name, args...)
	}}
	base, err := tools.cleanHead(t.Context(), checkout)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(checkout, "agent-edit"), []byte("checked"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := tools.checkAndCommit(t.Context(), checkout, base, "Commit checked change"); err == nil || !strings.Contains(err.Error(), "changed during") {
		t.Fatalf("the app accepted changes it did not check: %v", err)
	}
	if _, err := tools.git(t.Context(), checkout, "diff", "--cached", "--quiet", "--"); err != nil {
		t.Fatal("a refused commit left files staged")
	}
}
