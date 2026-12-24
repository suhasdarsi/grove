package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Writing a field's type and options into a tag's definition block, a
// field's value into a block, and renaming an option across the notes.

// definitionRow is the definition block's line for a field.
// FieldRow is the definition's row of field (its "Name: default" block),
// or nil.
func FieldRow(template *Block, field string) *Block { return definitionRow(template, field) }

func definitionRow(template *Block, field string) *Block {
	if template == nil {
		return nil
	}
	for _, row := range template.Children {
		if f, ok := ReadField(firstLineOf(row.Content)); ok && strings.EqualFold(f.Name, field) {
			return row
		}
	}
	return nil
}

// setLine sets row's child "key: value" line: changed in place, added
// when missing, removed when value is "". Only the line's own first line
// changes: what is written under it (more lines, child blocks) stays,
// and a line with anything under it is not removed (the error says so).
func setLine(doc *Document, row *Block, key, value string) error {
	var line *Block
	for _, child := range row.Children {
		k, _, ok := strings.Cut(firstLineOf(child.Content), ":")
		if ok && strings.EqualFold(strings.TrimSpace(k), key) {
			if line != nil { // the reader takes the last, an edit the first: neither is sure
				return fmt.Errorf("the field has two %q lines; keep one on the tag's page, then try again", key)
			}
			line = child
		}
	}
	content := key + ": " + value
	switch {
	case line == nil && value == "":
		return nil
	case line == nil:
		b := AppendBlock(doc, row, content)
		if b.Content == content {
			return nil
		}
		return ApplyOps(doc, []Op{{Op: "set_content", At: doc.PathOf(b), Content: content}})
	case value == "" && (len(line.Children) > 0 || len(line.Properties) > 0 || strings.Contains(line.Content, "\n") || hasText(line.tail)):
		return fmt.Errorf("the %q line has more written under it; remove that first, or edit the tag's page", key)
	case value == "":
		return ApplyOps(doc, []Op{{Op: "delete", At: doc.PathOf(line)}})
	}
	if _, rest, more := strings.Cut(line.Content, "\n"); more {
		content += "\n" + rest
	}
	if line.Content == content {
		return nil
	}
	return ApplyOps(doc, []Op{{Op: "set_content", At: doc.PathOf(line), Content: content}})
}

// SetFieldType writes the field's type under its line in the definition
// block: "type: choice"; text, the default, as no line at all. A choice's
// options line stays when the type changes, so changing back keeps them.
func SetFieldType(doc *Document, template *Block, field, typ string) error {
	row := definitionRow(template, field)
	if row == nil {
		return fmt.Errorf("the definition has no field %q", field)
	}
	t, known := TypeNamed(typ)
	if !known {
		return fmt.Errorf("not a field type: %q (one of %s)", typ, strings.Join(FieldTypes, ", "))
	}
	typ = t
	return setLine(doc, row, "type", pick(typ == TypeText, "", typ))
}

// SetFieldFrom writes the type a reference field takes: "from: Person".
func SetFieldFrom(doc *Document, template *Block, field, from string) error {
	row := definitionRow(template, field)
	if row == nil {
		return fmt.Errorf("the definition has no field %q", field)
	}
	if from = typeWord(from); strings.ContainsAny(from, "[]#\r\n") {
		return fmt.Errorf("not a type's name: %q", from)
	}
	return setLine(doc, row, "from", from)
}

// CheckOption is whether s can be one of a choice's options: one line,
// no comma (they separate options), no | (it separates a live query's
// parts), not empty.
func CheckOption(s string) error {
	switch {
	case strings.TrimSpace(s) == "":
		return errors.New("an option needs a name")
	case strings.ContainsAny(s, ",|\r\n"):
		return errors.New("an option can't hold a comma, a | or a line break")
	}
	return nil
}

// SetFieldOptions writes a choice field's options line: "options: Draft,
// In review, Published"; none, as no line.
func SetFieldOptions(doc *Document, template *Block, field string, options []string) error {
	row := definitionRow(template, field)
	if row == nil {
		return fmt.Errorf("the definition has no field %q", field)
	}
	_, had, _ := readFieldType(row) // the options as they are: written already, not checked again
	var clean []string
	for _, o := range options {
		if !slices.Contains(had, strings.TrimSpace(o)) {
			if err := CheckOption(o); err != nil {
				return err
			}
		}
		o = strings.TrimSpace(o)
		if optionIndex(clean, o) >= 0 {
			return fmt.Errorf("%q is an option already", o)
		}
		clean = append(clean, o)
	}
	colors, err := readOptionColors(row)
	if err != nil {
		return err
	}
	n := len(colors)
	for k := range colors {
		if optionIndex(clean, k) < 0 {
			delete(colors, k)
		}
	}
	if n != len(colors) {
		if err := writeOptionColors(doc, row, colors); err != nil {
			return err
		}
	}
	return setLine(doc, row, "options", strings.Join(clean, ", "))
}

// SetBlockField sets a block's field: its "Name: value" child (the rest
// of that child kept), else a property of that name, else a new child;
// a page's header block goes through SetPageField.
func SetBlockField(doc *Document, b *Block, name, value string, defs Defs) error {
	if HiddenProperty(name) || strings.ContainsAny(value, "\r\n") {
		return ErrHeader
	}
	if b.Pre {
		_, err := SetPageField(doc, name, value, defs)
		return err
	}
	for _, child := range b.Children {
		if f, ok := ReadField(firstLineOf(child.Content)); ok && strings.EqualFold(f.Name, name) {
			line, tail, multiline := strings.Cut(child.Content, "\n")
			label, _, _ := strings.Cut(line, ":")
			content := FieldLine(Field{Name: label, Value: value})
			if multiline {
				content += "\n" + tail
			}
			return ApplyOps(doc, []Op{{Op: "set_content", At: doc.PathOf(child), Content: content}})
		}
	}
	for i, kv := range b.Properties {
		if strings.EqualFold(kv[0], name) {
			return ApplyOps(doc, []Op{{Op: "set_property", At: doc.PathOf(b), Offset: i, Content: kv[0] + ":: " + value}})
		}
	}
	if IsTemplate(b) {
		return AppendField(doc, b, Field{Name: name, Value: value})
	}
	return InsertField(doc, b, Field{Name: name, Value: value}, defs)
}

// FieldSlot is where a new field line goes among b's children: after the
// last one that is a field of its tags, else first.
func FieldSlot(b *Block, defs Defs) int {
	tags := BlockTags(b)
	at := 0
	for i, child := range b.Children {
		if f, ok := ReadField(firstLineOf(child.Content)); ok {
			if _, def := defined(tags, defs, f.Name); def {
				at = i + 1
			}
		}
	}
	return at
}

// InsertField adds a "Name: value" child to a tagged block, with its
// other field lines (FieldSlot).
func InsertField(doc *Document, b *Block, f Field, defs Defs) error {
	at := FieldSlot(b, defs)
	if err := AppendField(doc, b, f); err != nil {
		return err
	}
	n := len(b.Children) - 1
	line := b.Children[n]
	copy(b.Children[at+1:], b.Children[at:n])
	b.Children[at] = line
	return nil
}

// AppendField adds a "Name: value" child under parent.
func AppendField(doc *Document, parent *Block, f Field) error {
	content := FieldLine(f)
	b := AppendBlock(doc, parent, content)
	if b.Content == content {
		return nil
	}
	return ApplyOps(doc, []Op{{Op: "set_content", At: doc.PathOf(b), Content: content}})
}

// OptionRename is what RenameOption did: every file it wrote, and every
// file it meant to write but did not, with why.
type OptionRename struct {
	Written    []OptionFile `json:"written"`     // each kept in grove/bak first
	NotWritten []OptionFile `json:"not_written"` // left as they were
	// RolledBack are notes written and then put back as they were, the
	// rename having stopped before the definition; Changed are notes
	// written whose file changed again since, left as they are now.
	RolledBack []OptionFile `json:"rolled_back"`
	Changed    []OptionFile `json:"changed_since"`
	Values     int          `json:"values"`     // notes' values changed, in the files written
	Definition bool         `json:"definition"` // the definition now lists the new name
	Default    bool         `json:"default"`    // and its default, which was the old option, is the new one
}

// OptionFile is one file of a rename: its values to change, and why it
// was not written when it wasn't.
type OptionFile struct {
	File    string `json:"file"`
	Values  int    `json:"values"`
	Queries int    `json:"queries,omitempty"` // a field's rename: live queries renamed in it
	Error   string `json:"error,omitempty"`
}

// Files are the files written.
func (r OptionRename) Files() []string {
	var out []string
	for _, f := range r.Written {
		out = append(out, f.File)
	}
	for _, f := range r.RolledBack {
		out = append(out, f.File)
	}
	return out
}

// RenameOption renames one of a choice field's options on the tag's page
// and, when notes is set, every value of that field that is the old
// option (as the editor reads it: case and spaces at the ends ignored) on
// what has the tag. Definitions' templates are not notes: only the tag's
// own default changes, when it is the old option. Each file is read once;
// it is written only if it still holds those bytes, kept in grove/bak
// first. The notes are written first, and the definition last, only when
// every note was written: until then the old option stays valid. The
// result lists what was written and what was not.
func RenameOption(dir, tag, field, from, to string, notes bool, now time.Time) (OptionRename, error) {
	res := OptionRename{Written: []OptionFile{}, NotWritten: []OptionFile{}, RolledBack: []OptionFile{}, Changed: []OptionFile{}}
	type wrote struct{ raw, data []byte }
	written := map[string]wrote{}
	if err := CheckOption(to); err != nil {
		return res, err
	}
	to = strings.TrimSpace(to)
	g, err := LoadGraph(dir)
	if err != nil {
		return res, err
	}
	if err := g.Unambiguous(tag); err != nil {
		return res, err
	}
	tp := g.ByLower[strings.ToLower(tag)]
	if tp == nil || !tp.HasFile {
		return res, fmt.Errorf("#%s has no page", tag)
	}
	read := func(p *Page) ([]byte, *Document, error) {
		raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p.File)))
		if err != nil {
			return nil, nil, err
		}
		return raw, ParseBytes(raw), nil
	}
	// The definition, read once: its options from these bytes, and these
	// bytes are what it must still hold when it is written.
	defRaw, defDoc, err := read(tp)
	if err != nil {
		return res, err
	}
	var def *Field
	for _, f := range TemplateFields(tag, defDoc) {
		if strings.EqualFold(f.Name, field) {
			def = &f
		}
	}
	if def == nil || !HasOptions(def.TypeOf()) {
		return res, fmt.Errorf("#%s has no choice field %q", tag, field)
	}
	at := optionIndex(def.Options, from)
	if at < 0 {
		return res, fmt.Errorf("%q is not an option of %s", from, field)
	}
	if i := optionIndex(def.Options, to); i >= 0 && i != at {
		return res, fmt.Errorf("%q is an option already", to)
	}
	chk := g.CheckFields() // another tag's fields read from one file of two refuse that note
	defs := func(t string) []Field {
		if strings.EqualFold(t, tag) {
			return TemplateFields(tag, defDoc)
		}
		return chk.Fields(t)
	}
	renamed := func(v string) (string, bool) { return RenamedValue(def.TypeOf(), v, from, to) }
	// The definition's own edit first, in memory: whatever would refuse
	// it refuses before any note is written.
	template := TemplateBlock(defDoc)
	if err := RenameFieldOption(defDoc, template, field, from, to); err != nil {
		return res, err
	}
	newDefault, dflt := renamed(strings.TrimSpace(def.Value))
	if dflt {
		if err := SetBlockField(defDoc, template, field, newDefault, defs); err != nil {
			return res, err
		}
	}
	// rewrite changes the values in doc: what has the tag, outside any
	// definition's template.
	rewrite := func(file string, doc *Document) (int, error) {
		var targets []*Block
		var values []string
		var walk func([]*Block)
		walk = func(bs []*Block) {
			for _, b := range bs {
				if IsTemplate(b) {
					continue // a definition's defaults, not a note
				}
				if hasTag(BlockTags(b), tag) {
					v, _ := BlockField(b, field, defs)
					if nv, ok := renamed(strings.TrimSpace(v)); ok {
						targets = append(targets, b)
						values = append(values, nv)
					}
				}
				walk(b.Children)
			}
		}
		chk.Err = nil
		walk(doc.Blocks)
		for i, b := range targets {
			if err := SetBlockField(doc, b, field, values[i], defs); err != nil {
				return 0, err
			}
		}
		if chk.Err != nil {
			return 0, chk.Err
		}
		return len(targets), nil
	}
	write := func(file string, raw []byte, doc *Document, n int) bool {
		data := Serialize(doc)
		if string(data) == string(raw) {
			return true
		}
		if _, err := WriteBacked(dir, file, raw, true, data, now); err != nil {
			if errors.Is(err, ErrChanged) {
				err = errors.New("it changed since it was read")
			}
			res.NotWritten = append(res.NotWritten, OptionFile{File: file, Values: n, Error: err.Error()})
			return false
		}
		res.Written = append(res.Written, OptionFile{File: file, Values: n})
		res.Values += n
		written[file] = wrote{raw, data}
		return true
	}
	all := true
	if notes {
		for _, p := range g.Pages {
			if !p.HasFile || p == tp {
				continue
			}
			raw, doc, err := read(p)
			if err != nil {
				res.NotWritten = append(res.NotWritten, OptionFile{File: p.File, Error: err.Error()})
				all = false
				continue
			}
			n, err := rewrite(p.File, doc)
			if err != nil {
				res.NotWritten = append(res.NotWritten, OptionFile{File: p.File, Values: n, Error: err.Error()})
				all = false
				continue
			}
			if n > 0 && !write(p.File, raw, doc, n) {
				all = false
			}
		}
	}
	// The definition last: its options, its own default, and notes on it.
	n := 0
	if notes {
		if n, err = rewrite(tp.File, defDoc); err != nil {
			res.NotWritten = append(res.NotWritten, OptionFile{File: tp.File, Error: err.Error()})
			all = false
		}
	}
	// Stopped partway: the definition keeps the old option, and the notes
	// written go back as they were, where they still hold what was
	// written; one that changed since is listed, left as it is now, and
	// no longer counted as renamed.
	stop := func(why string) (OptionRename, error) {
		res.Values = 0
		for _, f := range res.Written {
			w := written[f.File]
			path := filepath.Join(dir, filepath.FromSlash(f.File))
			if err := ReplaceFile(path, w.data, true, w.raw); err != nil {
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
	if !all {
		res.NotWritten = append(res.NotWritten, OptionFile{File: tp.File, Values: n, Error: "not every note was written, so the definition keeps the old option"})
		return stop("not every note was written")
	}
	// Each note written must still hold what was written: else the old
	// option may be back in it, and the definition keeps it.
	if beforeDefinitionWrite != nil {
		beforeDefinitionWrite()
	}
	for _, f := range res.Written {
		if cur, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(f.File))); err != nil || string(cur) != string(written[f.File].data) {
			res.NotWritten = append(res.NotWritten, OptionFile{File: tp.File, Values: n, Error: "a note changed after it was written, so the definition keeps the old option"})
			return stop("a note changed after it was written")
		}
	}
	if !write(tp.File, defRaw, defDoc, n) { // the definition itself could not be written: as any other stop
		return stop("the definition could not be written")
	}
	res.Definition = true
	res.Default = dflt
	return res, nil
}

// ErrNotRenamed is RenameOption's error when it stopped partway: the
// result says what was written, put back and left.
var ErrNotRenamed = errors.New("not renamed")

// beforeDefinitionWrite runs before RenameOption checks the notes it
// wrote and writes the definition: tests change a note there.
var beforeDefinitionWrite func()

// RenamedValue is a field's value with option from renamed to, and
// whether the value held it: a single select's whole value, or one of a
// multi-select's.
func RenamedValue(typ, value, from, to string) (string, bool) {
	v := strings.TrimSpace(value)
	if typ != TypeMulti {
		return to, v != "" && optionIndex([]string{from}, v) == 0
	}
	parts := MultiValues(v)
	held := false
	for i, part := range parts {
		if strings.EqualFold(part, strings.TrimSpace(from)) {
			parts[i], held = to, true
		}
	}
	return strings.Join(parts, ", "), held
}
