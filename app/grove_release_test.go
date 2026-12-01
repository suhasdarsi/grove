package main

import (
	"context"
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
	tools                                            groveTools
	checks                                           []string
	pushes, downloads, published                     int
	assets                                           []string
	draft, corrupt                                   bool
	fail, authFail                                   string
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
			return runGroveCommand(ctx, dir, env, name, "update-ref", "refs/remotes/origin/main", f.remoteMain)
		case "ls-remote":
			out := f.remoteMain + "\trefs/heads/main"
			if f.remoteTag != "" {
				out += "\n" + f.remoteTag + "\trefs/tags/v0.10.4"
			}
			return out, nil
		case "push":
			if !slices.Equal(f.checks, []string{"vet", "test", "verify", "build"}) ||
				!slices.Contains(a, "--atomic") || a[2] != groveRemote+".git" {
				return "", errors.New("unsafe push")
			}
			f.pushes++
			f.remoteMain, _, _ = strings.Cut(a[3], ":")
			f.remoteTag, _, _ = strings.Cut(a[4], ":")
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
			if err != nil || nextGroveVersion(data) != "0.10.5" {
				return "", errors.New("wrong build version")
			}
			built := filepath.Join(args[len(args)-1], "darwin-arm64")
			if err := os.MkdirAll(built, 0o700); err != nil {
				return "", err
			}
			return "", os.WriteFile(filepath.Join(built, update.DMGName("0.10.4")), []byte("fake dmg"), 0o600)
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
	if _, _, err := f.tools.publishRelease(t.Context(), plan); err == nil || !strings.Contains(err.Error(), "checksum verification") {
		t.Fatalf("corrupted download: %v", err)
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
		if _, err := f.tools.planRelease(t.Context(), f.source); err == nil || !strings.Contains(err.Error(), "uncommitted changes") || f.pushes != 0 {
			t.Fatalf("dirty checkout: %v", err)
		}
	})
	t.Run("missing login", func(t *testing.T) {
		f := newGroveReleaseFixture(t)
		f.authFail = "private details"
		if _, err := f.tools.planRelease(t.Context(), f.source); err == nil || err.Error() != "Sign in to GitHub with gh auth login before publishing Grove." || f.pushes != 0 {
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
		if _, _, err := f.tools.publishRelease(t.Context(), plan); err == nil || err.Error() != "Grove’s headless verifier failed." {
			t.Fatalf("verifier failure: %v", err)
		}
		head, err := f.tools.cleanHead(t.Context(), f.source)
		if err != nil || head != f.localHead || f.pushes != 0 || !slices.Equal(f.checks, []string{"vet", "test", "verify"}) {
			t.Fatalf("failed release changed HEAD/pushed: %q %v %+v", head, err, f)
		}
	})
}
