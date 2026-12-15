package core

import (
	"strings"
	"testing"
	"time"
)

// A rollup reads another tag's field by name: through a relation to that
// tag, or through the reverse of one of its relations. Renaming the field
// renames what each such rollup reads; a rollup reading a field of that
// name from another tag stays.
func TestRenamingAFieldCarriesRollupsOnOtherTags(t *testing.T) {
	person := "- Supertag fields\n  supertag-template:: true\n\t- Done:\n\t\t- type: checkbox\n" +
		"\t- Employer:\n\t\t- type: relation\n\t\t- relation-tag: Company\n\t\t- relation-reverse: Staff\n"
	company := "- Supertag fields\n  supertag-template:: true\n" +
		"\t- People:\n\t\t- type: relation\n\t\t- relation-tag: Person\n" +
		"\t- Projects:\n\t\t- type: relation\n\t\t- relation-tag: Project\n" +
		"\t- Active:\n\t\t- type: rollup\n\t\t- rollup-via: People\n\t\t- rollup-property: Done\n\t\t- rollup-calculate: Unchecked\n" +
		"\t- Staffed:\n\t\t- type: rollup\n\t\t- rollup-via: Staff\n\t\t- rollup-property: Done\n\t\t- rollup-calculate: Checked\n" +
		"\t- Shipped:\n\t\t- type: rollup\n\t\t- rollup-via: Projects\n\t\t- rollup-property: Done\n\t\t- rollup-calculate: Checked\n"
	project := "- Supertag fields\n  supertag-template:: true\n\t- Done:\n\t\t- type: checkbox\n"
	dir := writeGraph(t, map[string]string{"pages/Person.md": person, "pages/Company.md": company, "pages/Project.md": project})
	plan, err := PlanFieldRename(dir, "Person", "Done", "Finished")
	if err != nil {
		t.Fatal(err)
	}
	if plan.Rollups != 2 {
		t.Errorf("rollups counted: %d, want 2", plan.Rollups)
	}
	if _, err := ApplyFieldRename(plan, time.Now()); err != nil {
		t.Fatal(err)
	}
	want := company
	want = replaceOnce(want, "rollup-via: People\n\t\t- rollup-property: Done", "rollup-via: People\n\t\t- rollup-property: Finished")
	want = replaceOnce(want, "rollup-via: Staff\n\t\t- rollup-property: Done", "rollup-via: Staff\n\t\t- rollup-property: Finished")
	sameFiles(t, dir, map[string]string{"pages/Company.md": want, "pages/Project.md": project})
}

// A rollup reading a relation that is itself renamed follows it, in a
// definition rename that also changes that line.
func TestRenamingARelationCarriesItsRollups(t *testing.T) {
	company := "- Supertag fields\n  supertag-template:: true\n" +
		"\t- People:\n\t\t- type: relation\n\t\t- relation-tag: Person\n" +
		"\t- Count:\n\t\t- type: rollup\n\t\t- rollup-via: People\n\t\t- rollup-calculate: Count\n"
	dir := writeGraph(t, map[string]string{"pages/Company.md": company, "pages/Person.md": "- x\n"})
	plan, err := PlanFieldRename(dir, "Company", "People", "Staff")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyFieldRename(plan, time.Now()); err != nil {
		t.Fatal(err)
	}
	want := replaceOnce(replaceOnce(company, "\t- People:", "\t- Staff:"), "rollup-via: People", "rollup-via: Staff")
	sameFiles(t, dir, map[string]string{"pages/Company.md": want})
}

func replaceOnce(s, old, new string) string {
	if !strings.Contains(s, old) {
		panic("missing " + old)
	}
	return strings.Replace(s, old, new, 1)
}

// A rename of the case alone, with a rollup already spelling the new
// name: nothing to change there, and the rename is not refused.
func TestACaseRenameWithARollupSpelledSoAlready(t *testing.T) {
	person := "- Supertag fields\n  supertag-template:: true\n\t- Done:\n\t\t- type: checkbox\n"
	company := "- Supertag fields\n  supertag-template:: true\n\t- People:\n\t\t- type: relation\n\t\t- relation-tag: Person\n" +
		"\t- Active:\n\t\t- type: rollup\n\t\t- rollup-via: People\n\t\t- rollup-property: done\n\t\t- rollup-calculate: Checked\n"
	dir := writeGraph(t, map[string]string{"pages/Person.md": person, "pages/Company.md": company})
	plan, err := PlanFieldRename(dir, "Person", "Done", "done")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyFieldRename(plan, time.Now()); err != nil {
		t.Fatal(err)
	}
	sameFiles(t, dir, map[string]string{"pages/Company.md": company, "pages/Person.md": strings.Replace(person, "- Done:", "- done:", 1)})
}
