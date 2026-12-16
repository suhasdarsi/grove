package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

var collectionIcons = map[string]string{"People": "users", "Companies": "building", "Projects": "briefcase", "Topics": "layers", "References": "bookmarks", "Ideas": "bulb", "Tasks": "checklist", "Review": "inbox", "Activity": "history", "Ask Grove": "chat"}
var collectionColors = map[string]string{"People": "blue", "Companies": "red", "Projects": "orange", "Topics": "purple", "References": "teal", "Tasks": "green", "Ideas": "yellow"}
var singularKind = map[string]string{"People": "Person", "Companies": "Company", "Projects": "Project", "Topics": "Topic", "References": "Reference", "Tasks": "Task", "Ideas": "Idea"}

func (a *app) groupTag(f observation) string {
	for _, name := range []string{f.Tag, f.Kind, singularKind[f.Kind]} {
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if len(a.g.supertags[key]) > 0 || templateBlock(a.g.byName[key]) != nil {
			return a.g.supertagName(name)
		}
	}
	return ""
}

func (a *app) browse(section, key string) {
	a.sideDrawer = false
	a.goTo = &place{pages: knowledgePage, section: section, object: key}
}

type factRef struct {
	observation
	rel   string
	index int
}

func (a *app) knowledgeNav(c *ui.Context, name string) {
	th, k := a.th, &a.knowledge
	b := a.navigationRow(c).Height(a.controlHeight(37)).Gap(11).Cursor(ui.CursorPointer).Focusable().Role(ui.RoleButton).Label(name)
	tag := a.predefined(name)
	if tag != "" {
		b.Role(ui.RoleListItem).Label("Tag " + tag)
	}
	selected := a.pageList == knowledgePage && k.section == name
	if singularKind[name] != "" && a.supertagDetail && a.shown != nil {
		selected = strings.EqualFold(a.shown.name, a.predefined(name))
	}
	if selected {
		b.Background(th.sideChosen)
	} else if b.Hovered() {
		b.Background(th.hover)
	}
	b.Children(func() {
		glyph := collectionIcons[name]
		ink := pick(selected, th.text, th.text2)
		if tag != "" {
			ink = a.tagInk(tag, ink)
			if custom := a.tagIconName(tag); custom != "" {
				glyph = custom
			}
		}
		svg := reiconSVG(glyph)
		if name == "Search" {
			svg = icon("search")
		}
		ui.Icon(c, svg).Size(17, 17).Shrink(0).TextColor(ink)
		listText().on(ui.Text(c, name)).TextColor(th.sideText).Grow(1)
		if n := a.g.tagBlocks[strings.ToLower(tag)]; tag != "" && n > 0 {
			count := fmt.Sprint(n)
			tsCaption.on(ui.Text(c.Key("count"), count)).TextColor(th.text3).Shrink(0).Label(count + pick(n == 1, " has it", " have it"))
		}
		if name == "Review" && k.reviewCount() > 0 {
			tsCaption.on(ui.Text(c, fmt.Sprint(k.reviewCount()))).TextColor(th.text2)
		}
		if name == "Search" {
			tsCaption.on(ui.Text(c, "⌘ K")).TextColor(th.text2)
		}
	})
	if b.Clicked() || b.Shortcut(0, ui.KeyEnter) || b.Shortcut(0, ui.KeySpace) {
		a.sideDrawer = false
		switch name {
		case "Search":
			a.openPalette()
		case "Ask Grove":
			if !a.chat.open {
				a.openClaude()
			}
		default:
			if singularKind[name] != "" {
				a.openGroup(name)
			} else {
				a.browse(name, "")
			}
		}
		c.Invalidate()
	}
	if singularKind[name] != "" {
		a.contextMenu(c, b, func(m *ui.Menu) { a.tagMenu(c, m, a.predefined(name)) })
	}
}
func placePtr(p place) *place { return &p }
func (a *app) knowledgeHeading(c *ui.Context, title string) {
	tsCaption.on(ui.Text(c, title)).TextColor(a.th.text2).Padding(17, 0, 4, 0)
}
func (a *app) knowledgeRow(c *ui.Context, key any, f observation, label, detail string) bool {
	th := a.th
	b := ui.Row(c.Key(key)).Padding(6, 5).Gap(10).AlignItems(ui.Center).Radius(9).Transition(hoverMotion).Role(ui.RoleButton).Label(label).Focusable().Cursor(ui.CursorPointer)
	if b.Hovered() || b.Focused() {
		b.Background(th.hover)
	}
	b.Children(func() {
		if tag := a.groupTag(f); tag != "" {
			a.observationIcon(tag, f.Kind).element(c, 26)
		} else {
			col := th.tagHues[max(0, slices.Index(collections, f.Kind))%len(th.tagHues)]
			glyph := collectionIcons[f.Kind]
			if glyph == "" {
				glyph = "calendar"
			}
			a.tile(reiconSVG(glyph), col).element(c, 26)
		}
		ui.Column(c).Grow(1).MinWidth(0).Shrink(1).Children(func() {
			listText().w(500).on(ui.Text(c, label)).SingleLine()
			if detail != "" {
				tsCaption.on(ui.Text(c, detail)).TextColor(th.text2).SingleLine()
			}
		})
		iconEl(c, "chevron-right", th.text3).Size(14, 14)
	})
	return b.Clicked() || b.Shortcut(0, ui.KeyEnter) || b.Shortcut(0, ui.KeySpace)
}
func (a *app) factLink(c *ui.Context, r factRef) {
	detail := singularKind[r.Kind]
	if tag := a.groupTag(r.observation); tag != "" {
		detail = "#" + tag
	}
	if r.Due != "" {
		detail += " · " + r.Due
	}
	if a.knowledgeRow(c, fmt.Sprint(r.rel, "/", r.index), r.observation, r.Name, detail) {
		a.browse(r.Kind, r.key())
		c.Invalidate()
	}
}

func (a *app) knowledgeSource(c *ui.Context, rel, quote string) {
	for _, p := range a.g.byName {
		if p.rel != rel || !p.exists && !p.dirty {
			continue
		}
		if a.knowledgeRow(c, rel+quote, observation{}, p.shownName(), "") {
			to := place{p: p}
			if quote != "" {
				var find func([]*core.Block)
				find = func(bs []*core.Block) {
					for _, b := range bs {
						if strings.Contains(b.Content, quote) {
							to.focus = a.pathIn(p, b)
							return
						}
						find(b.Children)
						if to.focus != nil {
							return
						}
					}
				}
				find(p.doc.Blocks)
			}
			a.goTo = &to
			a.knowledge.expanded = false
			c.Invalidate()
		}
		return
	}
	tsCaption.on(ui.Text(c, "Source unavailable · "+rel)).TextColor(a.th.text2)
}

// Hash the saved outline once per reindex, never on each animation frame.
func (k *organizer) currentSource(p *pageState, src extraction) bool {
	if src.Hash == "" || p.dirty || p.changed || privateBlock(p.doc.Pre()) {
		return false
	}
	if k.checkedPage != p || k.checkedIndex != p.indexed {
		k.checkedPage, k.checkedIndex = p, p.indexed
		k.checkedHash = sourceHash(withoutPrivate(p.doc))
	}
	return k.checkedHash == src.Hash
}

func (a *app) knowledgePanel(c *ui.Context, width float32) {
	k, th := &a.knowledge, a.th
	heading := "From this note"
	bg := th.background.Mix(th.surface, .58)
	if a.journal {
		heading = "From today"
		bg = th.background
	}
	if a.pageList == knowledgePage {
		heading = "Connections"
	}
	ui.Column(c.Key("knowledge panel")).Width(width).Shrink(0).Padding(15, 19, 18, 19).Gap(9).Background(bg).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			tsBody.on(ui.Text(c, heading)).Font(uiFace).FontWeight(wt(600)).Grow(1)
			if a.iconButton(c, "close knowledge", "x", "Close panel", true).Clicked() {
				k.hidden = true
				k.expanded = false
				c.Invalidate()
			}
		})
		ui.Scroll(c.Key(heading)).Grow(1).Clip().Gap(9).Children(func() {
			if k.problem != "" {
				tsUI.on(ui.Text(c, k.problem)).TextColor(th.canceledText).Selectable()
			}
			if a.pageList == knowledgePage {
				a.connections(c)
				return
			}
			p := a.shown
			if p == nil {
				return
			}
			src, exists := k.Sources[p.rel]
			if k.running != nil {
				tsUI.on(ui.Text(c, "Organizing "+k.running.shownName()+"…")).TextColor(th.text2)
				if a.button(c, "cancel organization", "Stop", false).AlignSelf(ui.Start).Clicked() {
					k.stop()
				}
			} else {
				organized := a.journal && k.currentSource(p, src)
				if !organized && !k.Automatic {
					tsCaption.w(400).on(ui.Text(c, "Sends this note and known names to Claude Code. Usage may be billed.")).TextColor(th.text2)
				}
				ui.Row(c).AlignItems(ui.Center).Gap(8).Padding(8, 0).Children(func() {
					if organized {
						iconEl(c, "check", th.tag)
						tsUI.on(ui.Text(c, "Organized")).TextColor(th.tag).Grow(1)
					} else if a.button(c, "organize", "Organize now", true).Clicked() {
						a.finishPageEditors()
						a.organize(p)
						if k.running == p {
							k.runManual = true // asked for: a stop says why
						}
						c.Invalidate()
					}
					if a.button(c, "auto", pick(k.Automatic, "Pause", "Automate…"), false).Clicked() {
						if k.Automatic {
							k.automatic(false)
						} else {
							a.openSettingsAt("Agent")
						}
					}
				})
			}
			if _, ok := k.pending[p]; ok {
				tsCaption.on(ui.Text(c, "Waiting for edits to finish…")).TextColor(th.text2)
			}
			if exists && len(src.Facts) == 0 {
				tsUI.on(ui.Text(c, "No new connections found.")).TextColor(th.text2)
			}
			if a.journal {
				a.todayUpdates(c, src)
				return
			}
			if len(p.supertags) > 0 {
				a.knowledgeHeading(c, "Tags")
				var names []string
				for _, name := range p.supertags {
					names = append(names, name)
				}
				slices.Sort(names)
				for _, tag := range names {
					if a.knowledgeRow(c, "tag/"+tag, observation{Tag: tag}, "#"+tag, "") {
						a.goTo = placePtr(a.supertagPlace(tag))
						c.Invalidate()
					}
				}
			}
			for group, label := range []string{"Connections", "Needs review"} {
				started := false
				for i, f := range src.Facts {
					if f.Skipped {
						continue
					}
					needsReview := len(f.Candidates) > 0
					if needsReview != (group == 1) {
						continue
					}
					if !started {
						a.knowledgeHeading(c, label)
						started = true
					}
					if needsReview {
						if a.knowledgeRow(c, i, observation{Kind: "Review"}, "Which "+f.Name+"?", f.Quote) {
							a.browse("Review", f.reviewKey(p.rel))
							c.Invalidate()
						}
					} else {
						a.factLink(c, factRef{f, p.rel, i})
					}
				}
			}
		})
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			if a.button(c, "activity", "View activity", false).Clicked() {
				a.browse("Activity", "")
				c.Invalidate()
			}
			ui.Box(c).Grow(1)
			if n := len(k.History); n > 0 && a.button(c, "undo knowledge", "Undo", false).Tooltip(revisionLabel(k.History[n-1])).Clicked() {
				a.undoOrganization()
				c.Invalidate()
			}
		})
	})
}

func (a *app) connections(c *ui.Context) {
	k := &a.knowledge
	idx := k.lookup()
	seen := map[string]bool{}
	for _, id := range idx.objects[k.object] {
		r := idx.all[id]
		links := slices.Clone(idx.byPage[r.rel])
		for _, name := range append(slices.Clone(r.Related), r.Candidates...) {
			links = append(links, idx.names[name]...)
		}
		links = append(links, idx.reverse[r.Name]...)
		for _, j := range links {
			q := idx.all[j]
			if q.key() == r.key() || seen[q.key()] || len(q.Candidates) > 0 {
				continue
			}
			if slices.Contains(r.Related, q.Name) || slices.Contains(q.Related, r.Name) || slices.Contains(r.Candidates, q.Name) || r.rel == q.rel {
				seen[q.key()] = true
				a.factLink(c, q)
			}
		}
	}
	if len(seen) == 0 {
		tsUI.on(ui.Text(c, "Linked objects appear here as you organize notes.")).TextColor(a.th.text2)
	}
}

func (a *app) knowledgeView(c *ui.Context) {
	k, th := &a.knowledge, a.th
	idx := k.lookup()
	all := idx.all
	ui.Scroll(c.Key("knowledge " + k.section + k.object)).Grow(1).MinHeight(0).Clip().Children(func() {
		ui.Column(c).FillWidth().MaxWidth(800).AlignSelf(ui.Center).Padding(32, pick[float32](a.phone, 16, 42), 64, pick[float32](a.phone, 16, 42)).Gap(12).Children(func() {
			title := func(v string) {
				tsTitle.on(ui.Text(c, v)).Font(serifFaces).FontSize(tsTitle.size * 1.45).FontWeight(wt(500))
			}
			if k.problem != "" {
				tsUI.on(ui.Text(c, k.problem)).TextColor(th.canceledText)
			}
			switch k.section {
			case "Activity":
				title("Activity")
				if len(k.History) == 0 {
					tsUI.on(ui.Text(c, "Organization and review changes will appear here.")).TextColor(th.text2)
				}
				for i := len(k.History) - 1; i >= 0; i-- {
					r := k.History[i]
					ui.Row(c.Key(i)).Wrap().Gap(10).AlignItems(ui.Center).Children(func() {
						tsUI.on(ui.Text(c, r.At.Format("Jan 2 · 3:04 PM"))).TextColor(th.text2)
						listText().on(ui.Text(c, revisionLabel(r))).Grow(1).Shrink(1)
						if i == len(k.History)-1 && a.button(c, "undo revision", "Undo last change", false).Clicked() {
							a.undoOrganization()
							c.Invalidate()
						}
					})
				}
				return
			case "Review":
				if n := len(k.History); n > 0 {
					last := k.History[n-1]
					if strings.HasPrefix(last.Action, "Linked ") || strings.HasPrefix(last.Action, "Skipped ") {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							tsUI.on(ui.Text(c, last.Action)).TextColor(th.text2).Shrink(1)
							if a.button(c, "undo review", "Undo", false).Tooltip(revisionLabel(last)).Clicked() {
								a.undoOrganization()
								c.Invalidate()
							}
						})
					}
				}
				var match *factRef
				for _, i := range idx.review {
					r := all[i]
					if len(r.Candidates) > 0 && (k.object == "" || k.object == r.reviewKey(r.rel)) {
						match = &all[i]
						break
					}
				}
				if match == nil {
					title("Review")
					if k.reviewCount() > 0 {
						if a.button(c, "next review", "Review next", true).Clicked() {
							a.browse("Review", "")
							c.Invalidate()
						}
					} else {
						tsUI.on(ui.Text(c, "No open questions.")).TextColor(th.text2)
					}
					return
				}
				r := *match
				title("Which " + r.Name + "?")

				a.knowledgeSource(c, r.rel, r.Quote)
				tsBody.on(ui.Text(c, "“"+r.Quote+"”")).Font(uiFace).Padding(16).Radius(12).Background(th.hover)
				a.knowledgeHeading(c, "Link to")
				for _, name := range r.Candidates {
					detail := ""
					for _, j := range idx.names[name] {
						f := all[j]
						if f.Kind == "People" && f.Name == name && len(f.Candidates) == 0 {
							detail = f.Summary
							break
						}
					}
					if a.knowledgeRow(c, name, observation{Kind: "People"}, name, detail) {
						o := r.observation
						o.Name = name
						o.Candidates = nil
						k.editFact(r.rel, r.index, o, "Linked "+name, a.clock())
						k.object = ""
						c.Invalidate()
					}
				}
				if a.button(c, "skip", "Skip this mention", false).AlignSelf(ui.Start).Clicked() {
					o := r.observation
					o.Skipped = true
					k.editFact(r.rel, r.index, o, "Skipped "+o.Name, a.clock())
					k.object = ""
					c.Invalidate()
				}

				return
			}
			shown := false
			for _, j := range idx.objects[k.object] {
				r := all[j]
				if r.key() != k.object || len(r.Candidates) > 0 {
					continue
				}
				if !shown {
					shown = true
					title(r.Name)
					a.knowledgeTags(c, r)
					if r.Summary != "" {
						tsBody.on(ui.Text(c, r.Summary)).Font(uiFace).Selectable()
					}
					a.knowledgeHeading(c, "Source notes")
				}
				ui.Column(c.Key(fmt.Sprint(r.rel, r.index))).Background(th.hover).Radius(14).Padding(12).Gap(6).Children(func() {
					a.knowledgeSource(c, r.rel, r.Quote)
					tsBody.on(ui.Text(c, "“"+r.Quote+"”")).Font(uiFace).Padding(0, 6, 6, 6).Selectable()
				})
			}
			if !shown {
				title("No longer linked")
				if a.button(c, "back to list", "View collection", false).Clicked() {
					a.openGroup(k.section)
					c.Invalidate()
				}
			}
		})
	})
}

// Grouping uses the same table and note headers as manually authored tags.
func (a *app) knowledgeTags(c *ui.Context, r factRef) {
	ui.Row(c).Wrap().Gap(8).Children(func() {
		if p := a.g.find(r.Name); p != nil && p.exists && a.button(c, "open object", "Open note", false).Clicked() {
			a.goTo = &place{p: p}
			c.Invalidate()
		}
		if a.button(c, "open tag", "#"+a.predefined(r.Kind), false).Clicked() {
			a.openGroup(r.Kind)
			c.Invalidate()
		}
	})
}

func revisionLabel(r revision) string {
	page := pageState{rel: r.Page, name: core.PageName(strings.TrimPrefix(r.Page, "pages/"))}
	return r.Action + " · " + page.shownName()
}

func (a *app) hasKnowledgePanel() bool {
	if a.pageList == knowledgePage {
		return a.knowledge.object != "" && singularKind[a.knowledge.section] != ""
	}
	return !a.offNote()
}

// Show organization updates beside Today when there is room.
func (a *app) showKnowledgePanel(width float32) bool {
	k := &a.knowledge
	if onIOS || a.chat.open || a.focusMode || len(a.pane) > 0 || k.hidden || (width < 1080 && !k.expanded) {
		return false
	}
	if !a.hasKnowledgePanel() {
		return false
	}
	if a.pageList == knowledgePage {
		return true
	}
	if a.journal {
		return true
	}
	return k.expanded || k.Automatic
}

func (a *app) observationIcon(tag, kind string) objectTile {
	tile := a.tagTile(tag, a.th.text2)
	if glyph := a.tagIconName(tag); glyph != "" && glyph == collectionIcons[kind] {
		switch kind {
		case "People":
			tile.svg = reiconSVG("user")
		case "References":
			tile.svg = reiconSVG("globe")
		}
	}
	return tile
}

// Group destinations by the thought that produced them. Two bullets
// filed under the same company retain separate evidence.
func (a *app) todayUpdates(c *ui.Context, src extraction) {
	th := a.th
	if len(src.Facts) == 0 {
		return
	}
	if !a.knowledge.currentSource(a.shown, src) {
		a.knowledgeHeading(c, "Last organized version")
	}
	for _, review := range []bool{false, true} {
		groups := map[string][]observation{}
		var quotes []string
		for _, f := range src.Facts {
			if f.Skipped || (len(f.Candidates) > 0) != review {
				continue
			}
			if groups[f.Quote] == nil {
				quotes = append(quotes, f.Quote)
			}
			if !slices.ContainsFunc(groups[f.Quote], func(o observation) bool { return o.key() == f.key() }) {
				groups[f.Quote] = append(groups[f.Quote], f)
			}
		}
		if review && len(quotes) > 0 {
			a.knowledgeHeading(c, "Needs review")
		}
		for _, quote := range quotes {
			fill := pick(th.dark, th.background.Mix(th.text, .075), th.surface)
			ui.Column(c.Key(pick(review, "review/", "added/")+quote)).Padding(13, 14).Gap(6).Radius(17).Background(fill).Children(func() {
				title := a.readable(quote, 140, "")
				if title == "" {
					title = quote
				}
				listText().w(500).on(ui.Text(c, title)).TextColor(th.text)
				ui.Row(c).Wrap().Gap(4).AlignItems(ui.Center).Children(func() {
					if !review {
						tsCaption.w(400).on(ui.Text(c, "Added to")).TextColor(th.text2)
					}
					for _, f := range groups[quote] {
						destination := "#" + f.Name
						if f.Kind == "Tasks" {
							destination = "#Tasks"
							if due, err := time.Parse("2006-01-02", f.Due); err == nil {
								format := "Jan 2"
								if due.Year() != a.clock().Year() {
									format = "Jan 2, 2006"
								}
								destination += " · " + due.Format(format)
							}
						}
						label := "Added to " + destination
						if review {
							label = "Which " + f.Name + "?"
						}
						link := ui.Row(c.Key(f.key())).AlignItems(ui.Center).Gap(3).Padding(3, 4).Radius(6).Shrink(1).MinWidth(0).Transition(hoverMotion).Role(ui.RoleButton).Focusable().Cursor(ui.CursorPointer).Label(label)
						if link.Hovered() || link.Focused() {
							link.Background(th.hover)
						}
						link.Children(func() {
							if review {
								ui.Icon(c, reiconSVG("inbox")).Size(16, 16).TextColor(th.text2)
							} else {
								a.observationIcon(a.groupTag(f), f.Kind).element(c, 17)
							}
							tsUI.on(ui.Text(c, pick(review, label, destination))).TextColor(th.text).Shrink(1).MinWidth(0)
						})
						if link.Clicked() || link.Shortcut(0, ui.KeyEnter) || link.Shortcut(0, ui.KeySpace) {
							if review {
								a.browse("Review", f.reviewKey(a.shown.rel))
							} else if f.Kind == "Tasks" {
								a.openGroup("Tasks")
							} else {
								a.browse(f.Kind, f.key())
							}
							c.Invalidate()
						}
					}
				})
			})
		}
	}
}

func (f observation) reviewKey(rel string) string {
	return sourceHash([]byte(rel + "\x00" + f.key() + "\x00" + f.Quote))
}
