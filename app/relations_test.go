package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

func relationGraph(t *testing.T) *harness {
	h := open(t, "pages/Company.md", map[string]string{
		"pages/Company.md": "- Supertag fields\n  supertag-template:: true\n\t- People:\n\t- Total:\n",
		"pages/Person.md":  "- Supertag fields\n  supertag-template:: true\n\t- Hours:\n\t\t- type: number\n\t- Met:\n\t\t- type: date\n",
		"pages/Orchard.md": "#Company\nPeople: [[Ada]]\n\n- Company body\n",
		"pages/Ada.md":     "#Person\nHours: 3\nMet: 2026-01-02\n\n- A note\n",
		"pages/June.md":    "#Person\nHours: 7\nMet: 2026-03-05\n\n- More\n",
		"pages/Team.md":    "- Sam #Person\n\t- Hours: 5\n",
	})
	h.tt.SetSize(1280, 720)
	h.tt.Frame()
	h.openTagTable("Company")
	h.tt.Advance(time.Second)
	return h
}
func (h *harness) setRelationMenu(field string, path ...string) {
	h.t.Helper()
	h.click("Property " + field)
	if err := h.tt.ChooseMenuItem(path...); err != nil {
		h.t.Fatalf("%v, menu %q", err, h.tt.Menu())
	}
	h.tt.Frame()
	h.tt.Frame()
}
func TestRelationTableRoundTrip(t *testing.T) {
	h := relationGraph(t)
	before := h.fileOf("pages/Orchard.md")
	h.chooseProperty("People", "Relation")
	h.setRelationMenu("People", "Related tag", "#Person")
	h.setRelationMenu("People", "Show reverse links")
	h.chooseProperty("Total", "Rollup")
	h.setRelationMenu("Total", "Relation", "People")
	h.setRelationMenu("Total", "Hours", "Sum")
	h.flushAll()
	if got := h.fileOf("pages/Orchard.md"); got != before {
		t.Fatal(got)
	}
	h.shown("Ada", "3")
	h.click("Edit People")
	h.tt.Frame()
	pickOption(h, "June")
	h.tt.Frame()
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/Orchard.md"); !strings.Contains(got, "[[Ada]], [[June]]") {
		t.Fatalf("saved %q, %s", got, h.a.notice)
	}
	h.shown("10")
	h.click("Edit People")
	h.tt.Frame()
	h.tt.Type("Sam")
	h.tt.Frame()
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/Orchard.md"); !strings.Contains(got, "((") {
		t.Fatal(got)
	}
	h.shown("15")
	h.a.navigate(place{p: h.a.g.find("June")})
	h.tt.Frame()
	h.tt.Frame()
	h.shown("Company · People", "Orchard")
	if strings.Contains(h.fileOf("pages/June.md"), "Orchard") {
		t.Fatal("reverse link written to disk")
	}
}
func TestRelationSingleAndCreate(t *testing.T) {
	h := relationGraph(t)
	h.chooseProperty("People", "Relation")
	h.setRelationMenu("People", "Related tag", "#Person")
	h.setRelationMenu("People", "Limit to one")
	h.click("Edit People")
	h.tt.Frame()
	h.tt.Type("Kai")
	h.tt.Frame()
	pickOption(h, "Create “Kai”")
	h.tt.Frame()
	h.flushAll()
	if !strings.Contains(h.fileOf("pages/Kai.md"), "#Person") || !strings.Contains(h.fileOf("pages/Orchard.md"), "People: [[Kai]]") {
		t.Fatal(h.a.notice)
	}
	h.click("Edit People")
	h.tt.Frame()
	h.tt.Type("June")
	h.tt.Frame()
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	h.flushAll()
	if !strings.Contains(h.fileOf("pages/Orchard.md"), "People: [[Kai]]") {
		t.Fatal("cancel changed the relation")
	}
}
func TestRelationParsing(t *testing.T) {
	for _, v := range []string{"[[Ada, Jane]], ((abc))", "[[One]] [[Two]]"} {
		if links, ok := core.RelationLinks(v); !ok || len(links) != 2 {
			t.Fatal(v, links)
		}
	}
}

func TestRelationRecalculateAndCancel(t *testing.T) {
	h := relationGraph(t)
	h.chooseProperty("People", "Relation")
	h.setRelationMenu("People", "Related tag", "#Person")
	h.setRelationMenu("People", "Show reverse links")
	h.chooseProperty("Total", "Rollup")
	h.setRelationMenu("Total", "Relation", "People")
	h.setRelationMenu("Total", "Hours", "Sum")
	h.click("Edit People")
	h.tt.Frame()
	pickOption(h, "Sam · Team")
	h.tt.Frame()
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	h.flushAll()
	if got := h.fileOf("pages/Team.md"); strings.Contains(got, "id::") {
		t.Fatal(got)
	}
	h.shown("3")
	ada := h.a.g.find("Ada")
	h.a.writeCell(supertagCell{p: ada, b: ada.doc.Pre(), field: "Hours", tag: "Person"}, "3", "11")
	h.tt.Frame()
	h.shown("11")
	h.setRelationMenu("Total", "Met", "Latest")
	h.shown("2026-01-02")
	h.click("Edit People")
	h.tt.Frame()
	pickOption(h, "June")
	h.tt.Frame()
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.shown("2026-03-05")
	h.setRelationMenu("Total", "Hours", "Average")
	h.shown("9")
	h.setRelationMenu("Total", "Count")
	h.shown("2")
	h.click("Edit People")
	h.tt.Frame()
	pickOption(h, "Ada")
	h.tt.Frame()
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.shown("1")
	h.flushAll()
	if got := h.fileOf("pages/Orchard.md"); strings.Contains(got, "Total:") || strings.Contains(got, "[[Ada]]") {
		t.Fatal(got)
	}
	if got := h.a.related(ada.doc.Pre(), h.a.fieldDefOf("Person", "Company · People")); len(got) != 0 {
		t.Fatal("stale reverse links")
	}
}

func TestRelationBlockReverseAndDone(t *testing.T) {
	h := relationGraph(t)
	h.chooseProperty("People", "Relation")
	h.setRelationMenu("People", "Related tag", "#Person")
	h.setRelationMenu("People", "Show reverse links")
	h.click("Edit People")
	h.tt.Frame()
	pickOption(h, "Sam · Team")
	h.tt.Frame()
	h.click("Done linking")
	h.tt.Frame()
	h.flushAll()
	if !strings.Contains(h.fileOf("pages/Team.md"), "id::") {
		t.Fatal("target id did not save")
	}
	h.click("Open Sam")
	h.tt.Frame()
	h.tt.Frame()
	h.shown("Company · People", "Orchard")
}

func TestRelationIgnoreMissingAndWrongTags(t *testing.T) {
	h := open(t, "pages/Company.md", map[string]string{
		"pages/Company.md": "- Supertag fields\n  supertag-template:: true\n\t- People:\n\t\t- type: relation\n\t\t- relation-tag: Person\n\t- Active:\n\t\t- type: rollup\n\t\t- rollup-via: People\n\t\t- rollup-property: Done\n\t\t- rollup-calculate: Unchecked\n",
		"pages/Person.md":  "- Supertag fields\n  supertag-template:: true\n\t- Done:\n\t\t- type: checkbox\n",
		"pages/Orchard.md": "#Company\nPeople: [[Ada]], [[Missing]], [[Other]], [[ada]], [[June]]\n",
		"pages/Ada.md":     "#Person\nDone: No\n",
		"pages/June.md":    "#Person\nDone: Yes\n",
		"pages/Other.md":   "#Company\n",
	})
	h.tt.Frame()
	b := h.a.g.find("Orchard").doc.Pre()
	f := h.a.fieldDefOf("Company", "Active")
	if got := h.a.viewValue("Company", b, f); got != "1" {
		t.Fatal(got)
	}
	f.Calculation = "Count"
	if got := h.a.viewValue("Company", b, f); got != "2" {
		t.Fatal(got)
	}
	f.Calculation = "Show values"
	if got := h.a.viewValue("Company", b, f); got != "No, Yes" {
		t.Fatal(got)
	}
}

func TestCompactRelationPreview(t *testing.T) {
	h := open(t, "pages/Organization.md", map[string]string{
		"pages/Organization.md":   "- Supertag fields\n  supertag-template:: true\n\t- Category:\n\t- Website:\n\t- Topics:\n\t- Related:\n",
		"pages/Example.md":        "#Organization\nCategory: Technology\nTopics: [[Cloud security]], [[Identity management]], [[Data privacy]]\n",
		"pages/Cloud security.md": "- First\n", "pages/Identity management.md": "- Second\n", "pages/Data privacy.md": "- Third\n",
	})
	h.tt.SetSize(1120, 700)
	h.tt.Frame()
	h.openTagTable("Organization")
	h.chooseProperty("Topics", "Relation")
	h.tt.Advance(time.Second)
	h.tt.Frame()
	h.shown("Open Cloud security", "All Topics links", "Edit Topics")
	r, _ := h.tt.Find("All Topics links")
	h.tt.Move(r.X+5, r.Y+5)
	h.tt.Frame()
	h.tt.Advance(time.Second)
	h.tt.Frame()
	h.shown("Identity management", "Data privacy")
	h.click("All Topics links")
	h.chooseMenu("Data privacy")
	h.tt.Frame()
	h.showing("Data privacy")
}

// A related note whose checkbox is left blank counts as unchecked.
func TestUncheckedCountsABlankCheckbox(t *testing.T) {
	h := open(t, "pages/Company.md", map[string]string{
		"pages/Company.md": "- Supertag fields\n  supertag-template:: true\n\t- People:\n\t\t- type: relation\n\t\t- relation-tag: Person\n\t- Active:\n\t\t- type: rollup\n\t\t- rollup-via: People\n\t\t- rollup-property: Done\n\t\t- rollup-calculate: Unchecked\n",
		"pages/Person.md":  "- Supertag fields\n  supertag-template:: true\n\t- Done:\n\t\t- type: checkbox\n",
		"pages/Orchard.md": "#Company\nPeople: [[Ada]], [[June]], [[Kim]]\n",
		"pages/Ada.md":     "#Person\nDone: No\n",
		"pages/June.md":    "#Person\nDone: Yes\n",
		"pages/Kim.md":     "#Person\n",
	})
	h.tt.Frame()
	b := h.a.g.find("Orchard").doc.Pre()
	if got := h.a.viewValue("Company", b, h.a.fieldDefOf("Company", "Active")); got != "2" {
		t.Fatalf("unchecked %s, want 2", got)
	}
}
