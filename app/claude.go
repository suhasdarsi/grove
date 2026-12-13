package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

//go:embed claude/*.json claude/chat.mjs
var claudeFiles embed.FS

type claudeEvent struct{ Text, Session, Error string }
type claudeTurn struct{ question, answer string }
type claudeChat struct {
	open, ready, follow     bool
	ref                     ui.Ref
	draft, session, problem string
	attached                *pageState
	turns                   []claudeTurn
	events                  chan claudeEvent
	cancel                  context.CancelFunc
}

func claudeDir() (string, error) {
	d, err := os.UserConfigDir()
	return filepath.Join(d, "Grove", "claude-0.3.346"), err
}

func claudeTool(name string) (string, error) {
	home, _ := os.UserHomeDir()
	for _, dir := range []string{filepath.Join(home, ".local", "bin"), "/opt/homebrew/bin", "/usr/local/bin"} {
		if p, err := exec.LookPath(filepath.Join(dir, name)); err == nil {
			return p, nil
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p, nil
	}
	return "", fmt.Errorf("Install %s and reopen Claude.", name)
}

func runClaude(ctx context.Context, install bool, prompt, resume string, emit func(claudeEvent)) error {
	dir, err := claudeDir()
	if err != nil {
		return err
	}
	node, err := claudeTool("node")
	if err != nil {
		return err
	}
	cli, err := claudeTool("claude")
	if err != nil {
		return err
	}
	var cmd *exec.Cmd
	if install {
		npm, err := claudeTool("npm")
		if err != nil {
			return err
		}
		if err = os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		for _, name := range []string{"package.json", "package-lock.json"} {
			data, err := claudeFiles.ReadFile("claude/" + name)
			if err != nil {
				return err
			}
			if err = os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
				return err
			}
		}
		cmd = exec.CommandContext(ctx, npm, "ci", "--ignore-scripts", "--omit=optional", "--no-audit", "--no-fund")
	} else {
		script, err := claudeFiles.ReadFile("claude/chat.mjs")
		if err != nil {
			return err
		}
		cmd = exec.CommandContext(ctx, node, "--input-type=module", "-e", string(script), cli)
		data, err := json.Marshal(map[string]string{"prompt": prompt, "resume": resume})
		if err != nil {
			return err
		}
		cmd.Stdin = bytes.NewReader(data)
	}
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH="+filepath.Dir(node)+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 2 * time.Second
	if install {
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("SDK installation failed (%w). Check npm and your connection.", err)
		}
		return os.WriteFile(filepath.Join(dir, "ready"), nil, 0600)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	dec := json.NewDecoder(out)
	var session string
	var failure error
	for {
		var e claudeEvent
		if err := dec.Decode(&e); err != nil {
			break
		}
		if e.Error != "" {
			failure = errors.New(e.Error)
		}
		if e.Text != "" {
			emit(claudeEvent{Text: e.Text})
		}
		if e.Session != "" {
			session = e.Session
		}
	}
	out.Close()
	err = cmd.Wait()
	if failure != nil {
		return failure
	}
	if err != nil || session == "" {
		return errors.New("Claude stopped without completing. Check Claude Code authentication and Node.js.")
	}
	emit(claudeEvent{Session: session})
	return nil
}

func (s *claudeChat) stop() {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
		s.events = nil
		s.problem = "Stopped."
	}
}

func (s *claudeChat) start(prompt string) {
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan claudeEvent, 64)
	s.cancel, s.events, s.problem = cancel, ch, ""
	resume := s.session
	go func() {
		defer close(ch)
		emit := func(e claudeEvent) {
			select {
			case ch <- e:
			case <-ctx.Done():
			}
		}
		request, finish := context.WithTimeout(ctx, 10*time.Minute)
		defer finish()
		if err := runClaude(request, prompt == "", prompt, resume, emit); err != nil {
			if request.Err() == context.DeadlineExceeded {
				err = errors.New("Claude timed out.")
			}
			emit(claudeEvent{Error: err.Error()})
		}
	}()
}

func (s *claudeChat) tick(c *ui.Context) {
	for s.events != nil {
		select {
		case e, ok := <-s.events:
			if !ok {
				s.cancel()
				s.cancel = nil
				s.events = nil
				if s.problem == "" {
					s.ready = true
				}
				return
			}
			if e.Text != "" {
				s.turns[len(s.turns)-1].answer += e.Text
				s.follow = true
			}
			if e.Session != "" {
				s.session = e.Session
			}
			if e.Error != "" {
				s.problem = e.Error
			}
		default:
			c.After(40 * time.Millisecond)
			return
		}
	}
}

func (a *app) openClaude() {
	a.finishPageEditors()
	s := &a.chat
	s.open = true
	if dir, err := claudeDir(); err == nil {
		_, err = os.Stat(filepath.Join(dir, "ready"))
		s.ready = err == nil
	}
	s.ref.Focus()
}

func (a *app) sendClaude() {
	s := &a.chat
	q := strings.TrimSpace(s.draft)
	if q == "" || s.events != nil || !s.ready {
		return
	}
	a.finishPageEditors()
	prompt := q
	if p := s.attached; p != nil {
		if p != a.shown || a.offNote() || a.journal {
			s.attached = nil
			s.problem = "Page changed. Attach it again."
			return
		}
		prompt += "\n\nAttached page: " + p.name + "\n" + string(core.Serialize(p.doc))
		q += "  ·  " + p.name
	}
	s.turns = append(s.turns, claudeTurn{question: q})
	s.attached = nil
	s.draft = ""
	s.follow = true
	s.start(prompt)
}

func (a *app) claudeView(c *ui.Context, width float32) {
	s, th := &a.chat, a.th
	if a.offNote() || a.journal || a.shown != s.attached {
		s.attached = nil
	}
	ui.Column(c.Key("claude")).Width(width).Shrink(0).Padding(16).Gap(12).Background(th.background).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
			tsUI.on(ui.Text(c, "Claude")).FontWeight(wt(600)).Grow(1)
			if a.button(c, "new", "New chat", false).Clicked() {
				s.stop()
				s.session = ""
				s.turns = nil
				s.problem = ""
				s.attached = nil
				s.draft = ""
				s.ref.Focus()
			}
			if a.button(c, "close", "Close", false).Clicked() {
				s.stop()
				s.open = false
				a.outline.Focus()
			}
		})
		ui.Scroll(c.Key("history")).Grow(1).MinHeight(0).Clip().Gap(12).Children(func() {
			if len(s.turns) == 0 {
				tsUI.on(ui.Text(c, "Ask a question or attach a page for feedback. Claude Code keeps conversation history locally. Usage may incur charges.")).TextColor(th.text2)
			}
			if !s.ready {
				tsUI.on(ui.Text(c, "Install Node.js and Claude Code. For API billing, set ANTHROPIC_API_KEY in Grove’s environment. Grove uses npm to install Anthropic’s Agent SDK locally."))
				if s.events == nil && a.button(c, "installSDK", "Install SDK", true).Clicked() {
					s.start("")
					c.Invalidate()
				}
			}
			for i, t := range s.turns {
				tsUI.on(ui.Text(c, t.question)).Padding(10).Radius(10).Background(th.hover).Selectable()
				if t.answer != "" {
					tsUI.on(ui.Text(c, t.answer)).Selectable()
					if a.button(c, fmt.Sprint("copy", i), "Copy", false).AlignSelf(ui.Start).Clicked() {
						c.WriteClipboard(t.answer)
					}
				}
			}
			if s.events != nil {
				tsCaption.on(ui.Text(c, pick(s.ready, "Responding…", "Installing…"))).TextColor(th.text2)
			}
			if s.problem != "" {
				tsUI.on(ui.Text(c, s.problem)).Selectable()
			}
			if s.follow {
				ui.Text(c, "").Height(1).ScrollIntoView()
				s.follow = false
			}
		})
		if s.ready {
			ui.TextAreaBase(c.Key("draft"), &s.draft).Bind(&s.ref).Label("Message Claude").Placeholder("Message Claude").Lines(2, 6).Padding(10).Radius(10).Background(th.surface).TextColor(th.text).Font(uiFace).FontSize(tsUI.size).OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEnter && k.Mods == 0 {
					s.draft = k.Text()
					a.sendClaude()
					c.Invalidate()
					return true
				}
				return false
			})
		}
		ui.Row(c).Gap(6).Children(func() {
			if s.ready && !a.offNote() && !a.journal && a.shown != nil {
				if a.button(c, "attach", pick(s.attached != nil, "Remove page", "Attach page"), s.attached != nil).Clicked() {
					if s.attached != nil {
						s.attached = nil
					} else {
						s.attached = a.shown
					}
				}
			}
			ui.Text(c, "").Grow(1)
			if s.events != nil {
				if a.button(c, "stop", "Stop", false).Clicked() {
					s.stop()
				}
			} else if s.ready && a.button(c, "send", "Send", true).Clicked() {
				a.sendClaude()
				c.Invalidate()
			}
		})
	})
}
