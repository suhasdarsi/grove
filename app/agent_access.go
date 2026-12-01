package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type agentAccess struct {
	Level  string `json:",omitempty"`
	Folder string `json:",omitempty"`
}

const (
	agentNotesOnly = "notes-only"
	agentFolder    = "folder"
	agentThisMac   = "this-mac"
)

func (scope agentAccess) level() string {
	switch scope.Level {
	case agentFolder, agentThisMac:
		return scope.Level
	default:
		return agentNotesOnly
	}
}

func (scope *agentAccess) validate() error {
	scope.Folder = strings.TrimSpace(scope.Folder)
	switch scope.Level {
	case "", agentNotesOnly:
		scope.Folder = ""
		return nil
	case agentFolder, agentThisMac:
	default:
		return errors.New("Choose an agent access level.")
	}
	if scope.Level == agentThisMac && scope.Folder == "" {
		return nil
	}
	if !filepath.IsAbs(scope.Folder) {
		return errors.New("Enter the absolute path to an existing folder.")
	}
	folder, err := filepath.EvalSymlinks(scope.Folder)
	if err == nil {
		var info os.FileInfo
		info, err = os.Stat(folder)
		if err == nil && info.IsDir() {
			scope.Folder = folder
			return nil
		}
	}
	return errors.New("The agent's selected folder is unavailable.")
}

func (a *app) agentAccessSettings(c *ui.Context, draft *agentProfile) {
	tsUI.w(500).on(ui.Text(c, "Works on")).TextColor(a.th.text)
	settingsTrack(c.Key("computer access"), a.th).Children(func() {
		for _, choice := range [][2]string{{agentNotesOnly, "Notes only"}, {agentFolder, "A folder"}, {agentThisMac, "This Mac"}} {
			if a.settingsSegment(c, choice[1], draft.Access.level() == choice[0], 0).Clicked() {
				draft.Access.Level = choice[0]
				c.Invalidate()
			}
		}
	})
	switch draft.Access.level() {
	case agentFolder:
		a.agentFolderInput(c, "Folder path", draft)
		tsCaption.on(ui.Text(c, "Codex can read files and use the internet. Writes outside the workspace can require your approval.")).TextColor(a.th.text2)
	case agentThisMac:
		a.agentFolderInput(c, "Starting folder (optional)", draft)
		tsCaption.on(ui.Text(c, "Codex can read and change files and run commands anywhere your account can, without asking.")).TextColor(a.th.text2)
	}
	if r := a.daily.Records[a.daily.active]; r != nil && r.Job.Access != nil &&
		authorOfReply(r, r.Job).ProfileID == draft.ID {
		tsCaption.on(ui.Text(c, "This run keeps its current access. Your changes apply to the next run.")).TextColor(a.th.text2)
	}
}

func (a *app) agentFolderInput(c *ui.Context, label string, draft *agentProfile) {
	a.sourceInput(c, label, &draft.Access.Folder)
	s := a.daily
	if a.pickProject == nil || s.agentFolderPicked != nil {
		return
	}
	if a.threadSecondary(c, "Choose folder…").Clicked() {
		from, choose := draft.Access.Folder, a.pickProject
		done := make(chan string, 1)
		s.agentFolderPicked, s.folderDraftID = done, draft.ID
		go func() { done <- choose(from) }()
		c.After(100 * time.Millisecond)
	}
}

func (a *app) pollAgentFolder(c *ui.Context) {
	s := a.daily
	if s.agentFolderPicked == nil {
		return
	}
	select {
	case folder := <-s.agentFolderPicked:
		s.agentFolderPicked = nil
		if folder != "" && s.agentDraft.ID == s.folderDraftID && s.agentDraft.Engine == codexAgent && s.agentDraft.Access.level() != agentNotesOnly {
			s.agentDraft.Access.Folder = folder
		}
	default:
		c.After(100 * time.Millisecond)
	}
}

func (b *codexBridge) runDirectory() string {
	if b.project != "" {
		return b.project
	}
	if b.access.Folder != "" && b.access.level() != agentNotesOnly {
		return b.access.Folder
	}
	if b.access.level() == agentThisMac && b.userHome != "" {
		return b.userHome
	}
	return b.work
}

func (b *codexBridge) approvalPolicy() string {
	if b.access.level() == agentFolder {
		return "on-request"
	}
	return "never"
}

func (b *codexBridge) sandboxMode() string {
	switch b.access.level() {
	case agentFolder:
		return "workspace-write"
	case agentThisMac:
		return "danger-full-access"
	default:
		if b.project != "" {
			return "" // retain the existing linked-project permission profile
		}
		return "read-only"
	}
}

func (b *codexBridge) poweredCodexConfig() []string {
	quote := strconv.Quote
	args := []string{
		"-c", "sandbox_mode=" + quote(b.sandboxMode()),
		"-c", "approval_policy=" + quote(b.approvalPolicy()),
		"-c", `web_search="live"`,
		"-c", `features.shell_tool=true`,
		"-c", `features.codex_hooks=false`,
		"-c", `allow_login_shell=false`,
		"-c", `projects={` + quote(b.runDirectory()) + `={trust_level="untrusted"}}`,
		"-c", `shell_environment_policy.inherit="none"`,
		"-c", `shell_environment_policy.set.HOME=` + quote(b.work),
		"-c", `shell_environment_policy.set.PATH="/opt/homebrew/bin:/opt/zerobrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin"`,
		"-c", `shell_environment_policy.set.GIT_CONFIG_NOSYSTEM="1"`,
	}
	if b.access.level() == agentFolder {
		roots := []string{quote(b.work)}
		if b.access.Folder != b.runDirectory() {
			roots = append(roots, quote(b.access.Folder))
		}
		args = append(args, "-c", `approvals_reviewer="user"`,
			"-c", `sandbox_workspace_write.network_access=true`,
			"-c", `sandbox_workspace_write.exclude_tmpdir_env_var=true`,
			"-c", `sandbox_workspace_write.exclude_slash_tmp=true`,
			"-c", `sandbox_workspace_write.writable_roots=[`+strings.Join(roots, ",")+`]`)
	}
	return append(args, "-c", `shell_environment_policy.set.TMPDIR=`+quote(b.work))
}

func (scope agentAccess) display() string {
	switch scope.level() {
	case agentThisMac:
		return "This Mac"
	case agentFolder:
		return filepath.Base(scope.Folder)
	default:
		return "Notes only"
	}
}
