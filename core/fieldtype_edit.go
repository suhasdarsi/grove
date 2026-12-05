package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Writing a field's type and options into a tag's definition block, a
// field's value into a block, and renaming an option across the notes.

// definitionRow is the definition block's line for a field.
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
// when missing, removed when value is "".
func setLine(doc *Document, row *Block, key, value string) error {
	var line *Block
	for _, child := range row.Children {
		k, _, ok := strings.Cut(firstLineOf(child.Content), ":")
		if ok && strings.EqualFold(strings.TrimSpace(k), key) {
			line = child
			break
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
	case value == "":
		return ApplyOps(doc, []Op{{Op: "delete", At: doc.PathOf(line)}})
	case line.Content == content:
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
	known := false
	for _, t := range FieldTypes {
		known = known || t == typ
	}
	if !known {
		return fmt.Errorf("not a field type: %q (one of %s)", typ, strings.Join(FieldTypes, ", "))
	}
	return setLine(doc, row, "type", pick(typ == TypeText, "", typ))
}

// CheckOption is whether s can be one of a choice's options: one line,
// no comma (they separate options), not empty.
func CheckOption(s string) error {
	switch {
	case strings.TrimSpace(s) == "":
		return errors.New("an option needs a name")
	case strings.ContainsAny(s, ",\r\n"):
		return errors.New("an option can't hold a comma or a line break")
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
	var clean []string
	for _, o := range options {
		if err := CheckOption(o); err != nil {
			return err
		}
		o = strings.TrimSpace(o)
		if optionIndex(clean, o) >= 0 {
			return fmt.Errorf("%q is an option already", o)
		}
		clean = append(clean, o)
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
	return AppendField(doc, b, Field{Name: name, Value: value})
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

// OptionRename is what RenameOption wrote.
type OptionRename struct {
	Files   []string `json:"files"`   // the files written, each kept in grove/bak first
	Values  int      `json:"values"`  // the values changed in notes
	Skipped []string `json:"skipped"` // values it could not change, and why
}

// RenameOption renames one of a choice field's options on the tag's page
// and, when notes is set, every value of that field that is the old
// option (ignoring case) on what has the tag. Each file is kept in
// grove/bak before it is written, and none is written if it changed
// since it was read.
func RenameOption(dir, tag, field, from, to string, notes bool, now time.Time) (OptionRename, error) {
	res := OptionRename{Files: []string{}, Skipped: []string{}}
	if err := CheckOption(to); err != nil {
		return res, err
	}
	to = strings.TrimSpace(to)
	g, err := LoadGraph(dir)
	if err != nil {
		return res, err
	}
	tp := g.ByLower[strings.ToLower(tag)]
	if tp == nil || !tp.HasFile {
		return res, fmt.Errorf("#%s has no page", tag)
	}
	var def *Field
	for _, f := range g.TagFields(tag) {
		if strings.EqualFold(f.Name, field) {
			def = &f
		}
	}
	if def == nil || def.TypeOf() != TypeChoice {
		return res, fmt.Errorf("#%s has no choice field %q", tag, field)
	}
	at := optionIndex(def.Options, from)
	if at < 0 {
		return res, fmt.Errorf("%q is not an option of %s", from, field)
	}
	if i := optionIndex(def.Options, to); i >= 0 && i != at {
		return res, fmt.Errorf("%q is an option already", to)
	}
	options := append([]string(nil), def.Options...)
	options[at] = to
	for _, p := range g.Pages {
		if !p.HasFile || p != tp && !notes {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p.File)))
		if err != nil {
			return res, err
		}
		doc := ParseBytes(raw)
		if p == tp {
			if err := SetFieldOptions(doc, TemplateBlock(doc), field, options); err != nil {
				return res, err
			}
		}
		if notes {
			var targets []*Block
			walkBlocks(doc.Blocks, nil, func(_ []int, b *Block) {
				if !hasTag(BlockTags(b), tag) {
					return
				}
				if v, _ := BlockField(b, field, g.TagFields); strings.TrimSpace(v) != "" && strings.EqualFold(strings.TrimSpace(v), strings.TrimSpace(from)) {
					targets = append(targets, b)
				}
			})
			for _, b := range targets {
				if err := SetBlockField(doc, b, field, to, g.TagFields); err != nil {
					res.Skipped = append(res.Skipped, fmt.Sprintf("%s: %v", p.File, err))
					continue
				}
				res.Values++
			}
		}
		data := Serialize(doc)
		if string(data) == string(raw) {
			continue
		}
		if _, err := WriteBacked(dir, p.File, raw, true, data, now); err != nil {
			if errors.Is(err, ErrChanged) {
				err = fmt.Errorf("%s changed while it was read; it was not written", p.File)
			}
			return res, err
		}
		res.Files = append(res.Files, p.File)
	}
	return res, nil
}
