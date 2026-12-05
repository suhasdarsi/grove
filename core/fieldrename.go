package core

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Renaming a tag's field across the notes: the definition's line, every
// note's line of it (a block's "Old: value" child or old:: property, a
// page's header line or property) and every live query of the tag that
// names it (#Tag | Old = x | sort Old | group Old). Only those lines
// change, each to the same text under the new name.
//
// PlanFieldRename counts, refusing what the rename could not do safely;
// ApplyFieldRename writes, as RenameOption does: each file only if it
// still holds the bytes counted, kept in grove/bak first, the notes
// first and the definition last, everything written put back when it
// stops partway.

// FieldRenamePlan is a field's rename, as counted: the notes (pages and
// blocks) with a line of it, the live queries naming it, and each file
// to write. A file that holds other bytes when it is applied is not
// written.
type FieldRenamePlan struct {
	Tag        string       `json:"tag"`
	From       string       `json:"from"` // as the definition spells it
	To         string       `json:"to"`
	Pages      int          `json:"pages"`   // pages whose header has a line of it
	Blocks     int          `json:"blocks"`  // blocks with a line of it
	Queries    int          `json:"queries"` // live queries of the tag naming it
	Definition string       `json:"definition"`
	Files      []OptionFile `json:"files"` // the notes' files, then the definition's
	dir        string
	sums       map[string][32]byte // each file to write, as counted
}

// Notes is how many notes have a line of the field.
func (p FieldRenamePlan) Notes() int { return p.Pages + p.Blocks }

// FieldRename is what ApplyFieldRename did, shaped as OptionRename:
// every file written, and every file it meant to write but did not, with
// why.
type FieldRename struct {
	Written    []OptionFile `json:"written"`     // each kept in grove/bak first
	NotWritten []OptionFile `json:"not_written"` // left as they were
	RolledBack []OptionFile `json:"rolled_back"` // written, then put back: the rename stopped
	Changed    []OptionFile `json:"changed_since"`
	Values     int          `json:"values"`     // notes renamed, in the files written
	Queries    int          `json:"queries"`    // live queries renamed
	Definition bool         `json:"definition"` // the definition now has the new name
}

// Files are the files written.
func (r FieldRename) Files() []string {
	var out []string
	for _, fs := range [][]OptionFile{r.Written, r.RolledBack, r.Changed} {
		for _, f := range fs {
			out = append(out, f.File)
		}
	}
	return out
}

// ErrFieldRefused is a field rename refused before anything was written.
var ErrFieldRefused = errors.New("not renamed")

// fieldFile is one file of a rename: its bytes as read, and as they will
// be.
type fieldFile struct {
	OptionFile
	raw, data []byte
}

// PlanFieldRename counts a rename of tag's field from to to. It refuses
// (nothing written, ever) a name that is not a field's, one the tag
// already has, a built-in field, a tag whose page is two files, and a
// note where the rename would change another tag's field: one of its
// other tags defines either name, or it already has a line of the new
// name. The error names those notes.
func PlanFieldRename(dir, tag, from, to string) (FieldRenamePlan, error) {
	plan := FieldRenamePlan{Tag: tag, Files: []OptionFile{}, dir: dir, sums: map[string][32]byte{}}
	files, def, err := scanFieldRename(dir, tag, from, to, &plan)
	if err != nil {
		return plan, err
	}
	for _, f := range append(files, def) {
		if f.data != nil {
			plan.Files = append(plan.Files, f.OptionFile)
			plan.sums[f.File] = sha256.Sum256(f.raw)
		}
	}
	return plan, nil
}

// ApplyFieldRename does a planned rename: counted again, refused as the
// plan would be, and a file that changed since the count (or a note made
// since) is not written, nor is anything else: the rename stops before
// it starts. Each file is kept in grove/bak first; when a write fails, or
// a note changes after it was written, the notes written are put back
// and the definition keeps the old name.
func ApplyFieldRename(plan FieldRenamePlan, now time.Time) (FieldRename, error) {
	res := FieldRename{Written: []OptionFile{}, NotWritten: []OptionFile{}, RolledBack: []OptionFile{}, Changed: []OptionFile{}}
	var again FieldRenamePlan
	files, def, err := scanFieldRename(plan.dir, plan.Tag, plan.From, plan.To, &again)
	if err != nil {
		return res, err
	}
	all := append(files, def)
	for _, f := range all {
		if sum, ok := plan.sums[f.File]; f.data != nil && (!ok || sum != sha256.Sum256(f.raw)) {
			f.Error = "it changed since it was counted"
			res.NotWritten = append(res.NotWritten, f.OptionFile)
		}
	}
	if len(res.NotWritten) > 0 {
		return res, fmt.Errorf("%w: %s changed since it was counted; nothing was written, count again", ErrNotRenamed, plural(len(res.NotWritten), "file", "files"))
	}
	written := map[string]fieldFile{}
	stop := func(why string) (FieldRename, error) {
		res.Values, res.Queries = 0, 0
		for _, f := range res.Written {
			w := written[f.File]
			if err := ReplaceFile(filepath.Join(plan.dir, filepath.FromSlash(f.File)), w.data, true, w.raw); err != nil {
				if errors.Is(err, ErrChanged) {
					err = errors.New("it changed after it was written")
				}
				f.Error = err.Error()
				res.Changed = append(res.Changed, f)
				continue
			}
			res.RolledBack = append(res.RolledBack, f)
		}
		res.Written = []OptionFile{}
		return res, fmt.Errorf("%w: %s", ErrNotRenamed, why)
	}
	write := func(f fieldFile) bool {
		if _, err := WriteBacked(plan.dir, f.File, f.raw, true, f.data, now); err != nil {
			if errors.Is(err, ErrChanged) {
				err = errors.New("it changed since it was counted")
			}
			f.Error = err.Error()
			res.NotWritten = append(res.NotWritten, f.OptionFile)
			return false
		}
		res.Written = append(res.Written, f.OptionFile)
		res.Values += f.Values
		res.Queries += f.Queries
		written[f.File] = f
		return true
	}
	for _, f := range files {
		if f.data != nil && !write(f) {
			return stop("not every note was written, so the definition keeps the old name")
		}
	}
	if beforeDefinitionWrite != nil {
		beforeDefinitionWrite()
	}
	for _, f := range res.Written { // each note still as written: else the old name may be back in it
		if cur, err := os.ReadFile(filepath.Join(plan.dir, filepath.FromSlash(f.File))); err != nil || string(cur) != string(written[f.File].data) {
			return stop("a note changed after it was written, so the definition keeps the old name")
		}
	}
	if !write(def) {
		return stop("the definition could not be written")
	}
	res.Definition = true
	return res, nil
}

// scanFieldRename reads the graph and renames the field in memory: each
// file with something to rename has data; the definition's file is def,
// always written. plan gets the names and counts.
func scanFieldRename(dir, tag, from, to string, plan *FieldRenamePlan) ([]fieldFile, fieldFile, error) {
	refuse := func(format string, args ...any) ([]fieldFile, fieldFile, error) {
		return nil, fieldFile{}, fmt.Errorf("%w: %s", ErrFieldRefused, fmt.Sprintf(format, args...))
	}
	to = strings.TrimSpace(to)
	if !ValidFieldName(to) {
		return refuse("%q can't be a field's name (it starts with a letter or digit, and has no colon, brackets, #, | or backtick)", to)
	}
	g, err := LoadGraph(dir)
	if err != nil {
		return nil, fieldFile{}, err
	}
	if err := g.Unambiguous(tag); err != nil {
		return nil, fieldFile{}, fmt.Errorf("%w: %v", ErrFieldRefused, err)
	}
	tp := g.ByLower[strings.ToLower(tag)]
	if tp == nil || !tp.HasFile {
		return refuse("#%s has no page", tag)
	}
	plan.Tag, plan.Definition = tp.Name, tp.File
	read := func(p *Page) (fieldFile, *Document, error) {
		raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p.File)))
		if err != nil {
			return fieldFile{}, nil, err
		}
		return fieldFile{OptionFile: OptionFile{File: p.File}, raw: raw}, ParseBytes(raw), nil
	}
	def, defDoc, err := read(tp)
	if err != nil {
		return nil, fieldFile{}, err
	}
	oldFields := TemplateFields(tag, defDoc)
	old := ""
	for _, f := range oldFields {
		if strings.EqualFold(f.Name, strings.TrimSpace(from)) {
			old = f.Name
		}
	}
	template := TemplateBlock(defDoc)
	row := definitionRow(template, old)
	switch {
	case old == "":
		return refuse("#%s has no field %q", tag, from)
	case row == nil:
		return refuse("%s is a built-in field of #%s: it keeps its name", old, tag)
	case old == to:
		return refuse("the field is called %s already", to)
	}
	for _, f := range oldFields {
		if f.Name != old && strings.EqualFold(f.Name, to) {
			return refuse("#%s has a field %s already", tag, f.Name)
		}
	}
	plan.From, plan.To = old, to
	if err := renameChildLine(defDoc, row, to); err != nil {
		return nil, fieldFile{}, err
	}
	newFields := TemplateFields(tag, defDoc)
	chk := g.CheckFields() // another tag's fields, read from one file of two, refuse
	oldDefs := func(t string) []Field {
		if strings.EqualFold(t, tag) {
			return oldFields
		}
		return chk.Fields(t)
	}
	newDefs := func(t string) []Field {
		if strings.EqualFold(t, tag) {
			return newFields
		}
		return chk.Fields(t)
	}
	var clashes []string
	clash := func(note, why string) {
		clashes = append(clashes, note+" ("+why+")")
	}
	// rename renames the field in doc, page p's: its notes' lines and its
	// queries. It returns how many lines it changed.
	rename := func(p *Page, doc *Document, f *fieldFile) (int, error) {
		lines := 0
		// others is whether another tag of the note stands in the way: it
		// defines the new name (the line would be both tags'), or the old
		// one and the note has its line (renaming it takes it from that tag).
		others := func(tags []string, note string, has bool) bool {
			for _, t := range tags {
				if strings.EqualFold(t, tag) {
					continue
				}
				for _, d := range chk.Fields(t) {
					if strings.EqualFold(d.Name, to) || has && strings.EqualFold(d.Name, old) {
						clash(note, "#"+t+" has a field "+d.Name+" too")
						return true
					}
				}
			}
			return false
		}
		if pre := doc.Pre(); pre != nil {
			h := PreHeader(pre, oldDefs)
			note := p.Name
			if hasTag(h.Tags, tag) && !others(h.Tags, note, hasHeaderLine(pre, h, old)) {
				n, why := renameHeader(pre, h, old, to)
				if why != "" {
					clash(note, why)
				} else if n > 0 {
					lines += n
					plan.Pages++
					f.Values++
				}
			}
		}
		var walk func([]*Block) error
		walk = func(bs []*Block) error {
			for _, b := range bs {
				if b.Pre || IsTemplate(b) { // a definition's defaults are not notes
					continue
				}
				if IsQuery(b.Content) {
					if content, ok := renameQueryField(b.Content, tag, old, to); ok {
						if err := ApplyOps(doc, []Op{{Op: "set_content", At: doc.PathOf(b), Content: content}}); err != nil {
							return err
						}
						lines++
						plan.Queries++
						f.Queries++
					}
				} else if tags := BlockTags(b); hasTag(tags, tag) {
					note := "a block on " + p.Name
					if !others(tags, note, hasBlockLine(b, old)) {
						n, why, err := renameBlockField(doc, b, old, to)
						switch {
						case err != nil:
							return err
						case why != "":
							clash(note, why)
						case n > 0:
							lines += n
							plan.Blocks++
							f.Values++
						}
					}
				}
				if err := walk(b.Children); err != nil {
					return err
				}
			}
			return nil
		}
		return lines, walk(doc.Blocks)
	}
	// finish keeps a file's new bytes when they differ from its old ones
	// in exactly the lines renamed, and read back with the same values
	// under the new name.
	finish := func(f *fieldFile, doc *Document, lines int) error {
		data := Serialize(doc)
		if changedLines(f.raw, data) != lines || !sameValues(ParseBytes(f.raw), oldDefs, ParseBytes(data), newDefs, tag, old, to) {
			return fmt.Errorf("%w: %s would change more than the field's lines; edit it by hand", ErrFieldRefused, f.File)
		}
		f.data = data
		return nil
	}
	var files []fieldFile
	for _, p := range g.Pages {
		if !p.HasFile || p == tp {
			continue
		}
		f, doc, err := read(p)
		if err != nil {
			return nil, fieldFile{}, err
		}
		chk.Err = nil
		n, err := rename(p, doc, &f)
		if err == nil && chk.Err != nil {
			err = fmt.Errorf("%w: %v", ErrFieldRefused, chk.Err)
		}
		if err != nil {
			return nil, fieldFile{}, err
		}
		if n > 0 {
			if err := finish(&f, doc, n); err != nil {
				return nil, fieldFile{}, err
			}
		}
		files = append(files, f)
	}
	// The definition's page: its row, and notes and queries on it.
	chk.Err = nil
	n, err := rename(tp, defDoc, &def)
	if err == nil && chk.Err != nil {
		err = fmt.Errorf("%w: %v", ErrFieldRefused, chk.Err)
	}
	if err != nil {
		return nil, fieldFile{}, err
	}
	if len(clashes) > 0 {
		shown := clashes
		if len(shown) > 5 {
			shown = append(shown[:5:5], fmt.Sprintf("and %d more", len(clashes)-5))
		}
		return refuse("renaming %s to %s would change another field on %s: %s", old, to, plural(len(clashes), "note", "notes"), strings.Join(shown, "; "))
	}
	if err := finish(&def, defDoc, n+1); err != nil {
		return nil, fieldFile{}, err
	}
	return files, def, nil
}

// RenameDefinitionField renames a field in the tag's definition only:
// its row's own line, the rest byte for byte. Notes keep their lines of
// the old name, as text.
func RenameDefinitionField(doc *Document, template *Block, from, to string) error {
	row := definitionRow(template, from)
	if row == nil {
		return fmt.Errorf("the definition has no field %q", from)
	}
	return renameChildLine(doc, row, strings.TrimSpace(to))
}

// renameLabel is line, a "Name: value" or "name:: value" line, under the
// new name: the rest of it byte for byte.
func renameLabel(line, to string) string {
	name, _, _ := strings.Cut(line, ":")
	return to + line[len(strings.TrimRight(name, " \t")):]
}

// renameChildLine renames row's own "Name: value" line (its first line).
func renameChildLine(doc *Document, row *Block, to string) error {
	first, rest, more := strings.Cut(row.Content, "\n")
	content := renameLabel(first, to)
	if more {
		content += "\n" + rest
	}
	return ApplyOps(doc, []Op{{Op: "set_content", At: doc.PathOf(row), Content: content}})
}

// renameBlockField renames a block's lines of a field: its "Old: value"
// children and its old:: property. why says when it can't: the block has
// a line of the new name already.
func renameBlockField(doc *Document, b *Block, old, to string) (int, string, error) {
	var rows []*Block
	for _, child := range b.Children {
		if f, ok := ReadField(firstLineOf(child.Content)); ok {
			switch {
			case strings.EqualFold(f.Name, old):
				rows = append(rows, child)
			case strings.EqualFold(f.Name, to):
				return 0, "it has a " + f.Name + " line already", nil
			}
		}
	}
	var props []int
	for i, kv := range b.Properties {
		switch {
		case strings.EqualFold(kv[0], old):
			props = append(props, i)
		case strings.EqualFold(kv[0], to):
			return 0, "it has a " + kv[0] + ":: property already", nil
		}
	}
	for _, row := range rows {
		if err := renameChildLine(doc, row, to); err != nil {
			return 0, "", err
		}
	}
	for _, i := range props {
		if err := ApplyOps(doc, []Op{{Op: "set_property", At: doc.PathOf(b), Offset: i, Content: to + ":: " + b.Properties[i][1]}}); err != nil {
			return 0, "", err
		}
	}
	return len(rows) + len(props), "", nil
}

// renameHeader renames a page's header lines of a field: its field line
// and its old:: property. why says when it can't: the header has a line
// of the new name already.
func renameHeader(pre *Block, h Header, old, to string) (int, string) {
	if pre.edited {
		return 0, "its header was edited" // never so when read from a file
	}
	for _, line := range preTexts(pre) {
		if f, ok := ReadField(line); ok && strings.EqualFold(f.Name, to) && !strings.EqualFold(f.Name, old) {
			return 0, "its header has a " + f.Name + " line already"
		}
		if m := propertyLine.FindStringSubmatch(line); m != nil && strings.EqualFold(m[1], to) && !strings.EqualFold(m[1], old) {
			return 0, "its header has a " + m[1] + ":: property already"
		}
	}
	n := 0
	for k, f := range h.Fields {
		if strings.EqualFold(f.Name, old) {
			pre.head[h.lines[k]].text = renameLabel(pre.head[h.lines[k]].text, to)
			n++
		}
	}
	for i, kv := range pre.Properties { // property lines are the header's first lines
		if strings.EqualFold(kv[0], old) {
			pre.head[i].text = renameLabel(pre.head[i].text, to)
			n++
		}
	}
	if n > 0 {
		refreshPre(pre)
	}
	return n, ""
}

// changedLines counts the lines that differ between a and b, or -1 when
// they have different numbers of lines.
func changedLines(a, b []byte) int {
	la, lb := strings.Split(string(a), "\n"), strings.Split(string(b), "\n")
	if len(la) != len(lb) {
		return -1
	}
	n := 0
	for i := range la {
		if la[i] != lb[i] {
			n++
		}
	}
	return n
}

// sameValues is whether every note of tag in after has under to the
// value it had under old in before, and every other field of it the
// same value.
func sameValues(before *Document, oldDefs Defs, after *Document, newDefs Defs, tag, old, to string) bool {
	read := func(doc *Document, defs Defs, name string) []string {
		var out []string
		note := func(b *Block, tags []string) {
			for _, t := range tags {
				for _, f := range defs(t) {
					n := f.Name
					if strings.EqualFold(t, tag) && strings.EqualFold(n, name) {
						n = "\x00" // the renamed field, under either name
					}
					v, _ := BlockField(b, f.Name, defs)
					out = append(out, t+"\x01"+n+"\x01"+v)
				}
			}
		}
		if pre := doc.Pre(); pre != nil {
			if h := PreHeader(pre, defs); hasTag(h.Tags, tag) {
				note(pre, h.Tags)
			}
		}
		var walk func([]*Block)
		walk = func(bs []*Block) {
			for _, b := range bs {
				if b.Pre || IsTemplate(b) {
					continue
				}
				if tags := BlockTags(b); hasTag(tags, tag) {
					note(b, tags)
				}
				walk(b.Children)
			}
		}
		walk(doc.Blocks)
		return out
	}
	x, y := read(before, oldDefs, old), read(after, newDefs, to)
	return strings.Join(x, "\n") == strings.Join(y, "\n")
}

// renameQueryField renames a field in a live query of tag: its condition's
// field, and its sort and group. ok is false when the query is another
// tag's or does not name the field. Only those names change.
func renameQueryField(content, tag, old, to string) (string, bool) {
	line, rest, more := strings.Cut(content, "\n")
	lead := len(line) - len(strings.TrimLeft(line, " \t"))
	head, expr, pipe := strings.Cut(line[lead:], "|")
	if !pipe {
		return "", false
	}
	toks, ok := tagTokens(strings.TrimSpace(head))
	if !ok || len(toks) != 1 || !strings.EqualFold(toks[0].name, tag) {
		return "", false
	}
	segments, _ := QuerySegments(expr)
	changed := false
	// name replaces the name at s[i:] (after any spaces) when it is old.
	name := func(s string, i int, word string) string {
		i += len(s[i:]) - len(strings.TrimLeft(s[i:], " \t"))
		if !strings.EqualFold(word, old) || !strings.HasPrefix(s[i:], word) {
			return s
		}
		changed = true
		return s[:i] + to + s[i+len(word):]
	}
	for k, seg := range segments {
		if k == 0 {
			if field, _, ok := strings.Cut(seg, "="); ok {
				segments[k] = name(seg, 0, strings.TrimSpace(field))
			}
			continue
		}
		trimmed := strings.TrimSpace(seg)
		verb, arg, _ := strings.Cut(trimmed, " ")
		arg = strings.TrimSpace(arg)
		if !strings.EqualFold(verb, "sort") && !strings.EqualFold(verb, "group") {
			continue
		}
		if strings.EqualFold(verb, "sort") {
			if i := strings.LastIndexByte(arg, ' '); i >= 0 && (strings.EqualFold(arg[i+1:], "asc") || strings.EqualFold(arg[i+1:], "desc")) {
				arg = strings.TrimSpace(arg[:i])
			}
		}
		at := strings.Index(seg, verb) + len(verb)
		segments[k] = name(seg, at, arg)
	}
	if !changed {
		return "", false
	}
	out := line[:lead] + head + "|" + strings.Join(segments, "|")
	if more {
		out += "\n" + rest
	}
	return out, true
}

// QuerySegments splits a query's text after its tag at each pipe, but
// one in a quoted value: a quote that is the value's first character
// (after the clause's first "=" and any spaces) opens it, the next closes
// it; any other quote is text. closed is false when one is left open.
func QuerySegments(s string) (segments []string, closed bool) {
	in, from := false, 0
	opens := func(i int) bool {
		_, value, ok := strings.Cut(s[from:i], "=")
		return ok && strings.TrimSpace(value) == ""
	}
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '"' && in:
			in = false
		case s[i] == '"' && len(segments) == 0 && opens(i):
			in = true
		case s[i] == '|' && !in:
			segments = append(segments, s[from:i])
			from = i + 1
		}
	}
	return append(segments, s[from:]), !in
}

// hasHeaderLine is whether a page's header has a line of the field.
func hasHeaderLine(pre *Block, h Header, name string) bool {
	for _, f := range h.Fields {
		if strings.EqualFold(f.Name, name) {
			return true
		}
	}
	for _, kv := range pre.Properties {
		if strings.EqualFold(kv[0], name) {
			return true
		}
	}
	return false
}

// hasBlockLine is whether a block has a line of the field: a child or a
// property.
func hasBlockLine(b *Block, name string) bool {
	for _, child := range b.Children {
		if f, ok := ReadField(firstLineOf(child.Content)); ok && strings.EqualFold(f.Name, name) {
			return true
		}
	}
	for _, kv := range b.Properties {
		if strings.EqualFold(kv[0], name) {
			return true
		}
	}
	return false
}
