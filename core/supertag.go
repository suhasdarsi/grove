package core

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Supertags: a tag that defines fields. A tag's page defines them in a
// block marked `supertag-template:: true`, one child "Name: default" each.
//
// A block carries a tag in its text ("Draft post #[[Blog Post]]") and its
// fields as child blocks ("Status: Draft").
//
// A page carries tags in its header, the text before its first bullet: a
// first line made only of tags, then its fields one a line in the same
// "Name: value" form, up to the first blank line:
//
//	#[[Blog Post]] #idea
//	Status: Draft
//	Published: [[2026-12-01]]
//
//	- The first block of the page
//
// The header is the tag line (the first line after any `key:: value`
// properties, not indented, made only of tags) and the lines right after
// it that are fields one of those tags defines. It ends at the first line
// that is neither: a blank line, prose, a fence. A field-shaped line no
// tag defines is the page's own text, and nothing ever writes to it. An
// older `key:: value` property shows as a field of its name, unless it is
// bookkeeping (HiddenProperty), which is never shown or set as a field.
//
// Header edits change only their own lines, byte for byte elsewhere, and
// are refused when the result would not read back as the same header
// with the same outline below it.

// TemplateMarker is the property marking a tag page's field definitions.
const TemplateMarker = "supertag-template"

// IsTemplate is whether b is a definition block: its TemplateMarker is
// "true". Of two, the first counts, as for every property read twice
// (BlockField, TagIcon, the app's property). Its descendants
// are the fields' defaults, never uses of a tag: the one rule for the
// index, its counts, tagged, the app and tag deletion (walkUses).
func IsTemplate(b *Block) bool {
	for _, kv := range b.Properties {
		if kv[0] == TemplateMarker {
			return kv[1] == "true"
		}
	}
	return false
}

// walkUses is walkBlocks without definition blocks and what is under
// them: the blocks that can use a tag.
func walkUses(blocks []*Block, prefix []int, visit func(path []int, b *Block)) {
	for i, b := range blocks {
		if IsTemplate(b) && !b.Pre { // a page header's tag line is the page's own, marker or not
			continue
		}
		path := append(slices.Clip(prefix), i)
		visit(path, b)
		walkUses(b.Children, path, visit)
	}
}

// legacyFields are the fields the "Action Item" tag had built in. They are
// still read without a definition, so tasks tagged with it keep their
// fields, but Grove writes none of them into a new use (Field.Legacy).
var legacyFields = map[string][]string{"action item": {"Due", "Captured", "Source"}}

// Field is one "Name: value" line. A tag's definition of it also has
// its type and, for a choice, its options (fieldtype.go).
type Field struct {
	automatic OptionColors
	Name      string       `json:"name"`
	Value     string       `json:"value"`
	Type      string       `json:"type,omitempty"`
	Options   []string     `json:"options,omitempty"`
	Colors    OptionColors `json:"optionColors,omitempty"`
	From      string       `json:"from,omitempty"` // a reference's type
	Legacy    bool         `json:"-"`              // of legacyFields, not of a definition: read, never added
}

// ReadField reads a "Name: value" line. Whether it is a field depends on
// the tags around it (see above); this only reads its shape: the line
// starts with a valid field name, then a colon.
func ReadField(line string) (Field, bool) {
	name, value, ok := strings.Cut(line, ":")
	if !ok || strings.HasPrefix(value, ":") || !ValidFieldName(strings.TrimRight(name, " \t")) {
		return Field{}, false
	}
	return Field{Name: strings.TrimRight(name, " \t"), Value: strings.TrimSpace(value)}, true
}

// ValidFieldName is whether name can be a field's: it starts with a
// letter or digit, has no colon, brackets, # or backticks, no line break,
// and is not bookkeeping. Anything else would not read back as a field.
func ValidFieldName(name string) bool {
	if name == "" || strings.ContainsAny(name, ":[]#`|\r\n\t") || HiddenProperty(name) {
		return false
	}
	first := []rune(name)[0]
	last := []rune(name)[len([]rune(name))-1]
	return (unicode.IsLetter(first) || unicode.IsDigit(first)) && last != ' '
}

// HiddenProperty is whether a property is bookkeeping Grove and Logseq
// keep for themselves: never shown, and never set, as a field.
func HiddenProperty(key string) bool {
	k := strings.ToLower(strings.TrimSpace(key))
	switch k {
	case "id", "collapsed", "heading", "background-color", "created-at", "updated-at", "custom-id", TemplateMarker, IconProperty, ColorProperty:
		return true
	}
	return strings.HasPrefix(k, "logseq.") || strings.HasPrefix(k, "hl-")
}

// FieldLine writes a field as its line.
func FieldLine(f Field) string {
	if f.Value == "" {
		return f.Name + ":"
	}
	return f.Name + ": " + f.Value
}

// TagMarkdown writes a tag: #name, or #[[name]] when the name has
// characters a bare tag can't.
func TagMarkdown(name string) string {
	if name == "" || strings.ContainsFunc(name, func(r rune) bool { return !isTagRune(r) }) {
		return "#[[" + name + "]]"
	}
	return "#" + name
}

func isTagRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r) || r == '_' || r == '-' || r == '/' // a mark: Devanagari's vowel signs, an accent written apart
}

// tagTok is one tag of a tag line: its name and its bytes in the line.
type tagTok struct {
	name       string
	start, end int
}

// tagTokens reads a line made only of tags and spaces, not indented.
func tagTokens(line string) ([]tagTok, bool) {
	if line == "" || line[0] == ' ' || line[0] == '\t' {
		return nil, false
	}
	var toks []tagTok
	i := 0
	for i < len(line) {
		if line[i] == ' ' || line[i] == '\t' {
			i++
			continue
		}
		if line[i] != '#' || i+1 >= len(line) {
			return nil, false
		}
		start := i
		var name string
		if strings.HasPrefix(line[i:], "#[[") {
			end := strings.Index(line[i+3:], "]]")
			if end < 0 {
				return nil, false
			}
			name = strings.TrimSpace(line[i+3 : i+3+end])
			i += 3 + end + 2
			if name == "" || strings.ContainsAny(name, "[]") {
				return nil, false
			}
		} else {
			j := i + 1
			for j < len(line) {
				r, n := utf8.DecodeRuneInString(line[j:])
				if !isTagRune(r) {
					break
				}
				j += n
			}
			name = line[i+1 : j]
			i = j
			if name == "" {
				return nil, false
			}
		}
		if i < len(line) && line[i] != ' ' && line[i] != '\t' {
			return nil, false
		}
		toks = append(toks, tagTok{name, start, i})
	}
	return toks, len(toks) > 0
}

// TagLine reads a line made only of tags and spaces, not indented: the
// tags, or false for any other line (a "# Heading" is not one).
func TagLine(line string) ([]string, bool) {
	toks, ok := tagTokens(line)
	var tags []string
	for _, t := range toks {
		tags = append(tags, t.name)
	}
	return tags, ok
}

// TemplateFields are the fields a tag page's definition block defines,
// with their defaults, types and options, plus legacyFields (text). page
// may be nil.
func TemplateFields(tag string, page *Document) []Field {
	var fields []Field
	add := func(f Field) {
		for _, old := range fields {
			if strings.EqualFold(old.Name, f.Name) {
				return
			}
		}
		fields = append(fields, f)
	}
	if t := TemplateBlock(page); t != nil {
		for _, row := range t.Children {
			first, _, _ := strings.Cut(row.Content, "\n")
			if f, ok := ReadField(first); ok { // a name that would not read back is no field
				f.Type, f.Options, f.From = readFieldType(row)
				f.Colors, _ = readOptionColors(row)
				f.automatic = automaticColors(f.Options)
				add(f)
			}
		}
	}
	for _, name := range legacyFields[strings.ToLower(tag)] {
		add(Field{Name: name, Type: TypeText, Legacy: true})
	}
	return fields
}

// TemplateBlock is a tag page's definition block, or nil.
func TemplateBlock(page *Document) *Block {
	if page == nil {
		return nil
	}
	for _, b := range page.Blocks {
		if IsTemplate(b) {
			return b
		}
	}
	return nil
}

// Defs gives the fields a tag defines (TemplateFields, from wherever the
// caller keeps tag pages).
type Defs func(tag string) []Field

// Header is a page's tags and the fields its header writes.
type Header struct {
	Tags   []string
	Fields []Field // the defined fields written in the header, in order
	tagAt  int     // the tag line's index among the header block's lines; -1 for none
	lines  []int   // each field's line
	start  int     // the first line after the properties
	end    int     // the first line after the header
}

// defined is whether one of tags defines name, and its spelling there.
func defined(tags []string, defs Defs, name string) (string, bool) {
	if defs == nil {
		return "", false
	}
	for _, t := range tags {
		for _, f := range defs(t) {
			if strings.EqualFold(f.Name, name) {
				return f.Name, true
			}
		}
	}
	return "", false
}

// preTexts are the header block's lines as they will be written.
func preTexts(pre *Block) []string {
	var out []string
	if !pre.edited {
		for _, ln := range pre.head {
			out = append(out, ln.text)
		}
		return out
	}
	for _, kv := range pre.Properties {
		out = append(out, kv[0]+":: "+kv[1])
	}
	if pre.Content != "" {
		out = append(out, strings.Split(pre.Content, "\n")...)
	}
	n := len(pre.head)
	for n > 0 && isBlank(pre.head[n-1].text) {
		n--
	}
	for _, ln := range pre.head[n:] {
		out = append(out, ln.text)
	}
	return out
}

// ReadHeader reads a page's header (see above).
func ReadHeader(doc *Document, defs Defs) Header { return PreHeader(doc.Pre(), defs) }

// PreHeader is ReadHeader for the page's header block (nil for none).
func PreHeader(pre *Block, defs Defs) Header {
	h := Header{tagAt: -1}
	if pre == nil {
		return h
	}
	lines := preTexts(pre)
	i := 0
	for i < len(lines) && propertyLine.MatchString(lines[i]) {
		i++
	}
	h.start, h.end = i, i
	for i < len(lines) && isBlank(lines[i]) {
		i++
	}
	if i == len(lines) {
		return h
	}
	tags, ok := TagLine(lines[i])
	if !ok {
		return h
	}
	h.Tags, h.tagAt = tags, i
	seen := map[string]bool{}
	for i++; i < len(lines); i++ {
		f, ok := ReadField(lines[i])
		if !ok {
			break
		}
		if _, def := defined(tags, defs, f.Name); !def || seen[strings.ToLower(f.Name)] {
			break
		}
		seen[strings.ToLower(f.Name)] = true
		h.Fields = append(h.Fields, f)
		h.lines = append(h.lines, i)
	}
	h.end = i
	return h
}

// HeaderText is the page's own text before its first bullet: the lines
// after its header, without blank lines at the ends (all of them, after
// the properties, when there is no tag line).
func HeaderText(pre *Block, h Header) string {
	if pre == nil {
		return ""
	}
	lines := preTexts(pre)
	from := h.end
	if h.tagAt < 0 {
		from = h.start
	}
	return strings.Trim(strings.Join(lines[min(from, len(lines)):], "\n"), "\n \t")
}

// PreField is the page's value for a field: its header line, else a
// property of that name that is not bookkeeping.
func PreField(pre *Block, name string, defs Defs) (string, bool) {
	if pre == nil || HiddenProperty(name) {
		return "", false
	}
	for _, f := range PreHeader(pre, defs).Fields {
		if strings.EqualFold(f.Name, name) {
			return f.Value, true
		}
	}
	for _, kv := range pre.Properties {
		if strings.EqualFold(kv[0], name) {
			return kv[1], true
		}
	}
	return "", false
}

// HeaderField is PreField for the page.
func HeaderField(doc *Document, name string, defs Defs) (string, bool) {
	return PreField(doc.Pre(), name, defs)
}

// ErrHeader is a header edit refused because the result would not read
// back as written.
var ErrHeader = errors.New("that would not read back as the same page header")

// lineKinds says what each header line means: a property ("prop " and
// the line), "blank", the "tag" line, a field ("field " and its name, in
// lower case) or "text".
func lineKinds(lines []string, defs Defs) []string {
	kinds := make([]string, len(lines))
	i := 0
	for ; i < len(lines) && propertyLine.MatchString(lines[i]); i++ {
		kinds[i] = "prop " + lines[i]
	}
	for ; i < len(lines) && isBlank(lines[i]); i++ {
		kinds[i] = "blank"
	}
	if i < len(lines) {
		if tags, ok := TagLine(lines[i]); ok {
			kinds[i] = "tag"
			seen := map[string]bool{}
			for i++; i < len(lines); i++ {
				f, ok := ReadField(lines[i])
				name := strings.ToLower(f.Name)
				if _, def := defined(tags, defs, f.Name); !ok || !def || seen[name] {
					break
				}
				seen[name] = true
				kinds[i] = "field " + name
			}
		}
	}
	for ; i < len(lines); i++ {
		kinds[i] = pick(isBlank(lines[i]), "blank", "text")
	}
	return kinds
}

// matchLines pairs the lines of a and b with equal text, in order (a
// longest common subsequence): the lines an edit did not touch.
func matchLines(a, b []string) [][2]int {
	n, m := len(a), len(b)
	l := make([][]int, n+1)
	for i := range l {
		l[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				l[i][j] = l[i+1][j+1] + 1
			} else {
				l[i][j] = max(l[i+1][j], l[i][j+1])
			}
		}
	}
	var out [][2]int
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case a[i] == b[j]:
			out = append(out, [2]int{i, j})
			i++
			j++
		case l[i+1][j] >= l[i][j+1]:
			i++
		default:
			j++
		}
	}
	return out
}

// headerEdit is what an edit may do to the meaning of lines it did not
// write: adding a tag may make text lines fields (adopt), removing one may
// make its fields text (drop). Either may move field lines, so that the
// fields a page's tags define stay together under the tag line.
type headerEdit struct {
	adopt, drop string // the tag added or removed
	adopted     []string
	order       []int // the header lines' new order (moveLines); nil: as they were
}

// moveLines puts the header's lines in order, each place keeping its line
// ending, and tells e, so that the check follows the lines.
func (e *headerEdit) moveLines(pre *Block, order []int) {
	for i, k := range order {
		if i != k {
			texts := lineTexts(pre.head)
			for i, k := range order {
				pre.head[i].text = texts[k]
			}
			e.order = order
			return
		}
	}
}

// gatherFields moves the lines that name a field tag defines, among the
// "Name: value" lines from to on, up to to: a type put back picks up the
// lines it left, also those below another's.
func (e *headerEdit) gatherFields(pre *Block, from, to int, tag string, defs Defs) {
	seen := map[string]bool{}
	for i := from; i < to; i++ {
		if f, ok := ReadField(pre.head[i].text); ok {
			seen[strings.ToLower(f.Name)] = true
		}
	}
	var moved, rest []int
	i := to
	for ; i < len(pre.head); i++ {
		f, ok := ReadField(pre.head[i].text)
		if !ok {
			break
		}
		if name := strings.ToLower(f.Name); !seen[name] && tagDefines(tag, defs, name) {
			seen[name] = true
			moved = append(moved, i)
		} else {
			rest = append(rest, i)
		}
	}
	if len(moved) == 0 {
		return
	}
	order := make([]int, 0, len(pre.head))
	for k := 0; k < to; k++ {
		order = append(order, k)
	}
	order = append(append(order, moved...), rest...)
	for ; i < len(pre.head); i++ {
		order = append(order, i)
	}
	e.moveLines(pre, order)
}

// keepFields moves the header's fields that one of tags defines above the
// others, so that taking a tag off leaves them fields.
func (e *headerEdit) keepFields(pre *Block, h Header, tags []string, defs Defs) {
	var kept, dropped []int
	for k, i := range h.lines {
		if _, ok := defined(tags, defs, h.Fields[k].Name); ok {
			kept = append(kept, i)
		} else {
			dropped = append(dropped, i)
		}
	}
	if len(kept) == 0 || len(dropped) == 0 {
		return
	}
	order := make([]int, 0, len(pre.head))
	for k := 0; k < h.lines[0]; k++ {
		order = append(order, k)
	}
	order = append(append(order, kept...), dropped...)
	for k := h.end; k < len(pre.head); k++ {
		order = append(order, k)
	}
	e.moveLines(pre, order)
}

// leftFields is whether the "Name: value" lines from i on name a field of
// tag: what a type taken off a page left there.
func leftFields(pre *Block, i int, tag string, defs Defs) bool {
	for ; i < len(pre.head); i++ {
		f, ok := ReadField(pre.head[i].text)
		if !ok {
			return false
		}
		if tagDefines(tag, defs, f.Name) {
			return true
		}
	}
	return false
}

// without are the tags but every one named tag.
func without(tags []string, tag string) []string {
	var out []string
	for _, t := range tags {
		if !strings.EqualFold(t, tag) {
			out = append(out, t)
		}
	}
	return out
}

// meansTheSame is whether the edit from before to after changed only
// what it wrote: every untouched line means what it did (but for e's
// allowance), every line it removed or wrote is a tag line, field,
// property or blank line, and no new field line sits on prose.
func meansTheSame(before, after []string, defs Defs, e *headerEdit) bool {
	kb, ka := lineKinds(before, defs), lineKinds(after, defs)
	if e.order != nil { // the lines where the edit moved them, meaning what they did
		moved, kinds := make([]string, len(before)), make([]string, len(before))
		for i, k := range e.order {
			moved[i], kinds[i] = before[k], kb[k]
		}
		before, kb = moved, kinds
	}
	same := func(i, j int) bool { // before[i] and after[j], the same text: the same meaning?
		x, y := kb[i], ka[j]
		switch {
		case x == y:
		case e.adopt != "" && x == "text" && strings.HasPrefix(y, "field "):
			e.adopted = append(e.adopted, after[j])
		case e.drop != "" && strings.HasPrefix(x, "field ") && y == "text" && tagDefines(e.drop, defs, x[6:]):
		default:
			return false
		}
		return true
	}
	// The lines before and after the edit are where they were, counted
	// from the start and from the end: compared by position, in linear
	// time. Only the few lines between are lined up by text.
	pre := 0
	for pre < len(before) && pre < len(after) && before[pre] == after[pre] {
		pre++
	}
	suf := 0
	for suf < len(before)-pre && suf < len(after)-pre && before[len(before)-1-suf] == after[len(after)-1-suf] {
		suf++
	}
	mb, ma := before[pre:len(before)-suf], after[pre:len(after)-suf]
	if len(mb)+len(ma) > 400 { // an edit writes a few lines; this is something else
		return false
	}
	var untouchedB, untouchedA []bool = make([]bool, len(mb)), make([]bool, len(ma))
	for i := 0; i < pre; i++ {
		if !same(i, i) {
			return false
		}
	}
	for _, p := range matchLines(mb, ma) {
		untouchedB[p[0]], untouchedA[p[1]] = true, true
		if !same(pre+p[0], pre+p[1]) {
			return false
		}
	}
	for k := 1; k <= suf; k++ {
		if !same(len(before)-k, len(after)-k) {
			return false
		}
	}
	for i := range mb {
		if !untouchedB[i] && kb[pre+i] == "text" {
			return false
		}
	}
	for i := range ma {
		j := pre + i
		if untouchedA[i] {
			continue
		}
		if ka[j] == "text" {
			return false
		}
		// A new field line right on prose or a fence: refused. A field
		// line changed in place is not new, and one above a "Name: value"
		// line no tag defines (a type's left there) reads as written.
		if len(after) > len(before) && strings.HasPrefix(ka[j], "field ") && j+1 < len(ka) && ka[j+1] == "text" {
			if _, field := ReadField(after[j+1]); !field {
				return false
			}
		}
	}
	return true
}

func tagDefines(tag string, defs Defs, name string) bool {
	_, ok := defined([]string{tag}, defs, name)
	return ok
}

func lineTexts(head []rawLine) []string {
	out := make([]string, len(head))
	for i, ln := range head {
		out[i] = ln.text
	}
	return out
}

// editHeader runs fn on the page's header block, made if fn needs it,
// and keeps the result only if it reads back the same (the same tags and
// fields, every header line still the header block's, the outline below
// byte for byte as it was) and every line fn did not write means what
// it meant (meansTheSame).
func editHeader(doc *Document, defs Defs, e *headerEdit, fn func(pre *Block) (bool, error)) (bool, error) {
	blocks := append([]*Block(nil), doc.Blocks...)
	pre := doc.Pre()
	if pre == nil {
		pre = newBlock()
		pre.Pre = true
		doc.Blocks = insertAt(doc.Blocks, 0, pre)
	} else if pre.edited { // its lines as they will be written, to edit those
		lines := emitPre(nil, pre, doc)
		n := len(lines) - len(pre.tail)
		pre.head, pre.edited = lines[:n], false
	}
	before := append([]rawLine(nil), pre.head...)
	bodyBefore := body(doc)
	undo := func() {
		pre.head = before
		refreshPre(pre)
		doc.Blocks = blocks
	}
	changed, err := fn(pre)
	if err != nil || !changed {
		undo()
		return false, err
	}
	refreshPre(pre)
	if len(pre.head) == 0 && !hasText(pre.tail) { // nothing left of a header
		doc.Blocks = removeAt(doc.Blocks, 0)
	}
	re := ParseBytes(Serialize(doc))
	want, got := PreHeader(doc.Pre(), defs), PreHeader(re.Pre(), defs)
	same := bytes.Equal(body(re), bodyBefore) && bytes.Equal(body(doc), bodyBefore) &&
		fmt.Sprint(want.Tags, want.Fields) == fmt.Sprint(got.Tags, got.Fields) &&
		(doc.Pre() == nil) == (re.Pre() == nil) &&
		(doc.Pre() == nil || len(re.Pre().head) == len(doc.Pre().head)) &&
		meansTheSame(lineTexts(before), lineTexts(pre.head), defs, e)
	if !same {
		undo()
		return false, ErrHeader
	}
	return true, nil
}

// body is the page's bytes after its header block.
func body(doc *Document) []byte {
	blocks := doc.Blocks
	if len(blocks) > 0 && blocks[0].Pre {
		blocks = blocks[1:]
	}
	var out []rawLine
	out = emitSiblings(out, blocks, 0, -1, "", doc)
	var b []byte
	for _, ln := range out {
		b = append(b, ln.text...)
		b = append(b, ln.end...)
	}
	return b
}

func allBlank(pre *Block) bool {
	for _, ln := range pre.head {
		if !isBlank(ln.text) {
			return false
		}
	}
	return true
}

// refreshPre reads the header block's properties and text again from its
// lines.
func refreshPre(pre *Block) {
	pre.Properties = [][2]string{}
	pre.Content = ""
	pre.readPre()
	pre.ID = ""
	for _, kv := range pre.Properties {
		if kv[0] == "id" {
			pre.ID = kv[1]
		}
	}
	pre.PageRefs, pre.BlockRefs = collectRefs(pre.Content, pre.Properties)
}

// insertLine puts text at line i of the header block, ending like the
// lines around it.
func insertLine(doc *Document, pre *Block, i int, text string) {
	end := doc.Newline
	if i > 0 {
		if prev := &pre.head[i-1]; prev.end == "" { // was the file's last line
			prev.end = doc.Newline
			end = ""
		} else {
			end = prev.end
		}
	} else if len(pre.head) > 0 && pre.head[0].end != "" {
		end = pre.head[0].end
	}
	pre.head = append(pre.head, rawLine{})
	copy(pre.head[i+1:], pre.head[i:])
	pre.head[i] = rawLine{text, end}
}

func deleteLine(pre *Block, i int) {
	last := i == len(pre.head)-1 && pre.head[i].end == ""
	pre.head = append(pre.head[:i], pre.head[i+1:]...)
	if last && i > 0 {
		pre.head[i-1].end = ""
	}
}

// AddPageTag tags the page, writing a line for each of the tag's fields
// (with its default) that the page has no value for yet. It reports
// whether the page changed; a page with the tag already is left alone.
func AddPageTag(doc *Document, tag string, defs Defs) (bool, error) {
	changed, _, err := AddPageTagAdopting(doc, tag, defs)
	return changed, err
}

// AddPageTagAdopting is AddPageTag, and also says which of the page's
// header lines were text and are now fields, as the rule makes them: a
// line "Name: value" right after the tag line is a field of any tag on
// the page that defines Name. Lines a type taken off left behind are
// picked up again, with their values.
func AddPageTagAdopting(doc *Document, tag string, defs Defs) (bool, []string, error) {
	if tag == "" || strings.ContainsAny(tag, "[]#\r\n") {
		return false, nil, fmt.Errorf("not a tag name: %q", tag)
	}
	e := &headerEdit{adopt: tag}
	changed, err := editHeader(doc, defs, e, func(pre *Block) (bool, error) {
		h := PreHeader(pre, defs)
		for _, t := range h.Tags {
			if strings.EqualFold(t, tag) {
				return false, nil
			}
		}
		first := h.start // the first line with text
		for first < len(pre.head) && isBlank(pre.head[first].text) {
			first++
		}
		switch {
		case h.tagAt >= 0:
			e.gatherFields(pre, h.tagAt+1, h.end, tag, defs)
			line := &pre.head[h.tagAt]
			line.text = strings.TrimRight(line.text, " \t") + " " + TagMarkdown(tag)
		case leftFields(pre, first, tag, defs): // a type put back: the tag goes right above its lines
			e.gatherFields(pre, first, first, tag, defs)
			insertLine(doc, pre, first, TagMarkdown(tag))
		default:
			at := h.start
			insertLine(doc, pre, at, TagMarkdown(tag))
			at++
			if at == len(pre.head) || !isBlank(pre.head[at].text) { // keep what follows apart from the header
				insertLine(doc, pre, at, "")
			}
		}
		refreshPre(pre)
		h = PreHeader(pre, defs)
		at := h.end
		for _, f := range defs(tag) {
			if _, ok := PreField(pre, f.Name, defs); ok || f.Legacy {
				continue
			}
			insertLine(doc, pre, at, FieldLine(f))
			at++
		}
		if at > h.end && at < len(pre.head) && !isBlank(pre.head[at].text) {
			if _, field := ReadField(pre.head[at].text); !field { // prose stays apart from the new fields
				insertLine(doc, pre, at, "")
			}
		}
		return true, nil
	})
	if !changed {
		e.adopted = nil
	}
	return changed, e.adopted, err
}

// RemovePageTag takes the tag off the page's tag line, or the line when
// it was the only tag. The field lines stay: they are the person's
// values, and read as text once no tag defines them; the fields another
// tag defines move above them, to stay fields. It reports whether the
// page had the tag.
func RemovePageTag(doc *Document, tag string, defs Defs) (bool, error) {
	e := &headerEdit{drop: tag}
	return editHeader(doc, defs, e, func(pre *Block) (bool, error) {
		h := PreHeader(pre, defs)
		if h.tagAt < 0 {
			return false, nil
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
			others := slices.Delete(slices.Clone(h.Tags), k, k+1)
			e.keepFields(pre, h, others, defs)
			from, to := t.start, t.end
			if k > 0 { // the space before it goes with it
				from = toks[k-1].end
			} else {
				to = toks[1].start
			}
			pre.head[h.tagAt].text = line[:from] + line[to:]
			return true, nil
		}
		return false, nil
	})
}

// SetPageField sets one of the page's fields: its header line, else a
// property of that name; else, when a tag of the page defines it, a new
// line at the end of the header. Bookkeeping can't be set, nor a name no
// tag defines and no property has. Setting the value a field has
// already changes nothing. It reports whether the page changed.
func SetPageField(doc *Document, name, value string, defs Defs) (bool, error) {
	value = strings.TrimSpace(value)
	if HiddenProperty(name) {
		return false, fmt.Errorf("%q is kept by Grove for itself and is not a field", name)
	}
	if strings.ContainsAny(value, "\r\n") {
		return false, errors.New("a field's value is one line")
	}
	return editHeader(doc, defs, &headerEdit{}, func(pre *Block) (bool, error) {
		h := PreHeader(pre, defs)
		for k, f := range h.Fields {
			if strings.EqualFold(f.Name, name) {
				if f.Value == value {
					return false, nil
				}
				label, _, _ := strings.Cut(pre.head[h.lines[k]].text, ":")
				pre.head[h.lines[k]].text = FieldLine(Field{Name: label, Value: value})
				return true, nil
			}
		}
		for i, kv := range pre.Properties { // property lines are the block's first lines
			if strings.EqualFold(kv[0], name) {
				if strings.TrimSpace(kv[1]) == value {
					return false, nil
				}
				pre.head[i].text = kv[0] + ":: " + value
				return true, nil
			}
		}
		spelled, ok := defined(h.Tags, defs, name)
		if !ok {
			return false, fmt.Errorf("no tag of the page defines the field %q", name)
		}
		insertLine(doc, pre, h.end, FieldLine(Field{Name: spelled, Value: value}))
		return true, nil
	})
}
