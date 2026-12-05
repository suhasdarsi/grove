package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Settings › Library › Page tags: moves tags from a page's first block,
// where the page repeats its title to carry them, to the page itself
// (core/migrate.go). Preview lists what would change and what stays and
// why; only then does Convert write, keeping each file in logseq/bak.

func (a *app) pageTagsCard(c *ui.Context) {
	th := a.th
	a.card(c, "Page tags", func(row func(string, string, string, func()) ui.Element) {
		row("tag migration", "Move tags onto their pages",
			"Pages that start with a block repeating their title, with a tag and its fields under it, get that tag and those fields under the title instead. Each file it changes is kept in logseq/bak first.",
			func() {
				if a.tagPlan == nil && a.button(c, "preview tags", "Preview", false).Clicked() {
					a.previewPageTags()
					c.Invalidate()
				}
			})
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
							tsUI.on(ui.RichText(c.Key(t), supertagSpan("#"+t, th))).SingleLine()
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
			ui.Row(c.Key("tag plan actions")).Gap(8).Padding(8, 0, 0, 0).Children(func() {
				if len(plan.Convert) > 0 && a.button(c, "convert tags", fmt.Sprintf("Convert %d", len(plan.Convert)), true).Clicked() {
					a.applyPageTags()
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

// previewPageTags lists the conversion, from the files as they are with
// every edit saved.
func (a *app) previewPageTags() {
	a.flushEditing()
	plan, err := core.PlanPageTags(a.dir)
	if err != nil {
		a.notice = "Could not read the pages: " + err.Error()
		return
	}
	a.tagPlan = plan
}

// applyPageTags converts the pages, then takes in the new files.
func (a *app) applyPageTags() {
	a.flushEditing()
	if a.editing != nil { // nothing typed may win over the converted files
		a.stopEditing()
	}
	a.typing = false
	plan, err := core.ApplyPageTags(a.dir, a.clock())
	a.applyScan(scanGraph(a.dir, a.g.dateFmt), a.clock())
	a.version++
	a.tagPlan = nil
	if err != nil {
		a.notice = "Stopped converting: " + err.Error()
		return
	}
	n := len(plan.Convert)
	a.notice = fmt.Sprintf("Converted %d %s; the files as they were are in logseq/bak.", n, pick(n == 1, "page", "pages"))
}
