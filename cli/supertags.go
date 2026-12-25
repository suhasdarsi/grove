package cli

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"grove/core"
	"grove/reicon"
)

// The supertag commands: list tags, list what has a tag, tag and untag a
// page, set a page's field, and move tags from first blocks to their
// pages. Each write keeps the page as it was in grove/bak.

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
	cfg, _ := core.ReadConfig(args[0])
	defs := g.TagFields(tag)
	blocks := g.BlockByID()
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
			def := core.Field{Name: f.field}
			if d, ok := fieldDef(defs, f.field); ok {
				def = d
			}
			if def.TypeOf() == core.TypeRef {
				keep = keep && def.MatchRef(value, f.value, cfg.Format(), blocks)
			} else {
				keep = keep && def.MatchValue(value, f.value, cfg.Format())
			}
		}
		if keep {
			out = append(out, t)
		}
	}
	return printJSON(out)
}

// changePage writes a page with what edit makes of its bytes (nil for
// a page with no file yet), the one way every grove write goes: the page
// as it was is kept in grove/bak first, and nothing is written if the
// file changed since it was read (core.WriteBacked). A page edit leaves
// as it was is not written at all.
func changePage(dir string, t target, edit func(old []byte) ([]byte, error)) (changed, error) {
	path := filepath.Join(dir, filepath.FromSlash(t.file))
	out := changed{Page: t.name, File: t.file, Created: !t.exists}
	var old []byte
	if beforeRead != nil {
		beforeRead()
	}
	if t.exists {
		var err error
		if old, err = os.ReadFile(path); err != nil {
			return out, err
		}
	}
	data, err := edit(old)
	if err != nil {
		return out, err
	}
	if t.exists && string(data) == string(old) {
		return out, nil
	}
	out.Backup, err = core.WriteBacked(dir, t.file, old, t.exists, data, now())
	if errors.Is(err, core.ErrChanged) {
		return out, fmt.Errorf("%s changed while grove was writing it; nothing written, read it again", t.file)
	}
	if err != nil {
		return out, fmt.Errorf("not written: %w", err)
	}
	return out, nil
}

// changeDoc is changePage for an edit of the parsed page.
func changeDoc(dir, page string, edit func(doc *core.Document, g *core.Graph) error) (changed, error) {
	t, g, err := pageTarget(dir, page)
	if err != nil {
		return changed{}, err
	}
	return changePage(dir, t, func(old []byte) ([]byte, error) {
		doc := core.ParseBytes(old)
		if err := edit(doc, g); err != nil {
			return nil, err
		}
		return core.Serialize(doc), nil
	})
}

func cmdTag(args []string, add bool) error {
	usage := pick(add, "tag <graph> <page> <tag>", "untag <graph> <page> <tag>")
	if err := need(args, 3, usage); err != nil {
		return err
	}
	if len(args) > 3 {
		return fmt.Errorf("usage: grove %s (quote a tag or page with spaces)", usage)
	}
	tag, err := tagArg(args[2])
	if err != nil {
		return err
	}
	var adopted []string
	out, err := changeDoc(args[0], args[1], func(doc *core.Document, g *core.Graph) error {
		if err := g.Unambiguous(tag); err != nil { // its fields would be one file's of two
			return err
		}
		if p := g.ByLower[strings.ToLower(tag)]; p != nil {
			tag = p.Name // as the tag's page spells it
		}
		chk := g.CheckFields() // and so would any other tag's the page reads
		if add {
			added, took, err := core.AddPageTagAdopting(doc, tag, chk.Fields)
			adopted = took
			if p := g.ByLower[strings.ToLower(tag)]; err == nil && added && p != nil && p.HasFile {
				core.AddStarter(doc, nil, core.Starter(&core.Document{Blocks: p.Top}))
			}
			return cmp.Or(chk.Err, err)
		}
		had, err := core.RemovePageTag(doc, tag, chk.Fields)
		if chk.Err != nil {
			return chk.Err
		}
		if err == nil && !had {
			return fmt.Errorf("the page does not have the tag %q", tag)
		}
		return err
	})
	if err != nil {
		return err
	}
	if !add || adopted == nil {
		return printJSON(out)
	}
	// Header lines that were text and are fields of the new tag now, by
	// the rule: say so, for the owner.
	return printJSON(struct {
		changed
		Adopted []string `json:"became_fields"`
	}{out, adopted})
}

// cmdTagIcon sets the icon a tag's page names (none takes it off),
// making the tag's page when there is none. Only the icon's line changes.
func cmdTagIcon(args []string) error {
	const usage = "tag-icon <graph> <tag> <icon|none>"
	if err := need(args, 3, usage); err != nil {
		return err
	}
	if len(args) > 3 {
		return fmt.Errorf("usage: grove %s (quote a tag with spaces)", usage)
	}
	tag, err := tagArg(args[1])
	if err != nil {
		return err
	}
	name := strings.ToLower(strings.TrimSpace(args[2]))
	if name == "" {
		return fmt.Errorf("no icon given: name one of Grove's icons, or none")
	}
	if name == "none" {
		name = ""
	}
	if name != "" && !reicon.Has(name) {
		var like []string
		for _, ic := range reicon.Search(name) {
			if len(like) < 8 {
				like = append(like, ic.Name)
			}
		}
		if len(like) == 0 {
			return fmt.Errorf("no icon %q in Grove's set; try a simpler word such as book or star", args[2])
		}
		return fmt.Errorf("no icon %q; did you mean %s", args[2], strings.Join(like, ", "))
	}
	t, err := tagTarget(args[0], tag)
	if err != nil {
		return err
	}
	type result struct {
		changed
		Icon string `json:"icon"`
	}
	// The edit is made from, and checked against, one read of the file.
	out, err := changePage(args[0], t, func(old []byte) ([]byte, error) {
		doc := core.ParseBytes(old)
		did, err := core.SetTagIcon(doc, name)
		if err != nil {
			return nil, err
		}
		if !did {
			return nil, errUnchanged
		}
		return core.Serialize(doc), nil
	})
	if errors.Is(err, errUnchanged) { // nothing to write: no file made, none touched
		return printJSON(result{changed{Page: t.name, File: t.file}, name})
	}
	if err != nil {
		return err
	}
	return printJSON(result{out, name})
}

// cmdTagColor sets the colour a tag's page names: one of core.TagColors,
// none (drawn in the text colour), or default (the line taken off: the
// tag's hashed colour again). It makes the tag's page when there is none;
// only the colour's line changes.
func cmdTagColor(args []string) error {
	const usage = "tag-color <graph> <tag> <color|none|default>"
	if err := need(args, 3, usage); err != nil {
		return err
	}
	if len(args) > 3 {
		return fmt.Errorf("usage: grove %s (quote a tag with spaces)", usage)
	}
	tag, err := tagArg(args[1])
	if err != nil {
		return err
	}
	name := strings.ToLower(strings.TrimSpace(args[2]))
	if name == "" {
		return fmt.Errorf("no colour given: one of %s, none or default", strings.Join(core.TagColors, ", "))
	}
	if name == "default" {
		name = ""
	}
	if name != "" && !core.ValidTagColor(name) {
		return fmt.Errorf("no colour %q; one of %s, none or default", args[2], strings.Join(core.TagColors, ", "))
	}
	t, err := tagTarget(args[0], tag)
	if err != nil {
		return err
	}
	type result struct {
		changed
		Color string `json:"color"`
	}
	shown := name
	if shown == "" {
		shown = core.DefaultTagColor(t.name)
	}
	out, err := changePage(args[0], t, func(old []byte) ([]byte, error) {
		doc := core.ParseBytes(old)
		did, err := core.SetTagColor(doc, name)
		if err != nil {
			return nil, err
		}
		if !did {
			return nil, errUnchanged
		}
		return core.Serialize(doc), nil
	})
	if errors.Is(err, errUnchanged) {
		return printJSON(result{changed{Page: t.name, File: t.file}, shown})
	}
	if err != nil {
		return err
	}
	return printJSON(result{out, shown})
}

// beforeRead runs before changePage reads the page: tests change the
// file there, as another program could.
var beforeRead func()

// errUnchanged is an edit that leaves the page as it is: nothing written.
var errUnchanged = errors.New("unchanged")

// tagTarget is a tag's own page: the page of that name, never a journal
// for "today" or a date, and never another page whose file name the
// tag's would be ("A___B" is the file of "A/B"): that is refused.
func tagTarget(dir, tag string) (target, error) {
	g, err := core.LoadGraph(dir)
	if err != nil {
		return target{}, err
	}
	if err := g.Unambiguous(tag); err != nil { // two files for the tag's page: neither is written
		return target{}, err
	}
	if p, ok := g.ByLower[strings.ToLower(tag)]; ok && p.HasFile {
		return target{p.Name, p.File, true}, nil
	}
	cfg, _ := core.ReadConfig(dir)
	file := core.PageFileFor(tag, cfg.Format())
	for _, p := range g.Pages {
		if p.HasFile && strings.EqualFold(p.File, file) {
			return target{}, fmt.Errorf("%s is the page %q, not the tag's page %q; nothing changed", p.File, p.Name, tag)
		}
	}
	if _, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(file))); err == nil {
		return target{}, fmt.Errorf("%s is there but is not a page Grove reads; nothing changed", file)
	}
	return target{tag, file, false}, nil
}

// fieldDef is the definition of the field name among defs.
func fieldDef(defs []core.Field, name string) (core.Field, bool) {
	for _, f := range defs {
		if strings.EqualFold(f.Name, name) {
			return f, true
		}
	}
	return core.Field{}, false
}

// cmdSet sets one of a page's fields: one a tag of the page defines, or
// an older property the page has. Bookkeeping (id::, collapsed::) is not
// a field. A value that does not fit the field's type is refused, saying
// what it takes; a choice is written as its option is spelled.
func cmdSet(args []string) error {
	if err := need(args, 4, "set <graph> <page> <field> <value>"); err != nil {
		return err
	}
	field, value := strings.TrimSpace(args[2]), strings.Join(args[3:], " ")
	cfg, _ := core.ReadConfig(args[0])
	out, err := changeDoc(args[0], args[1], func(doc *core.Document, g *core.Graph) error {
		chk := g.CheckFields() // a field's definition read from one file of two refuses
		for _, tag := range core.ReadHeader(doc, chk.Fields).Tags {
			def, ok := fieldDef(chk.Fields(tag), field)
			if chk.Err != nil {
				return chk.Err
			}
			if ok {
				// A reference given as the name of a page of its type is
				// written as a link to it; anything else, as given.
				if def.TypeOf() == core.TypeRef {
					if name, typed := g.TypedPage(value, def.From); typed {
						value = "[[" + name + "]]"
					}
				}
				v, fits := def.Fit(value, cfg.Format())
				if !fits {
					return def.Refusal(value, cfg.Format())
				}
				value = v
				break
			}
		}
		if chk.Err != nil {
			return chk.Err
		}
		_, err := core.SetPageField(doc, field, value, chk.Fields)
		if chk.Err != nil {
			return chk.Err
		}
		if err != nil && strings.Contains(err.Error(), "defines") {
			err = fmt.Errorf("%w; grove tags lists each tag's fields", err)
		}
		return err
	})
	if err != nil {
		return err
	}
	return printJSON(out)
}

// cmdMigrateTags previews moving tags from first blocks that repeat the
// page's title onto their pages; --apply <plan> converts exactly the
// pages a saved preview lists ("-" reads it from standard input), and
// prints what it converted, skipped, failed and left untouched, even when
// it stops on a failure.
func cmdMigrateTags(args []string) error {
	const usage = "usage: grove migrate-tags <graph> [--apply <plan.json>|-]"
	switch {
	case len(args) == 1:
		plan, err := core.PlanPageTags(args[0])
		if err != nil {
			return err
		}
		return printJSON(plan)
	case len(args) != 3 || args[1] != "--apply":
		return errors.New(usage + "; the plan is what grove migrate-tags <graph> printed")
	}
	var raw []byte
	var err error
	if args[2] == "-" {
		raw, err = io.ReadAll(stdin)
	} else {
		raw, err = os.ReadFile(args[2])
	}
	if err != nil {
		return err
	}
	var plan core.TagPlan
	if err := json.Unmarshal(raw, &plan); err != nil || plan.Convert == nil {
		return fmt.Errorf("not a plan grove migrate-tags printed: %v", err)
	}
	for _, m := range plan.Convert {
		if m.File == "" || len(m.SHA256) != 64 {
			return errors.New("not a plan grove migrate-tags printed: a page has no file or sha256")
		}
	}
	res, err := core.ApplyPageTags(args[0], &plan, now())
	if err != nil {
		return err
	}
	if err := printJSON(struct {
		Applied bool `json:"applied"`
		*core.TagResult
	}{true, res}); err != nil {
		return err
	}
	return res.Err()
}

func pick[T any](c bool, a, b T) T {
	if c {
		return a
	}
	return b
}

// cmdTagDelete deletes a tag: off every page and block that has it, then
// its definition (the page to grove/.recycle when that is all it holds).
// --remove-fields removes the fields only it defined from those notes
// too; --dry-run prints the same result and writes nothing.
func cmdTagDelete(args []string) error {
	const usage = "tag-delete <graph> <tag> [--dry-run] [--remove-fields]"
	var rest []string
	dry, fields := false, false
	for _, a := range args {
		switch a {
		case "--dry-run":
			dry = true
		case "--remove-fields":
			fields = true
		default:
			rest = append(rest, a)
		}
	}
	if len(rest) != 2 {
		return fmt.Errorf("usage: grove %s (quote a tag with spaces)", usage)
	}
	tag, err := tagArg(rest[1])
	if err != nil {
		return err
	}
	res, err := core.DeleteTag(rest[0], tag, fields, dry, now())
	if err != nil {
		printJSON(res)
		return err
	}
	return printJSON(res)
}
