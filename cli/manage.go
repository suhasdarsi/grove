package cli

import (
	"fmt"
	"strings"

	"grove/core"
)

// The commands that close gaps in what the grove command could do:
// rename a choice's option, list and restore deleted pages, and the
// favorites.

// cmdRenameOption renames a choice field's option in the tag's
// definition and every note's value of it (core.RenameOption);
// --definition-only leaves the notes.
func cmdRenameOption(args []string) error {
	const usage = "rename-option <graph> <tag> <field> <from> <to> [--definition-only]"
	notes := true
	var rest []string
	for _, a := range args {
		if a == "--definition-only" {
			notes = false
			continue
		}
		rest = append(rest, a)
	}
	if len(rest) != 5 {
		return fmt.Errorf("usage: grove %s", usage)
	}
	tag, err := tagArg(rest[1])
	if err != nil {
		return err
	}
	res, err := core.RenameOption(rest[0], tag, rest[2], rest[3], rest[4], notes, now())
	if err != nil {
		printJSON(res)
		return err
	}
	return printJSON(res)
}

// savedViews says why a rename from the command leaves the app's saved
// views: they are the app's settings, not the notes.
const savedViews = "not updated: a tag's saved sort and group are the app's settings, not the notes; renaming in the app carries them"

// cmdRenameField renames a tag's field in its definition, every note's
// line of it and the tag's live queries naming it
// (core.PlanFieldRename, ApplyFieldRename); --dry-run counts and writes
// nothing.
func cmdRenameField(args []string) error {
	const usage = "rename-field <graph> <tag> <old> <new> [--dry-run]"
	dry := false
	var rest []string
	for _, a := range args {
		if a == "--dry-run" {
			dry = true
			continue
		}
		rest = append(rest, a)
	}
	if len(rest) != 4 {
		return fmt.Errorf("usage: grove %s", usage)
	}
	tag, err := tagArg(rest[1])
	if err != nil {
		return err
	}
	plan, err := core.PlanFieldRename(rest[0], tag, rest[2], rest[3])
	if err != nil {
		return err
	}
	if dry {
		return printJSON(struct {
			core.FieldRenamePlan
			DryRun     bool   `json:"dry_run"`
			SavedViews string `json:"saved_views"`
		}{plan, true, savedViews})
	}
	res, err := core.ApplyFieldRename(plan, now())
	out := struct {
		core.FieldRename
		SavedViews string `json:"saved_views"`
	}{res, savedViews}
	if err != nil {
		printJSON(out)
		return err
	}
	return printJSON(out)
}

// cmdRecycled lists the deleted pages in grove/.recycle.
func cmdRecycled(args []string) error {
	if err := need(args, 1, "recycled <graph>"); err != nil {
		return err
	}
	list, err := core.ListRecycled(args[0])
	if err != nil {
		return err
	}
	return printJSON(list)
}

// cmdRestore puts a deleted page back where it was.
func cmdRestore(args []string) error {
	const usage = "restore <graph> <recycled file> [--as <page name>]"
	as := ""
	if len(args) == 4 && args[2] == "--as" {
		as, args = args[3], args[:2]
	}
	if len(args) != 2 {
		return fmt.Errorf("usage: grove %s", usage)
	}
	to, err := core.Restore(args[0], args[1], as)
	if err != nil {
		return err
	}
	g, err := core.LoadGraph(args[0])
	page := ""
	if err == nil {
		for _, p := range g.Pages {
			if p.File == to {
				page = p.Name
			}
		}
	}
	return printJSON(map[string]string{"restored": to, "page": page}) // the name it is under now
}

// cmdPurge deletes deleted pages for good: one file of grove/.recycle (as
// grove recycled names it), or --all; --dry-run lists what would go and
// removes nothing. Nothing outside grove/.recycle is touched.
func cmdPurge(args []string) error {
	const usage = "usage: grove purge <graph> <recycled file>|--all [--dry-run]"
	var rest []string
	all, dry := false, false
	for _, a := range args {
		switch a {
		case "--all":
			all = true
		case "--dry-run":
			dry = true
		default:
			rest = append(rest, a)
		}
	}
	if len(rest) != pick(all, 1, 2) {
		return fmt.Errorf("%s", usage)
	}
	var files []string
	if !all {
		files = rest[1:]
	}
	gone, err := core.Purge(rest[0], files, all, dry)
	if err != nil && len(gone) == 0 { // refused, or the first failed: nothing went
		return err
	}
	if perr := printJSON(struct {
		Purged []string `json:"purged"`
		DryRun bool     `json:"dry_run"`
	}{gone, dry}); perr != nil {
		return perr
	}
	return err
}

// cmdFavorites lists the favorites, or adds or removes one.
func cmdFavorites(args []string) error {
	const usage = "favorites <graph> [add|remove <page>]"
	if len(args) != 1 && len(args) != 3 {
		return fmt.Errorf("usage: grove %s", usage)
	}
	if len(args) == 3 {
		name := strings.TrimSpace(args[2])
		if name == "" || (args[1] != "add" && args[1] != "remove") {
			return fmt.Errorf("usage: grove %s", usage)
		}
		err := core.UpdateConfig(args[0], func(c *core.Config) {
			var next []string
			for _, f := range c.Favorites {
				if !strings.EqualFold(f, name) {
					next = append(next, f)
				}
			}
			if args[1] == "add" {
				next = append(next, name)
			}
			c.Favorites = next
		})
		if err != nil {
			return err
		}
	}
	c, err := core.ReadConfig(args[0])
	if err != nil {
		return err
	}
	fav := c.Favorites
	if fav == nil {
		fav = []string{}
	}
	return printJSON(map[string][]string{"favorites": fav})
}
