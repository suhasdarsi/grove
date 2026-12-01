package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"grove/core/update"
)

type groveReleasePlan struct {
	Source, Head, Origin, Version, Suggestion, Store string
	Commit, DMG, Checksum, Line                      string
}

var groveVersion = regexp.MustCompile(`^([0-9]+)\.([0-9]+)\.([0-9]+)$`)
var groveVersionField = regexp.MustCompile(`("version"[ \t\r\n]*:[ \t\r\n]*")([0-9]+\.[0-9]+\.[0-9]+)(")`)

func (g groveTools) gh(ctx context.Context, dir string, args ...string) (string, error) {
	return g.command(ctx, dir, append(groveGitEnv(), "GH_HOST=github.com", "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1"), "gh", args...)
}

func (g groveTools) releaseGit(ctx context.Context, dir string, args ...string) (string, error) {
	return g.git(ctx, dir, append([]string{"-c", "credential.helper=", "-c", "credential.helper=!gh auth git-credential"}, args...)...)
}

func (g groveTools) releaseAccess(ctx context.Context, dir string) error {
	_, err := g.gh(ctx, dir, "auth", "status", "--hostname", "github.com")
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, exec.ErrNotFound) {
		return errors.New("Install the GitHub CLI (gh) to publish Grove.")
	}
	if err != nil {
		return errors.New("Sign in to GitHub with gh auth login before publishing Grove.")
	}
	for _, args := range [][]string{{"remote", "get-url", "origin"}, {"remote", "get-url", "--push", "origin"}} {
		remote, err := g.git(ctx, dir, args...)
		switch strings.TrimSuffix(remote, ".git") {
		case groveRemote, "git@github.com:" + groveRepo, "ssh://git@github.com/" + groveRepo:
			if err == nil {
				continue
			}
		}
		return errors.New("Point this checkout’s origin at the Grove GitHub repository before publishing.")
	}
	return nil
}

func (g groveTools) planRelease(ctx context.Context, source string) (*groveReleasePlan, error) {
	if err := g.releaseAccess(ctx, source); err != nil {
		return nil, err
	}
	gitDir, err := g.git(ctx, source, "rev-parse", "--absolute-git-dir")
	if err != nil || !filepath.IsAbs(gitDir) {
		return nil, errors.New("Couldn’t find the checkout’s Git data.")
	}
	store := filepath.Join(gitDir, "grove-publish")
	pending, err := os.ReadFile(filepath.Join(store, "pending.json"))
	if err == nil {
		var plan groveReleasePlan
		if json.Unmarshal(pending, &plan) != nil || !plan.validPending(source, store) {
			return nil, errors.New("Couldn’t read Grove’s saved release. Review the checkout’s release state.")
		}
		return &plan, nil
	}
	if !os.IsNotExist(err) {
		return nil, errors.New("Couldn’t read Grove’s saved release.")
	}
	head, err := g.cleanHead(ctx, source)
	if err != nil {
		return nil, err
	}
	if _, err := g.git(ctx, source, "symbolic-ref", "--quiet", "--short", "HEAD"); err != nil {
		return nil, errors.New("Switch the Grove checkout to a branch before publishing.")
	}
	if _, err := g.releaseGit(ctx, source, "fetch", "--no-tags", groveRemote+".git", "+refs/heads/main:refs/remotes/origin/main"); err != nil {
		return nil, errors.New("Couldn’t fetch Grove’s origin/main.")
	}
	origin, err := g.git(ctx, source, "rev-parse", "--verify", "refs/remotes/origin/main")
	if err != nil || !gitObjectID(origin) {
		return nil, errors.New("Couldn’t read Grove’s origin/main.")
	}
	if head == origin {
		return nil, errors.New("There are no local Grove commits to publish.")
	}
	if _, err := g.git(ctx, source, "merge-base", "--is-ancestor", origin, head); err != nil {
		return nil, errors.New("This branch can’t fast-forward Grove’s origin/main. Bring it up to date before publishing.")
	}
	cfg, err := os.ReadFile(filepath.Join(source, "app", "mygo.json"))
	version := nextGroveVersion(cfg)
	if err != nil || version == "" {
		return nil, errors.New("Grove’s app version must have a numeric major, minor, and patch.")
	}
	suggestion, _ := g.git(ctx, source, "log", "-1", "--format=%s", head)
	return &groveReleasePlan{Source: source, Head: head, Origin: origin, Version: version, Suggestion: suggestion, Store: store}, nil
}

func nextGroveVersion(config []byte) string {
	var val struct{ Version string }
	if json.Unmarshal(config, &val) != nil {
		return ""
	}
	m := groveVersion.FindStringSubmatch(val.Version)
	if len(m) != 4 {
		return ""
	}
	patch, err := strconv.ParseUint(m[3], 10, 63)
	if err != nil || patch == 1<<63-1 {
		return ""
	}
	return m[1] + "." + m[2] + "." + strconv.FormatUint(patch+1, 10)
}

func (p *groveReleasePlan) validPending(source, store string) bool {
	return p.Source == source && p.Store == store && groveVersion.MatchString(p.Version) &&
		gitObjectID(p.Head) && gitObjectID(p.Origin) && gitObjectID(p.Commit) &&
		p.DMG == update.DMGName(p.Version) &&
		len(p.Checksum) == 64 && strings.Trim(p.Checksum, "0123456789abcdef") == ""
}

func (p *groveReleasePlan) tag() string { return "v" + p.Version }

func (p *groveReleasePlan) releaseURL() string {
	return "https://github.com/" + groveRepo + "/releases/tag/" + p.tag()
}

func writeGroveVersion(dir, version, line string) error {
	cfg := filepath.Join(dir, "app", "mygo.json")
	data, err := os.ReadFile(cfg)
	if err != nil || nextGroveVersion(data) != version || len(groveVersionField.FindAllIndex(data, -1)) != 1 {
		return errors.New("Grove’s app version changed before the release.")
	}
	log := filepath.Join(dir, "CHANGELOG.md")
	changelog, err := os.ReadFile(log)
	const unreleased = "## Unreleased\n"
	info, statErr := os.Lstat(log)
	if err != nil || statErr != nil || !info.Mode().IsRegular() || !strings.Contains(string(changelog), unreleased) {
		return errors.New("Couldn’t find the Unreleased section in CHANGELOG.md.")
	}
	entry := fmt.Sprintf("\n## [%s] - %s\n\n### Changed\n\n- %s\n", version, time.Now().Format("2006-01-02"), line)
	bumped := groveVersionField.ReplaceAll(data, []byte("${1}"+version+"${3}"))
	if err := os.WriteFile(cfg, bumped, 0o644); err != nil {
		return errors.New("Couldn’t bump Grove’s app version.")
	}
	if err := os.WriteFile(log, []byte(strings.Replace(string(changelog), unreleased, unreleased+entry, 1)), 0o644); err != nil {
		return errors.New("Couldn’t add the Grove changelog entry.")
	}
	return nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (g groveTools) prepareRelease(ctx context.Context, p *groveReleasePlan) error {
	head, err := g.cleanHead(ctx, p.Source)
	if err != nil || head != p.Head {
		return errors.New("The Grove checkout changed after release preview. Open a new preview.")
	}
	if _, err := g.git(ctx, p.Source, "symbolic-ref", "--quiet", "HEAD"); err != nil {
		return errors.New("Switch the Grove checkout to a branch before publishing.")
	}
	// A detached worktree keeps both the checked-out branch and origin intact
	// while preparing the version commit and running validation.
	if err := os.MkdirAll(p.Store, 0o700); err != nil {
		return errors.New("Couldn’t create Grove’s release folder.")
	}
	checkout := filepath.Join(p.Store, "checkout")
	if _, err := g.git(ctx, p.Source, "worktree", "add", "--detach", checkout, p.Head); err != nil {
		return errors.New("Couldn’t create a temporary checkout for Grove’s release.")
	}
	prepared := false
	defer func() {
		if !prepared {
			g.cleanRelease(p)
		}
	}()
	if err := validateGroveConfig(checkout); err != nil {
		return err
	}
	if err := writeGroveVersion(checkout, p.Version, p.Line); err != nil {
		return err
	}
	commit, err := g.commit(ctx, checkout, p.Head, "Release Grove "+p.Version, "")
	if err != nil || commit == "" {
		return errors.New("Couldn’t create Grove’s release commit.")
	}
	envDir, err := os.MkdirTemp("", "grove-release-")
	if err != nil {
		return errors.New("Couldn’t create temporary folders for Grove’s release.")
	}
	defer os.RemoveAll(envDir)
	env, err := groveHeadlessEnv(envDir)
	if err != nil {
		return errors.New("Couldn’t prepare Grove’s headless release checks.")
	}
	if err := g.checks(ctx, checkout, env, true); err != nil {
		return err
	}
	output := filepath.Join(p.Store, "build")
	if _, err := g.command(ctx, filepath.Join(checkout, "app"), env, "go", "tool", "mygo", "build",
		"-platform", "darwin/arm64", "-sign", "-", "-skip-notarize", "-o", output); err != nil {
		return errors.New("Grove’s release build failed.")
	}
	dmg := update.DMGName(p.Version)
	checksum, err := fileSHA256(p.artifact(dmg))
	if err != nil {
		return errors.New("Couldn’t read the Grove release disk image.")
	}
	p.Commit, p.DMG, p.Checksum = commit, dmg, checksum
	if err := os.WriteFile(p.checksums(), []byte(checksum+"  "+p.DMG+"\n"), 0o600); err != nil {
		return errors.New("Couldn’t write Grove’s release checksums.")
	}
	if err := writeDailyJSON(filepath.Join(p.Store, "pending.json"), p); err != nil {
		return errors.New("Couldn’t save Grove’s release before pushing.")
	}
	prepared = true
	return nil
}

func (p *groveReleasePlan) artifact(name string) string {
	return filepath.Join(p.Store, "build", "darwin-arm64", name)
}

func (p *groveReleasePlan) checksums() string { return p.artifact("checksums.txt") }

func (g groveTools) cleanRelease(p *groveReleasePlan) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_, _ = g.git(ctx, p.Source, "worktree", "remove", "--force", filepath.Join(p.Store, "checkout"))
	_ = os.RemoveAll(p.Store)
}

func (g groveTools) pushRelease(ctx context.Context, p *groveReleasePlan) error {
	refs, err := g.releaseGit(ctx, p.Source, "ls-remote", "--refs", groveRemote+".git", "refs/heads/main", "refs/tags/"+p.tag())
	if err != nil {
		return errors.New("Couldn’t check Grove’s remote branch and tag. Retry Publish new version to resume.")
	}
	var main, tag string
	for line := range strings.SplitSeq(refs, "\n") {
		id, ref, _ := strings.Cut(line, "\t")
		switch ref {
		case "refs/heads/main":
			main = id
		case "refs/tags/" + p.tag():
			tag = id
		}
	}
	if tag == p.Commit {
		if main == p.Commit {
			return nil // the atomic push already succeeded
		}
		// The original push may have succeeded and main advanced afterward.
		if gitObjectID(main) {
			if _, err := g.releaseGit(ctx, p.Source, "fetch", "--no-tags", groveRemote+".git", "refs/heads/main"); err == nil {
				if _, err := g.git(ctx, p.Source, "merge-base", "--is-ancestor", p.Commit, main); err == nil {
					return nil
				}
			}
		}
	}
	if main != p.Origin || tag != "" {
		return errors.New("Grove’s remote branch or tag changed. Review origin/main and the release tag before continuing.")
	}
	head, err := g.cleanHead(ctx, p.Source)
	if err != nil || head != p.Head {
		return errors.New("The Grove checkout changed during release preparation. Review it before pushing.")
	}
	if _, err := g.git(ctx, p.Source, "merge-base", "--is-ancestor", p.Origin, p.Commit); err != nil {
		return errors.New("The prepared release can’t fast-forward Grove’s origin/main.")
	}
	if _, err := g.releaseGit(ctx, p.Source, "push", "--atomic", groveRemote+".git",
		p.Commit+":refs/heads/main", p.Commit+":refs/tags/"+p.tag()); err != nil {
		return errors.New("Couldn’t confirm the push of Grove’s main and tag. Retry Publish new version to resume.")
	}
	return nil
}

func (g groveTools) publishRelease(ctx context.Context, p *groveReleasePlan) (string, string, error) {
	if err := g.releaseAccess(ctx, p.Source); err != nil {
		return "", "", err
	}
	lock, err := os.OpenFile(p.Store+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return "", "", errors.New("Couldn’t lock Grove’s release folder.")
	}
	defer lock.Close()
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return "", "", errors.New("Another Grove release is already running for this checkout.")
	}
	if p.Commit == "" {
		// A release interrupted before it saved its journal has not pushed.
		// Only clear interrupted staging while holding this checkout’s lock.
		if _, err := os.Stat(filepath.Join(p.Store, "pending.json")); err == nil {
			return "", "", errors.New("Another Grove release was prepared. Open a new preview to resume it.")
		} else if !os.IsNotExist(err) {
			return "", "", errors.New("Couldn’t read Grove’s release folder.")
		}
		if _, err := os.Stat(p.Store); err == nil {
			g.cleanRelease(p)
		}
		if err := g.prepareRelease(ctx, p); err != nil {
			return "", "", err
		}
	}
	checksum, err := fileSHA256(p.artifact(p.DMG))
	sums, sumsErr := os.ReadFile(p.checksums())
	if err != nil || checksum != p.Checksum || sumsErr != nil || string(sums) != p.Checksum+"  "+p.DMG+"\n" {
		return "", "", errors.New("Couldn’t verify Grove’s prepared release files.")
	}
	if err := g.pushRelease(ctx, p); err != nil {
		return "", "", err
	}
	if err := g.publishAssets(ctx, p); err != nil {
		return "", "", err
	}
	_, _ = g.git(ctx, p.Source, "update-ref", "refs/remotes/origin/main", p.Commit, p.Origin)
	line := "Published Grove " + p.Version + " and verified the disk image checksum."
	if head, err := g.cleanHead(ctx, p.Source); err != nil || head != p.Head {
		line += " The checkout changed and still needs to be synced with origin/main."
	} else if _, err := g.git(ctx, p.Source, "merge", "--ff-only", p.Commit); err != nil {
		line += " Couldn’t sync the local branch with origin/main."
	}
	g.cleanRelease(p)
	return p.releaseURL(), line, nil
}

func (g groveTools) publishAssets(ctx context.Context, p *groveReleasePlan) error {
	releaseFailure := func(step string) error {
		return errors.New("Grove’s main and tag were pushed. " + step + " Retry Publish new version to resume.")
	}
	dir, tag := p.Source, p.tag()
	info, err := g.gh(ctx, dir, "release", "view", tag, "--repo", groveRepo, "--json", "isDraft")
	var release struct{ IsDraft bool }
	if err != nil {
		if _, err := g.gh(ctx, dir, "release", "create", tag, "--repo", groveRepo, "--draft",
			"--verify-tag", "--title", "Grove "+p.Version, "--notes", p.Line); err != nil {
			return releaseFailure("Couldn’t create the GitHub release draft.")
		}
		release.IsDraft = true
	} else if json.Unmarshal([]byte(info), &release) != nil {
		return releaseFailure("Couldn’t determine the GitHub release state.")
	}
	if release.IsDraft {
		if _, err := g.gh(ctx, dir, "release", "upload", tag, p.artifact(p.DMG), p.checksums(),
			"--repo", groveRepo, "--clobber"); err != nil {
			return releaseFailure("Couldn’t upload the release files.")
		}
	}
	download, err := os.MkdirTemp("", "grove-release-verify-")
	if err != nil {
		return releaseFailure("Couldn’t create a folder to verify the download.")
	}
	defer os.RemoveAll(download)
	if _, err := g.gh(ctx, dir, "release", "download", tag, "--repo", groveRepo,
		"--pattern", p.DMG, "--pattern", "checksums.txt", "--dir", download); err != nil {
		return releaseFailure("Couldn’t download the release files for verification.")
	}
	checksum, hashErr := fileSHA256(filepath.Join(download, p.DMG))
	sums, sumsErr := os.ReadFile(filepath.Join(download, "checksums.txt"))
	if hashErr != nil || sumsErr != nil || checksum != p.Checksum || string(sums) != p.Checksum+"  "+p.DMG+"\n" {
		return releaseFailure("The downloaded release files failed checksum verification.")
	}
	if release.IsDraft {
		if _, err := g.gh(ctx, dir, "release", "edit", tag, "--repo", groveRepo, "--draft=false", "--latest"); err != nil {
			return releaseFailure("Couldn’t make the verified GitHub release public.")
		}
	}
	return nil
}
