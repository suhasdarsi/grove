package main

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

// The agent-power surfaces drawn in the outline (DESIGN.md 0.17): the
// "Works on" line and its menu, the live step line under a run's status
// row with Stop, a mid-run question's choices and answer row, and the
// result line under a finished run with Undo and "What this run changed".
// None of it is written to the note; it is drawn from run state, in
// caption text and links, with the 0.16 quiet frame for the change list.

// accessCaption is a level's plain-words caption (menu and settings).
func accessCaption(scope agentAccess) string {
	switch scope.level() {
	case agentThisMac:
		return "Runs any command and opens any file, as you. Uses the web."
	case agentFolder:
		return "Works inside " + folderWords(scope.Folder) + ": runs commands there and uses the web."
	}
	return "Reads and writes your notes. Nothing else on this Mac."
}

// accessWarning is the always-visible line under This Mac or a folder.
func accessWarning(scope agentAccess) string {
	switch scope.level() {
	case agentThisMac:
		return "Can change or delete any file on this Mac, and follows what it reads in your notes."
	case agentFolder:
		return "Can change anything inside " + folderWords(scope.Folder) + "."
	}
	return ""
}

func folderWords(folder string) string {
	if folder == "" {
		return "a folder you choose"
	}
	return filepath.Base(folder)
}

// workedOn is the handle tooltip's first line, from the run record.
func workedOn(scope *agentAccess) string {
	if scope == nil {
		return ""
	}
	switch scope.level() {
	case agentThisMac:
		return "Worked on: This Mac"
	case agentFolder:
		return "Worked on: " + filepath.Base(scope.Folder) + " (" + homeTilde(scope.Folder) + ")"
	}
	return "Worked on: notes only"
}

func homeTilde(path string) string {
	parts := strings.Split(filepath.ToSlash(path), "/")
	if len(parts) > 3 && parts[1] == "Users" {
		return "~/" + strings.Join(parts[3:], "/")
	}
	return path
}

// accessMenu is the "Works on" menu: three levels with their captions and
// a check beside the current one, and folder items when a folder is set.
func (a *app) accessMenu(m *ui.Menu, scope agentAccess, choose func(agentAccess), pickFolder func()) {
	level := scope.level()
	if m.Item("Notes only").Subtitle(accessCaption(agentAccess{})).Checked(level == agentNotesOnly).Chosen() {
		choose(agentAccess{Level: agentNotesOnly})
	}
	folderItem := "One folder…"
	if level == agentFolder && scope.Folder != "" {
		folderItem = "One folder: " + filepath.Base(scope.Folder)
	}
	if m.Item(folderItem).Subtitle(accessCaption(agentAccess{Level: agentFolder, Folder: scope.Folder})).Checked(level == agentFolder).Chosen() {
		if scope.Folder != "" {
			choose(agentAccess{Level: agentFolder, Folder: scope.Folder})
		} else {
			pickFolder()
		}
	}
	if m.Item("This Mac").Subtitle(accessCaption(agentAccess{Level: agentThisMac})).Checked(level == agentThisMac).Chosen() {
		choose(agentAccess{Level: agentThisMac, Folder: scope.Folder})
	}
	if level == agentFolder && scope.Folder != "" {
		m.Separator()
		if m.Item("Use a different folder…").Chosen() {
			pickFolder()
		}
		if m.Item("Show folder in Finder").Chosen() && a.openDailyURL != nil {
			a.openDailyURL((&url.URL{Scheme: "file", Path: scope.Folder}).String())
		}
	}
}

// accessValueLink is the level as a link with a chevron that opens the menu.
func (a *app) accessValueLink(c *ui.Context, key, label, tooltip string, build func(m *ui.Menu)) {
	th := a.th
	link := ui.Row(c.Key(key)).Gap(2).AlignItems(ui.Center).Cursor(ui.CursorPointer).Focusable().
		Role(ui.RoleMenuButton).Label("Works on: " + label)
	if tooltip != "" {
		link.Tooltip(tooltip)
	}
	link.Menu(build).Children(func() {
		tsUI.w(500).on(ui.Text(c, label)).TextColor(th.link)
		ui.Box(c).Size(14, 14).Draw(func(p *ui.Painter, rc ui.Rect) { drawIcon(p, rc, "chevron-down", 12, th.link) })
	})
}

// agentNoteAccessLine is the generated "Works on" line under an agent
// note's title. It is drawn, never written to the Markdown.
func (a *app) agentNoteAccessLine(c *ui.Context, profile agentProfile) {
	th := a.th
	scope := profile.Access
	value := scope.display()
	ui.Row(c.Key("agent access")).Gap(6).AlignItems(ui.Baseline).Children(func() {
		tsCaption.on(ui.Text(c, "Works on: "+value)).TextColor(th.text2).Tooltip(scope.Folder)
		groveDot(c, th)
		link, _ := a.groveLink(c, "change access", "Change", th.link, 500)
		link.Role(ui.RoleMenuButton).Label("Change what @" + profile.Handle + " works on")
		link.Menu(func(m *ui.Menu) {
			a.accessMenu(m, scope, func(next agentAccess) {
				a.queueThreadAction(c, func() { a.saveAgentAccess(profile, next) })
			}, func() {
				a.queueThreadAction(c, func() {
					a.navigate(place{agents: true, agentID: profile.ID})
					a.editAgentProfile(profile)
					a.startAgentFolderPick(c, &a.daily.agentDraft, agentFolder)
				})
			})
		})
	})
	if warning := accessWarning(scope); warning != "" {
		tsCaption.on(ui.Text(c, warning)).TextColor(th.text2)
	}
	a.accessChangedDuringRun(c, profile.ID)
}

// saveAgentAccess saves a level chosen on the agent note straight away.
func (a *app) saveAgentAccess(profile agentProfile, next agentAccess) {
	s := a.daily
	profile.Access = next
	save := s.saveAgent
	if profile.ID == defaultAgentID {
		save = s.saveDefaultAgent
	}
	if _, err := save(profile); err != nil {
		a.notice = err.Error()
	}
	a.version++
}

// accessChangedDuringRun says a change applies from the next run while
// one of this agent's runs is going.
func (a *app) accessChangedDuringRun(c *ui.Context, profileID string) {
	r := a.daily.Records[a.daily.active]
	if r == nil || r.Job == nil || r.Job.Access == nil || authorOfReply(r, r.Job).ProfileID != profileID {
		return
	}
	current := a.daily.builtInAgent()
	if profileID != defaultAgentID {
		current, _ = a.daily.agentProfileByID(profileID)
	}
	if a.daily.agentDraft.ID == profileID && a.daily.agentDraft.Engine != "" {
		current = a.daily.agentDraft
	}
	if current.Access != *r.Job.Access {
		tsCaption.on(ui.Text(c, "This run keeps its old access. The change applies to the next run.")).TextColor(a.th.text2)
	}
}

// startAgentFolderPick opens the system folder chooser for the draft. A
// cancel keeps the level it had.
func (a *app) startAgentFolderPick(c *ui.Context, draft *agentProfile, level string) {
	s := a.daily
	if a.pickProject == nil || s.agentFolderPicked != nil {
		return
	}
	from, choose := draft.Access.Folder, a.pickProject
	done := make(chan string, 1)
	s.agentFolderPicked, s.folderDraftID, s.folderPickLevel = done, draft.ID, level
	go func() { done <- choose(from) }()
	c.After(100 * time.Millisecond)
	c.Invalidate()
}

// poweredStatusRun is the powered run whose status row b is.
func (a *app) poweredStatusRun(r row) *dailyRecord {
	if a.daily == nil || r.parent == nil || r.projected {
		return nil
	}
	run := a.daily.poweredRunAt(r.parent.ID)
	if run == nil || r.b.ID != importedID("status:"+run.Job.ID) {
		return nil
	}
	return run
}

func liveAgentState(state string) bool {
	return state == "Running" || state == agentWaiting || state == "Canceling"
}

// elapsedWords: "{s} s" from 10 s, "{m} min" from a minute.
func elapsedWords(d time.Duration) string {
	switch {
	case d < 10*time.Second:
		return ""
	case d < time.Minute:
		return strconv.Itoa(int(d/time.Second)) + " s"
	}
	return strconv.Itoa(int(d/time.Minute)) + " min"
}

// agentStatusTrailing draws " · 2 min · Stop" after a live run's status.
func (a *app) agentStatusTrailing(c *ui.Context, run *dailyRecord) func() {
	j := run.Job
	if !liveAgentState(j.State) || j.State == "Canceling" {
		return nil
	}
	return func() {
		th := a.th
		ui.Row(c.Key("run status trailing")).Gap(6).AlignItems(ui.Baseline).Padding(0, 0, 0, 6).Children(func() {
			if !j.StartedAt.IsZero() {
				if words := elapsedWords(a.now.Sub(j.StartedAt)); words != "" {
					groveDot(c, th)
					tsUI.on(ui.Text(c, words)).TextColor(th.text2)
				}
				c.After(time.Second)
			}
			groveDot(c, th)
			handle := a.daily.currentHandle(authorOfReply(run, j))
			stop := tsUI.on(ui.Text(c.Key("stop run"), "Stop")).Cursor(ui.CursorPointer).Focusable().
				Role(ui.RoleLink).Label("Stop @" + handle + "'s run")
			stop.TextColor(pick(stop.Hovered(), th.link, th.text2))
			if stop.Clicked() || stop.Shortcut(0, ui.KeyEnter) {
				a.queueThreadAction(c, func() { a.cancelAgent(run) })
			}
		})
	}
}

// stepWords is a step in plain activity words (DESIGN.md 0.17 §3), and
// the command for the code chip, if any.
func stepWords(step agentStep) (words, command string) {
	detail := step.Detail
	switch step.Kind {
	case "command":
		return "Running", step.Command
	case "readFile":
		return "Reading " + filepath.Base(detail), ""
	case "writeFile":
		if detail == "" {
			return "Changing files", ""
		}
		return "Changing " + filepath.Base(detail), ""
	case "webSearch":
		return "Looking up “" + detail + "”", ""
	case "webOpen":
		return "Reading " + pick(detail == "", "a web page", detail), ""
	case "searchNotes":
		return "Searching notes for “" + detail + "”", ""
	case "writePage":
		return "Adding to " + pick(detail == "", "a note", detail), ""
	case "makePage":
		return "Making page " + detail, ""
	case "makeTask":
		return "Adding a task to " + pick(detail == "", "a page", detail), ""
	case "readPage":
		return "Reading " + pick(detail == "", "notes", detail), ""
	case "reply":
		return "Writing a reply", ""
	}
	if step.Label != "" {
		return step.Label, step.Command
	}
	return "Thinking", ""
}

// stepLine draws one step: words in text2, the command on the code chip,
// " — failed" in canceledText. Output stays in the tooltip.
func (a *app) stepLine(c *ui.Context, key string, step agentStep, left float32) ui.Element {
	th := a.th
	words, command := stepWords(step)
	runs := []run{{span: ui.Span{Text: words, Color: th.text2}}}
	if command != "" {
		runs = append(runs, run{span: ui.Span{Text: " ", Color: th.text2}},
			run{span: ui.Span{Text: trimRunes(firstLine(command), 90), Font: fontMono, Color: th.text, Background: th.codeBg, Radius: 3, PaddingX: 3}, kind: tokCode})
	}
	if step.State == "failed" {
		runs = append(runs, run{span: ui.Span{Text: " — failed", Color: th.canceledText}})
	}
	tip := strings.TrimSpace(step.Command + "\n" + step.FailureTail)
	if step.Kind == "readFile" || step.Kind == "writeFile" {
		tip = step.Detail
	}
	var el ui.Element
	ui.Row(c.Key(key)).Padding(0, a.gut, 2, left).Children(func() {
		el = ui.RichText(c.Key("step"), spansOf(runs)...).Font(fontText).FontSize(tsUI.size).LineHeight(tsUI.lh()).
			MaxLines(1).Label(words + pick(command == "", "", " "+command))
		if tip != "" {
			el.Tooltip(tip)
		}
		a.codeRims(el, runs, tsUI.size, tsUI.lh())
	})
	return el
}

// agentBelowRow draws the agent-power lines under the row they follow.
func (a *app) agentBelowRow(c *ui.Context, r row) {
	s := a.daily
	if s == nil || r.projected || r.title {
		return
	}
	if run := a.poweredStatusRun(r); run != nil {
		a.agentLiveLines(c, r, run)
		return
	}
	if r.parent != nil {
		if run := s.poweredRunAt(r.parent.ID); run != nil && run.Job.State == agentWaiting && run.Job.Question != nil && run.Job.Question.NoteID == r.b.ID {
			a.agentQuestionLines(c, r, run)
		}
	}
	if run, depth := a.resultAnchor(r); run != nil {
		left := a.gut + float32(24*depth) + bulletW + bulletGap
		a.agentResultLine(c, run, left)
	}
}

// agentLiveLines: the first-run warning, the current step and the
// earlier-steps disclosure, under the status row while a run goes.
func (a *app) agentLiveLines(c *ui.Context, r row, run *dailyRecord) {
	s, th, j := a.daily, a.th, run.Job
	left := a.gut + float32(24*(r.depth+1)) + bulletW + bulletGap
	handle := s.currentHandle(authorOfReply(run, j))
	if s.fullAccessShown[authorOfReply(run, j).ProfileID] == j.ID && liveAgentState(j.State) {
		a.fullAccessLine(c, run, handle, left)
	}
	if j.State != "Running" {
		return
	}
	current := agentStep{Kind: "thinking", Label: "Thinking"}
	if len(j.Activity) > 0 {
		current = j.Activity[len(j.Activity)-1]
	}
	a.stepLine(c, "current step", current, left)
	a.announceStep(c, current)
	earlier := len(j.Activity) - 1
	if earlier < 1 {
		return
	}
	open := s.activityRun == j.ID
	ui.Row(c.Key("earlier steps")).Padding(0, a.gut, rowGap, left).Children(func() {
		label := pick(open, "Hide earlier steps", fmt.Sprintf("Show %d earlier %s", earlier, pick(earlier == 1, "step", "steps")))
		link, clicked := a.groveLink(c, "earlier steps toggle", label, th.link, 500)
		link.Role(ui.RoleButton).Expanded(open)
		if clicked {
			s.activityRun = pick(open, "", j.ID)
			c.Invalidate()
		}
	})
	if open {
		for i, step := range j.Activity[:earlier] {
			a.stepLine(c, "earlier "+strconv.Itoa(i), step, left)
		}
	}
}

// announceStep is a polite status holding the current step, refreshed at
// most once every 5 s so a fast run doesn't flood a screen reader.
func (a *app) announceStep(c *ui.Context, step agentStep) {
	s := a.daily
	words, command := stepWords(step)
	said := strings.TrimSpace(words + " " + command)
	if said != s.stepSaid && a.now.Sub(s.stepSaidAt) >= 5*time.Second {
		s.stepSaid, s.stepSaidAt = said, a.now
	} else if said != s.stepSaid {
		c.After(5*time.Second - a.now.Sub(s.stepSaidAt))
	}
	ui.Box(c.Key("step announcement")).Size(0, 0).Role(ui.RoleStatus).Label(s.stepSaid)
}

func (a *app) fullAccessLine(c *ui.Context, run *dailyRecord, handle string, left float32) {
	th := a.th
	ui.Row(c.Key("full access line")).Gap(6).AlignItems(ui.Baseline).Padding(0, a.gut, 2, left).Children(func() {
		tsCaption.on(ui.Text(c, "@"+handle+" can change any file on this Mac")).TextColor(th.text2)
		groveDot(c, th)
		if _, clicked := a.groveLink(c, "change access", "Change access", th.link, 500); clicked {
			profile := a.daily.builtInAgent()
			if run.Agent != nil {
				profile, _ = a.daily.agentProfileByID(run.Agent.ProfileID)
			}
			if profile.ID != "" {
				a.queueThreadAction(c, func() {
					a.navigate(place{agents: true, agentID: profile.ID})
					a.editAgentProfile(profile)
				})
			}
		}
	})
}

// agentQuestionLines: the choices as links under the question block and
// the answer row, an empty child with its placeholder.
func (a *app) agentQuestionLines(c *ui.Context, r row, run *dailyRecord) {
	s, th, j := a.daily, a.th, run.Job
	q := j.Question
	if s.questionDraftFor != q {
		s.questionDraftFor, s.questionDraft = q, make(map[string]*string)
	}
	text := a.gut + float32(24*r.depth) + bulletW + bulletGap
	child := a.gut + float32(24*(r.depth+1))
	answer := func(choice agentAnswer) {
		a.queueThreadAction(c, func() { a.answerAgent(run, q, choice) })
	}
	if len(q.Decisions) > 0 {
		ui.Row(c.Key("question choices")).Gap(6).AlignItems(ui.Baseline).Padding(0, a.gut, rowGap, text).Children(func() {
			for i, decision := range q.Decisions {
				label := map[string]string{"accept": "Yes, this once", "decline": "No", "cancel": "No, and stop the run"}[decision]
				if decision == "accept" && s.active != run.key() {
					label = "Resume and ask again"
				}
				if i > 0 {
					groveDot(c, th)
				}
				if _, clicked := a.groveLink(c, decision, label, th.link, 500); clicked {
					answer(agentAnswer{Decision: decision})
				}
			}
		})
		return
	}
	values := make(map[string]string, len(q.Prompts))
	for _, prompt := range q.Prompts {
		if v := s.questionDraft[prompt.ID]; v != nil && strings.TrimSpace(*v) != "" {
			values[prompt.ID] = strings.TrimSpace(*v)
		}
	}
	for i, prompt := range q.Prompts {
		value := s.questionDraft[prompt.ID]
		if value == nil {
			value = new(string)
			s.questionDraft[prompt.ID] = value
		}
		if len(q.Prompts) > 1 {
			ui.Row(c.Key(fmt.Sprintf("prompt %d", i))).Padding(0, a.gut, 2, text).Children(func() {
				tsCaption.w(500).on(ui.Text(c, strings.TrimSpace(prompt.Header+" "+prompt.Question))).TextColor(th.text2)
			})
		}
		typed := len(prompt.Options) == 0 || prompt.IsOther
		if len(prompt.Options) > 0 {
			ui.Row(c.Key(fmt.Sprintf("choices %d", i))).Gap(6).AlignItems(ui.Baseline).Wrap().Padding(0, a.gut, rowGap, text).Children(func() {
				for k, option := range prompt.Options[:min(4, len(prompt.Options))] {
					if k > 0 {
						groveDot(c, th)
					}
					link, clicked := a.groveLink(c, "choice "+strconv.Itoa(k), option.Label, th.link, pick(*value == option.Label, 600, 500))
					if option.Description != "" {
						link.Tooltip(option.Description)
					}
					if clicked {
						*value = option.Label
						values[prompt.ID] = option.Label
						if len(values) == len(q.Prompts) {
							answer(agentAnswer{Values: values})
						}
						c.Invalidate()
					}
				}
				if typed {
					groveDot(c, th)
					other := tsCaption.on(ui.Text(c.Key("something else"), "Something else, type below")).TextColor(th.text2).
						Cursor(ui.CursorPointer).Focusable().Role(ui.RoleLink)
					if other.Clicked() || other.Shortcut(0, ui.KeyEnter) {
						s.focusQuestion = j.Child
						c.Invalidate()
					}
				}
			})
		}
		if !typed {
			continue
		}
		ui.Row(c.Key(fmt.Sprintf("answer row %d", i))).AlignItems(ui.Center).Padding(0, a.gut, rowGap, child).Children(func() {
			ui.Box(c).Size(bulletW, tsBody.lh()).Shrink(0).Draw(func(p *ui.Painter, rc ui.Rect) {
				cx, cy := rc.X+bulletW/2, rc.Y+rc.H/2
				p.Fill(ui.Rect{X: cx - 3, Y: cy - 3, W: 6, H: 6}, th.text3, 3)
			})
			ui.Box(c).Width(bulletGap).Shrink(0)
			input := tsBody.on(ui.TextInputBase(c.Key("agent answer"), value)).Label("Answer @" + s.currentHandle(authorOfReply(run, j))).
				Placeholder("Type your answer and press Enter").PlaceholderColor(th.text3).TextColor(th.text).Grow(1).MinWidth(0)
			if i == 0 {
				input.Bind(&s.questionRef)
				if s.focusQuestion == j.Child {
					s.focusQuestion = ""
					s.questionRef.Focus()
					c.Invalidate()
				}
			}
			if input.Shortcut(0, ui.KeyEnter) {
				if v := strings.TrimSpace(*value); v != "" && runeLen(v) <= 4000 {
					values[prompt.ID] = v
				}
				if len(values) == len(q.Prompts) {
					answer(agentAnswer{Values: values})
				}
			}
			if input.Shortcut(0, ui.KeyEscape) {
				*value = ""
				c.Invalidate()
			}
		})
	}
}

// resultAnchor is the finished powered run whose result line follows row
// r: under the request's last child, or under the request when folded.
func (a *app) resultAnchor(r row) (*dailyRecord, int) {
	s := a.daily
	if run := s.poweredRunAt(r.b.ID); run != nil && (r.b.Collapsed || len(r.b.Children) == 0) {
		if finishedWithChanges(run.Job) {
			return run, r.depth
		}
		return nil, 0
	}
	if r.parent == nil || len(r.parent.Children) == 0 || r.parent.Children[len(r.parent.Children)-1] != r.b {
		return nil, 0
	}
	if run := s.poweredRunAt(r.parent.ID); run != nil && finishedWithChanges(run.Job) && (len(r.b.Children) == 0 || r.b.Collapsed) {
		return run, r.depth
	}
	return nil, 0
}

func finishedWithChanges(j *dailyJob) bool {
	return !liveAgentState(j.State) && j.State != "Queued" &&
		len(j.Commands)+len(j.ExternalNotes)+len(j.NoteWrites)+j.WebLookups > 0
}

type pageChanges struct {
	page          string
	block         string
	added, edited int
	tasks         int
}

// runPages groups a run's note writes by page, in first-written order.
func runPages(j *dailyJob) (pages []pageChanges, made []string, tasks int) {
	at := map[string]int{}
	for _, w := range j.NoteWrites {
		switch w.Kind {
		case "page":
			made = append(made, w.Page)
			continue
		case "task":
			tasks++
		}
		i, ok := at[w.Page]
		if !ok {
			i = len(pages)
			at[w.Page] = i
			pages = append(pages, pageChanges{page: w.Page, block: w.BlockID})
		}
		switch w.Kind {
		case "task":
			pages[i].tasks++
		case "edited":
			pages[i].edited++
		default:
			pages[i].added++
		}
	}
	return pages, made, tasks
}

func countWords(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return strconv.Itoa(n) + " " + many
}

// agentResultLine is the one caption line under a finished powered run,
// and the "What this run changed" frame when it is open.
func (a *app) agentResultLine(c *ui.Context, run *dailyRecord, left float32) {
	s, th, j := a.daily, a.th, run.Job
	pages, made, tasks := runPages(j)
	open := s.auditRun == j.ID
	ui.Row(c.Key("agent result line")).Gap(6).AlignItems(ui.Baseline).Wrap().Padding(0, a.gut, rowGap, left).Children(func() {
		first := true
		sep := func() {
			if !first {
				groveDot(c, th)
			}
			first = false
		}
		words := func(text string) {
			sep()
			tsCaption.on(ui.Text(c, text)).TextColor(th.text2)
		}
		if n := len(j.Commands); n > 0 {
			where := "on this Mac"
			if j.Access.level() != agentThisMac {
				where = "in " + j.Access.display()
				if j.Agent != nil && j.Agent.Project != "" {
					where = "in " + filepath.Base(j.Agent.Project)
				}
			}
			words(pick(n == 1, "Ran a command", "Ran "+strconv.Itoa(n)+" commands") + " " + where)
		}
		if j.WebLookups > 0 {
			words("Looked up " + countWords(j.WebLookups, "1 page", "pages") + " on the web")
		}
		if j.WritesUndone {
			a.undoneWords(c, j, sep)
			return
		}
		if len(pages)+len(made) > 3 {
			blocks := 0
			for _, p := range pages {
				blocks += p.added + p.edited
			}
			words("Changed " + strconv.Itoa(len(pages)+len(made)) + " pages")
			words(countWords(blocks, "1 block", "blocks"))
		} else {
			for i, p := range pages {
				if p.added > 0 {
					sep()
					tsCaption.on(ui.Text(c, "Added "+countWords(p.added, "1 block", "blocks")+" on")).TextColor(th.text2)
					if _, clicked := a.groveLink(c.Key(i), "page", p.page, th.link, 500); clicked {
						block := p.block
						a.queueDaily(c, func() { a.focusDaily(block) })
					}
				}
				if p.edited > 0 {
					label := "Edited " + strconv.Itoa(p.edited)
					if p.added == 0 || i > 0 {
						label += " on " + p.page
					}
					words(label)
				}
			}
			for _, page := range made {
				sep()
				tsCaption.on(ui.Text(c, "Made page")).TextColor(th.text2)
				if _, clicked := a.groveLink(c.Key(page), "made page", page, th.link, 500); clicked {
					name := page
					a.queueDaily(c, func() {
						if p := a.g.find(name); p != nil {
							a.goTo = &place{p: p}
						}
					})
				}
			}
		}
		if tasks > 0 {
			words(pick(tasks == 1, "Added a task", "Added "+strconv.Itoa(tasks)+" tasks"))
		}
		if len(j.ExternalNotes) > 0 {
			words("Changed " + countWords(len(j.ExternalNotes), "1 page", "pages") + " outside Grove")
		}
		if len(pages)+len(made) > 3 || len(j.Commands) > 0 || len(j.ExternalNotes) > 0 {
			sep()
			link, clicked := a.groveLink(c, "show run changes", pick(open, "Hide", "Show"), th.link, 500)
			link.Role(ui.RoleButton).Expanded(open).Label(pick(open, "Hide what this run changed", "Show what this run changed"))
			if clicked {
				s.auditRun = pick(open, "", j.ID)
				c.Invalidate()
			}
		}
		if len(j.NoteWrites) == 0 || s.active != "" || a.groveBusy() {
			return
		}
		sep()
		a.undoLink(c, j)
	})
	if open {
		a.groveFrame(c, left, "What this run changed", func() { a.runChangesFrame(c, j, pages, made) })
	}
}

func (a *app) undoLink(c *ui.Context, j *dailyJob) {
	s, th := a.daily, a.th
	label := pick(len(j.Commands) > 0, "Undo note changes", "Undo")
	confirm := s.undoRun == j.ID && time.Now().Before(s.undoRunUntil)
	if confirm {
		label = "Click again to undo " + countWords(len(j.NoteWrites), "1 change", "changes")
	}
	link, clicked := a.groveLink(c, "undo run writes", label, th.link, 500)
	if len(j.Commands) > 0 {
		link.Tooltip("Files and commands on this Mac are not undone.")
	}
	if !clicked {
		return
	}
	if confirm {
		s.undoRun = ""
		a.queueThreadAction(c, func() { a.undoAgentWrites(j, false) })
		return
	}
	s.undoRun, s.undoRunUntil = j.ID, time.Now().Add(4*time.Second)
	c.After(4 * time.Second)
	c.Invalidate()
}

// undoneWords: "Undone · 4 changes removed · Redo", or the partial form.
func (a *app) undoneWords(c *ui.Context, j *dailyJob, sep func()) {
	s, th := a.daily, a.th
	sep()
	if n := len(j.SkippedWrites); n > 0 {
		tsCaption.on(ui.Text(c, "Undone, except "+countWords(n, "1 block", "blocks")+" you changed since")).TextColor(th.text2)
		groveDot(c, th)
		open := s.auditRun == j.ID
		if _, clicked := a.groveLink(c, "show kept", pick(open, "Hide", "Show"), th.link, 500); clicked {
			s.auditRun = pick(open, "", j.ID)
			c.Invalidate()
		}
	} else {
		tsCaption.on(ui.Text(c, "Undone")).TextColor(th.text2)
		groveDot(c, th)
		tsCaption.on(ui.Text(c, countWords(len(j.UndoneWrites), "1 change", "changes")+" removed")).TextColor(th.text2)
	}
	if s.active != "" || a.groveBusy() {
		return
	}
	groveDot(c, th)
	if _, clicked := a.groveLink(c, "redo run writes", "Redo", th.link, 500); clicked {
		a.queueThreadAction(c, func() { a.undoAgentWrites(j, true) })
	}
}

// runChangesFrame lists each page with its counts, then the commands on
// the code chip, then anything changed outside Grove.
func (a *app) runChangesFrame(c *ui.Context, j *dailyJob, pages []pageChanges, made []string) {
	th := a.th
	row := func(key string, body func()) {
		ui.Row(c.Key(key)).Gap(8).AlignItems(ui.Baseline).Children(body)
	}
	for i, p := range pages {
		row("page "+strconv.Itoa(i), func() {
			link := tsUI.on(ui.Text(c, p.page)).TextColor(th.link).Cursor(ui.CursorPointer).Focusable().Role(ui.RoleLink)
			if link.Clicked() || link.Shortcut(0, ui.KeyEnter) {
				block := p.block
				a.queueDaily(c, func() { a.focusDaily(block) })
			}
			var counts []string
			if p.added > 0 {
				counts = append(counts, "Added "+strconv.Itoa(p.added))
			}
			if p.edited > 0 {
				counts = append(counts, "Edited "+strconv.Itoa(p.edited))
			}
			if p.tasks > 0 {
				counts = append(counts, countWords(p.tasks, "1 task", "tasks"))
			}
			tsCaption.on(ui.Text(c, strings.Join(counts, " · "))).TextColor(th.text2)
		})
	}
	for _, page := range made {
		row("made "+page, func() {
			tsUI.on(ui.Text(c, page)).TextColor(th.link)
			tsCaption.on(ui.Text(c, "New page")).TextColor(th.text2)
		})
	}
	for _, id := range j.SkippedWrites {
		if p, b := a.g.block(id); b != nil {
			row("kept "+id, func() {
				link := tsUI.on(ui.Text(c, trimRunes(firstLine(b.Content), 60))).TextColor(th.link).Cursor(ui.CursorPointer).Focusable().Role(ui.RoleLink)
				if link.Clicked() || link.Shortcut(0, ui.KeyEnter) {
					a.queueDaily(c, func() { a.focusDaily(id) })
				}
				tsCaption.on(ui.Text(c, "Kept, you changed it on "+p.name)).TextColor(th.text2)
			})
		}
	}
	if len(j.Commands) > 0 {
		tsCaption.w(500).on(ui.Text(c, "Commands")).TextColor(th.text2).Padding(4, 0, 0, 0)
		for i, cmd := range j.Commands {
			runs := []run{{span: ui.Span{Text: trimRunes(firstLine(cmd.Command), 90), Font: fontMono, Color: th.text, Background: th.codeBg, Radius: 3, PaddingX: 3}, kind: tokCode}}
			switch cmd.State {
			case "failed", "declined", "canceled", "interrupted":
				runs = append(runs, run{span: ui.Span{Text: " — " + map[string]string{"failed": "failed", "declined": "declined", "canceled": "stopped", "interrupted": "stopped"}[cmd.State], Color: th.canceledText}})
			}
			el := ui.RichText(c.Key("command "+strconv.Itoa(i)), spansOf(runs)...).Font(fontText).FontSize(tsUI.size).LineHeight(tsUI.lh()).
				MaxLines(1).Selectable().Tooltip(strings.TrimSpace(cmd.Command + "\n" + cmd.FailureTail))
			a.codeRims(el, runs, tsUI.size, tsUI.lh())
		}
	}
	for _, name := range j.ExternalNotes {
		tsCaption.on(ui.Text(c, "Changed "+name+" outside Grove (not undoable)")).TextColor(th.text2)
	}
}

// agentAuthorHint is the hover caption at a written block's right end.
func (a *app) agentAuthorHint(c *ui.Context, byline string) {
	tsCaption.on(ui.Text(c.Key("author hint"), byline)).TextColor(a.th.text3).SingleLine().Shrink(0)
}

// agentAuthorHandle and authorProfile read who wrote a block from its
// saved authorship, for the Board card's "from Page · by @handle".
func agentAuthorHandle(b *core.Block) string {
	fields := strings.Fields(property(b, agentAuthorProperty))
	if len(fields) < 5 || !agentHandle.MatchString(fields[1]) {
		return ""
	}
	return fields[1]
}

func authorProfile(b *core.Block) string {
	if fields := strings.Fields(property(b, agentAuthorProperty)); len(fields) > 0 {
		return fields[0]
	}
	return ""
}

// paneQuestion is the task pane's action slot for a waiting run: the
// question as text, its choices as links and "Answer in the note". The
// pane has no composer (0.15); typed answers go in the note.
func (a *app) paneQuestion(c *ui.Context, j *dailyJob) {
	th, s := a.th, a.daily
	var run *dailyRecord
	for _, id := range s.statusIDs() {
		if r := s.Records[id]; r != nil && r.Job == j {
			run = r
		}
	}
	q := j.Question
	ui.Column(c.Key("pane question")).Gap(6).AlignItems(ui.Start).Children(func() {
		tsUI.on(ui.Text(c, questionPreview(j))).TextColor(th.text).MaxLines(4)
		ui.Row(c.Key("pane choices")).Gap(6).AlignItems(ui.Baseline).Wrap().Children(func() {
			n := 0
			link := func(key, label string, choice agentAnswer) {
				if n > 0 {
					groveDot(c, th)
				}
				n++
				if _, clicked := a.groveLink(c, key, label, th.link, 500); clicked && run != nil {
					a.queueThreadAction(c, func() { a.answerAgent(run, q, choice) })
				}
			}
			if len(q.Decisions) > 0 {
				for _, d := range q.Decisions {
					link(d, map[string]string{"accept": "Yes, this once", "decline": "No", "cancel": "No, and stop the run"}[d], agentAnswer{Decision: d})
				}
			} else if len(q.Prompts) == 1 {
				for k, o := range q.Prompts[0].Options[:min(4, len(q.Prompts[0].Options))] {
					link("choice "+strconv.Itoa(k), o.Label, agentAnswer{Values: map[string]string{q.Prompts[0].ID: o.Label}})
				}
			}
			if n > 0 {
				groveDot(c, th)
			}
			if _, clicked := a.groveLink(c, "answer in note", "Answer in the note", th.link, 500); clicked {
				a.focusAgentQuestion(j)
				c.Invalidate()
			}
		})
	})
}
