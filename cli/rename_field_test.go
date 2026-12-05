package cli

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// grove rename-field: --dry-run counts and writes nothing; the rename
// prints what it wrote, shaped as rename-option's, and says the app's
// saved views are not updated; refusals change nothing; the guide says it.
func TestRenameField(t *testing.T) {
	def := "- Supertag fields\n  supertag-template:: true\n\t- Status: Draft\n\t- Owner:\n"
	dir := graph(t, map[string]string{
		"pages/Post.md":  def,
		"pages/Essay.md": "#Post\nStatus: Draft\n\n- body\n- #Post | Status = Draft | sort Status\n",
		"pages/Ideas.md": "- Idea #Post\n\t- Status: Done\n",
	})
	var plan struct {
		Tag, From, To          string
		Pages, Blocks, Queries int
		Definition             string
		Files                  []struct {
			File            string
			Values, Queries int
		}
		DryRun     bool   `json:"dry_run"`
		SavedViews string `json:"saved_views"`
	}
	if err := json.Unmarshal([]byte(grove(t, "", "rename-field", dir, "Post", "status", "Stage", "--dry-run")), &plan); err != nil {
		t.Fatal(err)
	}
	if !plan.DryRun || plan.From != "Status" || plan.To != "Stage" || plan.Pages != 1 || plan.Blocks != 1 || plan.Queries != 1 || len(plan.Files) != 3 || !strings.HasPrefix(plan.SavedViews, "not updated") {
		t.Fatalf("dry run: %+v", plan)
	}
	if file(t, dir, "pages/Post.md") != def {
		t.Fatal("the dry run wrote")
	}
	var res map[string]any
	if err := json.Unmarshal([]byte(grove(t, "", "rename-field", dir, "#Post", "Status", "Stage")), &res); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"written", "not_written", "rolled_back", "changed_since", "values", "queries", "queries_not_updated", "definition", "saved_views"} {
		if _, ok := res[k]; !ok {
			t.Errorf("no %q in %v", k, res)
		}
	}
	if res["definition"] != true || res["values"] != float64(2) || res["queries"] != float64(1) {
		t.Fatalf("%v", res)
	}
	if file(t, dir, "pages/Essay.md") != "#Post\nStage: Draft\n\n- body\n- #Post | Stage = Draft | sort Stage\n" || file(t, dir, "pages/Ideas.md") != "- Idea #Post\n\t- Stage: Done\n" {
		t.Fatalf("%q %q", file(t, dir, "pages/Essay.md"), file(t, dir, "pages/Ideas.md"))
	}
	for _, args := range [][]string{
		{"rename-field", dir, "Post", "Stage", "Owner"}, // the tag has it
		{"rename-field", dir, "Post", "Nope", "Other"},  // no such field
		{"rename-field", dir, "Post", "Stage", "a:b"},
		{"rename-field", dir, "Post", "Stage", "State = phase"}, // a query could not name it   // not a name
		{"rename-field", dir, "Post", "Stage"},                  // too few
		{"rename-field", dir, "Post", "Stage", "X", "--apply"},
	} {
		if _, err := groveErr(t, args...); err == nil {
			t.Errorf("%v: no refusal", args[2:])
		}
	}
	if !strings.Contains(file(t, dir, "pages/Post.md"), "\t- Stage: Draft\n") {
		t.Fatal("a refusal wrote")
	}
	guide, _ := os.ReadFile("guide.md")
	if !strings.Contains(string(guide), `grove rename-field $G "Blog Post" Status Stage`) {
		t.Fatal("the guide does not say rename-field")
	}
}
