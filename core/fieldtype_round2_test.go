package core

import (
	"strings"
	"testing"
	"time"
)

// Round 2 of the types review: R2-1 and R2-3.

// R2-1: an option written before | was refused stays usable: renaming
// another option checks only the new name, and nothing that could refuse
// waits until after the notes are written.
func TestRenameBesideAnOptionWithAPipe(t *testing.T) {
	def := strings.Replace(renameDef, "Draft, Closed", "Draft, A | B", 1)
	dir, read := typesGraph(t, map[string]string{"pages/Tag.md": def, "pages/A.md": "- a #Tag\n\t- Status: Draft\n"})
	res, err := RenameOption(dir, "Tag", "Status", "Draft", "Open", true, time.Now())
	if err != nil || !res.Definition || res.Values != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if !strings.Contains(read("pages/Tag.md"), "options: Open, A | B") || read("pages/A.md") != "- a #Tag\n\t- Status: Open\n" {
		t.Fatalf("%q %q", read("pages/Tag.md"), read("pages/A.md"))
	}
	doc := ParseBytes([]byte(def))
	if err := SetFieldOptions(doc, TemplateBlock(doc), "Status", []string{"Draft", "A | B", "C"}); err != nil {
		t.Fatalf("adding beside it: %v", err)
	}
	if SetFieldOptions(doc, TemplateBlock(doc), "Status", []string{"Draft", "A | B", "C | D"}) == nil {
		t.Fatal("a new option with | was accepted")
	}
}

// R2-3: a type or options line with a property under it is not removed.
func TestADeclarationWithAPropertyIsNotRemoved(t *testing.T) {
	page := "- Supertag fields\n  supertag-template:: true\n\t- Status: Draft\n\t\t- type: choice\n\t\t  note:: keep this\n\t\t- options: Draft\n\t\t  note:: and this\n"
	doc := ParseBytes([]byte(page))
	tpl := TemplateBlock(doc)
	for name, err := range map[string]error{
		"type":    SetFieldType(doc, tpl, "Status", TypeText),
		"options": SetFieldOptions(doc, tpl, "Status", nil),
	} {
		if err == nil || !strings.Contains(err.Error(), "more written under it") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if got := string(Serialize(doc)); got != page {
		t.Fatalf("%q", got)
	}
}
