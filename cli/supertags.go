package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"grove/core"
)

// The supertag commands: list tags, list what has a tag, tag and untag a
// page, set a page's field, and move tags from first blocks to their
// pages. Each write keeps the page as it was in logseq/bak.

// tagArg reads a tag as typed: "Blog Post", "#idea" or "#[[Blog Post]]".
func tagArg(s string) (string, error) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "#"))
	if strings.HasPrefix(s, "[[") && strings.HasSuffix(s, "]]") {
		s = strings.TrimSpace(s[2 : len(s)-2])
	}
	if s == "" || strings.ContainsAny(s, "[]#\r\n") {
		return "", fmt.Errorf("not a tag name: %q", s)
	}
	return s, nil
}

func cmdTags(args []string) error {
	if err := need(args, 1, "tags <graph>"); err != nil {
		return err
	}
	g, err := core.LoadGraph(args[0])
	if err != nil {
		return err
	}
	return printJSON(g.Tags())
}

// cmdTagged lists what has a tag, with its fields; Field=value arguments
// keep only what matches them all, as a live query does.
func cmdTagged(args []string) error {
	if err := need(args, 2, "tagged <graph> <tag> [Field=value...]"); err != nil {
		return err
	}
	tag, err := tagArg(args[1])
	if err != nil {
		return err
	}
	g, err := core.LoadGraph(args[0])
	if err != nil {
		return err
	}
	type filter struct{ field, value string }
	var filters []filter
	for _, a := range args[2:] {
		field, value, ok := strings.Cut(a, "=")
		if !ok || strings.TrimSpace(field) == "" {
			return fmt.Errorf("filter %q: use Field=value", a)
		}
		filters = append(filters, filter{strings.TrimSpace(field), strings.TrimSpace(value)})
	}
	out := []core.Tagged{}
	for _, t := range g.Tagged(tag) {
		keep := true
		for _, f := range filters {
			value := ""
			for name, v := range t.Fields {
				if strings.EqualFold(name, f.field) {
					value = v
				}
			}
			keep = keep && core.SameFieldValue(value, f.value)
		}
		if keep {
			out = append(out, t)
		}
	}
	return printJSON(out)
}

// changePage rewrites a page with fn, keeping it as it was in logseq/bak
// first; a page fn leaves as it was is not written.
func changePage(dir, page string, fn func(doc *core.Document, g *core.Graph) error) (changed, error) {
	t, g, err := pageTarget(dir, page)
	if err != nil {
		return changed{}, err
	}
	path := filepath.Join(dir, filepath.FromSlash(t.file))
	out := changed{Page: t.name, File: t.file, Created: !t.exists}
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return out, err
	}
	doc := core.ParseBytes(old)
	if err := fn(doc, g); err != nil {
		return out, err
	}
	data := core.Serialize(doc)
	if string(data) == string(old) {
		out.Created = false
		return out, nil
	}
	if t.exists {
		if out.Backup, err = core.Backup(dir, t.file, old, now()); err != nil {
			return out, fmt.Errorf("not written: could not keep the page as it was: %w", err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return out, err
	}
	return out, core.WriteFileAtomic(path, data)
}

func cmdTag(args []string, add bool) error {
	usage := pick(add, "tag <graph> <page> <tag>", "untag <graph> <page> <tag>")
	if err := need(args, 3, usage); err != nil {
		return err
	}
	tag, err := tagArg(args[2])
	if err != nil {
		return err
	}
	out, err := changePage(args[0], args[1], func(doc *core.Document, g *core.Graph) error {
		if p := g.ByLower[strings.ToLower(tag)]; p != nil {
			tag = p.Name // as the tag's page spells it
		}
		if add {
			core.AddPageTag(doc, tag, g.TagFields(tag))
		} else if !core.RemovePageTag(doc, tag) {
			return fmt.Errorf("the page does not have the tag %q", tag)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return printJSON(out)
}

// cmdSet sets one of a page's fields. The page needs a tag that defines
// the field; an older page property of that name is set where it is.
func cmdSet(args []string) error {
	if err := need(args, 4, "set <graph> <page> <field> <value>"); err != nil {
		return err
	}
	field, value := strings.TrimSpace(args[2]), strings.TrimSpace(strings.Join(args[3:], " "))
	if field == "" || strings.ContainsAny(field, ":[]#\r\n") || strings.ContainsAny(value, "\r\n") {
		return fmt.Errorf("use a field name without :, brackets or #, and a value on one line")
	}
	out, err := changePage(args[0], args[1], func(doc *core.Document, g *core.Graph) error {
		if _, ok := core.HeaderField(doc, field); ok {
			core.SetPageField(doc, field, value)
			return nil
		}
		for _, tag := range core.ReadHeader(doc).Tags {
			for _, f := range g.TagFields(tag) {
				if strings.EqualFold(f.Name, field) {
					core.SetPageField(doc, f.Name, value)
					return nil
				}
			}
		}
		return fmt.Errorf("no tag of the page defines the field %q; grove tags lists each tag's fields", field)
	})
	if err != nil {
		return err
	}
	return printJSON(out)
}

// cmdMigrateTags lists the pages whose first block repeats the title with
// a tag, and with --apply makes those tags and fields the page's own.
func cmdMigrateTags(args []string) error {
	if err := need(args, 1, "migrate-tags <graph> [--apply]"); err != nil {
		return err
	}
	apply := len(args) > 1 && args[1] == "--apply"
	if len(args) > 1 && !apply {
		return fmt.Errorf("usage: grove migrate-tags <graph> [--apply]")
	}
	var plan *core.TagPlan
	var err error
	if apply {
		plan, err = core.ApplyPageTags(args[0], now())
	} else {
		plan, err = core.PlanPageTags(args[0])
	}
	if err != nil {
		return err
	}
	return printJSON(struct {
		Applied bool `json:"applied"`
		*core.TagPlan
	}{apply, plan})
}

func pick[T any](c bool, a, b T) T {
	if c {
		return a
	}
	return b
}
