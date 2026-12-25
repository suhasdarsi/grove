package core

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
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
// PlanPageTags finds them; ApplyPageTags rewrites the pages a plan lists,
// and only those, into the page's own tags and fields, keeping a copy of
// each file in grove/bak first:
//
//	#[[Blog Post]]
//	Status: Draft
//
//	- The first paragraph.
//
// Only that shape is converted: a page (not a journal day) with nothing
// above its first bullet; a first block that is not a task, one line,
// its text the page's name (ignoring case and repeated spaces) followed
// only by tags, each with a definition; under it only fields those tags
// define, one line each, nothing under them; and nothing anywhere in the
// graph's text naming the block's id. Every other page whose first block
// has a tag is listed with why it stays. A converted page is no longer a
// candidate, so a second run changes nothing.

// TagMove is one page the conversion rewrites (or rewrote).
type TagMove struct {
	Page    string   `json:"page"`
	File    string   `json:"file"`
	SHA256  string   `json:"sha256"`        // the file's bytes the plan was made from
	Removed string   `json:"removed_block"` // the first block's text, which goes
	Tags    []string `json:"tags"`
	Fields  []Field  `json:"fields"`
	Backup  string   `json:"backup,omitempty"` // once applied: the file as it was
}

// TagSkip is a page left as it is, and why.
type TagSkip struct {
	Page   string `json:"page"`
	File   string `json:"file"`
	Block  string `json:"block,omitempty"`
	Reason string `json:"reason"`
}

// TagPlan is what the conversion would do to a graph.
type TagPlan struct {
	Convert []TagMove `json:"convert"`
	Skip    []TagSkip `json:"leave_alone"`
}

// TagFailure is a page the conversion could not write.
type TagFailure struct {
	Page   string `json:"page"`
	File   string `json:"file"`
	Error  string `json:"error"`
	Backup string `json:"backup,omitempty"` // made before the write failed: the file as it was
}

// TagResult is what ApplyPageTags did with a plan: every page the plan
// listed to convert is in exactly one of its lists.
type TagResult struct {
	Converted []TagMove    `json:"converted"`
	Skipped   []TagSkip    `json:"skipped"`   // changed since the plan, or no longer the shape
	Failed    []TagFailure `json:"failed"`    // could not be written; the conversion stopped there
	Untouched []TagMove    `json:"untouched"` // not tried, after a failure
}

// Err is the failure, if one stopped the conversion.
func (r *TagResult) Err() error {
	if len(r.Failed) == 0 {
		return nil
	}
	f := r.Failed[0]
	return fmt.Errorf("stopped at %s: %s", f.File, f.Error)
}

// PlanPageTags lists what ApplyPageTags would change in the graph at dir,
// and what it would leave alone and why. It writes nothing.
func PlanPageTags(dir string) (*TagPlan, error) {
	snap, err := takeSnapshot(dir)
	if err != nil {
		return nil, err
	}
	plan := &TagPlan{Convert: []TagMove{}, Skip: []TagSkip{}}
	for _, p := range snap.g.Pages {
		if !p.HasFile {
			continue
		}
		move, _, skip, candidate := snap.convert(p, snap.raw[p.File])
		switch {
		case !candidate:
		case skip != "":
			plan.Skip = append(plan.Skip, TagSkip{Page: p.Name, File: p.File, Block: move.Removed, Reason: skip})
		default:
			if err := canMake(dir, backupFolder(p.File)); err != nil { // the conversion could not keep it first
				plan.Skip = append(plan.Skip, TagSkip{Page: p.Name, File: p.File, Block: move.Removed, Reason: err.Error()})
				continue
			}
			plan.Convert = append(plan.Convert, move)
		}
	}
	return plan, nil
}

// ApplyPageTags converts exactly the pages plan lists, each only if its
// file still has the bytes the plan was made from and is still the shape
// above; any other is reported skipped. Each file is backed up, then
// replaced only if nothing wrote it meanwhile (WriteBacked). A page that
// can't be written stops the conversion; the result says what was
// converted, skipped, failed and left untouched. The error is for a graph
// that can't be read at all.
func ApplyPageTags(dir string, plan *TagPlan, now time.Time) (*TagResult, error) {
	snap, err := takeSnapshot(dir)
	if err != nil {
		return nil, err
	}
	res := &TagResult{Converted: []TagMove{}, Skipped: []TagSkip{}, Failed: []TagFailure{}, Untouched: []TagMove{}}
	for i, m := range plan.Convert {
		skip := func(reason string) {
			res.Skipped = append(res.Skipped, TagSkip{Page: m.Page, File: m.File, Block: m.Removed, Reason: reason})
		}
		p, raw := snap.byFile[m.File], snap.raw[m.File]
		if p == nil || sum(raw) != m.SHA256 {
			skip("it changed since the preview")
			continue
		}
		// The plan only names files the owner agreed to: the conversion
		// is made again from the file, and must be the one they saw.
		move, out, reason, candidate := snap.convert(p, raw)
		switch {
		case !candidate:
			skip("it is not a page the conversion takes")
			continue
		case reason != "":
			skip(reason)
			continue
		case move.Page != m.Page || move.Removed != m.Removed || fmt.Sprint(move.Tags, move.Fields) != fmt.Sprint(m.Tags, m.Fields):
			skip("its tags or fields are not the ones previewed")
			continue
		}
		bak, err := WriteBacked(dir, m.File, raw, true, out, now)
		switch {
		case errors.Is(err, ErrChanged):
			skip("it changed since the preview")
			continue
		case err != nil:
			res.Failed = append(res.Failed, TagFailure{Page: m.Page, File: m.File, Error: err.Error(), Backup: bak})
			res.Untouched = append(res.Untouched, plan.Convert[i+1:]...)
			return res, nil
		}
		move.Backup = bak
		res.Converted = append(res.Converted, move)
	}
	return res, nil
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// snapshot is the graph's pages and every page file's bytes, read once.
type snapshot struct {
	g      *Graph
	raw    map[string][]byte
	lower  map[string][]byte // raw, lower-cased, for finding ids
	byFile map[string]*Page
	linked map[string]bool // page files that are symbolic links: left alone
}

func takeSnapshot(dir string) (*snapshot, error) {
	g, err := LoadGraph(dir)
	if err != nil {
		return nil, err
	}
	s := &snapshot{g: g, raw: map[string][]byte{}, lower: map[string][]byte{}, byFile: map[string]*Page{}, linked: map[string]bool{}}
	for _, p := range g.Pages {
		if !p.HasFile {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p.File)))
		if err != nil {
			return nil, err
		}
		s.raw[p.File], s.lower[p.File], s.byFile[p.File] = raw, bytes.ToLower(raw), p
		if st, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(p.File))); err == nil && st.Mode()&os.ModeSymlink != 0 {
			s.linked[p.File] = true
		}
	}
	return s, nil
}

// definition is whether tag has a definition: a tag page with a fields
// block, or one with legacyFields.
func (s *snapshot) definition(tag string) bool {
	if legacyFields[strings.ToLower(tag)] != nil {
		return true
	}
	p := s.g.ByLower[strings.ToLower(tag)]
	return p != nil && p.HasFile && TemplateBlock(&Document{Blocks: p.Top}) != nil
}

// named is whether any page's text, with the file at rel as out, has id.
func (s *snapshot) named(id, rel string, out []byte) bool {
	id = strings.ToLower(id)
	for file, text := range s.lower {
		if file == rel {
			text = bytes.ToLower(out)
		}
		if bytes.Contains(text, []byte(id)) {
			return true
		}
	}
	return false
}

// convert reads a page's bytes and, if its first block has a tag (it is
// a candidate), converts it: the move and the new bytes, or why not.
func (s *snapshot) convert(p *Page, raw []byte) (move TagMove, out []byte, skip string, candidate bool) {
	doc := ParseBytes(raw)
	first := firstOutlineBlock(doc)
	if first == nil {
		return move, nil, "", false
	}
	var found []string
	ScanTags(first.Content, func(t string) { found = append(found, t) })
	if len(found) == 0 {
		return move, nil, "", false
	}
	move = TagMove{Page: p.Name, File: p.File, SHA256: sum(raw), Removed: first.Content, Fields: []Field{}}
	if s.linked[p.File] {
		return move, nil, "its file is a symbolic link", true
	}
	if err := Inside(s.g.Dir, p.File); err != nil {
		return move, nil, "its backup folder is outside the graph, through a symbolic link", true
	}
	out, skip = s.rewrite(doc, p, first, &move)
	return move, out, skip, true
}

func (s *snapshot) rewrite(doc *Document, p *Page, first *Block, move *TagMove) ([]byte, string) {
	switch {
	case p.Journal:
		return nil, "journal days stay as they are"
	case first.Marker != nil:
		return nil, "its first block is a task"
	case strings.Contains(first.Content, "\n"):
		return nil, "its first block has more than one line"
	case hasText(first.tail):
		return nil, "text follows its first block outside the outline"
	}
	if pre := doc.Pre(); pre != nil && (!allBlank(pre) || hasText(pre.tail)) {
		return nil, "it has properties or text above its first block"
	}
	title, tags := trailingTags(first.Content)
	var all []string
	ScanTags(first.Content, func(t string) { all = append(all, t) })
	if fmt.Sprint(all) != fmt.Sprint(tags) {
		return nil, "a tag is inside its first block's text, not after it"
	}
	if !strings.EqualFold(strings.Join(strings.Fields(title), " "), strings.Join(strings.Fields(p.Name), " ")) {
		return nil, "its first block's text is not the page's name"
	}
	move.Tags = tags
	for _, t := range tags {
		if err := s.g.Unambiguous(t); err != nil {
			return nil, err.Error()
		}
		if !s.definition(t) {
			return nil, TagMarkdown(t) + " has no definition (a tag page with fields)"
		}
	}
	id := ""
	for _, kv := range first.Properties {
		switch kv[0] {
		case "id": // one plain id, or the page stays: references to it must be found
			if id != "" || kv[1] == "" || strings.TrimSpace(kv[1]) != kv[1] || strings.ContainsAny(kv[1], " \t") {
				return nil, "its first block's id is unusual (more than one, or spaced)"
			}
			id = kv[1]
		case "collapsed":
		default:
			return nil, "its first block has the property " + kv[0] + "::"
		}
	}
	chk := s.g.CheckFields() // fields read from one file of two: the page stays
	defs := chk.Fields
	seen := map[string]bool{}
	lines := []string{}
	for _, child := range first.Children {
		f, ok := ReadField(child.Content)
		switch {
		case strings.Contains(child.Content, "\n") || !ok:
			return nil, fmt.Sprintf("%q under its first block is not a field", firstLineOf(child.Content))
		case seen[strings.ToLower(f.Name)]:
			return nil, fmt.Sprintf("the field %q is under it twice", f.Name)
		case len(child.Children) > 0 || len(child.Properties) > 0 || hasText(child.tail):
			return nil, fmt.Sprintf("the field %q has more under it", f.Name)
		}
		if _, def := defined(tags, defs, f.Name); !def {
			return nil, fmt.Sprintf("no tag of its first block defines the field %q", f.Name)
		}
		seen[strings.ToLower(f.Name)] = true
		move.Fields = append(move.Fields, f)
		lines = append(lines, child.Content)
	}
	if chk.Err != nil {
		return nil, chk.Err.Error()
	}

	// The new header: the blank lines there were above the first block,
	// the tag line, the fields, then the blank lines that were in and
	// after the block, which kept the outline apart.
	end := doc.Newline
	if len(first.head) > 0 && first.head[0].end != "" {
		end = first.head[0].end
	}
	var head []rawLine
	if pre := doc.Pre(); pre != nil {
		head = append(head, pre.head...)
	}
	var tagText []string
	for _, t := range tags {
		tagText = append(tagText, TagMarkdown(t))
	}
	head = append(head, rawLine{strings.Join(tagText, " "), end})
	for _, l := range lines {
		head = append(head, rawLine{l, end})
	}
	kept := append([]rawLine(nil), first.tail...)
	for _, child := range first.Children {
		kept = append(kept, child.tail...)
	}
	last := lastRawLine(first)
	rest := len(doc.Blocks) - 1
	if doc.Pre() != nil {
		rest--
	}
	if len(kept) == 0 && rest > 0 {
		kept = append(kept, rawLine{"", end})
	}
	head = append(head, kept...)
	if rest == 0 { // the file ends as the block did
		head[len(head)-1].end = last.end
	}
	pre := newBlock()
	pre.Pre = true
	pre.head = head
	refreshPre(pre)
	var blocks []*Block
	blocks = append(blocks, pre)
	for _, b := range doc.Blocks {
		if !b.Pre && b != first {
			blocks = append(blocks, b)
		}
	}
	bodyBefore := body(&Document{Blocks: blocks[1:], Newline: doc.Newline, IndentUnit: doc.IndentUnit, finalNewline: doc.finalNewline})
	doc.Blocks = blocks
	out := Serialize(doc)

	re := ParseBytes(out)
	got := PreHeader(re.Pre(), defs)
	if re.Pre() == nil || len(re.Pre().head) != len(head) || !bytes.Equal(body(re), bodyBefore) ||
		fmt.Sprint(got.Tags, got.Fields) != fmt.Sprint(tags, move.Fields) {
		return nil, "it would not read back the same once converted"
	}
	if id != "" && s.named(id, move.File, out) {
		return nil, "other text names its first block's id"
	}
	return out, ""
}

// lastRawLine is the last line a block and its children own.
func lastRawLine(b *Block) rawLine {
	for len(b.Children) > 0 {
		b = b.Children[len(b.Children)-1]
	}
	if len(b.tail) > 0 {
		return b.tail[len(b.tail)-1]
	}
	return b.head[len(b.head)-1]
}

func firstOutlineBlock(doc *Document) *Block {
	for _, b := range doc.Blocks {
		if !b.Pre {
			return b
		}
	}
	return nil
}

func firstLineOf(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

// trailingTags splits a line into its text and the tags at its end, each
// after a space: "Title #[[Blog Post]] #idea" is "Title" and both.
func trailingTags(line string) (string, []string) {
	var tags []string
	s := strings.TrimRight(line, " \t")
	for {
		var name string
		at := -1
		if strings.HasSuffix(s, "]]") {
			if k := strings.LastIndex(s, "#[["); k >= 0 {
				name, at = strings.TrimSpace(s[k+3:len(s)-2]), k
				if name == "" || strings.ContainsAny(name, "[]") {
					at = -1
				}
			}
		} else if k := strings.LastIndexByte(s, '#'); k >= 0 && k+1 < len(s) {
			name, at = s[k+1:], k
			for _, r := range name {
				if !isTagRune(r) {
					at = -1
					break
				}
			}
		}
		if at < 0 || at > 0 && s[at-1] != ' ' && s[at-1] != '\t' {
			break
		}
		tags = append([]string{name}, tags...)
		s = strings.TrimRight(s[:at], " \t")
	}
	return s, tags
}
