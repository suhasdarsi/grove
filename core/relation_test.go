package core

import (
	"strings"
	"testing"
)

func TestRelationsPersist(t *testing.T) {
	doc := parseText("- Supertag fields\n  supertag-template:: true\n\t- People:\n\t\t- type: relation\n\t- Total:\n\t\t- type: rollup\n")
	template := TemplateBlock(doc)
	if err := SetLinkSpec(doc, template, "People", LinkSpec{Target: "Person", Single: true, Reverse: "Employers"}); err != nil {
		t.Fatal(err)
	}
	if err := SetLinkSpec(doc, template, "Total", LinkSpec{Via: "People", Property: "Hours", Calculation: "Sum"}); err != nil {
		t.Fatal(err)
	}
	if err := RenameDefinitionField(doc, template, "People", "Staff"); err != nil {
		t.Fatal(err)
	}
	fields := TemplateFields("Company", ParseBytes(Serialize(doc)))
	if fields[0].Target != "Person" || !fields[0].Single || fields[0].Reverse != "Employers" || fields[1].Via != "Staff" || fields[1].Calculation != "Sum" {
		t.Fatal(fields)
	}
	for _, v := range []string{"[[A]], [[B]]", "[[Unclosed", "[[A]] with prose", "[[]]"} {
		if _, ok := fields[0].Fit(v, ""); ok {
			t.Fatal(v)
		}
	}
	page := ParseBytes(nil)
	if _, err := AddPageTag(page, "Company", func(string) []Field { return fields }); err != nil {
		t.Fatal(err)
	}
	if text := string(Serialize(page)); strings.Contains(text, "Total:") || !strings.Contains(text, "Staff:") {
		t.Fatal(text)
	}
}
