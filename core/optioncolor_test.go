package core

import (
	"strings"
	"testing"
)

func TestOptionColorRoundTrip(t *testing.T) {
	for _, kind := range []string{TypeChoice, TypeMulti} {
		t.Run(kind, func(t *testing.T) {
			doc := parseText("- Supertag fields\n  supertag-template:: true\n\t- Stage:\n\t\t- type: " + kind + "\n\t\t- options: Draft, A & B, Published\n")
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			colors := func() Field {
				reopened := parseText(string(Serialize(doc)))
				return TemplateFields("Tasks", reopened)[0]
			}
			row := TemplateBlock(doc)
			if f := colors(); f.OptionColor("DRAFT") != "yellow" || f.OptionColor("Published") != "green" || f.OptionColor("old") != NoColor {
				t.Fatal(f)
			}
			check(SetOptionColor(doc, row, "Stage", "a & b", "red"))
			check(SetFieldOptions(doc, row, "Stage", []string{"Published", "A & B", "Draft"}))
			check(RenameFieldOption(doc, row, "Stage", "A & B", "Research"))
			check(RenameFieldOption(doc, row, "Stage", "Draft", "Review"))
			if f := colors(); f.OptionColor("research") != "red" || f.OptionColor("review") != "yellow" {
				t.Fatal(f)
			}
			check(SetOptionColor(doc, row, "Stage", "Research", ""))
			check(SetFieldOptions(doc, row, "Stage", []string{"Research", "Published"}))
			if f := colors(); f.OptionColor("research") != "blue" || strings.Contains(string(Serialize(doc)), optionColorKey) {
				t.Fatal(f)
			}
		})
	}
}
