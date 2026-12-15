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
	Pages      int          `json:"pages"`             // pages whose header has a line of it
	Blocks     int          `json:"blocks"`            // blocks with a line of it
	Queries    int          `json:"queries"`           // live queries of the tag naming it
	Rollups    int          `json:"rollups,omitempty"` // rollups, on any tag, reading the field
	Definition string       `json:"definition"`
	Files      []OptionFile `json:"files"` // the notes' files, then the definition's
	// QueriesNotUpdated are queries of the tag that mention the old name
	// but that the app does not read as a valid one-line query: left as
	// written.
	QueriesNotUpdated []QueryNote `json:"queries_not_updated"`
	dir               string
	sums              map[string][32]byte // each file to write, as counted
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
	// QueriesNotUpdated are as the plan lists them.
	QueriesNotUpdated []QueryNote `json:"queries_not_updated"`
}

// QueryNote is a query left as written: where it is and its text.
type QueryNote struct {
	File string `json:"file"`
	Page string `json:"page"`
	Text string `json:"text"`
}

// Counted is whether data are the bytes file had when the rename was
// counted (the files it would write).
func (p FieldRenamePlan) Counted(file string, data []byte) bool {
	sum, ok := p.sums[file]
	return ok && sum == sha256.Sum256(data)
}

// CheckNewFieldName is whether name can be given to a field, by adding
// it or renaming one to it, and why not: a name that reads back as a
// field's (ValidFieldName), with no "=", "|" or quote (a live query
// could not name it), one line, and no spaces at its ends.
func CheckNewFieldName(name string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return errors.New("a field needs a name")
	case strings.TrimSpace(name) != name:
		return fmt.Errorf("%q has spaces at its ends; a field's name has none", name)
	case strings.ContainsAny(name, "\r\n"):
		return errors.New("a field's name is one line")
	case strings.ContainsAny(name, "=|\""):
		return fmt.Errorf("%q has a =, | or \": a live query could not name it", name)
	case !ValidFieldName(name):
		return fmt.Errorf("%q can't be a field's name: it starts with a letter or digit, and has no colon, brackets, # or backtick", name)
	}
	return nil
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
	plan := FieldRenamePlan{Tag: tag, Files: []OptionFile{}, QueriesNotUpdated: []QueryNote{}, dir: dir, sums: map[string][32]byte{}}
	files, def, err := scanFieldRename(dir, tag, from, to, &plan, nil)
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

// ApplyFieldRename does a planned rename, exactly as planned: it counts
// again and refuses before writing anything (naming the files) when the
// files or their counts differ from the plan either way: a file changed,
// one that no longer has the field, one that has it now. Each file is
// kept in grove/bak first, the notes are written, and the graph is
// counted once more just before the definition is written: a new note
// with the old name, or any failure, puts back every note written and
// the definition keeps the old name. What can still slip in is a note
// written between that last count and the definition's write.
func ApplyFieldRename(plan FieldRenamePlan, now time.Time) (FieldRename, error) {
	res := FieldRename{Written: []OptionFile{}, NotWritten: []OptionFile{}, RolledBack: []OptionFile{}, Changed: []OptionFile{}, QueriesNotUpdated: plan.QueriesNotUpdated}
	if res.QueriesNotUpdated == nil {
		res.QueriesNotUpdated = []QueryNote{}
	}
	var again FieldRenamePlan
	files, def, err := scanFieldRename(plan.dir, plan.Tag, plan.From, plan.To, &again, nil)
	if err != nil {
		return res, err
	}
	if diff := plan.differs(append(files, def), nil); len(diff) > 0 {
		res.NotWritten = diff
		return res, fmt.Errorf("%w: %s changed since it was counted; nothing was written, count again", ErrNotRenamed, plural(len(diff), "file", "files"))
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
	// Counted once more, but for the notes written: nothing else may have
	// the old name now, and the definition must be as counted.
	skip := map[string]bool{}
	for f := range written {
		skip[f] = true
	}
	var last FieldRenamePlan
	lastFiles, lastDef, err := scanFieldRename(plan.dir, plan.Tag, plan.From, plan.To, &last, skip)
	if err != nil {
		return stop(strings.TrimPrefix(err.Error(), ErrFieldRefused.Error()+": "))
	}
	if diff := plan.differs(append(lastFiles, lastDef), skip); len(diff) > 0 {
		res.NotWritten = append(res.NotWritten, diff...)
		return stop(plural(len(diff), "file", "files") + " changed while the notes were written, so the definition keeps the old name")
	}
	if !write(def) {
		return stop("the definition could not be written")
	}
	res.Definition = true
	return res, nil
}

// differs lists the files of a count that are not as the plan counted
// them, either way, and why; files in skip are left out of both.
func (p FieldRenamePlan) differs(files []fieldFile, skip map[string]bool) []OptionFile {
	got := map[string]fieldFile{}
	for _, f := range files {
		if f.data != nil {
			got[f.File] = f
		}
	}
	var out []OptionFile
	for _, want := range p.Files {
		if skip[want.File] {
			continue
		}
		f, ok := got[want.File]
		switch {
		case !ok:
			want.Error = "it no longer has the field or a query naming it"
		case f.Values != want.Values || f.Queries != want.Queries || p.sums[want.File] != sha256.Sum256(f.raw):
			want = f.OptionFile
			want.Error = "it changed since it was counted"
		default:
			continue
		}
		out = append(out, want)
	}
	for _, f := range files {
		if _, planned := p.sums[f.File]; f.data != nil && !planned && !skip[f.File] {
			f.Error = "it was not counted: it has the field, or a query naming it, now"
			out = append(out, f.OptionFile)
		}
	}
	return out
}

// scanFieldRename reads the graph and renames the field in memory: each
// file with something to rename has data; the definition's file is def,
// always written. plan gets the names and counts.
//
// Files in skip are not read: a rename's last count leaves out the notes
// it has written.
func scanFieldRename(dir, tag, from, to string, plan *FieldRenamePlan, skip map[string]bool) ([]fieldFile, fieldFile, error) {
	refuse := func(format string, args ...any) ([]fieldFile, fieldFile, error) {
		return nil, fieldFile{}, fmt.Errorf("%w: %s", ErrFieldRefused, fmt.Sprintf(format, args...))
	}
	if err := CheckNewFieldName(to); err != nil {
		return refuse("%v", err)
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
	defLines, err := renameDefinitionField(defDoc, template, old, to)
	if err != nil {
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
					content, state := renameQuery(b.Content, tag, old, to)
					switch state {
					case queryRenamed:
						if err := ApplyOps(doc, []Op{{Op: "set_content", At: doc.PathOf(b), Content: content}}); err != nil {
							return err
						}
						lines++
						plan.Queries++
						f.Queries++
					case queryLeft:
						plan.QueriesNotUpdated = append(plan.QueriesNotUpdated, QueryNote{File: p.File, Page: p.Name, Text: firstLineOf(b.Content)})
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
		if err := walk(doc.Blocks); err != nil {
			return lines, err
		}
		n, err := renameRollups(doc, TemplateBlock(doc), p.Name, tag, old, to, oldFields)
		lines += n
		plan.Rollups += n
		return lines, err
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
		if !p.HasFile || p == tp || skip[p.File] {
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
		return refuse("renaming %s to %s can't be done on %s: %s", old, to, plural(len(clashes), "note", "notes"), strings.Join(shown, "; "))
	}
	if err := finish(&def, defDoc, n+defLines); err != nil {
		return nil, fieldFile{}, err
	}
	return files, def, nil
}

// RenameDefinitionField renames a field in the tag's definition only:
// its row and references to it from local rollups. Notes keep their lines of
// the old name, as text.
func RenameDefinitionField(doc *Document, template *Block, from, to string) error {
	_, err := renameDefinitionField(doc, template, from, to)
	return err
}

// renameDefinitionField is RenameDefinitionField, saying how many lines
// it changed.
func renameDefinitionField(doc *Document, template *Block, from, to string) (int, error) {
	row := definitionRow(template, from)
	if row == nil {
		return 0, fmt.Errorf("the definition has no field %q", from)
	}
	if err := CheckNewFieldName(to); err != nil {
		return 0, err
	}
	n := 0
	for _, other := range template.Children {
		typ, _ := readFieldType(other)
		if via := readLinkSpec(other).Via; typ == TypeRollup && strings.EqualFold(via, from) && via != to { // already spelled so: no line changes
			if err := setLine(doc, other, "rollup-via", to); err != nil {
				return n, err
			}
			n++
		}
	}
	_, err := renameChildLine(doc, row, to)
	return n + 1, err
}

// renameRollups points the rollups of owner's definition (template) that
// read tag's field from at its new name to. A rollup reads tag's fields
// through a relation of owner's to tag, or through the reverse of one of
// tag's relations to owner (tagFields are tag's fields before the
// rename). It returns how many lines it changed.
func renameRollups(doc *Document, template *Block, owner, tag, from, to string, tagFields []Field) (int, error) {
	if template == nil {
		return 0, nil
	}
	reaches := func(via string) bool {
		if row := definitionRow(template, via); row != nil {
			typ, _ := readFieldType(row)
			return typ == TypeRelation && strings.EqualFold(readLinkSpec(row).Target, tag)
		}
		for _, f := range tagFields {
			if f.Type == TypeRelation && strings.EqualFold(f.Target, owner) && strings.EqualFold(f.Reverse, via) {
				return true
			}
		}
		return false
	}
	n := 0
	for _, row := range template.Children {
		typ, _ := readFieldType(row)
		if s := readLinkSpec(row); typ == TypeRollup && strings.EqualFold(s.Property, from) && s.Property != to && reaches(s.Via) {
			if err := setLine(doc, row, "rollup-property", to); err != nil {
				return n, err
			}
			n++
		}
	}
	return n, nil
}

// renameLabel is line, a "Name: value" or "name:: value" line, under the
// new name: the rest of it byte for byte.
func renameLabel(line, to string) string {
	name, _, _ := strings.Cut(line, ":")
	return to + line[len(strings.TrimRight(name, " \t")):]
}

// renameChildLine renames row's own "Name: value" line (its first line),
// saying whether it changed: one spelled so already does not.
func renameChildLine(doc *Document, row *Block, to string) (bool, error) {
	first, rest, more := strings.Cut(row.Content, "\n")
	content := renameLabel(first, to)
	if more {
		content += "\n" + rest
	}
	if content == row.Content {
		return false, nil
	}
	return true, ApplyOps(doc, []Op{{Op: "set_content", At: doc.PathOf(row), Content: content}})
}

// propertyName is whether name can be a property's (name:: value).
func propertyName(name string) bool { return propertyLine.MatchString(name + ":: x") }

// noProperty is why a note's old:: property can't take the new name.
func noProperty(key, to string) string {
	return fmt.Sprintf("its %s:: property can't be named %q: a property's name is a letter, then letters, digits, - and _", key, to)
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
			case strings.EqualFold(f.Name, to) && !strings.EqualFold(to, old):
				return 0, "it has a " + f.Name + " line already", nil
			}
		}
	}
	var props []int
	for i, kv := range b.Properties {
		switch {
		case strings.EqualFold(kv[0], old):
			props = append(props, i)
		case strings.EqualFold(kv[0], to) && !strings.EqualFold(to, old):
			return 0, "it has a " + kv[0] + ":: property already", nil
		}
	}
	n := 0
	for _, i := range props {
		if key := b.Properties[i][0]; key != to && !propertyName(to) {
			return 0, noProperty(key, to), nil
		}
	}
	for _, row := range rows {
		changed, err := renameChildLine(doc, row, to)
		if err != nil {
			return 0, "", err
		}
		if changed {
			n++
		}
	}
	for _, i := range props {
		if b.Properties[i][0] == to {
			continue
		}
		if err := ApplyOps(doc, []Op{{Op: "set_property", At: doc.PathOf(b), Offset: i, Content: to + ":: " + b.Properties[i][1]}}); err != nil {
			return 0, "", err
		}
		n++
	}
	return n, "", nil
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
	for _, kv := range pre.Properties {
		if strings.EqualFold(kv[0], old) && kv[0] != to && !propertyName(to) {
			return 0, noProperty(kv[0], to)
		}
	}
	n := 0
	set := func(i int) {
		if text := renameLabel(pre.head[i].text, to); text != pre.head[i].text {
			pre.head[i].text = text
			n++
		}
	}
	for k, f := range h.Fields {
		if strings.EqualFold(f.Name, old) {
			set(h.lines[k])
		}
	}
	for i, kv := range pre.Properties { // property lines are the header's first lines
		if strings.EqualFold(kv[0], old) {
			set(i)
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

// What renameQuery did with a query of the tag.
const (
	queryOther   = iota // another tag's, or it does not name the field
	queryRenamed        // the field's names in it renamed
	queryLeft           // it mentions the old name but is not a valid one-line query: left as written
)

// renameQuery renames the field in a live query of tag that the app reads
// as valid (ParseQuery), checking it reads back with only those names
// changed; one it does not read as valid, or that would not read back so,
// is left as written (queryLeft) when it mentions the old name.
func renameQuery(content, tag, old, to string) (string, int) {
	q, ok := ParseQuery(content)
	if !ok || !strings.EqualFold(q.Tag, tag) {
		return "", queryOther
	}
	mentions := strings.Contains(strings.ToLower(content), strings.ToLower(old))
	if !q.Valid {
		if mentions {
			return "", queryLeft
		}
		return "", queryOther
	}
	names := func(s string) bool { return strings.EqualFold(s, old) }
	if !names(q.Field) && !names(q.Sort) && !names(q.Group) {
		return "", queryOther
	}
	if spelled := func(s string) bool { return !names(s) || s == to }; spelled(q.Field) && spelled(q.Sort) && spelled(q.Group) {
		return "", queryOther // a case-only rename, spelled so already: nothing to change
	}
	out, renamed := renameQueryField(content, tag, old, to)
	want := q
	for _, s := range []*string{&want.Field, &want.Sort, &want.Group} {
		if names(*s) {
			*s = to
		}
	}
	if got, ok := ParseQuery(out); !renamed || !ok || got != want {
		return "", queryLeft
	}
	return out, queryRenamed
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
		if !strings.EqualFold(word, old) || !strings.HasPrefix(s[i:], word) || word == to {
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
