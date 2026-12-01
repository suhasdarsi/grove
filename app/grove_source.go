package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	groveRemote        = "https://github.com/suhasdarsi/grove"
	groveRepo          = "suhasdarsi/grove"
	groveBundleID      = "run.superalign.grove"
	groveChangeMarker  = "[GROVE_SOURCE_CHANGE]"
	grovePublishMarker = "[GROVE_SOURCE_PUBLISH]"
	grovePreparing     = "Preparing Grove source"
	groveChecking      = "Checking Grove changes"
	groveReleaseReady  = "Confirm Grove release"
	grovePublishing    = "Publishing Grove"
)

type groveRun struct {
	Request        string
	Publish        bool              `json:",omitempty"`
	Forwarded      bool              `json:",omitempty"`
	ReleaseLine    string            `json:",omitempty"`
	ReleaseURL     string            `json:",omitempty"`
	Base           string            `json:",omitempty"`
	Commit         string            `json:",omitempty"`
	Revert         string            `json:",omitempty"`
	Superseded     bool              `json:",omitempty"`
	Thread         string            `json:",omitempty"`
	Discarded      bool              `json:",omitempty"`
	Attempt        int               `json:",omitempty"`
	Failure        *groveFailure     `json:",omitempty"`
	ReleaseFailure *groveFailure     `json:",omitempty"`
	ReleaseStage   groveReleaseStage `json:",omitempty"`
	ReleaseVersion string            `json:",omitempty"`
	BlockedBy      string            `json:",omitempty"`
}

type groveCommand func(ctx context.Context, dir string, env []string, name string, args ...string) (string, error)

type groveTools struct {
	command groveCommand
	managed string
}

func (a *app) sourceTools() groveTools {
	if a.groveTools != nil {
		return *a.groveTools
	}
	// Keep source in Application Support, separate from Grove’s settings,
	// graphs, and sign-in files so it can be granted to a project agent.
	return groveTools{
		command: runGroveCommand,
		managed: filepath.Join(filepath.Dir(filepath.Dir(settingsPath())), "Grove Source", "grove"),
	}
}

var groveToolSearchPaths = [...]string{"/opt/homebrew/bin", "/opt/zerobrew/bin", "/usr/local/go/bin", "/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin"}

func runGroveCommand(ctx context.Context, dir string, env []string, name string, args ...string) (string, error) {
	paths := groveToolSearchPaths[:]
	exe, err := exec.LookPath(name)
	if err != nil {
		for _, path := range paths {
			candidate := filepath.Join(path, name)
			if exe, err = exec.LookPath(candidate); err == nil {
				break
			}
		}
	}
	if err != nil {
		return "", exec.ErrNotFound
	}
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = dir
	cmd.WaitDelay = 2 * time.Second
	cmd.Env = env
	if env != nil {
		paths = append([]string{filepath.Dir(exe)}, paths...)
		for _, pair := range env {
			if path, ok := strings.CutPrefix(pair, "PATH="); ok {
				paths = append(paths, path)
				break
			}
		}
		cmd.Env = append(env, "PATH="+strings.Join(paths, string(os.PathListSeparator)))
	}
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func (g groveTools) git(ctx context.Context, dir string, args ...string) (string, error) {
	return g.gitIndex(ctx, dir, "", args...)
}

func (g groveTools) gitIndex(ctx context.Context, dir, index string, args ...string) (string, error) {
	// Grove commits are local and headless, including in checkouts with hooks.
	args = append([]string{"-c", "core.hooksPath=/dev/null", "-c", "commit.gpgSign=false"}, args...)
	env := append(groveGitEnv(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=Never", "GIT_NO_REPLACE_OBJECTS=1")
	if index != "" {
		env = append(env, "GIT_INDEX_FILE="+index)
	}
	return g.command(ctx, dir, env, "git", args...)
}

func groveGitEnv() []string {
	var env []string
	for _, pair := range os.Environ() {
		name, _, _ := strings.Cut(pair, "=")
		if strings.HasPrefix(name, "GIT_") || name == "GH_TOKEN" || name == "GITHUB_TOKEN" {
			continue
		}
		env = append(env, pair)
	}
	return env
}

func groveCheckout(dir, graph, daily string) (string, error) {
	folder, err := projectCheckout(dir, graph, daily)
	if err != nil {
		return "", err
	}
	if err := validateGroveConfig(folder); err != nil {
		return "", err
	}
	return folder, nil
}

func validateGroveConfig(folder string) error {
	cfg := filepath.Join(folder, "app", "mygo.json")
	resolved, err := filepath.EvalSymlinks(cfg)
	if err != nil || resolved != cfg {
		return errors.New("That folder doesn’t hold Grove’s code.")
	}
	data, err := os.ReadFile(cfg)
	if err != nil || !isGroveConfig(data) {
		return errors.New("That folder doesn’t hold Grove’s code.")
	}
	return nil
}

func isGroveConfig(data []byte) bool {
	var config struct{ Identifier string }
	return json.Unmarshal(data, &config) == nil && config.Identifier == groveBundleID
}

// The unfinished edit may itself have damaged app/mygo.json. A recovery
// action authenticates the checkout using the unchanged starting commit.
func (g groveTools) recoveryCheckout(ctx context.Context, dir, graph, daily, base string) (string, error) {
	folder, err := projectCheckout(dir, graph, daily)
	if err != nil || folder != dir || !gitObjectID(base) {
		return "", errors.New("Couldn’t check Grove’s code folder.")
	}
	head, err := g.sourceHead(ctx, folder)
	if err != nil || head != base {
		return "", errors.New("Grove’s code changed since this run started. The unfinished change was kept.")
	}
	cfg, err := g.git(ctx, folder, "show", base+":app/mygo.json")
	if err != nil || !isGroveConfig([]byte(cfg)) {
		return "", errors.New("Couldn’t check Grove’s code at the starting point.")
	}
	return folder, nil
}

func (g groveTools) source(ctx context.Context, folder, graph, daily string) (string, error) {
	if folder != "" {
		return groveCheckout(folder, graph, daily)
	}
	if _, err := os.Lstat(g.managed); err == nil {
		return groveCheckout(g.managed, graph, daily)
	} else if !os.IsNotExist(err) {
		return "", errors.New("Couldn’t open Grove’s source folder.")
	}
	parent := filepath.Dir(g.managed)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return "", errors.New("Couldn’t create Grove’s source folder.")
	}
	stage, err := os.MkdirTemp(parent, ".clone-")
	if err != nil {
		return "", errors.New("Couldn’t create a folder to clone Grove.")
	}
	defer os.RemoveAll(stage)
	checkout := filepath.Join(stage, "grove")
	if _, err := g.git(ctx, stage, "clone", "--", groveRemote+".git", checkout); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return "", errors.New("Install Git so Grove can get its code from GitHub.")
		}
		return "", errors.New("Couldn’t clone Grove’s source from GitHub.")
	}
	if _, err := groveCheckout(checkout, graph, daily); err != nil {
		return "", err
	}
	if err := os.Rename(checkout, g.managed); err != nil {
		if folder, existing := groveCheckout(g.managed, graph, daily); existing == nil {
			return folder, nil
		}
		return "", errors.New("Couldn’t save Grove’s code.")
	}
	return groveCheckout(g.managed, graph, daily)
}

var errGroveDirty = errors.New("Grove’s code has unsaved edits. Discard them or finish that change first.")

type groveDirtyTree struct{ head string }

func (e groveDirtyTree) Error() string { return errGroveDirty.Error() }
func (e groveDirtyTree) Unwrap() error { return errGroveDirty }

func (g groveTools) sourceHead(ctx context.Context, dir string) (string, error) {
	head, err := g.git(ctx, dir, "rev-parse", "--verify", "HEAD")
	if errors.Is(err, exec.ErrNotFound) {
		return "", errors.New("Install Git so Grove can change its code.")
	}
	if err != nil || !gitObjectID(head) {
		return "", errors.New("Couldn’t read Grove’s code folder.")
	}
	return head, nil
}

func (g groveTools) cleanHead(ctx context.Context, dir string) (string, error) {
	head, err := g.sourceHead(ctx, dir)
	if err != nil {
		return "", err
	}
	status, err := g.git(ctx, dir, "status", "--porcelain=v1", "--untracked-files=all", "--ignore-submodules=none")
	if err != nil {
		return "", errors.New("Couldn’t check Grove’s working tree.")
	}
	if status != "" {
		return "", groveDirtyTree{head: head}
	}
	return head, nil
}

func gitObjectID(s string) bool {
	return (len(s) == 40 || len(s) == 64) && strings.Trim(s, "0123456789abcdef") == ""
}

func groveHeadlessEnv(dir string) ([]string, error) {
	for _, name := range []string{"home", "graph", "tmp"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o700); err != nil {
			return nil, err
		}
	}
	return []string{
		"HOME=" + filepath.Join(dir, "home"),
		"GROVE_GRAPH=" + filepath.Join(dir, "graph"),
		"TMPDIR=" + filepath.Join(dir, "tmp"),
		"GOCACHE=" + filepath.Join(dir, "go-cache"),
		"GOTELEMETRY=off",
		"GOWORK=off",
		"CI=1",
	}, nil
}

func (g groveTools) checks(ctx context.Context, dir string, env []string, verify bool) error {
	for _, check := range []string{"vet", "test"} {
		if out, err := g.command(ctx, dir, env, "go", check, "./..."); err != nil {
			name := "go " + check
			if errors.Is(err, exec.ErrNotFound) {
				return &groveFailure{Kind: groveGoMissing, Step: name, Message: "Checks need Go, and it isn’t installed."}
			}
			return &groveFailure{Kind: groveCheckFailed, Step: name, Tail: groveOutputTail(out, err), Message: "A check fails: " + name + "."}
		}
	}
	if verify {
		if out, err := g.command(ctx, dir, env, "python3", "verify/run.py"); err != nil {
			return &groveFailure{Kind: groveCheckFailed, Step: "python3 verify/run.py", Tail: groveOutputTail(out, err), Message: "A check fails: verify."}
		}
	}
	return nil
}

func (g groveTools) commit(ctx context.Context, dir, base, message, checkedTree string) (string, error) {
	if _, err := g.git(ctx, dir, "diff", "--cached", "--quiet", "--"); err != nil {
		return "", errors.New("Grove’s code changed during the run, so nothing was saved.")
	}
	if current, err := g.git(ctx, dir, "rev-parse", "--verify", "HEAD"); err != nil || current != base {
		return "", errors.New("Grove’s code changed during the run, so nothing was saved.")
	}
	if _, err := g.git(ctx, dir, "add", "--all", "--"); err != nil {
		return "", errors.New("Couldn’t stage Grove’s changes.")
	}
	if checkedTree != "" {
		staged, err := g.git(ctx, dir, "write-tree")
		if err != nil || staged != checkedTree {
			g.unstage(ctx, dir, base)
			return "", errors.New("Files changed during the checks, so nothing was saved.")
		}
	}
	if _, err := g.git(ctx, dir, "diff", "--cached", "--quiet", "--"); err == nil {
		return "", nil
	}
	args := []string{"commit", "-m", message}
	if _, err := g.git(ctx, dir, "var", "GIT_AUTHOR_IDENT"); err != nil {
		args = append([]string{"-c", "user.name=Grove", "-c", "user.email=grove@localhost"}, args...)
	}
	if _, err := g.git(ctx, dir, args...); err != nil {
		g.unstage(ctx, dir, base)
		return "", errors.New("Couldn’t save the change. Git needs your name and email.")
	}
	head, err := g.git(ctx, dir, "rev-parse", "--verify", "HEAD")
	if err != nil || !gitObjectID(head) {
		return "", errors.New("Saved the change but couldn’t read it back.")
	}
	return head, nil
}

func (g groveTools) unstage(ctx context.Context, dir, base string) {
	if head, _ := g.git(ctx, dir, "rev-parse", "--verify", "HEAD"); head == base {
		_, _ = g.git(ctx, dir, "reset", "--mixed", base)
	}
}

func (g groveTools) worktreeSnapshot(ctx context.Context, dir, base, index string) (string, error) {
	for _, args := range [][]string{{"read-tree", base}, {"add", "--all", "--"}} {
		if _, err := g.gitIndex(ctx, dir, index, args...); err != nil {
			return "", errors.New("Couldn’t snapshot Grove’s edits before checking them.")
		}
	}
	tree, err := g.gitIndex(ctx, dir, index, "write-tree")
	if err != nil || !gitObjectID(tree) {
		return "", errors.New("Couldn’t snapshot Grove’s edits before checking them.")
	}
	return tree, nil
}

func (g groveTools) checkAndCommit(ctx context.Context, dir, base, message string) (string, error) {
	if err := validateGroveConfig(dir); err != nil {
		return "", err
	}
	work, err := os.MkdirTemp("", "grove-source-check-")
	if err != nil {
		return "", errors.New("Couldn’t create temporary folders for Grove’s checks.")
	}
	defer os.RemoveAll(work)
	env, err := groveHeadlessEnv(work)
	if err != nil {
		return "", errors.New("Couldn’t prepare the checks.")
	}
	tree, err := g.worktreeSnapshot(ctx, dir, base, filepath.Join(work, "index"))
	if err != nil {
		return "", err
	}
	if err := g.checks(ctx, dir, env, false); err != nil {
		return "", err
	}
	return g.commit(ctx, dir, base, message, tree)
}

func (a *app) groveSourceSettings(c *ui.Context, section func(string)) {
	section("Grove’s code")
	folder := a.prefs.GroveSource
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		label := folder
		if folder == "" {
			label = "Not downloaded yet"
		}
		tsUI.on(ui.Text(c, settingsPathSummary(label))).TextColor(a.th.text2).SingleLine().Grow(1).Tooltip(label)
		if a.pickGroveSource != nil && !a.groveBusy() && a.groveSourcePick == nil {
			if a.button(c, "choose grove source", pick(folder == "", "Choose folder…", "Change…"), false).Clicked() {
				done, choose := make(chan string, 1), a.pickGroveSource
				a.groveSourcePick = done
				go func() { done <- choose(folder) }()
				c.Invalidate()
			}
		}
	})
	if folder == "" {
		managed := a.sourceTools().managed
		tsCaption.on(ui.Text(c, "Grove gets its code from GitHub the first time you ask an agent to change Grove. It goes in "+settingsPathSummary(managed)+".")).
			TextColor(a.th.text2).Tooltip(managed)
		return
	}
	if summary := a.groveCodeSummary(folder); summary != "" {
		tsCaption.on(ui.Text(c, summary)).TextColor(a.th.text2)
	}
}
