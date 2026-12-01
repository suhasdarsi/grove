package main

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

type projectSelection struct {
	page *pageState
	done chan string
}

func (a *app) projectPageMenu(c *ui.Context, p *pageState, closeMenu func()) {
	if a.daily == nil || a.daily.path == "" || a.pickProject == nil {
		return
	}
	if _, origin := a.workOrigin(p); origin != nil {
		return
	}
	folder := a.daily.ProjectFolders[p.rel]
	if a.menuRow(c, "project folder", "code", pick(folder == "", "Link code checkout…", "Change code checkout…"), a.projectSelection == nil).Tooltip(folder).Clicked() &&
		a.projectSelection == nil {
		closeMenu()
		selectFolder, done := a.pickProject, make(chan string, 1)
		a.projectSelection = &projectSelection{page: p, done: done}
		go func() { done <- selectFolder(folder) }()
	}
	if folder != "" && a.menuRow(c, "unlink project folder", "x", "Unlink code checkout", true).Clicked() {
		closeMenu()
		a.setProjectFolder(p.rel, "")
	}
}

func (a *app) projectFolderTick(c *ui.Context) {
	pick := a.projectSelection
	if pick == nil {
		return
	}
	select {
	case dir := <-pick.done:
		a.projectSelection = nil
		if dir == "" || a.g.find(pick.page.name) != pick.page {
			return
		}
		folder, err := projectCheckout(dir, a.dir, filepath.Dir(a.daily.path))
		if err != nil {
			a.notice = err.Error()
			return
		}
		if a.setProjectFolder(pick.page.rel, folder) {
			a.notice = "Linked " + filepath.Base(folder) + ". Codex mentions on this page can edit this checkout."
		}
	default:
		c.After(100 * time.Millisecond)
	}
}

func (a *app) setProjectFolder(page, folder string) bool {
	s := a.daily
	if s == nil || s.ProjectFolders[page] == folder {
		return false
	}
	before := s.ProjectFolders
	s.ProjectFolders = maps.Clone(before)
	if s.ProjectFolders == nil {
		s.ProjectFolders = map[string]string{}
	}
	if folder == "" {
		delete(s.ProjectFolders, page)
	} else {
		s.ProjectFolders[page] = folder
	}
	if err := s.persist(); err != nil {
		s.ProjectFolders = before
		a.notice = "Could not save the linked checkout."
		return false
	}
	if r := s.Records[s.active]; r != nil && r.Agent != nil && r.Job.Agent.Project != "" {
		if p, _ := a.g.block(r.Job.Parent); p != nil {
			if origin, _ := a.workOrigin(p); origin != nil {
				p = origin
			}
			if p.rel == page {
				a.cancelAgent(r)
			}
		}
	}
	return true
}

func (a *app) moveProjectFolder(from, to string) {
	if a.daily == nil || a.daily.ProjectFolders[from] == "" || from == to {
		return
	}
	folders := a.daily.ProjectFolders
	folder := folders[from]
	delete(folders, from)
	folders[to] = folder
	if err := a.daily.persist(); err != nil {
		delete(folders, to)
	}
}

func projectCheckout(dir, graphDir, dailyDir string) (string, error) {
	folder, err := filepath.EvalSymlinks(dir)
	if err != nil || !filepath.IsAbs(folder) {
		return "", errors.New("Choose an existing local Git checkout.")
	}
	// A repository can contain notes or credentials and must never overlap
	// the active graph or Grove's local settings and sign-in directories.
	home, _ := os.UserHomeDir()
	appData := filepath.Dir(settingsPath())
	for _, protected := range []string{graphDir, dailyDir, appData} {
		if protected == "" || protected == "." {
			continue
		}
		protected, err := filepath.EvalSymlinks(protected)
		if err != nil {
			continue
		}
		if pathContains(folder, protected) || pathContains(protected, folder) {
			return "", errors.New("Choose a checkout separate from your notes and Grove settings.")
		}
	}
	if home, err := filepath.EvalSymlinks(home); err == nil && pathContains(folder, home) {
		return "", errors.New("Choose a checkout separate from your home folder.")
	}
	git, err := os.Lstat(filepath.Join(folder, ".git"))
	if err != nil || !(git.IsDir() || git.Mode().IsRegular()) {
		return "", errors.New("Choose the root folder of a local Git checkout.")
	}
	return folder, nil
}

func pathContains(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func projectMention(prompt string) bool {
	prompt, _ = agentCommand(prompt, "+")
	if _, _, memory := memoryRequest(prompt); memory {
		return false
	}
	for _, command := range []string{"/app", "/edit", "/feedback", "/read", "/skill"} {
		if _, matched := agentCommand(prompt, command); matched {
			return false
		}
	}
	return prompt != ""
}

// For a new branch or a different agent, pass the visible ancestry only.
// A sibling feature's requirements or result never enter this request.
func projectOutline(p *pageState, parent *core.Block) string {
	path := p.doc.PathOf(parent)
	start := max(1, len(path)-7)
	var out strings.Builder
	for depth := start; depth <= len(path); depth++ {
		if b := p.doc.At(path[:depth]); b != nil && !strings.HasPrefix(b.Content, "Grove status: ") {
			out.WriteString(strings.Repeat("  ", depth-start) + "- " + trimRunes(b.Content, 600) + "\n")
		}
	}
	return out.String()
}

func (a *app) checkProjectRun(run *agentRun, job *dailyJob, profile agentProfile) error {
	p, parent := a.g.block(job.Parent)
	childPage, child := a.g.block(job.Child)
	checkout := ""
	if p != nil {
		checkout = a.checkoutForPage(p)
	}
	if job.Grove != nil {
		checkout = a.prefs.GroveSource
	}
	if p == nil || childPage != p || !immediateDailyChild(p, parent, child) ||
		strings.TrimSpace(child.Content) != run.Mention || checkout != run.Project {
		return errors.New("The mention or linked checkout changed. Review the page and send a new mention.")
	}
	if profile.ID == "" || profile.Archived || profile.Engine != codexAgent || profile.ReadOnly {
		return errors.New("This agent is no longer available for code changes.")
	}
	// Grove-source runs validate the app identifier in their preflight or
	// recovery. The run may be fixing the worktree’s app configuration.
	folder, err := projectCheckout(run.Project, a.dir, filepath.Dir(a.daily.path))
	if err != nil || folder != run.Project {
		return errors.New("The linked checkout moved or is unavailable. Link it again and send a new mention.")
	}
	return nil
}
