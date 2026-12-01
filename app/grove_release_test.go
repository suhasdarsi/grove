package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"grove/core/update"
)

type groveReleaseFixture struct {
	source, origin, localHead, remoteMain, remoteTag string
	remoteTagRef                                     string
	tools                                            groveTools
	checks                                           []string
	pushes, downloads, published                     int
	assets                                           []string
	draft, corrupt                                   bool
	fail, authFail                                   string
	fetches                                          int
	fetchFail                                        bool
}

func newGroveReleaseFixture(t *testing.T) *groveReleaseFixture {
	t.Helper()
	source, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := &groveReleaseFixture{source: source}
	if err := fixtureGrove(f.source); err != nil {
		t.Fatal(err)
	}
	f.tools = groveTools{command: f.command}
	f.origin, err = f.tools.cleanHead(t.Context(), f.source)
	if err != nil {
		t.Fatal(err)
	}
	f.remoteMain = f.origin
	for _, name := range []string{"first", "second"} {
		if err := os.WriteFile(filepath.Join(f.source, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := f.tools.git(t.Context(), f.source, "add", "--all"); err != nil {
			t.Fatal(err)
		}
		if _, err := f.tools.git(t.Context(), f.source, "commit", "-m", "Change "+name); err != nil {
			t.Fatal(err)
		}
	}
	f.localHead, err = f.tools.cleanHead(t.Context(), f.source)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *groveReleaseFixture) command(ctx context.Context, dir string, env []string, name string, args ...string) (string, error) {
	if name == "git" {
		a := args
		for len(a) > 2 && a[0] == "-c" {
			a = a[2:]
		}
		switch a[0] {
		case "fetch":
			f.fetches++
			if f.fetchFail {
				return "", errors.New("fatal: unable to access: Could not resolve host: github.com")
			}
			return runGroveCommand(ctx, dir, env, name, "update-ref", "refs/remotes/origin/main", f.remoteMain)
		case "ls-remote":
			out := f.remoteMain + "\trefs/heads/main"
			if f.remoteTag != "" && f.remoteTagRef == a[len(a)-1] {
				out += "\n" + f.remoteTag + "\t" + f.remoteTagRef
			}
			return out, nil
		case "push":
			if !slices.Equal(f.checks, []string{"vet", "test", "verify", "build"}) ||
				!slices.Contains(a, "--atomic") || a[2] != groveRemote+".git" {
				return "", errors.New("unsafe push")
			}
			f.pushes++
			f.remoteMain, _, _ = strings.Cut(a[3], ":")
			f.remoteTag, f.remoteTagRef, _ = strings.Cut(a[4], ":")
			return "", nil
		}
	}
	if name == "go" || name == "python3" {
		if !headlessFixture(env) {
			return "", errors.New("missing temp HOME or graph")
		}
		step := args[0]
		if name == "python3" {
			step = "verify"
		}
		if step == "tool" {
			step = "build"
		}
		f.checks = append(f.checks, step)
		if step == f.fail {
			return "", errors.New("sensitive fixture output")
		}
		if step == "build" {
			data, err := os.ReadFile(filepath.Join(dir, "mygo.json"))
			var config struct{ Version string }
			if err != nil || json.Unmarshal(data, &config) != nil || !groveVersion.MatchString(config.Version) {
				return "", errors.New("wrong build version")
			}
			built := filepath.Join(args[len(args)-1], "darwin-arm64")
			if err := os.MkdirAll(built, 0o700); err != nil {
				return "", err
			}
			return "", os.WriteFile(filepath.Join(built, update.DMGName(config.Version)), []byte("fake dmg"), 0o600)
		}
		return "", nil
	}
	if name == "gh" {
		if args[0] == "auth" {
			if f.authFail != "" {
				return "", errors.New(f.authFail)
			}
			return "", nil
		}
		if !slices.Contains(args, groveRepo) || f.remoteTag == "" {
			return "", errors.New("wrong release target or ordering")
		}
		switch args[1] {
		case "view":
			if f.draft {
				return "{\"isDraft\":true}", nil
			}
			if f.published != 0 {
				return "{\"isDraft\":false}", nil
			}
			return "", errors.New("no release yet")
		case "create":
			if !slices.Contains(args, "--draft") || !slices.Contains(args, "--verify-tag") {
				return "", errors.New("draft release must use existing tag")
			}
			f.draft = true
			return "", nil
		case "upload":
			f.assets = args[3:5]
			return "", nil
		case "download":
			f.downloads++
			dest := args[len(args)-1]
			for _, asset := range f.assets {
				data, err := os.ReadFile(asset)
				if err != nil {
					return "", err
				}
				if f.corrupt && strings.HasSuffix(asset, ".dmg") {
					data = []byte("corrupted download")
				}
				if err := os.WriteFile(filepath.Join(dest, filepath.Base(asset)), data, 0o600); err != nil {
					return "", err
				}
			}
			return "", nil
		case "edit":
			if f.downloads == 0 || f.corrupt || !slices.Contains(args, "--draft=false") {
				return "", errors.New("unverified release cannot publish")
			}
			f.published++
			f.draft = false
			return "", nil
		}
		return "", errors.New("unexpected GitHub command")
	}
	return runGroveCommand(ctx, dir, env, name, args...)
}

func TestGroveReleaseResumesAndPublishesVerifiedDraft(t *testing.T) {
	f := newGroveReleaseFixture(t)
	plan, err := f.tools.planRelease(t.Context(), f.source)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Version != "0.10.4" || plan.Suggestion != "Change second" || f.pushes != 0 || len(f.checks) != 0 {
		t.Fatalf("preview ran a release or lost its scope: %+v", plan)
	}
	plan.Line = "Refine tables and headings"
	f.corrupt = true
	var stages []groveReleaseStage
	record := func(stage groveReleaseStage) { stages = append(stages, stage) }
	if _, _, err := f.tools.publishRelease(t.Context(), plan, record); err == nil || !strings.Contains(err.Error(), "checksum verification") || groveErrorDetails(err).Kind != groveReleaseLeft {
		t.Fatalf("corrupted download: %v", err)
	}
	if !slices.Equal(stages, []groveReleaseStage{groveReleaseChecking, groveReleaseBuilding, groveReleaseUploading, groveReleaseMaking}) {
		t.Fatalf("unexpected publishing stages: %v", stages)
	}
	if f.pushes != 1 || !f.draft || f.published != 0 || f.remoteTag != plan.Commit {
		t.Fatalf("release escaped its draft or remote refs are wrong: %+v", f)
	}
	head, err := f.tools.cleanHead(t.Context(), f.source)
	if err != nil || head != f.localHead {
		t.Fatalf("preview checkout changed before publish: %q %v", head, err)
	}
	retry, err := f.tools.planRelease(t.Context(), f.source)
	if err != nil || retry.Commit != plan.Commit || retry.Line != plan.Line {
		t.Fatalf("pending release could not be read: %+v %v", retry, err)
	}
	f.corrupt = false
	url, _, err := f.tools.publishRelease(t.Context(), retry)
	if err != nil || url != "https://github.com/suhasdarsi/grove/releases/tag/v0.10.4" || f.pushes != 1 || f.published != 1 ||
		f.downloads != 2 || !slices.Equal(f.checks, []string{"vet", "test", "verify", "build"}) {
		t.Fatalf("resume did not publish once: %q %v %+v", url, err, f)
	}
	config, err := os.ReadFile(filepath.Join(f.source, "app", "mygo.json"))
	log, logErr := os.ReadFile(filepath.Join(f.source, "CHANGELOG.md"))
	if err != nil || logErr != nil || nextGroveVersion(config) != "0.10.5" || !strings.Contains(string(log), "- "+plan.Line+"\n") {
		t.Fatalf("local checkout lacks the version commit: %s %s %v %v", config, log, err, logErr)
	}
	if _, err := os.Stat(retry.Store); !os.IsNotExist(err) {
		t.Fatalf("finished release state remained: %v", err)
	}
}

func TestGroveReleaseDoesNotPushOnFailures(t *testing.T) {
	t.Run("dirty tree", func(t *testing.T) {
		f := newGroveReleaseFixture(t)
		if err := os.WriteFile(filepath.Join(f.source, "unrelated"), []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := f.tools.planRelease(t.Context(), f.source); err == nil || !strings.Contains(err.Error(), "unsaved edits") || f.pushes != 0 {
			t.Fatalf("dirty checkout: %v", err)
		}
	})
	t.Run("missing login", func(t *testing.T) {
		f := newGroveReleaseFixture(t)
		f.authFail = "private details"
		if _, err := f.tools.planRelease(t.Context(), f.source); err == nil || err.Error() != "GitHub is not signed in on this Mac." || f.pushes != 0 {
			t.Fatalf("login failure: %v", err)
		}
	})
	t.Run("verifier fails", func(t *testing.T) {
		f := newGroveReleaseFixture(t)
		plan, err := f.tools.planRelease(t.Context(), f.source)
		if err != nil {
			t.Fatal(err)
		}
		plan.Line, f.fail = "Preflight", "verify"
		if _, _, err := f.tools.publishRelease(t.Context(), plan); err == nil || err.Error() != "A check fails: verify." {
			t.Fatalf("verifier failure: %v", err)
		}
		head, err := f.tools.cleanHead(t.Context(), f.source)
		if err != nil || head != f.localHead || f.pushes != 0 || !slices.Equal(f.checks, []string{"vet", "test", "verify"}) {
			t.Fatalf("failed release changed HEAD/pushed: %q %v %+v", head, err, f)
		}
	})
}

func TestGroveReleaseMinorVersionAndOutgoingChanges(t *testing.T) {
	f := newGroveReleaseFixture(t)
	plan, err := f.tools.planRelease(t.Context(), f.source)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Changes) != 2 || plan.Changes[0].ID != f.localHead || plan.Changes[0].Subject != "Change second" ||
		plan.Changes[0].Date == "" || plan.Changes[1].Subject != "Change first" || plan.MinorVersion != "0.11.0" {
		t.Fatalf("wrong outgoing changes or version: %+v", plan)
	}
	plan.Version, plan.Line = "0.11.1", "Combine the changes"
	if _, _, err := f.tools.publishRelease(t.Context(), plan); err == nil || f.pushes != 0 {
		t.Fatal("an arbitrary version was accepted")
	}
	plan.Version = plan.MinorVersion
	url, _, err := f.tools.publishRelease(t.Context(), plan)
	if err != nil || !strings.HasSuffix(url, "/v0.11.0") || f.remoteTagRef != "refs/tags/v0.11.0" || f.published != 1 {
		t.Fatalf("minor release: %q, %v, %+v", url, err, f)
	}
}

func TestGroveReleaseTypesTagCollisionAndCheckFailure(t *testing.T) {
	t.Run("existing tag", func(t *testing.T) {
		f := newGroveReleaseFixture(t)
		f.remoteTag, f.remoteTagRef = f.origin, "refs/tags/v0.10.4"
		plan, err := f.tools.planRelease(t.Context(), f.source)
		if err != nil {
			t.Fatal(err)
		}
		plan.Line = "Preview"
		_, _, err = f.tools.publishRelease(t.Context(), plan)
		if err == nil || groveErrorDetails(err).Kind != groveTagExists || f.pushes != 0 {
			t.Fatalf("existing tag: %v", err)
		}
		next, err := f.tools.planRelease(t.Context(), f.source)
		if err != nil || next.Commit != "" || next.MinorVersion != "0.11.0" {
			t.Fatalf("tag collision should allow a new version preview: %+v, %v", next, err)
		}
	})
	t.Run("failed check", func(t *testing.T) {
		f := newGroveReleaseFixture(t)
		plan, err := f.tools.planRelease(t.Context(), f.source)
		if err != nil {
			t.Fatal(err)
		}
		plan.Line, f.fail = "Preview", "test"
		_, _, err = f.tools.publishRelease(t.Context(), plan)
		if err == nil || groveErrorDetails(err).Kind != groveCheckFailed || groveErrorDetails(err).Step != "go test" || f.pushes != 0 {
			t.Fatalf("failed check: %v", err)
		}
	})
}
