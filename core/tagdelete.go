package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
)

// TagDeletion is what DeleteTag did (or, dry, would do): the tag taken
// off Pages page headers and Blocks blocks, Fields field lines removed
// with it, and its definition: removed from its page (Definition), or
// the page, which held nothing else, moved to grove/.recycle (Recycled).
// Written are the files written (each kept in grove/bak first), in
// order; NotWritten the file it stopped at, with why, and every file it
// did not get to.
type TagDeletion struct {
	Tag        string       `json:"tag"`
	DryRun     bool         `json:"dry_run"`
	Pages      int          `json:"pages"`
	Blocks     int          `json:"blocks"`
	Fields     int          `json:"fields"`
	FieldsKept int          `json:"fields_kept"`         // field lines left, being more than a line (see untagDoc)
	Relations  int          `json:"relations,omitempty"` // other tags' relations to it, now to any page
	Definition bool         `json:"definition"`
	Recycled   string       `json:"recycled,omitempty"`
	Written    []DeleteFile `json:"written"`
	NotWritten []DeleteFile `json:"not_written"`
}

// DeleteFile is one file of a deletion: what it changes there, and why
// it was not written when it wasn't.
type DeleteFile struct {
	File       string `json:"file"`
	Pages      int    `json:"pages,omitempty"`
	Blocks     int    `json:"blocks,omitempty"`
	Fields     int    `json:"fields,omitempty"`
	FieldsKept int    `json:"fields_kept,omitempty"`
	Relations  int    `json:"relations,omitempty"`
	Definition bool   `json:"definition,omitempty"`
	Recycle    bool   `json:"recycle,omitempty"`
	Error      string `json:"error,omitempty"`
	raw, out   []byte
}

// DeleteTag deletes a tag: it takes the tag off every page header and
// block that has it, as the index reads a use (BlockTags: its text and
// property values, never inside code or a fence, a query or a
// definition's template), then its definition. A tag page that holds
// only the definition moves to grove/.recycle; one with more keeps it,
// without the definition block. The field lines on notes stay as text,
// unless fields is set: then the lines of fields the tag defined, and no
// other tag of theirs defines, go too (see untagDoc).
//
// Dry, it plans and checks that the plan can be carried out, writing
// nothing: the result is the plan, which ApplyTagDeletion carries out as
// it is. Otherwise it plans and applies at once.
func DeleteTag(dir, tag string, fields, dry bool, now time.Time) (TagDeletion, error) {
	plan, err := planTagDeletion(dir, tag, fields)
	if err != nil {
		return plan, err
	}
	if err := canWrite(dir, plan); err != nil {
		return plan, err
	}
	if dry {
		return plan, nil
	}
	return ApplyTagDeletion(dir, plan, now)
}

func planTagDeletion(dir, tag string, fields bool) (TagDeletion, error) {
	res := TagDeletion{Tag: tag, DryRun: true, Written: []DeleteFile{}, NotWritten: []DeleteFile{}}
	if strings.EqualFold(strings.TrimSpace(tag), ActionItem) { // the day's actions are found by it
		return res, fmt.Errorf("#%s is Grove's own tag for the day's actions; it can't be deleted", ActionItem)
	}
	g, err := LoadGraph(dir)
	if err != nil {
		return res, err
	}
	if err := g.Unambiguous(tag); err != nil {
		return res, err
	}
	tp := g.ByLower[strings.ToLower(tag)]
	if tp != nil {
		tag = tp.Name
		res.Tag = tag
	}
	if strings.EqualFold(tag, ActionItem) { // reached by another spelling (a legacy file name)
		return res, fmt.Errorf("#%s is Grove's own tag for the day's actions; it can't be deleted", ActionItem)
	}
	read := func(p *Page) ([]byte, *Document, error) {
		raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p.File)))
		if err != nil {
			return nil, nil, err
		}
		return raw, ParseBytes(raw), nil
	}
	var defDoc *Document
	var defRaw []byte
	if tp != nil && tp.HasFile {
		if defRaw, defDoc, err = read(tp); err != nil {
			return res, err
		}
	}
	chk := g.CheckFields() // another tag's fields read from one file of two: nothing is written
	defs := func(t string) []Field {
		if strings.EqualFold(t, tag) && defDoc != nil {
			return TemplateFields(tag, defDoc)
		}
		return chk.Fields(t)
	}
	add := func(f DeleteFile) {
		res.Written = append(res.Written, f)
		res.Pages += f.Pages
		res.Blocks += f.Blocks
		res.Fields += f.Fields
		res.FieldsKept += f.FieldsKept
		res.Relations += f.Relations
		res.Definition = res.Definition || f.Definition
	}
	for _, p := range g.Pages {
		if !p.HasFile || p == tp {
			continue
		}
		raw, doc, err := read(p)
		if err != nil {
			return res, fmt.Errorf("%s: %w", p.File, err)
		}
		f := DeleteFile{File: p.File, raw: raw}
		if err := untagDoc(doc, tag, fields, defs, &f); err != nil {
			return res, fmt.Errorf("%s: %w", p.File, err)
		}
		if chk.Err != nil {
			return res, fmt.Errorf("%s: %w", p.File, chk.Err)
		}
		if err := unrelate(doc, TemplateBlock(doc), tag, &f); err != nil {
			return res, fmt.Errorf("%s: %w", p.File, err)
		}
		if f.Pages+f.Blocks+f.Relations > 0 {
			f.out = Serialize(doc)
			add(f)
		}
	}
	if defDoc != nil { // the tag's own page last: its uses there, then the definition
		f := DeleteFile{File: tp.File, raw: defRaw}
		if err := untagDoc(defDoc, tag, fields, defs, &f); err != nil {
			return res, fmt.Errorf("%s: %w", tp.File, err)
		}
		if chk.Err != nil {
			return res, fmt.Errorf("%s: %w", tp.File, chk.Err)
		}
		if t := TemplateBlock(defDoc); t != nil {
			if tailText([]*Block{t}) {
				// Lines at another indentation inside the definition are
				// prose the parser keeps with it: deleting the block would
				// take them too. Refused, as nothing else says where to.
				return res, fmt.Errorf("%s: the definition of #%s has text inside it that is not its own (lines at another indentation); move that text out of the definition, then delete the tag", tp.File, tag)
			}
			f.Definition = true
			if onlyDefinition(defDoc, t) {
				f.Recycle = true
			} else if err := ApplyOps(defDoc, []Op{{Op: "delete", At: defDoc.PathOf(t)}}); err != nil {
				return res, err
			}
		}
		if f.Pages+f.Blocks > 0 || f.Definition {
			f.out = Serialize(defDoc)
			add(f)
		}
	}
	return res, nil
}

// unrelate turns the relations of a definition (template) to the tag
// being deleted into relations to any page: a relation to a tag that is
// gone would take no link at all.
func unrelate(doc *Document, template *Block, tag string, f *DeleteFile) error {
	if template == nil {
		return nil
	}
	for _, row := range template.Children {
		typ, _ := readFieldType(row)
		if typ != TypeRelation || !strings.EqualFold(readLinkSpec(row).Target, tag) {
			continue
		}
		for _, key := range []string{"relation-tag", "relation-reverse"} {
			if err := setLine(doc, row, key, ""); err != nil {
				return err
			}
		}
		f.Relations++
	}
	return nil
}

// canWrite checks what a deletion needs, writing nothing: that each
// file's folder in grove/bak (and grove/.recycle, when a page goes
// there) can be made inside the graph: a file in their place, or a link
// out, refuses the plan.
func canWrite(dir string, plan TagDeletion) error {
	var need []string
	for _, f := range plan.Written {
		need = append(need, backupFolder(f.File))
		if f.Recycle {
			need = append(need, RecycleDir)
		}
	}
	return canMake(dir, need...)
}

// ApplyTagDeletion carries out a plan DeleteTag made dry: each file it
// lists is written as planned (kept in grove/bak first) only if it still
// holds the bytes it was planned from; one that changed since is skipped,
// listed, and the others go on. The tag's own page is last, and only when
// every other planned file was written: else its definition stays. A
// failure other than a change stops it: NotWritten lists that file and
// the rest.
func ApplyTagDeletion(dir string, plan TagDeletion, now time.Time) (TagDeletion, error) {
	res := TagDeletion{Tag: plan.Tag, Written: []DeleteFile{}, NotWritten: []DeleteFile{}}
	if err := canWrite(dir, plan); err != nil {
		return res, err
	}
	g, err := LoadGraph(dir)
	if err != nil {
		return res, err
	}
	skipped := false
	for i, f := range plan.Written {
		if f.Definition && skipped {
			f.Error = "not every note was changed, so the definition stays"
			res.NotWritten = append(res.NotWritten, f)
			continue
		}
		if beforeDeleteWrite != nil {
			beforeDeleteWrite(f.File)
		}
		var err error
		if f.Recycle {
			res.Recycled, err = recycleIfSame(g, plan.Tag, f.File, f.raw, now)
		} else {
			_, err = WriteBacked(dir, f.File, f.raw, true, f.out, now)
		}
		if errors.Is(err, ErrChanged) {
			f.Error = "it changed since the deletion was planned"
			res.NotWritten = append(res.NotWritten, f)
			skipped = true
			continue
		}
		if err != nil {
			f.Error = err.Error()
			res.NotWritten = append(res.NotWritten, f)
			res.NotWritten = append(res.NotWritten, plan.Written[i+1:]...)
			return res, fmt.Errorf("stopped at %s: %s", f.File, f.Error)
		}
		res.Written = append(res.Written, f)
		res.Pages += f.Pages
		res.Blocks += f.Blocks
		res.Fields += f.Fields
		res.FieldsKept += f.FieldsKept
		res.Relations += f.Relations
		res.Definition = res.Definition || f.Definition
	}
	if skipped {
		return res, errors.New("some files changed since the deletion was planned and were left as they are")
	}
	return res, nil
}

// beforeDeleteWrite runs before each file DeleteTag writes: tests change
// the file there.
var beforeDeleteWrite func(rel string)

// recycleIfSame moves the tag's page to grove/.recycle if it still holds
// raw, kept in grove/bak first.
func recycleIfSame(g *Graph, name, rel string, raw []byte, now time.Time) (string, error) {
	cur, err := os.ReadFile(filepath.Join(g.Dir, filepath.FromSlash(rel)))
	if err != nil {
		return "", err
	}
	if string(cur) != string(raw) {
		return "", ErrChanged
	}
	if _, err := Backup(g.Dir, rel, raw, now); err != nil {
		return "", err
	}
	if afterBackup != nil {
		afterBackup()
	}
	// As a replace does: still those bytes after the backup, or nothing.
	if cur, err := os.ReadFile(filepath.Join(g.Dir, filepath.FromSlash(rel))); err != nil || string(cur) != string(raw) {
		return "", ErrChanged
	}
	return g.Trash(name)
}

// tailText is whether any of bs, or a block under them, has text in its
// tail: lines after its own at another indentation.
func tailText(bs []*Block) bool {
	for _, b := range bs {
		if hasText(b.tail) || tailText(b.Children) {
			return true
		}
	}
	return false
}

// onlyDefinition is whether a tag page holds nothing but its definition:
// no header text or tags, and every other block empty.
func onlyDefinition(doc *Document, t *Block) bool {
	// Any line of the file that is not the definition's or empty: prose
	// in a block's tail (after its lines, at another indentation) too.
	if tailText(doc.Blocks) {
		return false
	}
	for _, b := range doc.Blocks {
		switch {
		case b == t:
		case b.Pre:
			if strings.TrimSpace(b.Content) != "" || len(b.Properties) > 0 {
				return false
			}
		case strings.TrimSpace(b.Content) != "" || len(b.Children) > 0 || len(b.Properties) > 0:
			return false
		}
	}
	return true
}

// untagDoc takes tag off doc's page header and blocks, counting into f;
// with fields, the lines of the fields only it defined go too.
func untagDoc(doc *Document, tag string, fields bool, defs Defs, f *DeleteFile) error {
	own := map[string]bool{} // the tag's fields, by lower name
	for _, fd := range defs(tag) {
		own[strings.ToLower(fd.Name)] = true
	}
	onlyMine := func(others []string, name string) bool {
		if !own[strings.ToLower(name)] {
			return false
		}
		for _, t := range others {
			for _, fd := range defs(t) {
				if strings.EqualFold(fd.Name, name) {
					return false
				}
			}
		}
		return true
	}
	if pre := doc.Pre(); pre != nil && hasTag(PreHeader(pre, defs).Tags, tag) {
		ok, err := editHeader(doc, defs, &headerEdit{drop: tag}, func(pre *Block) (bool, error) {
			h := PreHeader(pre, defs)
			var others []string
			for _, t := range h.Tags {
				if !strings.EqualFold(t, tag) {
					others = append(others, t)
				}
			}
			if fields {
				for k := len(h.Fields) - 1; k >= 0; k-- {
					if onlyMine(others, h.Fields[k].Name) {
						deleteLine(pre, h.lines[k])
						f.Fields++
					}
				}
			}
			took := false
			for { // every one of them: #Post #Post #Other leaves #Other
				line := pre.head[h.tagAt].text
				toks, _ := tagTokens(line)
				k := slices.IndexFunc(toks, func(t tagTok) bool { return strings.EqualFold(t.name, tag) })
				if k < 0 {
					return took, nil
				}
				took = true
				if len(toks) == 1 {
					deleteLine(pre, h.tagAt)
					return true, nil
				}
				from, to := toks[k].start, toks[k].end
				if k > 0 {
					from = toks[k-1].end
				} else {
					to = toks[1].start
				}
				pre.head[h.tagAt].text = line[:from] + line[to:]
			}
		})
		if err != nil {
			return err
		}
		if ok {
			f.Pages++
		}
	}
	var walk func([]*Block) error
	walk = func(bs []*Block) error {
		for _, b := range bs {
			if b.Pre {
				continue
			}
			if IsTemplate(b) {
				continue // a definition's defaults, and all under it: not uses
			}
			tags := BlockTags(b) // the index's uses: none in a query
			if hasTag(tags, tag) {
				text, n := RemoveTagText(b.Content, tag)
				var ops []Op
				for i, kv := range b.Properties { // a value's tags are uses too
					if SupertagMarker(kv[0]) {
						continue
					}
					if v, k := RemoveTagText(kv[1], tag); k > 0 {
						if strings.TrimSpace(v) == "" {
							// A value that was only the tag is empty: the property
							// stays, written "key:: " (the space is the parser's: a
							// "key::" line is no property).
							v = ""
						}
						n += k
						ops = append(ops, Op{Op: "set_property", At: doc.PathOf(b), Offset: i, Content: kv[0] + ":: " + v}) // only the tag goes: the value's other spaces stay
					}
				}
				if n > 0 {
					if fields {
						var others []string
						for _, t := range tags {
							if !strings.EqualFold(t, tag) {
								others = append(others, t)
							}
						}
						for k := len(b.Children) - 1; k >= 0; k-- {
							if err := removeField(doc, b.Children[k], others, onlyMine, f); err != nil {
								return err
							}
						}
					}
					ops = append(ops, Op{Op: "set_content", At: doc.PathOf(b), Content: text})
					if err := ApplyOps(doc, ops); err != nil {
						return err
					}
					f.Blocks++
				}
			}
			if err := walk(b.Children); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(doc.Blocks)
}

// removeField takes the field line c is off its block, when c is a field
// of the tag's alone: a block of that line alone goes; one with more text
// keeps the rest (its next line becomes its first). One that would be
// left odd (only properties, or children, under the line) is kept, and
// counted in FieldsKept.
func removeField(doc *Document, c *Block, others []string, onlyMine func([]string, string) bool, f *DeleteFile) error {
	fd, ok := ReadField(firstLineOf(c.Content))
	if !ok || !onlyMine(others, fd.Name) {
		return nil
	}
	_, rest, _ := strings.Cut(c.Content, "\n")
	first, _, _ := strings.Cut(rest, "\n")
	switch {
	case len(c.Children) > 0:
		f.FieldsKept++
		return nil
	case rest == "" && len(c.Properties) == 0:
		f.Fields++
		return ApplyOps(doc, []Op{{Op: "delete", At: doc.PathOf(c)}})
	case strings.TrimSpace(first) != "":
		f.Fields++
		return ApplyOps(doc, []Op{{Op: "set_content", At: doc.PathOf(c), Content: rest}})
	}
	f.FieldsKept++
	return nil
}

// RemoveTagText takes every #tag and #[[tag]] that names tag out of a
// block's text, where ScanTags reads them (never in code, a fence, a
// link or a block reference), with the space before it (or after it, at
// the start of a line). It returns the text and how many it took.
func RemoveTagText(s, tag string) (string, int) {
	type span struct{ from, to int }
	var cut []span
	r := []rune(s)
	ScanTagsAt(s, func(name string, start, end int) {
		if !strings.EqualFold(strings.TrimSpace(name), tag) {
			return
		}
		from, to := start, end
		switch {
		case from > 0 && r[from-1] == ' ':
			from--
		case to < len(r) && r[to] == ' ':
			to++
		}
		cut = append(cut, span{from, to})
	})
	if len(cut) == 0 {
		return s, 0
	}
	var out []rune
	at := 0
	for _, c := range cut {
		if c.from < at {
			c.from = at
		}
		out = append(out, r[at:c.from]...)
		at = c.to
	}
	out = append(out, r[at:]...)
	text := string(out)
	// A line left with only spaces where the tag was is empty.
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if strings.TrimFunc(l, unicode.IsSpace) == "" {
			lines[i] = ""
		}
	}
	return strings.Join(lines, "\n"), len(cut)
}
