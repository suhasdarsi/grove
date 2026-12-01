package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *app) flagExternalAgentNote(name string) {
	s := a.daily
	if s == nil || s.runSession == nil || name == "" {
		return
	}
	j := s.Records[s.active].Job
	if j.Access == nil || j.Access.level() == agentNotesOnly || slices.Contains(j.ExternalNotes, name) {
		return
	}
	j.ExternalNotes = append(j.ExternalNotes, name)
	if err := s.persist(); err != nil {
		a.notice = err.Error()
	}
	a.version++
}

func (a *app) agentRunAudit(c *ui.Context, j *dailyJob) {
	s := a.daily
	if len(j.Commands)+len(j.ExternalNotes)+len(j.NoteWrites)+j.WebLookups == 0 {
		return
	}
	ui.Column(c.Key("run changes")).Gap(4).AlignItems(ui.Start).Children(func() {
		parts := make([]string, 0, 4)
		if len(j.Commands) != 0 {
			where := j.Access.display()
			if j.Agent != nil && j.Agent.Project != "" && j.Access.level() != agentThisMac {
				where = filepath.Base(j.Agent.Project)
			}
			parts = append(parts, plural(len(j.Commands), "command")+" · "+where)
		}
		if j.WebLookups != 0 {
			parts = append(parts, "Looked up "+plural(j.WebLookups, "page")+" on the web")
		}
		if len(j.NoteWrites) > 0 {
			parts = append(parts, plural(len(j.NoteWrites), "note change"))
		}
		tsCaption.on(ui.Text(c, strings.Join(parts, " · "))).TextColor(a.th.text2).SingleLine()
		if s.auditRun == j.ID {
			for i, write := range j.NoteWrites {
				label := map[string]string{"added": "Added a block", "edited": "Edited a block", "page": "Made a page", "task": "Added a task"}[write.Kind]
				if a.threadSecondary(c.Key(i), label+" · "+write.Page).Clicked() {
					a.focusDaily(write.BlockID)
					c.Invalidate()
				}
			}
			for i, cmd := range j.Commands {
				label := cmd.Command
				switch cmd.State {
				case "failed", "declined", "canceled", "interrupted":
					label += " — " + cmd.State
				}
				tsCaption.on(ui.Text(c.Key(i), label)).TextColor(a.th.text2).SingleLine().
					Tooltip(strings.TrimSpace(cmd.Command + "\n" + cmd.FailureTail))
			}
			for _, name := range j.ExternalNotes {
				tsCaption.on(ui.Text(c, "Changed outside Grove · "+name)).TextColor(a.th.text2)
			}
			for _, blockID := range j.SkippedWrites {
				if p, b := a.g.block(blockID); b != nil {
					if a.threadSecondary(c.Key(blockID), "Kept newer changes · "+p.name).Clicked() {
						a.focusDaily(blockID)
						c.Invalidate()
					}
				}
			}
		}
		if a.threadSecondary(c.Key("audit toggle"), pick(s.auditRun == j.ID, "Hide changes", "Show what this run changed")).Clicked() {
			s.auditRun = pick(s.auditRun == j.ID, "", j.ID)
			c.Invalidate()
		}
		if len(j.NoteWrites) == 0 || s.active != "" || a.groveBusy() {
			return
		}
		if j.WritesUndone {
			tsCaption.on(ui.Text(c, fmt.Sprintf("Undone · %d restored or removed · %d skipped", len(j.UndoneWrites), len(j.SkippedWrites)))).TextColor(a.th.text2)
			if a.threadSecondary(c.Key("redo run writes"), "Redo note changes").Clicked() {
				a.queueThreadAction(c, func() { a.undoAgentWrites(j, true) })
			}
			return
		}
		label := "Undo note changes"
		confirm := s.undoRun == j.ID && time.Now().Before(s.undoRunUntil)
		if confirm {
			label = fmt.Sprintf("Click again to undo %d changes", len(j.NoteWrites))
		}
		if a.threadSecondary(c.Key("undo run writes"), label).Tooltip("Files changed by commands stay as they are.").Clicked() {
			if confirm {
				s.undoRun = ""
				a.queueThreadAction(c, func() { a.undoAgentWrites(j, false) })
			} else {
				s.undoRun, s.undoRunUntil = j.ID, time.Now().Add(4*time.Second)
				c.After(4 * time.Second)
				c.Invalidate()
			}
		}
	})
}
