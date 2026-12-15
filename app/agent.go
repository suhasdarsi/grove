package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/cli"
	"grove/core"
	"grove/core/update"
)

// Settings › Agent: lets an agent such as Claude Code read and change the
// notes, through the grove command (cli/). The app's own binary is the
// command ("Grove cli …"); Install puts a small script calling it in
// ~/.local/bin, and the skill, cli.Guide with a header, in Claude Code's
// skills folder. Nothing is sent anywhere.

// skillHeader is the skill's front matter: what Claude Code reads to know
// when to use it.
const skillHeader = `---
name: grove
description: Read, search, tag and change the user's notes in Grove, an outliner that keeps plain Markdown outlines in one folder, with the grove command. Use when the user asks about their notes, journal, pages, tasks or supertags (tags with fields), or asks to add, edit, classify, reorganise, rename or delete them.
---

`

// shimMark is in the script Install writes, so that Install replaces only
// a script of its own.
const shimMark = "# The grove command, installed by Grove's Settings › Agent."

// agentPaths are where the skill and the command go, under home.
func agentPaths(home string) (skill, command string) {
	return filepath.Join(home, ".claude", "skills", "grove", "SKILL.md"), filepath.Join(home, ".local", "bin", "grove")
}

func skillText() string { return skillHeader + cli.Guide }

// shimText is the command's script: it runs exe as the grove command.
func shimText(exe string) string {
	return "#!/bin/sh\n" + shimMark + "\nexec '" + strings.ReplaceAll(exe, "'", `'\''`) + "' cli \"$@\"\n"
}

// installState is whether path holds want ("installed"), something older
// of ours ("update"), nothing ("") or another file ("other").
func installState(path, want, mark string) string {
	data, err := os.ReadFile(path)
	switch {
	case err != nil:
		return ""
	case string(data) == want:
		return "installed"
	case strings.Contains(string(data), mark):
		return "update"
	}
	return "other"
}

var errNotOurs = errors.New("another file is there; Grove left it alone")

// install writes want at path, unless another file of the user's is there.
func install(path, want, mark string, mode os.FileMode) error {
	if installState(path, want, mark) == "other" {
		return errNotOurs
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := core.WriteFileAtomic(path, []byte(want)); err != nil {
		return err
	}
	return os.Chmod(path, mode)
}

// groveExe is the binary the command runs: the installed app's, never a
// development build's, which goes away.
func groveExe() (string, error) {
	bundle, err := update.Bundle()
	if err != nil {
		return "", err
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	if !strings.HasPrefix(exe, bundle+string(filepath.Separator)) {
		return "", errors.New("not in the app")
	}
	if err := lastingBundle(bundle); err != nil {
		return "", err
	}
	return exe, nil
}

var errTemporaryCopy = errors.New("Grove is running from a temporary copy. Move it to Applications and open it from there to install the command")

// lastingBundle refuses an app that goes away: run from its disk image,
// or from the copy macOS translocates a downloaded app to. A command
// written to run it would stop working.
func lastingBundle(bundle string) error {
	if strings.HasPrefix(bundle, "/Volumes/") || strings.Contains(bundle, "/AppTranslocation/") {
		return errTemporaryCopy
	}
	return nil
}

func (a *app) agentPage(c *ui.Context) {
	th := a.th
	home, _ := os.UserHomeDir()
	skillPath, cmdPath := agentPaths(home)
	exe, exeErr := a.agentExe()
	tilde := func(p string) string { return "~" + strings.TrimPrefix(p, home) }

	status := func(key, state string) {
		label := map[string]string{"installed": "Installed", "update": "Update available", "other": "Another file is there"}[state]
		if label != "" {
			tsCaption.on(ui.Text(c.Key(key), label)).TextColor(th.text2)
		}
	}
	if !onIOS {
		a.card(c, "Claude", func(row settingRow) {
			row("organize", "Organize edited notes", "Sends each edited page and known names to Claude Code after a pause. Tagged notes stay on this Mac. Usage may be billed.", func() {
				k := &a.knowledge
				if a.button(c, "automatic", pick(k.Automatic, "Turn off", "Turn on"), k.Automatic).Clicked() {
					k.automatic(!k.Automatic)
				}
			})
			row("chat", "Claude Code", "Sign in with claude auth login in Terminal.", func() {
				if a.button(c, "askClaude", "Ask Claude", false).Clicked() {
					a.closeSettings()
					a.openClaude()
				}
			})
		})
	}
	a.card(c, "Command", func(row settingRow) {
		want := ""
		if exeErr == nil {
			want = shimText(exe)
		}
		state := installState(cmdPath, want, shimMark)
		detail := "Lets Terminal and agents list, read, search and change your pages. Goes in " + tilde(cmdPath) + "; no password."
		if exeErr != nil {
			detail = "Available in the installed app, not a development build."
			if errors.Is(exeErr, errTemporaryCopy) {
				detail = exeErr.Error() + "."
			}
		}
		row("command", "The grove command", detail, func() {
			status("command state", state)
			if exeErr != nil || state == "installed" || state == "other" {
				return
			}
			if a.button(c, "install command", pick(state == "update", "Update", "Install"), true).Clicked() {
				if err := install(cmdPath, want, shimMark, 0o755); err != nil {
					a.notice = "Could not install the command: " + err.Error()
				} else {
					a.notice = "Installed " + tilde(cmdPath) + ". If your shell can't find grove, add ~/.local/bin to your PATH."
				}
				c.Invalidate()
			}
		})
		a.codeBlock(c, "examples", "G=$(grove where --plain)\ngrove search \"$G\" garden\ngrove append \"$G\" today \"TODO Call [[Sam]]\"\ngrove help")
	})

	a.card(c, "Claude Code", func(row settingRow) {
		want := skillText()
		state := installState(skillPath, want, "name: grove")
		row("skill", "Grove skill", "Requires the grove command. Installs in "+tilde(filepath.Dir(skillPath))+".", func() {
			status("skill state", state)
			if state == "installed" || state == "other" {
				return
			}
			if a.button(c, "install skill", pick(state == "update", "Update", "Install"), true).Clicked() {
				if err := install(skillPath, want, "name: grove", 0o644); err != nil {
					a.notice = "Could not install the skill: " + err.Error()
				} else {
					a.notice = "Installed the skill. Ask Claude Code about your notes."
				}
				c.Invalidate()
			}
		})
	})

	a.card(c, "Other agents", func(row settingRow) {
		row("prompt", "Any agent that runs commands", "Copy this prompt after installing the command.", nil)
		a.codeBlock(c, "prompt", "Run `grove help` and follow it to read and change my Grove notes.")
	})
}

// codeBlock is text to copy, in the code face on the code wash, with a
// copy button.
func (a *app) codeBlock(c *ui.Context, key, text string) {
	th := a.th
	ui.Row(c.Key(key)).Margin(0, 14, 12, 14).Padding(10, 12).Gap(8).Radius(6).Background(th.codeBg).AlignItems(ui.Start).Children(func() {
		ui.Text(c, text).Font(codeFace).FontSize(tsMono.size).TextColor(th.text).Grow(1).Shrink(1).Selectable()
		if a.iconButton(c, key+" copy", "copy", "Copy", true).Clicked() {
			c.WriteClipboard(text)
			a.notice = "Copied."
			c.Invalidate()
		}
	})
}
