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
	PatchVersion, MinorVersion                       string
	Changes                                          []groveOutgoingChange
	PushAttempted, RemotePushed                      bool
}

type groveOutgoingChange struct {
	ID, Subject, Date string
	Block             string `json:",omitempty"`
}

type groveReleaseStage string

const (
	groveReleaseChecking  groveReleaseStage = "checking"
	groveReleaseBuilding  groveReleaseStage = "building"
	groveReleaseUploading groveReleaseStage = "uploading"
	groveReleaseMaking    groveReleaseStage = "making-release"
)

func (s groveReleaseStage) line(version string) string {
	switch s {
	case groveReleaseChecking:
		return "Checking the changes…"
	case groveReleaseBuilding:
		return "Building Grove " + version + "…"
	case groveReleaseUploading:
		return "Uploading to GitHub…"
	case groveReleaseMaking:
		return "Making the release…"
	}
	return ""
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
	out, err := g.gh(ctx, dir, "auth", "status", "--hostname", "github.com")
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, exec.ErrNotFound) {
		return &groveFailure{Kind: groveGHMissing, Message: "Publishing needs the GitHub command line tool, and it isn’t installed."}
	}
	if err != nil {
		if groveCLIUnavailable(out, err) {
			return &groveFailure{Kind: groveOffline, Message: "Couldn’t reach GitHub."}
		}
		return &groveFailure{Kind: groveNotSignedIn, Message: "GitHub is not signed in on this Mac."}
	}
	for _, args := range [][]string{{"remote", "get-url", "origin"}, {"remote", "get-url", "--push", "origin"}} {
		remote, err := g.git(ctx, dir, args...)
		switch strings.TrimSuffix(remote, ".git") {
		case groveRemote, "git@github.com:" + groveRepo, "ssh://git@github.com/" + groveRepo:
			if err == nil {
				continue
			}
		}
		return errors.New("This copy of Grove’s code isn’t linked to Grove on GitHub.")
	}
	return nil
}

func (g groveTools) fetchGroveMain(ctx context.Context, source string) error {
	out, err := g.releaseGit(ctx, source, "fetch", "--no-tags", groveRemote+".git", "+refs/heads/main:refs/remotes/origin/main")
	if err != nil {
		return groveRemoteFailure(out, err, false)
	}
	return nil
}

func (g groveTools) outgoingChanges(ctx context.Context, source, origin, head string) ([]groveOutgoingChange, error) {
	// Merges only bring in GitHub's version; they are not changes he made.
	out, err := g.git(ctx, source, "log", "--no-merges", "--format=%H%x00%s%x00%cI", origin+".."+head, "--")
	if err != nil {
		return nil, errors.New("Couldn’t list the changes waiting to publish.")
	}
	var changes []groveOutgoingChange
	if out == "" {
		return nil, errors.New("Nothing new to publish.")
	}
	for line := range strings.SplitSeq(out, "\n") {
		fields := strings.Split(line, "\x00")
		if len(fields) != 3 || !gitObjectID(fields[0]) {
			return nil, errors.New("Couldn’t read a change waiting to publish.")
		}
		changes = append(changes, groveOutgoingChange{ID: fields[0], Subject: fields[1], Date: fields[2]})
	}
	return changes, nil
}

func (g groveTools) planRelease(ctx context.Context, source string) (*groveReleasePlan, error) {
	gitDir, err := g.git(ctx, source, "rev-parse", "--absolute-git-dir")
	if err != nil || !filepath.IsAbs(gitDir) {
		return nil, errors.New("Couldn’t read Grove’s code folder.")
	}
	store := filepath.Join(gitDir, "grove-publish")
	pending, err := os.ReadFile(filepath.Join(store, "pending.json"))
	if err == nil {
		var plan groveReleasePlan
		if json.Unmarshal(pending, &plan) != nil || !plan.validPending(source, store) {
			return nil, errors.New("Couldn’t read the release Grove saved earlier.")
		}
		if err := g.releaseAccess(ctx, source); err != nil {
			return nil, plan.releaseError(err)
		}
		if plan.PatchVersion == "" {
			plan.PushAttempted = true // older journals did not record push attempts
		}
		cfg, err := g.git(ctx, source, "show", plan.Head+":app/mygo.json")
		plan.PatchVersion, plan.MinorVersion = groveVersions([]byte(cfg))
		if err != nil || !plan.hasVersion(plan.Version) {
			return nil, plan.releaseError(errors.New("The release Grove saved earlier no longer matches its code."))
		}
		plan.Changes, err = g.outgoingChanges(ctx, source, plan.Origin, plan.Head)
		if err != nil {
			return nil, plan.releaseError(err)
		}
		return &plan, nil
	}
	if !os.IsNotExist(err) {
		return nil, errors.New("Couldn’t read Grove’s saved release.")
	}
	if err := g.releaseAccess(ctx, source); err != nil {
		return nil, err
	}
	head, err := g.cleanHead(ctx, source)
	if err != nil {
		return nil, err
	}
	if _, err := g.git(ctx, source, "symbolic-ref", "--quiet", "--short", "HEAD"); err != nil {
		return nil, errors.New("Grove’s code folder isn’t on the main version of Grove’s code, so it can’t publish.")
	}
	if err := g.fetchGroveMain(ctx, source); err != nil {
		return nil, err
	}
	// Bring GitHub's newer version in first, so publishing goes out on top
	// of it. Only a clash with a saved change still stops here.
	if head, err = g.catchUp(ctx, source, head); err != nil {
		var clash *groveCatchUpClash
		if errors.As(err, &clash) {
			return nil, &groveFailure{Kind: groveRemoteAhead, Message: clash.Error()}
		}
		return nil, err
	}
	origin, err := g.git(ctx, source, "rev-parse", "--verify", "refs/remotes/origin/main")
	if err != nil || !gitObjectID(origin) {
		return nil, errors.New("Couldn’t read what is already on GitHub.")
	}
	if head == origin {
		return nil, errors.New("Nothing new to publish.")
	}
	if _, err := g.git(ctx, source, "merge-base", "--is-ancestor", origin, head); err != nil {
		return nil, &groveFailure{Kind: groveRemoteAhead, Message: "GitHub has changes this Mac doesn’t have yet."}
	}
	cfg, err := os.ReadFile(filepath.Join(source, "app", "mygo.json"))
	patch, minor := groveVersions(cfg)
	if err != nil || patch == "" {
		return nil, errors.New("Grove’s app version must have a numeric major, minor, and patch.")
	}
	changes, err := g.outgoingChanges(ctx, source, origin, head)
	if err != nil {
		return nil, err
	}
	return &groveReleasePlan{Source: source, Head: head, Origin: origin, Version: patch, PatchVersion: patch,
		MinorVersion: minor, Suggestion: changes[0].Subject, Changes: changes, Store: store}, nil
}

func groveVersions(config []byte) (patchVersion, minorVersion string) {
	var val struct{ Version string }
	if json.Unmarshal(config, &val) != nil {
		return "", ""
	}
	m := groveVersion.FindStringSubmatch(val.Version)
	if len(m) != 4 {
		return "", ""
	}
	patch, err := strconv.ParseUint(m[3], 10, 63)
	if err != nil || patch == 1<<63-1 {
		return "", ""
	}
	patchVersion = m[1] + "." + m[2] + "." + strconv.FormatUint(patch+1, 10)
	if minor, err := strconv.ParseUint(m[2], 10, 63); err == nil && minor < 1<<63-1 {
		minorVersion = m[1] + "." + strconv.FormatUint(minor+1, 10) + ".0"
	}
	return patchVersion, minorVersion
}

func nextGroveVersion(config []byte) string {
	patch, _ := groveVersions(config)
	return patch
}

func (p *groveReleasePlan) hasVersion(version string) bool {
	return version != "" && (version == p.PatchVersion || version == p.MinorVersion)
}

func (p *groveReleasePlan) releaseError(err error) *groveFailure {
	failure := *groveErrorDetails(err)
	if p.RemotePushed {
		if failure.Kind != groveReleaseLeft {
			failure = groveFailure{Kind: groveReleaseLeft, Message: "The changes are on GitHub, but the release wasn’t made. " + failure.Message}
		}
	} else if p.PushAttempted {
		failure = groveFailure{Kind: grovePushUnknown, Message: "Couldn’t tell whether the changes reached GitHub. " + failure.Message}
	}
	return &failure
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
	patch, minor := groveVersions(data)
	if err != nil || version == "" || version != patch && version != minor || len(groveVersionField.FindAllIndex(data, -1)) != 1 {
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

func (g groveTools) prepareRelease(ctx context.Context, p *groveReleasePlan, progress func(groveReleaseStage)) error {
	head, err := g.cleanHead(ctx, p.Source)
	if err != nil || head != p.Head {
		return errors.New("Grove’s code changed after you opened Publish. Open it again.")
	}
	if _, err := g.git(ctx, p.Source, "symbolic-ref", "--quiet", "HEAD"); err != nil {
		return errors.New("Grove’s code folder isn’t on the main version of Grove’s code, so it can’t publish.")
	}
	// A detached worktree keeps both the checked-out branch and origin intact
	// while preparing the version commit and running validation.
	if err := os.MkdirAll(p.Store, 0o700); err != nil {
		return errors.New("Couldn’t create Grove’s release folder.")
	}
	checkout := filepath.Join(p.Store, "checkout")
	if _, err := g.git(ctx, p.Source, "worktree", "add", "--detach", checkout, p.Head); err != nil {
		return errors.New("Couldn’t make a separate copy of Grove’s code to publish from.")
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
		return errors.New("Couldn’t save the new version in Grove’s code.")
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
	progress(groveReleaseChecking)
	if err := g.checks(ctx, checkout, env, true); err != nil {
		return err
	}
	progress(groveReleaseBuilding)
	output := filepath.Join(p.Store, "build")
	if out, err := g.command(ctx, filepath.Join(checkout, "app"), env, "go", "tool", "mygo", "build",
		"-platform", "darwin/arm64", "-sign", "-", "-skip-notarize", "-o", output); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return &groveFailure{Kind: groveGoMissing, Step: "go tool mygo build", Message: "Publishing needs Go to build Grove, and it isn’t installed."}
		}
		return &groveFailure{Kind: groveBuildFailed, Step: "go tool mygo build", Tail: groveOutputTail(out, err), Message: "Grove " + p.Version + " didn’t build."}
	}
	dmg := update.DMGName(p.Version)
	checksum, err := fileSHA256(p.artifact(dmg))
	if err != nil {
		return &groveFailure{Kind: groveBuildFailed, Step: "disk image", Message: "Couldn’t read the Grove release disk image."}
	}
	p.Commit, p.DMG, p.Checksum = commit, dmg, checksum
	if err := os.WriteFile(p.checksums(), []byte(checksum+"  "+p.DMG+"\n"), 0o600); err != nil {
		return errors.New("Couldn’t write Grove’s release checksums.")
	}
	if err := p.savePending(); err != nil {
		return errors.New("Couldn’t save the release before sending it to GitHub.")
	}
	prepared = true
	return nil
}

func (p *groveReleasePlan) savePending() error {
	return writeDailyJSON(filepath.Join(p.Store, "pending.json"), p)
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
		return p.releaseError(groveRemoteFailure(refs, err, false))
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
	if tag != "" {
		return p.releaseError(&groveFailure{Kind: groveTagExists, Message: "Grove " + p.Version + " already exists on GitHub."})
	}
	if main != p.Origin {
		return p.releaseError(&groveFailure{Kind: groveRemoteAhead, Message: "GitHub has changes this Mac doesn’t have yet."})
	}
	head, err := g.cleanHead(ctx, p.Source)
	if err != nil || head != p.Head {
		return p.releaseError(errors.New("Grove’s code changed while the release was being built."))
	}
	if _, err := g.git(ctx, p.Source, "merge-base", "--is-ancestor", p.Origin, p.Commit); err != nil {
		return p.releaseError(&groveFailure{Kind: groveRemoteAhead, Message: "GitHub has changes this Mac doesn’t have yet."})
	}
	previousAttempt := p.PushAttempted
	p.PushAttempted = true
	if err := p.savePending(); err != nil {
		p.PushAttempted = previousAttempt
		return p.releaseError(errors.New("Couldn’t save the release before sending it to GitHub."))
	}
	if out, err := g.releaseGit(ctx, p.Source, "push", "--atomic", groveRemote+".git",
		p.Commit+":refs/heads/main", p.Commit+":refs/tags/"+p.tag()); err != nil {
		failure := groveRemoteFailure(out, err, true)
		if !previousAttempt && failure.Kind != grovePushUnknown {
			// The remote explicitly rejected the first atomic push.
			p.PushAttempted = false
			_ = p.savePending()
			return failure
		}
		return p.releaseError(failure)
	}
	return nil
}

func (g groveTools) publishRelease(ctx context.Context, p *groveReleasePlan, stages ...func(groveReleaseStage)) (string, string, error) {
	progress := func(stage groveReleaseStage) {
		for _, report := range stages {
			report(stage)
		}
	}
	if !p.hasVersion(p.Version) {
		return "", "", p.releaseError(errors.New("Choose Grove’s next patch or minor version."))
	}
	if err := g.releaseAccess(ctx, p.Source); err != nil {
		return "", "", p.releaseError(err)
	}
	lock, err := os.OpenFile(p.Store+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return "", "", p.releaseError(errors.New("Couldn’t lock Grove’s release folder."))
	}
	defer lock.Close()
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return "", "", p.releaseError(errors.New("Grove is already publishing. Wait for that to finish."))
	}
	if p.Commit == "" {
		// A release interrupted before it saved its journal has not pushed.
		// Only clear interrupted staging while holding this checkout’s lock.
		if _, err := os.Stat(filepath.Join(p.Store, "pending.json")); err == nil {
			return "", "", errors.New("Another release was prepared. Open Publish again to finish it.")
		} else if !os.IsNotExist(err) {
			return "", "", errors.New("Couldn’t read Grove’s release folder.")
		}
		if _, err := os.Stat(p.Store); err == nil {
			g.cleanRelease(p)
		}
		if err := g.prepareRelease(ctx, p, progress); err != nil {
			return "", "", err
		}
	} else {
		var saved groveReleasePlan
		data, err := os.ReadFile(filepath.Join(p.Store, "pending.json"))
		if err != nil || json.Unmarshal(data, &saved) != nil || !saved.validPending(p.Source, p.Store) ||
			saved.Version != p.Version || saved.Commit != p.Commit || saved.Checksum != p.Checksum {
			return "", "", p.releaseError(errors.New("The version doesn’t match the release Grove prepared. Open Publish again."))
		}
		p.PushAttempted = p.PushAttempted || saved.PushAttempted
		p.RemotePushed = saved.RemotePushed
	}
	checksum, err := fileSHA256(p.artifact(p.DMG))
	sums, sumsErr := os.ReadFile(p.checksums())
	if err != nil || checksum != p.Checksum || sumsErr != nil || string(sums) != p.Checksum+"  "+p.DMG+"\n" {
		return "", "", p.releaseError(errors.New("Couldn’t verify Grove’s prepared release files."))
	}
	progress(groveReleaseUploading)
	if err := g.pushRelease(ctx, p); err != nil {
		failure := groveErrorDetails(err)
		if !p.PushAttempted && !p.RemotePushed && (failure.Kind == groveTagExists || failure.Kind == groveRemoteAhead) {
			g.cleanRelease(p)
		}
		return "", "", err
	}
	p.RemotePushed = true
	if err := p.savePending(); err != nil {
		return "", "", p.releaseError(errors.New("Couldn’t save Grove’s progress after sending to GitHub."))
	}
	if err := g.publishAssets(ctx, p, progress); err != nil {
		return "", "", err
	}
	_, _ = g.git(ctx, p.Source, "update-ref", "refs/remotes/origin/main", p.Commit, p.Origin)
	line := "Published Grove " + p.Version + "."
	if head, err := g.cleanHead(ctx, p.Source); err != nil || head != p.Head {
		line += " Grove’s code on this Mac changed while publishing, so it doesn’t include the published version yet."
	} else if _, err := g.git(ctx, p.Source, "merge", "--ff-only", p.Commit); err != nil {
		line += " Grove’s code on this Mac doesn’t include the published version yet."
	}
	g.cleanRelease(p)
	return p.releaseURL(), line, nil
}

func (g groveTools) publishAssets(ctx context.Context, p *groveReleasePlan, progress func(groveReleaseStage)) error {
	releaseFailure := func(step string) error {
		return &groveFailure{Kind: groveReleaseLeft, Message: "The changes are on GitHub, but the release wasn’t made. " + step}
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
	progress(groveReleaseMaking)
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
