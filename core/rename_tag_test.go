package core

import "testing"

// A page renamed to a name a bare #tag cannot hold keeps its tags
// pointing at it: #node becomes #[[Node.js]], never #Node.js (read #Node).
func TestRenameToANameATagCannotHoldBracketsIt(t *testing.T) {
	for name, want := range map[string]string{"Node.js": "- x #[[Node.js]]", "C#": "- x #[[C#]]", "Nodes": "- x #Nodes", "x's": "- x #[[x's]]"} {
		if got := rewriteText("- x #node", "node", name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

// A relation names its tag plainly: renaming the tag's page renames it
// there too. Another tag's relation, and prose, stay.
func TestRenameCarriesARelationsTag(t *testing.T) {
	in := "- Supertag fields\n  supertag-template:: true\n\t- People:\n\t\t- type: relation\n\t\t- relation-tag: person\n\t- Firms:\n\t\t- type: relation\n\t\t- relation-tag:: Company\r\n- relation-tag is a word about Person\n"
	want := "- Supertag fields\n  supertag-template:: true\n\t- People:\n\t\t- type: relation\n\t\t- relation-tag: Human Being\n\t- Firms:\n\t\t- type: relation\n\t\t- relation-tag:: Company\r\n- relation-tag is a word about Person\n"
	if got := rewriteText(in, "Person", "Human Being"); got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}
