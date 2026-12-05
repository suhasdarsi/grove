package core

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Moving tags from a page's first block to the page (see supertag.go).
//
// Pages written before pages could carry tags often start with a block
// that repeats the page's title with its tag, and the tag's fields under
// it:
//
//	- Why plain text lasts #[[Blog Post]]
//		- Status: Draft
//	- The first paragraph.
//
// PlanPageTags finds them; ApplyPageTags rewrites each into the page's
// own tags and fields, keeping a copy of the file in logseq/bak first:
//
//	#[[Blog Post]]
//	Status: Draft
//
//	- The first paragraph.
//
// Only that exact shape is converted: the first block's text, without its
// tags, is the page's name; everything under it is a field one of its tags
// defines, one line each, with nothing under it; nothing refers to the
// block; and the page has no tags or text of its own before it yet. Every
// other page with a tagged first block is listed with why it was left as
// it is. Once converted, a page is no longer a candidate, so a second run
// changes nothing.

// TagMove is one page the conversion rewrites (or rewrote).
type TagMove struct {
	Page    string   `json:"page"`
	File    string   `json:"file"`
	Removed string   `json:"removed_block"` // the first block's text, which goes
	Tags    []string `json:"tags"`
	Fields  []Field  `json:"fields"`
	Backup  string   `json:"backup,omitempty"` // once applied: the file as it was
}

// TagSkip is a page with a tagged first block that stays as it is.
type TagSkip struct {
	Page   string `json:"page"`
	File   string `json:"file"`
	Block  string `json:"block"`
	Reason string `json:"reason"`
}

// TagPlan is what the conversion does to a graph.
type TagPlan struct {
	Convert []TagMove `json:"convert"`
	Skip    []TagSkip `json:"leave_alone"`
}

// PlanPageTags lists what ApplyPageTags would change in the graph at dir,
// and what it would leave alone and why. It writes nothing.
func PlanPageTags(dir string) (*TagPlan, error) {
	plan, _, err := planPageTags(dir)
	return plan, err
}

// ApplyPageTags converts the pages PlanPageTags lists, reading each file
// again just before writing it, backing it up first.
func ApplyPageTags(dir string, now time.Time) (*TagPlan, error) {
	plan, docs, err := planPageTags(dir)
	if err != nil {
		return nil, err
	}
	for i := range plan.Convert {
		m := &plan.Convert[i]
		path := filepath.Join(dir, filepath.FromSlash(m.File))
		old, err := os.ReadFile(path)
		if err != nil {
			return plan, err
		}
		if !bytes.Equal(old, docs[i].raw) {
			return plan, fmt.Errorf("%s changed while converting; run it again", m.File)
		}
		bak, err := Backup(dir, m.File, old, now)
		if err != nil {
			return plan, err
		}
		m.Backup = bak
		if err := WriteFileAtomic(path, docs[i].out); err != nil {
			return plan, err
		}
	}
	return plan, nil
}

type converted struct {
	raw, out []byte
}

func planPageTags(dir string) (*TagPlan, []converted, error) {
	g, err := LoadGraph(dir)
	if err != nil {
		return nil, nil, err
	}
	referenced := map[string]bool{}
	for _, p := range g.Pages {
		walkBlocks(p.Top, nil, func(_ []int, b *Block) {
			for _, id := range b.BlockRefs {
				referenced[strings.ToLower(id)] = true
			}
		})
	}
	defs := map[string][]Field{}
	fieldsOf := func(tag string) []Field {
		key := strings.ToLower(tag)
		if f, ok := defs[key]; ok {
			return f
		}
		var doc *Document
		if p := g.ByLower[key]; p != nil && p.HasFile {
			doc = &Document{Blocks: p.Top}
		}
		defs[key] = TemplateFields(tag, doc)
		return defs[key]
	}
	plan := &TagPlan{Convert: []TagMove{}, Skip: []TagSkip{}}
	var docs []converted
	for _, p := range g.Pages {
		if !p.HasFile {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p.File)))
		if err != nil {
			return nil, nil, err
		}
		doc := ParseBytes(raw)
		first := firstOutlineBlock(doc)
		if first == nil {
			continue
		}
		line, _, _ := strings.Cut(first.Content, "\n")
		title, tags := titleAndTags(line)
		if len(tags) == 0 {
			continue
		}
		skip := func(reason string) {
			plan.Skip = append(plan.Skip, TagSkip{Page: p.Name, File: p.File, Block: line, Reason: reason})
		}
		move, reason := convertPage(doc, p.Name, first, title, tags, fieldsOf, referenced)
		if reason != "" {
			skip(reason)
			continue
		}
		move.File = p.File
		plan.Convert = append(plan.Convert, move)
		docs = append(docs, converted{raw: raw, out: Serialize(doc)})
	}
	return plan, docs, nil
}

func firstOutlineBlock(doc *Document) *Block {
	for _, b := range doc.Blocks {
		if !b.Pre {
			return b
		}
	}
	return nil
}

// convertPage rewrites doc's first block, b, into the page's tags and
// fields, or says why it doesn't.
func convertPage(doc *Document, page string, b *Block, title string, tags []string, fieldsOf func(string) []Field, referenced map[string]bool) (TagMove, string) {
	move := TagMove{Page: page, Removed: b.Content, Tags: tags, Fields: []Field{}}
	switch {
	case strings.Contains(b.Content, "\n"):
		return move, "its first block has more than one line"
	case !strings.EqualFold(title, page):
		return move, "its first block's text is not the page's name"
	case hasText(b.tail):
		return move, "text follows its first block outside the outline"
	}
	if pre := doc.Pre(); pre != nil {
		if strings.TrimSpace(pre.Content) != "" {
			return move, "it has text before its first block"
		}
	}
	for _, kv := range b.Properties {
		switch kv[0] {
		case "id":
			if referenced[strings.ToLower(kv[1])] {
				return move, "other blocks refer to its first block"
			}
		case "collapsed":
		default:
			return move, "its first block has the property " + kv[0] + "::"
		}
	}
	defined := func(name string) bool {
		for _, t := range tags {
			for _, f := range fieldsOf(t) {
				if strings.EqualFold(f.Name, name) {
					return true
				}
			}
		}
		return false
	}
	var lines []string
	for _, child := range b.Children {
		f, ok := ReadField(child.Content)
		switch {
		case strings.Contains(child.Content, "\n") || !ok:
			return move, fmt.Sprintf("%q under its first block is not a field", firstLineOf(child.Content))
		case !defined(f.Name):
			return move, fmt.Sprintf("no tag of its first block defines the field %q", f.Name)
		case len(child.Children) > 0 || len(child.Properties) > 0 || hasText(child.tail):
			return move, fmt.Sprintf("the field %q has more under it", f.Name)
		}
		if _, dup := PreField(doc.Pre(), f.Name); dup {
			return move, fmt.Sprintf("the page already has a property %q", f.Name)
		}
		move.Fields = append(move.Fields, f)
		lines = append(lines, strings.TrimSpace(child.Content))
	}
	if err := opDelete(doc, doc.PathOf(b)); err != nil {
		return move, err.Error()
	}
	setHeader(doc, Header{Tags: tags, Lines: lines})
	return move, ""
}

func firstLineOf(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

// titleAndTags splits a line into its text without tags, spaces made
// single, and its tags in order.
func titleAndTags(line string) (string, []string) {
	var words, tags []string
	r := []rune(line)
	start := 0
	flush := func(end int) {
		words = append(words, strings.Fields(string(r[start:end]))...)
	}
	for i := 0; i < len(r); i++ {
		if r[i] != '#' || i > 0 && r[i-1] != ' ' && r[i-1] != '\t' {
			continue
		}
		var name string
		end := i
		if i+2 < len(r) && r[i+1] == '[' && r[i+2] == '[' {
			k := strings.Index(string(r[i+3:]), "]]")
			if k < 0 {
				continue
			}
			inner := []rune(string(r[i+3:])[:k])
			name = strings.TrimSpace(string(inner))
			end = i + 3 + len(inner) + 2
		} else {
			j := i + 1
			for j < len(r) && isTagRune(r[j]) {
				j++
			}
			name = string(r[i+1 : j])
			end = j
		}
		if name == "" || strings.ContainsAny(name, "[]") || end < len(r) && r[end] != ' ' && r[end] != '\t' {
			continue
		}
		flush(i)
		tags = append(tags, name)
		start = end
		i = end - 1
	}
	flush(len(r))
	return strings.Join(words, " "), tags
}
