package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// fieldRenameGraph is typedGraph's tag with a live query naming Status,
// the definition open, and a saved view sorted and grouped by Status.
func fieldRenameGraph(t *testing.T) *harness {
	h := open(t, "journals/2026_12_01.md", map[string]string{
		"pages/Blog Post.md":     typedBlogDef,
		"pages/Alpha.md":         "#[[Blog Post]]\nStatus: Draft\nWords: 1200\nFeatured: No\n\n- body\n",
		"pages/Beta.md":          "#[[Blog Post]]\nStatus:  in REVIEW \nWords: many\n\n- body\n",
		"pages/Board.md":         "- #[[Blog Post]] | Status = Draft | sort Status desc\n- #Other | Status = x\n",
		"journals/2026_12_01.md": "- Gamma #[[Blog Post]]\n\t- Status: draft\n",
	})
	h.tt.SetSize(1300, 760)
	h.a.setTagView("Blog Post", tableView{Sort: "Status", Group: "Status", Cards: true})
	h.a.navigate(place{p: h.a.g.find("Blog Post")})
	h.tt.Frame()
	h.click("More")
	h.click("Configure supertag")
	h.tt.Advance(time.Second)
	return h
}

// renameField clicks the field's name in the definition and types a new
// one.
func (h *harness) renameField(from, to string) {
	h.t.Helper()
	h.click("Rename field " + from)
	h.tt.Frame()
	h.tt.Type(to)
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.tt.Frame()
}

// The definition asks, with the counts; Enter renames in the notes (an
// edit not yet saved is committed and saved first, and kept), the live
// query, and the saved view; the app shows what the files hold.
func TestRenamingAFieldOffersToRenameItInTheNotes(t *testing.T) {
	h := fieldRenameGraph(t)
	alpha := h.a.g.find("Alpha")
	if err := h.a.open(alpha); err != nil {
		t.Fatal(err)
	}
	h.a.cur = alpha
	h.a.change(func() error { // an edit not yet on disk
		return core.ApplyOps(alpha.doc, []core.Op{{Op: "set_content", At: []int{1}, Content: "body, edited"}})
	})
	files := map[string]string{}
	for _, rel := range []string{"pages/Beta.md", "pages/Board.md", "journals/2026_12_01.md", "pages/Blog Post.md"} {
		files[rel] = h.fileOf(rel)
	}
	h.renameField("Status", "Stage")
	h.shown("2 pages and 1 block have a Status line, and 1 live query names it. Rename it to Stage there too? Each file is kept in grove/bak first. Only here renames the definition alone: notes keep their Status lines, as text.",
		"Rename in notes", "Only here", "Cancel")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	if h.a.fieldRename != nil || !strings.Contains(h.a.notice, "Renamed the field Status to Stage in #Blog Post's definition, 3 notes and 1 live query. Its saved sort and group follow.") {
		t.Fatalf("notice %q", h.a.notice)
	}
	if got := h.fileOf("pages/Alpha.md"); got != "#[[Blog Post]]\nStage: Draft\nWords: 1200\nFeatured: No\n\n- body, edited\n" {
		t.Fatalf("Alpha %q", got)
	}
	for rel, was := range files {
		want := strings.Replace(was, "Status", "Stage", 1)
		if rel == "pages/Board.md" {
			want = strings.Replace(want, "sort Status", "sort Stage", 1)
		}
		if got := h.fileOf(rel); got != want {
			t.Errorf("%s: %q, want %q", rel, got, want)
		}
	}
	if v := h.a.prefs.TagViews[tagViewKey(h.a.dir, "Blog Post")]; v.Sort != "Stage" || v.Group != "Stage" {
		t.Fatalf("saved view %+v", v)
	}
	if v := h.a.fieldValue(h.a.g.find("Beta").doc.Pre(), "Stage"); v != "in REVIEW" {
		t.Fatalf("the app shows %q", v)
	}
	baks, _ := filepath.Glob(filepath.Join(h.a.dir, "grove", "bak", "*", "*"))
	if len(baks) < 5 {
		t.Fatalf("backups %v", baks)
	}
}

// Only here renames the definition alone, one undoable edit: the notes
// keep their lines; the saved view follows the field. Escape cancels.
func TestOnlyHereRenamesTheDefinitionAlone(t *testing.T) {
	h := fieldRenameGraph(t)
	alpha, board := h.fileOf("pages/Alpha.md"), h.fileOf("pages/Board.md")
	h.renameField("Status", "Stage")
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	if h.a.fieldRename != nil || strings.Contains(h.fileOf("pages/Blog Post.md"), "Stage") {
		t.Fatal("Escape renamed")
	}
	h.renameField("Status", "Stage")
	h.click("Only here")
	h.tt.Frame()
	h.flushAll()
	if !strings.Contains(h.fileOf("pages/Blog Post.md"), "\t- Stage: Draft\n\t\t- type: choice\n") || h.fileOf("pages/Alpha.md") != alpha || h.fileOf("pages/Board.md") != board {
		t.Fatal("only here")
	}
	if !strings.Contains(h.a.notice, "3 notes keep their Status lines, as text. 1 live query still names Status. Its saved sort and group follow.") {
		t.Fatalf("notice %q", h.a.notice)
	}
	if v := h.a.prefs.TagViews[tagViewKey(h.a.dir, "Blog Post")]; v.Sort != "Stage" {
		t.Fatalf("saved view %+v", v)
	}
	h.a.undoStep()
	h.tt.Frame()
	h.flushAll()
	if !strings.Contains(h.fileOf("pages/Blog Post.md"), "\t- Status: Draft\n") {
		t.Fatalf("undo: %q", h.fileOf("pages/Blog Post.md"))
	}
}

// A refused name changes nothing and says why; a file changed between
// the question and the answer stops the rename before it writes.
func TestFieldRenameRefusalsAndChangesSinceTheCount(t *testing.T) {
	h := fieldRenameGraph(t)
	def := h.fileOf("pages/Blog Post.md")
	h.renameField("Status", "words")
	if h.a.fieldRename != nil || !strings.Contains(h.a.notice, "#Blog Post has a field Words already. Nothing was changed.") {
		t.Fatalf("notice %q", h.a.notice)
	}
	h.renameField("Status", "Stage")
	os.WriteFile(filepath.Join(h.a.dir, "pages", "Beta.md"), []byte("#[[Blog Post]]\nStatus: Published\n\n- body\n"), 0o644)
	h.click("Rename in notes")
	h.tt.Frame()
	if !strings.Contains(h.a.notice, "Not renamed: 1 file changed since it was counted; nothing was written, count again. Not written: pages/Beta.md (it changed since it was counted).") {
		t.Fatalf("notice %q", h.a.notice)
	}
	if h.fileOf("pages/Blog Post.md") != def || !strings.Contains(h.fileOf("pages/Alpha.md"), "Status: Draft") {
		t.Fatal("written")
	}
}

func TestRenderFieldRename(t *testing.T) {
	if os.Getenv("GROVE_RENDER_DIR") == "" {
		t.Skip("GROVE_RENDER_DIR not set")
	}
	for _, dark := range []bool{false, true} {
		h := fieldRenameGraph(t)
		h.tt.SetDark(dark)
		h.tt.SetTitleBar(lightsBar)
		h.renameField("Status", "Stage")
		renderTo(t, h, "field-rename"+pick(dark, "-dark", "-light")+".png")
	}
}

// "Only here" renames only from the bytes it counted: a definition
// changed on disk after the count (not yet read back by the app) is not
// written over, and nothing is renamed; a clean one is renamed and saved
// at once, with no conflict backup (the reviewer's two cases). The same
// holds when no note has the field and nothing asks.
func TestOnlyHereNeverWritesOverAChangedDefinition(t *testing.T) {
	h := fieldRenameGraph(t)
	h.renameField("Status", "Stage")
	path := filepath.Join(h.a.dir, "pages", "Blog Post.md")
	outside := strings.Replace(h.fileOf("pages/Blog Post.md"), "- Status: Draft", "- Status: Published", 1) + "- Outside edit\n"
	os.WriteFile(path, []byte(outside), 0o644)
	h.click("Only here")
	notice := h.a.notice // before the watcher reads the outside edit back
	h.flushAll()
	if h.fileOf("pages/Blog Post.md") != outside {
		t.Fatalf("written over: %q", h.fileOf("pages/Blog Post.md"))
	}
	if !strings.Contains(notice, "Not renamed: 1 file changed since it was counted; nothing was written, count again. Not written: pages/Blog Post.md (it changed since it was counted).") {
		t.Fatalf("notice %q", notice)
	}

	h = fieldRenameGraph(t)
	h.renameField("Status", "Stage")
	h.click("Only here")
	h.tt.Frame()
	if !strings.Contains(h.fileOf("pages/Blog Post.md"), "\t- Stage: Draft\n") { // saved at once
		t.Fatalf("%q", h.fileOf("pages/Blog Post.md"))
	}
	if baks, _ := filepath.Glob(filepath.Join(h.a.dir, "grove", "bak", "pages", "Blog Post", "*")); len(baks) != 0 {
		t.Fatalf("a conflict backup: %v", baks)
	}

	// The disk holds an edit the app has not read back: the count saw it,
	// the page the app would write from lacks it. Refused (the path a
	// rename no note uses takes, straight to the definition).
	h = fieldRenameGraph(t)
	path = filepath.Join(h.a.dir, "pages", "Blog Post.md")
	os.WriteFile(path, []byte(typedBlogDef+"- Outside edit\n"), 0o644)
	plan, _ := core.PlanFieldRename(h.a.dir, "Blog Post", "Words", "Length") // counted with the outside edit; the app holds the older page
	h.a.renameFieldHere(h.a.g.find("Blog Post"), plan)
	notice = h.a.notice
	h.flushAll()
	if got := h.fileOf("pages/Blog Post.md"); got != typedBlogDef+"- Outside edit\n" || !strings.Contains(notice, "changed since it was counted") {
		t.Fatalf("%q %q", got, notice)
	}
}

// Undoing "Only here" brings the saved sort and group back with the
// field's old name (the reviewer's nit).
func TestUndoingOnlyHereKeepsTheSavedView(t *testing.T) {
	h := fieldRenameGraph(t)
	h.renameField("Status", "Stage")
	h.click("Only here")
	h.tt.Frame()
	h.flushAll()
	h.a.undoStep()
	h.tt.Frame()
	h.flushAll()
	if v := h.a.tagView("Blog Post"); v.Sort != "Status" || v.Group != "Status" {
		t.Fatalf("after undo %+v", v)
	}
	h.a.redoStep()
	h.tt.Frame()
	if v := h.a.tagView("Blog Post"); v.Sort != "Stage" || v.Group != "Stage" {
		t.Fatalf("after redo %+v", v)
	}
}

// The confirmation lists queries it leaves as written, with their pages;
// a field's new name a query could not hold is refused, here and when a
// field is added.
func TestFieldRenameSaysWhatItLeavesAndRefusesQueryBreakingNames(t *testing.T) {
	h := fieldRenameGraph(t)
	os.WriteFile(filepath.Join(h.a.dir, "pages", "Drafts.md"), []byte("- #[[Blog Post]] | Status = \"unfinished\n"), 0o644)
	h.renameField("Status", "Stage")
	h.shown("Not updated: 1 live query mentioning Status that is not a valid one-line query, on Drafts.")
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	def := h.fileOf("pages/Blog Post.md")
	h.renameField("Status", "Stage = phase")
	if !strings.Contains(h.a.notice, `"Stage = phase" has a =, | or ": a live query could not name it. Nothing was changed.`) || h.fileOf("pages/Blog Post.md") != def {
		t.Fatalf("notice %q", h.a.notice)
	}
	h.a.addSupertagField(h.a.g.find("Blog Post"), `Say "x"`)
	if !strings.Contains(h.a.notice, "Could not add the field") {
		t.Fatalf("notice %q", h.a.notice)
	}
}

// A field no note has a line of, read by another tag's rollup: the
// rename is not asked about, and the rollup reads the new name.
func TestRenamingAFieldARollupReadsCarriesTheRollup(t *testing.T) {
	company := "- Supertag fields\n  supertag-template:: true\n\t- People:\n\t\t- type: relation\n\t\t- relation-tag: Person\n" +
		"\t- Active:\n\t\t- type: rollup\n\t\t- rollup-via: People\n\t\t- rollup-property: Done\n\t\t- rollup-calculate: Checked\n"
	h := open(t, "pages/Person.md", map[string]string{
		"pages/Person.md":  "- Supertag fields\n  supertag-template:: true\n\t- Done:\n\t\t- type: checkbox\n",
		"pages/Company.md": company,
	})
	h.a.askFieldRename(h.a.g.find("Person"), "Done", "Finished")
	if h.a.fieldRename != nil {
		t.Fatal("asked, with no note to rename")
	}
	data, _ := os.ReadFile(filepath.Join(h.a.dir, "pages", "Company.md"))
	if want := strings.Replace(company, "rollup-property: Done", "rollup-property: Finished", 1); string(data) != want {
		t.Errorf("Company.md:\n%q\nwant\n%q", data, want)
	}
	if !strings.Contains(h.a.notice, "1 rollup reading it") {
		t.Errorf("notice: %q", h.a.notice)
	}
}
