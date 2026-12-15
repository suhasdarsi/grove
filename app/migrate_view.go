package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Settings › Library › Page tags: moves tags from a page's first block,
// where the page repeats its title to carry them, to the page itself
// (core/migrate.go). Preview lists what would change and what stays and
// why; only then does Convert write, keeping each file in grove/bak.

func (a *app) pageTagsCard(c *ui.Context) {
	th := a.th
	switch a.tagConverting { // Convert runs on the UI thread, so nothing else writes meanwhile; the frame before says why the window waits
	case 1:
		a.tagConverting = 2
		c.After(30 * time.Millisecond)
	case 2:
		a.tagConverting = 0
		a.applyPageTags()
	}
	a.card(c, "Page tags", func(row settingRow) {
		row("tag migration", "Move tags onto their pages",
			"Pages that start with a block repeating their title, with a tag and its fields under it, get that tag and those fields under the title instead. Each file it changes is kept in grove/bak first.",
			func() {
				if a.tagPlan == nil && a.tagResult == nil && a.button(c, "preview tags", "Preview", false).Clicked() {
					a.previewPageTags()
					c.Invalidate()
				}
			})
		if a.tagResult != nil {
			a.tagResultView(c, a.tagResult)
			return
		}
		plan := a.tagPlan
		if plan == nil {
			return
		}
		ui.Column(c.Key("tag plan")).Padding(0, 14, 12, 14).Gap(6).Children(func() {
			if len(plan.Convert) == 0 {
				tsUI.on(ui.Text(c, "Nothing to convert.")).TextColor(th.text)
			} else {
				tsUI.w(600).on(ui.Text(c, fmt.Sprintf("Will convert %d %s", len(plan.Convert), pick(len(plan.Convert) == 1, "page", "pages")))).TextColor(th.text)
			}
			for i, m := range plan.Convert {
				ui.Column(c.Key(i)).Gap(1).Padding(2, 0).Children(func() {
					ui.Row(c).Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
						tsUI.on(ui.Text(c, m.Page)).TextColor(th.text)
						for _, t := range m.Tags {
							tsUI.on(a.tagLabel(c.Key(t), t, tsUI.size)).SingleLine()
						}
					})
					var fields []string
					for _, f := range m.Fields {
						fields = append(fields, f.Name+": "+pick(f.Value == "", "—", f.Value))
					}
					detail := "Removes the block “" + m.Removed + "”"
					if len(fields) > 0 {
						detail += "; fields " + strings.Join(fields, ", ")
					}
					tsCaption.on(ui.Text(c, detail)).TextColor(th.text2)
				})
			}
			if len(plan.Skip) > 0 {
				tsUI.w(600).on(ui.Text(c, fmt.Sprintf("Leaves %d as %s", len(plan.Skip), pick(len(plan.Skip) == 1, "it is", "they are")))).
					TextColor(th.text).Padding(8, 0, 0, 0)
				for i, s := range plan.Skip {
					ui.Row(c.Key(fmt.Sprint("skip ", i))).Gap(8).Children(func() {
						tsUI.on(ui.Text(c, s.Page)).TextColor(th.text).Shrink(0).MaxWidth(240)
						tsCaption.on(ui.Text(c, s.Reason)).TextColor(th.text2).Grow(1).Shrink(1).MinWidth(0)
					})
				}
			}
			if a.tagConverting > 0 {
				tsUI.w(600).on(ui.Text(c.Key("tag converting"), fmt.Sprintf("Converting %d %s… Grove waits until it is done.", len(plan.Convert), pick(len(plan.Convert) == 1, "page", "pages")))).
					TextColor(th.text).Padding(8, 0, 0, 0)
				return
			}
			ui.Row(c.Key("tag plan actions")).Gap(8).Padding(8, 0, 0, 0).Children(func() {
				if len(plan.Convert) > 0 && a.button(c, "convert tags", fmt.Sprintf("Convert %d", len(plan.Convert)), true).Clicked() {
					a.tagConverting = 1
					c.Invalidate()
				}
				if a.button(c, "close tag plan", pick(len(plan.Convert) > 0, "Cancel", "Done"), false).Clicked() {
					a.tagPlan = nil
					c.Invalidate()
				}
			})
		})
	})
}

// tagResultView is what Convert did: every page the preview listed is
// converted (with its backup), skipped (and why), failed, or untouched.
func (a *app) tagResultView(c *ui.Context, r *core.TagResult) {
	th := a.th
	ui.Column(c.Key("tag result")).Padding(0, 14, 12, 14).Gap(6).Children(func() {
		group := func(key, title string, n int, rows func(row func(page, detail string))) {
			if n == 0 {
				return
			}
			tsUI.w(600).on(ui.Text(c.Key(key), fmt.Sprintf("%s %d %s", title, n, pick(n == 1, "page", "pages")))).TextColor(th.text).Padding(4, 0, 0, 0)
			i := 0
			rows(func(page, detail string) {
				ui.Row(c.Key(fmt.Sprint(key, i))).Gap(8).Children(func() {
					tsUI.on(ui.Text(c, page)).TextColor(th.text).Shrink(0).MaxWidth(240)
					tsCaption.on(ui.Text(c, detail)).TextColor(th.text2).Grow(1).Shrink(1).MinWidth(0)
				})
				i++
			})
		}
		group("converted", "Converted", len(r.Converted), func(row func(string, string)) {
			for _, m := range r.Converted {
				row(m.Page, "as it was: "+m.Backup)
			}
		})
		group("skipped", "Skipped", len(r.Skipped), func(row func(string, string)) {
			for _, s := range r.Skipped {
				row(s.Page, s.Reason)
			}
		})
		group("failed", "Failed", len(r.Failed), func(row func(string, string)) {
			for _, f := range r.Failed {
				row(f.Page, f.Error+pick(f.Backup == "", "", "; as it was: "+f.Backup))
			}
		})
		group("untouched", "Not tried", len(r.Untouched), func(row func(string, string)) {
			for _, m := range r.Untouched {
				row(m.Page, "left as it is, after the failure")
			}
		})
		if len(r.Converted)+len(r.Skipped)+len(r.Failed)+len(r.Untouched) == 0 {
			tsUI.on(ui.Text(c, "Nothing was converted.")).TextColor(th.text)
		}
		ui.Row(c.Key("tag result actions")).Gap(8).Padding(8, 0, 0, 0).Children(func() {
			if a.button(c, "close tag result", "Done", false).Clicked() {
				a.tagResult = nil
				c.Invalidate()
			}
		})
	})
}

// previewPageTags lists the conversion, from the files as they are with
// every edit saved; it refuses while an edit could not be saved, as the
// files would not be what the outline shows.
func (a *app) previewPageTags() {
	if err := a.leaveForFiles(); err != nil {
		a.notice = "Not previewed: " + err.Error()
		return
	}
	plan, err := core.PlanPageTags(a.dir)
	if err != nil {
		a.notice = "Could not read the pages: " + err.Error()
		return
	}
	a.tagPlan, a.tagResult = plan, nil
}

// applyPageTags converts the pages the preview listed, those only, each
// only if its file is still what the preview read; then takes in the new
// files. Nothing is converted while a save is failed or pending.
func (a *app) applyPageTags() {
	plan := a.tagPlan
	if plan == nil {
		return
	}
	if err := a.leaveForFiles(); err != nil { // nothing typed may win over the converted files
		a.notice = "Not converted: " + err.Error()
		return
	}
	for _, p := range a.g.byName {
		if p.unsaved() {
			a.notice = fmt.Sprintf("Not converted: %q has edits not yet saved.", p.name)
			return
		}
	}
	res, err := core.ApplyPageTags(a.dir, plan, a.clock())
	a.applyScan(scanGraph(a.dir, a.g.dateFmt), a.clock())
	a.version++
	a.tagPlan = nil
	if err != nil {
		a.notice = "Could not convert: " + err.Error()
		return
	}
	a.tagResult = res
	n := len(res.Converted)
	a.notice = fmt.Sprintf("Converted %d %s; the files as they were are in grove/bak.", n, pick(n == 1, "page", "pages"))
	if err := res.Err(); err != nil {
		a.notice = fmt.Sprintf("Converted %d, then %v. Settings lists what was and wasn't converted.", n, err)
	}
}
