package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
	Definition bool   `json:"definition,omitempty"`
	Recycle    bool   `json:"recycle,omitempty"`
	Error      string `json:"error,omitempty"`
	raw, out   []byte
}

// DeleteTag deletes a tag: it takes the tag off every page header and
// block that has it (never inside code or a fence, nor a definition's
// defaults), then its definition. A tag page that holds only the
// definition moves to grove/.recycle; one with more keeps it, without
// the definition block (its fields, types, options and icon). The field
// lines on notes stay as text, unless fields is set: then the lines of
// fields the tag defined, and no other tag of theirs defines, go too.
//
// Each file is read once and changed only in its lines involved; it is
// written only if it still holds those bytes, kept in grove/bak first.
// Notes are written first and the definition last. At the first file
// that cannot be written it stops: NotWritten lists that file and the
// rest. Dry, it writes nothing and reports the same.
func DeleteTag(dir, tag string, fields, dry bool, now time.Time) (TagDeletion, error) {
	res := TagDeletion{Tag: tag, DryRun: dry, Written: []DeleteFile{}, NotWritten: []DeleteFile{}}
	g, err := LoadGraph(dir)
	if err != nil {
		return res, err
	}
	tp := g.ByLower[strings.ToLower(tag)]
	if tp != nil {
		tag = tp.Name
		res.Tag = tag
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
	defs := func(t string) []Field {
		if strings.EqualFold(t, tag) && defDoc != nil {
			return TemplateFields(tag, defDoc)
		}
		return g.TagFields(t)
	}
	var plan []DeleteFile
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
		if f.Pages+f.Blocks > 0 {
			f.out = Serialize(doc)
			plan = append(plan, f)
		}
	}
	if defDoc != nil { // the tag's own page last: its uses there, then the definition
		f := DeleteFile{File: tp.File, raw: defRaw}
		if err := untagDoc(defDoc, tag, fields, defs, &f); err != nil {
			return res, fmt.Errorf("%s: %w", tp.File, err)
		}
		if t := TemplateBlock(defDoc); t != nil {
			f.Definition = true
			if onlyDefinition(defDoc, t) {
				f.Recycle = true
			} else if err := ApplyOps(defDoc, []Op{{Op: "delete", At: defDoc.PathOf(t)}}); err != nil {
				return res, err
			}
		}
		if f.Pages+f.Blocks > 0 || f.Definition {
			f.out = Serialize(defDoc)
			plan = append(plan, f)
		}
	}
	for i, f := range plan {
		if !dry {
			if beforeDeleteWrite != nil {
				beforeDeleteWrite(f.File)
			}
			var err error
			if f.Recycle {
				res.Recycled, err = recycleIfSame(g, tp.Name, f.File, f.raw, now)
			} else if _, err = WriteBacked(dir, f.File, f.raw, true, f.out, now); errors.Is(err, ErrChanged) {
				err = errors.New("it changed since it was read")
			}
			if err != nil {
				f.Error = err.Error()
				res.NotWritten = append(res.NotWritten, f)
				res.NotWritten = append(res.NotWritten, plan[i+1:]...)
				return res, fmt.Errorf("stopped at %s: %s", f.File, f.Error)
			}
		}
		res.Written = append(res.Written, f)
		res.Pages += f.Pages
		res.Blocks += f.Blocks
		res.Fields += f.Fields
		res.Definition = res.Definition || f.Definition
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
		return "", errors.New("it changed since it was read")
	}
	if _, err := Backup(g.Dir, rel, raw, now); err != nil {
		return "", err
	}
	return g.Trash(name)
}

// onlyDefinition is whether a tag page holds nothing but its definition:
// no header text or tags, and every other block empty.
func onlyDefinition(doc *Document, t *Block) bool {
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
			line := pre.head[h.tagAt].text
			toks, _ := tagTokens(line)
			for k, t := range toks {
				if !strings.EqualFold(t.name, tag) {
					continue
				}
				if len(toks) == 1 {
					deleteLine(pre, h.tagAt)
					return true, nil
				}
				from, to := t.start, t.end
				if k > 0 {
					from = toks[k-1].end
				} else {
					to = toks[1].start
				}
				pre.head[h.tagAt].text = line[:from] + line[to:]
				return true, nil
			}
			return false, nil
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
			tags := BlockTags(b)
			if hasTag(tags, tag) && !IsQuery(b.Content) {
				text, n := RemoveTagText(b.Content, tag)
				if n > 0 {
					if fields {
						var others []string
						for _, t := range tags {
							if !strings.EqualFold(t, tag) {
								others = append(others, t)
							}
						}
						for k := len(b.Children) - 1; k >= 0; k-- {
							c := b.Children[k]
							if fd, ok := ReadField(firstLineOf(c.Content)); ok && len(c.Children) == 0 && onlyMine(others, fd.Name) {
								if err := ApplyOps(doc, []Op{{Op: "delete", At: doc.PathOf(c)}}); err != nil {
									return err
								}
								f.Fields++
							}
						}
					}
					if err := ApplyOps(doc, []Op{{Op: "set_content", At: doc.PathOf(b), Content: text}}); err != nil {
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
