package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *app) claudeView(c *ui.Context, width float32) {
	s, th := &a.chat, a.th
	if a.offNote() || a.journal || a.shown != s.attached {
		s.attached = nil
	}
	inset := max(float32(14), (width-720)/2)
	ui.Column(c.Key("claude")).Width(width).Shrink(0).Padding(8, inset, 14, inset).Gap(10).Background(th.background).Children(func() {
		left := float32(0)
		w, _ := c.Size()
		if width >= w-1 && c.TitleBar().Height > 0 {
			left = lightsEnd
		}
		ui.Row(c).Padding(0, 0, 0, left).AlignItems(ui.Center).Gap(4).Children(func() {
			title := "Claude"
			if len(s.turns) > 0 {
				title = strings.SplitN(s.turns[0].question, "\n", 2)[0]
			}
			tsUI.on(ui.Text(c, title)).SingleLine().MinWidth(0).Shrink(1).Grow(1).FontWeight(wt(600)).Tooltip(s.account)
			if s.ready && a.iconButton(c, "new", "pencil", "New chat", true).Tooltip("New chat").Clicked() {
				s.stop()
				s.session = ""
				s.turns = nil
				s.problem = ""
				s.attached = nil
				s.draft = ""
				s.copyUntil = time.Time{}
				s.ref.Focus()
			}
			if a.iconButton(c, "close", "x", "Close", true).Tooltip("Close chat").Clicked() {
				s.stop()
				s.open = false
				a.outline.Focus()
			}
		})
		if len(s.turns) == 0 && s.ready && s.problem == "" {
			ui.Column(c).Grow(1).MinHeight(0).Clip().Center().Gap(8).Children(func() {
				tsUI.on(ui.Text(c, "How can I help?")).FontSize(tsH1.size).LineHeight(tsH1.lh()).FontWeight(wt(500))
				tsCaption.on(ui.Text(c, s.account)).TextColor(th.text2).SingleLine()
			})
		} else {
			ui.Scroll(c.Key("history")).Grow(1).MinHeight(0).Clip().Gap(16).Padding(8, 2).Children(func() {
				for i, t := range s.turns {
					tsUI.on(ui.Text(c, t.question)).FontSize(listText().size).LineHeight(listText().lh()).AlignSelf(ui.End).MaxWidthPercent(86).Padding(9, 13).Radius(16).Background(th.hover).Selectable()
					if t.answer != "" {
						ui.Column(c.Key(i)).Gap(4).Children(func() {
							tsUI.on(ui.Text(c, t.answer)).FontSize(listText().size).LineHeight(tsBody.lh()).Selectable()
							glyph := "copy"
							if s.copied == i && c.Now().Before(s.copyUntil) {
								glyph = "check"
								c.After(s.copyUntil.Sub(c.Now()))
							}
							if a.iconButton(c, fmt.Sprint("copy", i), glyph, "Copy", true).Tooltip("Copy response").Clicked() {
								c.WriteClipboard(t.answer)
								s.copied = i
								s.copyUntil = c.Now().Add(1500 * time.Millisecond)
								c.Invalidate()
							}
						})
					}
				}
				if s.events != nil {
					tsUI.on(ui.Text(c, pick(s.ready, "Working…", "Checking Claude Code…"))).TextColor(th.text2)
				}
				if s.problem != "" {
					tsUI.on(ui.Text(c, s.problem)).Selectable()
				}
				if !s.ready && s.events == nil && a.button(c, "checkCLI", "Check again", true).AlignSelf(ui.Start).Clicked() {
					s.start("")
					c.Invalidate()
				}
				if s.follow {
					ui.Text(c, "").Height(1).ScrollIntoView()
					s.follow = false
				}
			})
		}
		if s.ready {
			a.claudeComposer(c)
		} else if s.events != nil && a.button(c, "stop", "Stop", false).Clicked() {
			s.stop()
		}
	})
}

func (a *app) claudeComposer(c *ui.Context) {
	s, th := &a.chat, a.th
	ui.Column(c.Key("composer")).Shrink(0).Gap(8).Padding(12, 9, 8, 9).Background(th.raised).BorderWidth(1).BorderColor(th.divider).Radius(20).Shadow(0, 2, 8, 0, th.shadow.Alpha(.06)).Children(func() {
		if s.attached != nil {
			ui.Row(c).AlignSelf(ui.Start).MaxWidthPercent(100).Padding(0, 2, 0, 8).Radius(9).Background(th.hover).Gap(5).AlignItems(ui.Center).Children(func() {
				iconEl(c, "file-text", th.text2)
				tsCaption.on(ui.Text(c, s.attached.name)).SingleLine().Shrink(1).MinWidth(0)
				if a.iconButton(c, "remove", "x", "Remove page", true).Clicked() {
					s.attached = nil
				}
			})
		}
		ui.TextAreaBase(c.Key("draft"), &s.draft).Bind(&s.ref).Label("Message Claude").Placeholder("Ask Claude anything").PlaceholderColor(th.text3).Lines(2, 6).Padding(0, 5).TextColor(th.text).CaretColor(th.text).SelectionColor(th.textSel).Font(uiFace).FontSize(listText().size).LineHeight(listText().lh()).OnTextKey(func(k ui.TextKey) bool {
			if k.Key != ui.KeyEnter || k.Mods != 0 {
				return false
			}
			s.draft = k.Text()
			a.sendClaude()
			c.Invalidate()
			return true
		})
		ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
			if !a.offNote() && !a.journal && a.shown != nil && s.attached == nil {
				if a.iconButton(c, "attach", "plus", "Attach page", true).Tooltip("Attach current page").Clicked() {
					s.attached = a.shown
					s.ref.Focus()
				}
			}
			ui.Text(c, "").Grow(1)
			a.chatChoice(c, "Model", &s.model, []string{"Claude", "Sonnet", "Opus", "Haiku"})
			a.chatChoice(c, "Effort", &s.effort, []string{"Default", "Low", "Medium", "High"})
			busy := s.events != nil
			active := busy || strings.TrimSpace(s.draft) != ""
			label := pick(busy, "Stop", "Send")
			b := ui.Box(c.Key(label)).Role(ui.RoleButton).Label(label).Tooltip(label).Size(30, 30).Shrink(0).Center().Radius(15).Background(pick(active, th.text, th.text3)).Transition(hoverMotion)
			if active {
				b.Cursor(ui.CursorPointer)
			}
			b.Children(func() {
				if busy {
					ui.Box(c).Size(11, 11).Radius(2).Background(th.background)
				} else {
					iconEl(c, "arrow-right", th.background).Rotate(-90).Size(18, 18)
				}
			})
			if b.Clicked() && active {
				if busy {
					s.stop()
				} else {
					a.sendClaude()
					s.ref.Focus()
				}
				c.Invalidate()
			}
		})
	})
}

func (a *app) chatChoice(c *ui.Context, label string, value *string, choices []string) {
	th := a.th
	current := choices[0]
	for _, choice := range choices[1:] {
		if strings.EqualFold(choice, *value) {
			current = choice
		}
	}
	b := ui.Row(c.Key(label)).Label(label).Role(ui.RoleButton).AlignItems(ui.Center).Gap(3).Height(28).Padding(0, 5).Shrink(1).MinWidth(0).Radius(8).Cursor(ui.CursorPointer).Transition(hoverMotion)
	if b.Hovered() {
		b.Background(th.hover)
	}
	b.Children(func() {
		tsUI.on(ui.Text(c, current)).TextColor(pick(label == "Model", th.text, th.text2)).SingleLine().MinWidth(0).Shrink(1)
		iconEl(c, "chevron-down", th.text2).Size(12, 12)
	})
	a.pickerMenu(c, b, func(m *ui.Menu) {
		for i, choice := range choices {
			if m.Item(choice).Checked(current == choice).Chosen() {
				*value = pick(i == 0, "", strings.ToLower(choice))
				c.Invalidate()
			}
		}
	})
}
