package main

import (
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

// The Grove's-code surfaces drawn under a request or its reply in the
// outline (DESIGN-self-build): the result line, the publish confirm, its
// progress, failure and finished lines, and Show what changed. All of them
// are drawn from run state and none is written into the note. The confirm
// and the change panel use the catch-up's quiet frame: a 1px divider border,
// radius 8, no fill, no scrim.

// groveStatusWords is the state a Grove's-code status row shows, in plain
// words. The saved row keeps the mechanism's state; only the drawing changes.
func groveStatusWords(state, err string) (words, reason string, failed bool) {
	switch state {
	case "Running":
		return "Working in Grove’s code", "", false
	case grovePreparing:
		if strings.Contains(err, "GitHub") {
			return "Getting Grove’s code from GitHub…", "", false
		}
		return "Working in Grove’s code", "", false
	case groveChecking:
		return "Checking the change…", "", false
	case groveReleaseReady:
		return "Waiting for you to publish", "", false
	case grovePublishing:
		if err != "" {
			return err, "", false
		}
		return "Publishing…", "", false
	case "Failed":
		return "Run failed", err, true
	case "Queued":
		return "Queued", "", false
	}
	return state, err, false
}

// groveAnchor is the job whose Grove's-code lines sit under row r: the
// reply when it is showing, else the status row, else the request itself.
func (a *app) groveAnchor(r row) *dailyJob {
	s := a.daily
	if s == nil || r.projected || r.title {
		return nil
	}
	if j := s.groveJobAt(r.b.ID); j != nil && j.Grove != nil {
		if !r.b.Collapsed && a.groveLastChild(r.b, j) != nil {
			return nil
		}
		return j
	}
	if r.parent != nil {
		if j := s.groveJobAt(r.parent.ID); j != nil && j.Grove != nil && a.groveLastChild(r.parent, j) == r.b {
			return j
		}
	}
	return nil
}

// groveLastChild is the reply under the request, or else its showing
// status row: the row the Grove's-code lines follow.
func (a *app) groveLastChild(request *core.Block, j *dailyJob) *core.Block {
	var status *core.Block
	for _, child := range request.Children {
		switch child.ID {
		case importedID("reply:" + j.ID):
			return child
		case importedID("status:" + j.ID):
			if !a.quietStatus(child) {
				status = child
			}
		}
	}
	return status
}

// groveStatusShowing reports whether the request's status row is drawn
// under it (not folded away as quiet).
func (a *app) groveStatusShowing(request *core.Block, j *dailyJob) bool {
	for _, child := range request.Children {
		if child.ID == importedID("status:"+j.ID) {
			return !a.quietStatus(child)
		}
	}
	return false
}

// groveBelowRow draws the Grove's-code lines under the anchor row.
func (a *app) groveBelowRow(c *ui.Context, r row) {
	j := a.groveAnchor(r)
	if j == nil {
		return
	}
	left := a.gut + float32(24*r.depth) + bulletW + bulletGap
	switch {
	case a.groveRelease != nil && a.groveRelease.job == j:
		a.groveFrame(c, left, "Publish Grove "+a.groveRelease.version, func() { a.groveConfirm(c, a.groveRelease) })
	case a.groveReleaseJob == j && a.groveOperation != nil:
		if a.groveReleaseVer == "" { // looking for what to publish, before the confirm
			ui.Row(c.Key("grove release line")).Padding(0, a.gut, rowGap, left).Children(func() {
				tsCaption.on(ui.Text(c, "Checking the changes…")).TextColor(a.th.text2)
			})
			break
		}
		a.groveFrame(c, left, "Publishing Grove "+a.groveReleaseVer, func() { a.groveProgress(c, j) })
	case j.Grove.ReleaseFailure != nil:
		a.groveFrame(c, left, "Not published", func() { a.groveFailure(c, j) })
	}
	if a.groveDiff != nil && a.groveDiffJob == j {
		a.groveFrame(c, left, "What changed", func() { a.groveChangePanel(c, a.groveDiff) })
	}
	a.groveResultLine(c, j, left)
}

// groveFrame is the quiet frame: its text lines up with the row's text.
func (a *app) groveFrame(c *ui.Context, left float32, label string, body func()) {
	ui.Column(c.Key("grove frame "+label)).Padding(2, a.gut-12, 12, left-12).Children(func() {
		ui.Column(c.Key("frame")).Padding(10, 12).Gap(6).Radius(8).Border(1, a.th.divider).
			Role(ui.RoleGroup).Label(label).Children(body)
	})
}

// groveLink is an action in link text on a caption line.
func (a *app) groveLink(c *ui.Context, key, label string, ink ui.Color, weight int) (ui.Element, bool) {
	link := tsCaption.w(weight).on(ui.Text(c.Key(key), label)).TextColor(ink).
		Cursor(ui.CursorPointer).Focusable().Role(ui.RoleLink).Label(label)
	return link, link.Clicked() || link.Shortcut(0, ui.KeyEnter)
}

func groveDot(c *ui.Context, th *theme) {
	tsCaption.on(ui.Text(c, "·")).TextColor(th.text3)
}

// groveConfirm is the publish confirm's body: warning, change note, the
// changes that go out, and the actions as links.
func (a *app) groveConfirm(c *ui.Context, prompt *groveReleasePrompt) {
	th := a.th
	if prompt.confirmed {
		a.startGroveRelease(prompt)
		c.Invalidate()
		return
	}
	cancel := func() {
		a.closeGroveRelease()
		c.Invalidate()
	}
	tsBody.w(600).on(ui.Text(c, "Publish Grove "+prompt.version)).TextColor(th.text)
	tsUI.on(ui.Text(c, "Goes to GitHub as a public release. This can’t be undone.")).TextColor(th.text2)
	tsCaption.on(ui.Text(c, "Change note")).TextColor(th.text2)
	if prompt.plan.Commit != "" { // the prepared version already holds its note
		tsUI.on(ui.Text(c, prompt.line)).TextColor(th.text)
	} else {
		field := tsUI.on(ui.TextInputBase(c.Key("grove change note"), &prompt.line)).Label("Change note").
			TextColor(th.text).Height(28).PaddingX(8).Radius(6).Border(1, th.border).AutoFocus()
		if field.Submitted() { // Enter never publishes: it moves to Publish
			a.groveFocusPublish = true
			c.Invalidate()
		}
		if field.Shortcut(0, ui.KeyEscape) {
			cancel()
			return
		}
	}
	n := len(prompt.plan.Changes)
	tsCaption.on(ui.Text(c, pick(n == 1, "1 change goes out", strconv.Itoa(n)+" changes go out"))).TextColor(th.text2)
	ui.Scroll(c.Key("outgoing Grove changes")).MaxHeight(200).Children(func() {
		ui.Column(c).Gap(2).Children(func() {
			for _, change := range prompt.plan.Changes {
				date := change.Date
				if parsed, err := time.Parse(time.RFC3339, date); err == nil {
					date = parsed.Local().Format("Jan 2")
				}
				ui.Row(c.Key(change.ID)).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(bulletW, 18).Shrink(0).Draw(func(p *ui.Painter, rc ui.Rect) {
						cx, cy := rc.X+bulletW/2, rc.Y+9
						p.Fill(ui.Rect{X: cx - 2.5, Y: cy - 2.5, W: 5, H: 5}, th.text3, 2.5)
					})
					if change.Block == "" {
						tsUI.on(ui.Text(c, "Change made outside Grove · "+change.Subject)).TextColor(th.text2).Shrink(1)
					} else {
						row := tsUI.on(ui.Text(c, change.Subject)).TextColor(th.link).Cursor(ui.CursorPointer).
							Focusable().Role(ui.RoleLink).Shrink(1)
						if row.Clicked() || row.Shortcut(0, ui.KeyEnter) {
							block := change.Block
							a.queueDaily(c, func() { a.focusDaily(block) })
						}
					}
					tsCaption.on(ui.Text(c, date)).TextColor(th.text2).Shrink(0)
				})
			}
		})
	})
	ui.Row(c.Key("grove confirm actions")).Gap(8).AlignItems(ui.Baseline).Padding(4, 0, 0, 0).Children(func() {
		note := strings.TrimSpace(prompt.line)
		if note != "" && runeLen(note) <= 240 {
			publish, clicked := a.groveLink(c, "confirm grove release", "Publish "+prompt.version, th.link, 600)
			publish.Label("Publish Grove " + prompt.version + " to GitHub, can’t be undone")
			if a.groveFocusPublish {
				a.groveFocusPublish = false
				publish.Focus()
			}
			if clicked {
				prompt.confirmed = true
				c.Invalidate()
			}
			groveDot(c, th)
		}
		if prompt.plan.Commit == "" && prompt.plan.MinorVersion != "" {
			other := pick(prompt.version == prompt.plan.PatchVersion, prompt.plan.MinorVersion, prompt.plan.PatchVersion)
			if _, clicked := a.groveLink(c, "grove release version", "Use "+other+" instead", th.link, 500); clicked {
				prompt.version = other
				c.Invalidate()
			}
			groveDot(c, th)
		}
		if link, clicked := a.groveLink(c, "cancel grove release", "Cancel", th.text2, 500); clicked || link.Shortcut(0, ui.KeyEscape) {
			cancel()
		}
	})
}

// groveProgress is the publishing frame: the stage, and how far along it is.
// The status row above already says "Publishing Grove V".
func (a *app) groveProgress(c *ui.Context, j *dailyJob) {
	stage := j.Grove.ReleaseStage
	if stage == "" {
		stage = groveReleaseChecking
	}
	steps := []groveReleaseStage{groveReleaseChecking, groveReleaseBuilding, groveReleaseUploading, groveReleaseMaking}
	step := 1
	for i, s := range steps {
		if s == stage {
			step = i + 1
		}
	}
	tsBody.w(500).on(ui.Text(c, stage.line(a.groveReleaseVer))).TextColor(a.th.text).Role(ui.RoleStatus)
	tsUI.on(ui.Text(c, "Step "+strconv.Itoa(step)+" of "+strconv.Itoa(len(steps))+" · you can keep working")).TextColor(a.th.text2)
}

// groveFailure is the frame after a publish stopped: "Not published", the
// reason, and the one action the mechanism can take again.
func (a *app) groveFailure(c *ui.Context, j *dailyJob) {
	th := a.th
	f := j.Grove.ReleaseFailure
	if f.Message == "Nothing new to publish." {
		tsUI.on(ui.Text(c, "Nothing new to publish. Grove has every saved change.")).TextColor(th.text)
		return
	}
	tsBody.w(600).on(ui.Text(c, "Not published")).TextColor(th.canceledText)
	reason := f.Message
	if f.Kind != groveReleaseLeft && f.Kind != grovePushUnknown {
		reason += " Nothing was sent."
	}
	tsUI.on(ui.Text(c, reason)).TextColor(th.text)
	if command := groveFixCommand(f.Kind); command != "" { // the one step only he can take
		a.groveStep(c, command)
	}
	tryAgain := func(label string) {
		if _, clicked := a.groveLink(c, "grove release again", label, th.link, 500); clicked {
			a.queueThreadAction(c, func() { a.requestGroveRelease(j) })
		}
	}
	ui.Row(c.Key("grove failure actions")).Gap(8).AlignItems(ui.Baseline).Children(func() {
		switch f.Kind {
		case groveReleaseLeft:
			tryAgain("Make the release")
		case groveNotSignedIn, groveGoMissing, groveGHMissing,
			groveNoPermission, groveOffline, grovePushUnknown, groveLocalFailure, groveRemoteAhead, "":
			tryAgain("Try again")
		}
	})
}

// groveFixCommand is the Terminal line that fixes a failure on this Mac,
// or "" when there is no one-line fix.
func groveFixCommand(kind groveFailureKind) string {
	switch kind {
	case groveNotSignedIn:
		return "gh auth login"
	case groveGHMissing:
		return "brew install gh"
	case groveGoMissing:
		return "brew install go"
	}
	return ""
}

// groveStep is a visible instruction with the command on the inline code
// chip, so the step can be read and copied, not hidden in a tooltip.
func (a *app) groveStep(c *ui.Context, command string) {
	th := a.th
	runs := []run{
		{span: ui.Span{Text: "Open Terminal and run: ", Color: th.text}},
		{span: ui.Span{Text: command, Font: fontMono, Color: th.text, Background: th.codeBg, Radius: 3, PaddingX: 3}, kind: tokCode},
	}
	el := ui.RichText(c.Key("grove step"), spansOf(runs)...).Font(fontText).FontSize(tsUI.size).LineHeight(tsUI.lh()).
		Selectable().Label("Open Terminal and run: " + command)
	a.codeRims(el, runs, tsUI.size, tsUI.lh())
}

// groveFrameShowing reports whether a publish frame under j carries the
// detail, so its status row keeps only the state.
func (a *app) groveFrameShowing(j *dailyJob) bool {
	if j == nil || j.Grove == nil {
		return false
	}
	return a.groveRelease != nil && a.groveRelease.job == j ||
		a.groveReleaseJob == j && a.groveOperation != nil && a.groveReleaseVer != "" ||
		j.Grove.ReleaseFailure != nil
}

// groveFileWords turns one "M\tpath" line into plain words.
func groveFileWords(line string) string {
	kind, rest, ok := strings.Cut(line, "\t")
	if !ok {
		return line
	}
	switch {
	case strings.HasPrefix(kind, "A"):
		return "Added " + rest
	case strings.HasPrefix(kind, "D"):
		return "Removed " + rest
	case strings.HasPrefix(kind, "R"), strings.HasPrefix(kind, "C"):
		from, to, _ := strings.Cut(rest, "\t")
		return "Renamed " + from + " to " + to
	}
	return "Changed " + rest
}

// groveChangePanel leads with the files in plain words; the code changes
// sit behind a disclosure.
func (a *app) groveChangePanel(c *ui.Context, d *groveChangeDetails) {
	th := a.th
	ui.Row(c).Gap(8).AlignItems(ui.Baseline).Children(func() {
		tsBody.w(600).on(ui.Text(c, "What changed")).TextColor(th.text).Grow(1)
		if link, clicked := a.groveLink(c, "close grove change", "Close", th.text2, 500); clicked || link.Shortcut(0, ui.KeyEscape) {
			a.groveDiff, a.groveDiffJob, a.groveDiffOpen = nil, nil, false
			c.Invalidate()
		}
	})
	for _, file := range d.Files {
		if strings.TrimSpace(file) != "" {
			tsUI.on(ui.Text(c, groveFileWords(file))).TextColor(th.text)
		}
	}
	if d.Diff == "" {
		return
	}
	toggle := tsCaption.w(500).on(ui.Text(c.Key("grove diff toggle"), pick(a.groveDiffOpen, "Hide the code changes", "Show the code changes"))).
		TextColor(th.link).Cursor(ui.CursorPointer).Focusable().Role(ui.RoleDisclosure).Expanded(a.groveDiffOpen)
	if toggle.Clicked() || toggle.Shortcut(0, ui.KeyEnter) {
		a.groveDiffOpen = !a.groveDiffOpen
		c.Invalidate()
	}
	if !a.groveDiffOpen {
		return
	}
	ui.Scroll(c.Key("grove diff contents")).MaxHeight(360).Children(func() {
		a.codePanel(c, func() {
			for line := range strings.SplitSeq(d.Diff, "\n") {
				ink := th.text
				switch {
				case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
					ink = th.tag
				case strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---"):
					ink = th.canceledText
				case strings.HasPrefix(line, "@@"), strings.HasPrefix(line, "diff "), strings.HasPrefix(line, "index "):
					ink = th.text2
				}
				ui.RichText(c, ui.Span{Text: line + " ", Font: fontMono, Size: tsUI.size, Color: ink}).LineHeight(tsUI.lh())
			}
		})
	})
	if d.Truncated {
		tsCaption.on(ui.Text(c, "Only the first part is shown.")).TextColor(th.text2)
	}
}

// groveResultLine is the one caption line under a finished run.
func (a *app) groveResultLine(c *ui.Context, j *dailyJob, left float32) {
	run := j.Grove
	th := a.th
	var draw func()
	switch {
	case run.Revert != "":
		draw = func() { tsCaption.on(ui.Text(c, "Removed from Grove’s code")).TextColor(th.text2) }
	case run.Discarded:
		draw = func() {
			tsCaption.on(ui.Text(c, "Discarded · nothing was saved in Grove’s code")).TextColor(th.text2)
		}
	case unfinishedGrove(j) && j.State == "Failed":
		draw = func() {
			tsCaption.on(ui.Text(c, "Not saved in Grove’s code")).TextColor(th.text2)
			groveDot(c, th)
			if _, clicked := a.groveLink(c, "grove try again", "Try again", th.link, 500); clicked {
				a.queueThreadAction(c, func() { a.retryGroveJob(j) })
			}
		}
	case run.Commit != "" && j.State == "Ready":
		draw = func() {
			tsCaption.on(ui.Text(c, "Saved in Grove’s code")).TextColor(th.text2).
				Tooltip("Saved as " + run.Commit[:min(7, len(run.Commit))])
			groveDot(c, th)
			if run.ReleaseURL != "" && run.ReleaseVersion != "" {
				tsCaption.on(ui.Text(c, "Published in")).TextColor(th.text2)
				link, clicked := a.groveLink(c, "grove release result", "Grove "+run.ReleaseVersion, th.link, 500)
				link.Tooltip(run.ReleaseURL)
				if clicked && a.openDailyURL != nil {
					a.openDailyURL(run.ReleaseURL)
				}
			} else {
				tsCaption.on(ui.Text(c, "not published")).TextColor(th.text2)
			}
		}
	case run.Publish && run.ReleaseURL != "" && run.ReleaseVersion != "":
		draw = func() {
			tsCaption.on(ui.Text(c, "Published Grove "+run.ReleaseVersion)).TextColor(th.text2)
			groveDot(c, th)
			if _, clicked := a.groveLink(c, "grove release result", "Open release", th.link, 500); clicked && a.openDailyURL != nil {
				a.openDailyURL(run.ReleaseURL)
			}
		}
	}
	if draw == nil {
		return
	}
	ui.Row(c.Key("grove result line")).Gap(6).AlignItems(ui.Baseline).Padding(0, a.gut, rowGap, left).Children(draw)
}

// groveCodeSummary is the Settings caption: what is saved but not yet
// published from the folder, and the last published version.
func (a *app) groveCodeSummary(folder string) string {
	if a.daily == nil || folder == "" {
		return ""
	}
	waiting, last := 0, ""
	for j := range a.daily.groveJobs() {
		if j.Agent == nil || j.Agent.Project != folder {
			continue
		}
		if j.Grove.ReleaseVersion != "" {
			last = j.Grove.ReleaseVersion
		}
		if j.Grove.Commit != "" && j.Grove.Revert == "" && !j.Grove.Discarded && j.Grove.ReleaseURL == "" && j.State == "Ready" {
			waiting++
		}
	}
	if waiting == 0 {
		return "Everything is published"
	}
	line := pick(waiting == 1, "1 change not published yet", strconv.Itoa(waiting)+" changes not published yet")
	if last != "" {
		line += " · last published Grove " + last
	}
	return line
}
