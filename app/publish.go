package main

import (
	"crypto/rand"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// A site belongs to one local library. Credentials and rendered notes are
// deliberately outside preferences and never go into the library.
type publishSite struct {
	Title        string
	Introduction string
	Worker       string
	Account      string
	URL          string
	Selection    map[string]bool
	Live         map[string]string
}

type publishResult struct {
	url string
	err error
}
type publishState struct {
	site                  publishSite
	query, token, message string
	offset                int
	onlySelected          bool
	review                *siteSnapshot
	preview               string
	pending               chan publishResult
}

func (a *app) initPublish() {
	p := &a.publish
	if p.site.Worker != "" {
		return
	}
	p.site = a.prefs.Sites[a.dir]
	if p.site.Worker == "" {
		var id [8]byte
		rand.Read(id[:])
		p.site.Worker = fmt.Sprintf("grove-%x", id)
		p.site.Title = "Field notes"
	}
	p.site.Selection = maps.Clone(p.site.Selection)
	if p.site.Selection == nil {
		p.site.Selection = map[string]bool{}
	}
}

func (a *app) savePublish() {
	if a.prefs.Sites == nil {
		a.prefs.Sites = map[string]publishSite{}
	}
	site := a.publish.site
	site.Selection = maps.Clone(site.Selection)
	a.prefs.Sites[a.dir] = site
	a.saveSettings()
}

func (a *app) publishNote(page *pageState) {
	a.openSettingsAt("Publish")
	a.initPublish()
	p := &a.publish
	if p.pending != nil {
		return
	}
	p.discardPreview()
	p.review = nil
	p.offset = 0
	p.onlySelected = false
	p.query = page.shownName()
	p.message = ""
	p.site.Selection[page.rel] = true
}

func (p *publishState) discardPreview() {
	if p.preview != "" {
		// Only files under the snapshot's own freshly created temporary folder.
		os.RemoveAll(filepath.Dir(p.preview))
		p.preview = ""
	}
}

func (a *app) publishTick(c *ui.Context) {
	p := &a.publish
	if !a.settingsOpen || a.settingsIndex || a.settingsTab != "Publish" {
		p.token = ""
		if p.pending == nil {
			p.discardPreview()
			p.review = nil
		}
	}
	if p.pending == nil {
		return
	}
	select {
	case res := <-p.pending:
		p.pending = nil
		if res.err != nil {
			p.message = res.err.Error()
			return
		}
		p.site.Live = p.review.published
		p.site.URL = res.url
		p.message = "Published " + plural(len(p.site.Live), "note") + " to Cloudflare."
		p.discardPreview()
		p.review = nil
		p.query = ""
		p.offset = 0
		a.savePublish()
		c.Invalidate()
	default:
		c.After(150 * time.Millisecond)
	}
}

func (a *app) publishInput(c *ui.Context, label string, value *string, password bool) {
	th := a.th
	ui.Row(c.Key(label)).Height(a.controlHeight(38)).PaddingX(11).Gap(7).Radius(7).Border(1, th.border).Background(th.surface).AlignItems(ui.Center).Children(func() {
		input := ui.TextInputBase(c.Key("input"), value).Label(label).Placeholder(label).Font(uiFace).FontSize(listText().size).LineHeight(listText().lh()).
			Grow(1).MinWidth(0).TextColor(th.text).CaretColor(th.accent).SelectionColor(th.textSel).PlaceholderColor(th.text2)
		if password {
			input.Password()
		}

	})
}

func (a *app) publishButton(c *ui.Context, label string, primary bool) bool {
	b := a.button(c, label, label, primary).Role(ui.RoleButton).Label(label).Focusable()
	if primary {
		fill := a.th.accent
		if b.Hovered() || b.Focused() {
			fill = fill.Mix(a.th.text, 0.14)
		}
		b.Background(fill).TextColor(a.th.surface).Padding(8, 13)
	}
	return b.Clicked() || b.Shortcut(0, ui.KeyEnter) || b.Shortcut(0, ui.KeySpace)
}

func (a *app) publishPage(c *ui.Context) {
	a.initPublish()
	p := &a.publish
	th := a.th
	if p.pending != nil {
		listText().on(ui.Text(c, "Publishing to Cloudflare…")).TextColor(th.text)
		tsUI.on(ui.Text(c, "Keep Grove open until the upload finishes.")).TextColor(th.text2)
		return
	}
	if p.message != "" {
		tsUI.on(ui.Text(c, p.message)).Padding(10).Radius(7).Background(th.hover).TextColor(th.text)
	}
	if p.review != nil {
		a.publishReview(c)
		return
	}
	if p.site.URL != "" {
		ui.Row(c.Key("live")).Wrap().Gap(6).AlignItems(ui.Center).Children(func() {
			if a.publishButton(c, "Open site", false) {
				openExternal(p.site.URL)
			}
			if a.publishButton(c, "Copy site link", false) {
				c.WriteClipboard(p.site.URL)
			}
			tsCaption.on(ui.Text(c, plural(len(p.site.Live), "live note"))).TextColor(th.text2)
			if len(p.site.Live) > 0 {
				a.button(c, "live links", "Copy note link", false).Menu(func(m *ui.Menu) {
					paths := slices.Sorted(maps.Keys(p.site.Live))
					for _, rel := range paths {
						if m.Item(p.site.Live[rel]).ID(rel).Chosen() {
							c.WriteClipboard(p.site.URL + "/" + noteURL(rel))
						}
					}
				})
			}
		})
	}
	tsUI.on(ui.Text(c, "Choose individual notes for a public website. Review the site before anything leaves this device.")).TextColor(th.text2)
	tsCaption.on(ui.Text(c, "Site title")).TextColor(th.text).Padding(9, 0, 0, 0)
	a.publishInput(c, "Site title", &p.site.Title, false)
	a.publishInput(c, "Site introduction (optional)", &p.site.Introduction, false)
	ui.Row(c.Key("selection")).Wrap().Gap(6).Padding(12, 0, 2, 0).AlignItems(ui.Center).Children(func() {
		listText().w(600).on(ui.Text(c, itoa(len(p.site.Selection))+" selected")).TextColor(th.text).Grow(1)
		if (p.onlySelected || len(p.site.Selection) > 0) && a.publishButton(c, pick(p.onlySelected, "All notes", "Selected only"), false) {
			p.onlySelected = !p.onlySelected
			p.query = ""
			p.offset = 0
			c.Invalidate()
		}
		if len(p.site.Selection) > 0 && a.publishButton(c, "Clear selection", false) {
			clear(p.site.Selection)
			p.onlySelected = false
			p.offset = 0
			c.Invalidate()
		}
	})
	before := p.query
	a.filterInput(c, &p.query, "Find a note", "Find a note", "Clear search")
	if before != p.query {
		p.offset = 0
	}
	query := strings.ToLower(strings.TrimSpace(p.query))
	var matched []*pageState
	missing := maps.Clone(p.site.Selection)
	for _, page := range a.fileList() {
		delete(missing, page.rel)
		if p.onlySelected && !p.site.Selection[page.rel] {
			continue
		}
		if query == "" || strings.Contains(strings.ToLower(page.shownName()), query) || strings.Contains(strings.ToLower(page.name), query) {
			matched = append(matched, page)
		}
	}
	if len(missing) > 0 {
		for rel := range missing {
			delete(p.site.Selection, rel)
		}
		p.message = "Missing notes were deselected. Review removals before publishing."
		c.Invalidate()
	}
	const batch = 7
	if p.offset >= len(matched) {
		p.offset = 0
	}
	end := min(len(matched), p.offset+batch)
	ui.Column(c.Key("notes")).Background(th.panelFill()).Radius(12).Padding(4).Children(func() {
		if len(matched) == 0 {
			a.emptyResult(c, "search", pick(p.onlySelected && len(p.site.Selection) == 0, "No notes selected. Choose All notes to browse.", "No matching notes"))
		}
		for _, page := range matched[p.offset:end] {
			selected := p.site.Selection[page.rel]
			row := ui.Row(c.Key(page.rel)).Transition(hoverMotion).Height(a.controlHeight(36)).AlignItems(ui.Center).Gap(9).PaddingX(10).Radius(6).
				Cursor(ui.CursorPointer).Role(ui.RoleCheckBox).Checked(selected).Focusable().Label("Include " + page.shownName())
			if row.Hovered() || row.Focused() {
				row.Background(th.hover)
			}
			row.Children(func() {
				iconEl(c, pick(selected, "square-check-big", "square"), pick(selected, th.link, th.text3))
				if page.journal() {
					iconEl(c, "calendar", th.text2)
				}
				listText().on(ui.Text(c, page.shownName())).TextColor(th.text).SingleLine().Grow(1).Shrink(1).MinWidth(0).Tooltip(page.shownName())
				if _, live := p.site.Live[page.rel]; live {
					tsCaption.on(ui.Text(c, pick(selected, "Live", "Remove"))).TextColor(pick(selected, th.link, th.canceledText))
				}
			})
			if row.Clicked() || row.Shortcut(0, ui.KeySpace) {
				if selected {
					delete(p.site.Selection, page.rel)
				} else {
					p.site.Selection[page.rel] = true
				}
				p.message = ""
				c.Invalidate()
			}
		}
	})
	ui.Row(c.Key("actions")).AlignItems(ui.Center).Wrap().Gap(6).Padding(6, 0).Children(func() {
		if len(matched) > batch {
			if p.offset > 0 && a.iconButton(c, "previous", "chevron-left", "Previous notes", true).Clicked() {
				p.offset -= batch
				c.Invalidate()
			}
			tsCaption.on(ui.Text(c, fmt.Sprintf("%d–%d of %d", p.offset+1, end, len(matched)))).TextColor(th.text2)
			if end < len(matched) && a.iconButton(c, "next", "chevron-right", "Next notes", true).Clicked() {
				p.offset = end
				c.Invalidate()
			}
		}
		ui.Box(c).Grow(1)
		if (len(p.site.Selection) > 0 || len(p.site.Live) > 0) && a.publishButton(c, "Review site", true) {
			a.reviewPublish()
			c.Invalidate()
		}
	})
}

func (a *app) reviewPublish() {
	p := &a.publish
	p.site.Title = strings.TrimSpace(p.site.Title)
	if p.site.Title == "" {
		p.message = "Give the site a title."
		return
	}
	if len(p.site.Selection) == 0 && len(p.site.Live) == 0 {
		p.message = "Select at least one note."
		return
	}
	snapshot, err := a.buildSite(p.site.Title, p.site.Introduction, p.site.Selection)
	if err != nil {
		p.message = err.Error()
		return
	}
	p.review = snapshot
	p.message, p.preview, p.token = "", "", ""
	a.savePublish()
}

func (a *app) publishReview(c *ui.Context) {
	p := &a.publish
	s := p.review
	th := a.th
	if a.publishButton(c, "‹ Edit selection", false) {
		p.discardPreview()
		p.review = nil
		p.token = ""
		p.message = ""
		c.Invalidate()
		return
	}
	sectionTitle().on(ui.Text(c, p.site.Title)).TextColor(th.text).Padding(8, 0, 0, 0)
	if p.site.Introduction != "" && len(s.notes) > 0 {
		listText().on(ui.Text(c, p.site.Introduction)).TextColor(th.text)
	}
	tsUI.on(ui.Text(c, "All selected text, including collapsed blocks and code, will be public. Page metadata, templates and blocks marked private:: true are excluded. Check the preview for sensitive text.")).TextColor(th.text2)
	if s.hidden > 0 {
		tsUI.on(ui.Text(c, plural(s.hidden, "private link")+" hidden in this version.")).TextColor(th.text2)
	}
	var removed []string
	for rel, title := range p.site.Live {
		if _, ok := s.published[rel]; !ok {
			removed = append(removed, title)
		}
	}
	slices.Sort(removed)
	ui.Column(c.Key("summary")).Transition(surfaceMotion).Gap(5).Padding(12).Radius(12).Background(th.panelFill()).Children(func() {
		tsCaption.on(ui.Text(c, plural(len(s.notes), "public note"))).TextColor(th.text2)
		for _, n := range s.notes {
			listText().on(ui.Text(c, n.Title)).TextColor(th.text)
		}
		if len(removed) > 0 {
			tsCaption.on(ui.Text(c, "Remove from the live site")).TextColor(th.canceledText)
			for _, name := range removed {
				listText().on(ui.Text(c, name)).TextColor(th.text)
			}
		}
	})
	if !onIOS {
		ui.Row(c.Key("local")).Wrap().Gap(8).Padding(4, 0).Children(func() {
			if a.publishButton(c, "Preview locally", false) {
				var err error
				if p.preview == "" {
					p.preview, err = s.write("")
				}
				if err == nil {
					err = mygo.Shell.OpenPath(p.preview)
				}
				if err != nil {
					p.message = err.Error()
				}
			}
			if a.publishButton(c, "Export folder", false) {
				home, err := os.UserHomeDir()
				if err == nil {
					var index string
					index, err = s.write(filepath.Join(home, "Downloads"))
					if err == nil {
						p.message = "Exported to " + filepath.Dir(index)
						if a.reveal != nil {
							a.reveal(index)
						}
					}
				}
				if err != nil {
					p.message = err.Error()
				}
				c.Invalidate()
			}
		})
	}
	listText().w(600).on(ui.Text(c, "Cloudflare")).Padding(10, 0, 0, 0).TextColor(th.text)
	if p.site.URL == "" {
		tsUI.on(ui.Text(c, "Create a dedicated static site named "+p.site.Worker+" on your workers.dev subdomain.")).TextColor(th.text2)
		a.publishInput(c, "Cloudflare account ID", &p.site.Account, false)
	} else {
		tsUI.on(ui.Text(c, "Replace the public site at "+p.site.URL+". Previous copies may still exist in caches or deployment history.")).TextColor(th.text2)
	}
	tsUI.on(ui.Text(c, "Use an API token with Workers Scripts edit access for this account. Grove never saves it.")).TextColor(th.text2)
	a.publishInput(c, "Cloudflare API token", &p.token, true)
	ui.Row(c.Key("deploy")).Wrap().Gap(8).AlignItems(ui.Center).Padding(6, 0).Children(func() {
		if a.publishButton(c, pick(len(s.notes) == 0, "Unpublish all notes", "Publish to Cloudflare"), true) {
			a.startPublish()
			c.Invalidate()
		}
		if a.publishButton(c, "Find account ID ↗", false) {
			openExternal("https://developers.cloudflare.com/fundamentals/account/find-account-and-zone-ids/")
		}
		if a.publishButton(c, "Create API token ↗", false) {
			openExternal("https://dash.cloudflare.com/profile/api-tokens")
		}
	})
}
