package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Notes written by features since removed (relations, rollups, the
// organizer's collection pages, escaped type tags, chosen icons) stay
// plain Markdown.
func removedFeatureNotes() map[string]string {
	return map[string]string{
		"pages/People.md": "- Supertag fields\n  supertag-template:: true\n  supertag-icon:: user\n  supertag-color:: teal\n" +
			"\t- Summary:\n\t- Company:\n\t\t- type: relation\n\t\t- relation-tag: Organization\n\t\t- relation-limit: one\n\t\t- relation-reverse: People\n" +
			"\t- Source:\n\t\t- type: relation\n",
		"pages/Organization.md": "- Supertag fields\n  supertag-template:: true\n\t- Staff:\n\t\t- type: rollup\n\t\t- rollup-via: People\n\t\t- rollup-property: Summary\n\t\t- rollup-calculate: Count\n",
		"pages/Ada.md":          "#People\nSummary: Engineer\nCompany: [[Acme]]\nSource:\n\n- Escaped \\#Organization stays as written\n",
		"pages/Acme.md":         "#Organization\nStaff: 1\n\n- A company\n",
		"pages/Team.md":         "- Grace #People\n\t- Company: [[Acme]]\n",
	}
}

func unchanged(t *testing.T, h *harness, files map[string]string) {
	t.Helper()
	h.flushAll()
	for rel, want := range files {
		h.wantFileOf(rel, want)
	}
}

func TestNotesFromRemovedFeaturesOpenAndStayAsWritten(t *testing.T) {
	files := removedFeatureNotes()
	h := open(t, "pages/Ada.md", files)
	h.tt.SetSize(1360, 900)
	h.tt.Frame()
	// A relation that names its type is a reference field; one that names
	// none, and a rollup, are text.
	for _, f := range append(h.a.tagDefs("People"), h.a.tagDefs("Organization")...) {
		want := core.TypeText
		if f.Name == "Company" {
			want = core.TypeRef
		}
		if f.TypeOf() != want {
			t.Fatalf("%s is read as %s, not %s", f.Name, f.TypeOf(), want)
		}
	}
	h.shown("Company", "Summary", "Engineer")
	// The icon set on the collection page still shows.
	if h.a.tagIconName("People") != "user" || h.a.tagColorName("People") != "teal" {
		t.Fatal("the tag's look is lost")
	}
	// A link in what was a relation is a link; in a page's or a block's
	// field it counts as a backlink, as any field's does.
	link, ok := h.tt.Find("Acme")
	if !ok {
		t.Fatalf("texts %q", h.tt.Texts())
	}
	h.tt.ClickAt(link.X+8, link.Y+link.H/2) // on the link's own letters
	h.tt.Frame()
	h.tt.Frame()
	if h.a.shown.name != "Acme" || h.a.supertagDetail {
		t.Fatalf("the link did not open: %q", h.a.shown.name)
	}
	h.shown("2 linked references")
	h.click("Tag People")
	h.tt.Frame()
	h.shown("Ada", "Company", "Grace", "Acme")
	h.click("Tag Organization")
	h.tt.Frame()
	h.shown("Staff")
	unchanged(t, h, files)
}

// Editing beside them leaves the old definition lines. Renaming the tag a
// relation pointed at renames it there too, and deleting it leaves them.
func TestOldRelationLinesSurviveEditsRenameAndDelete(t *testing.T) {
	files := removedFeatureNotes()
	h := open(t, "pages/Ada.md", files)
	h.tt.SetSize(1360, 900)
	h.tt.Frame()
	h.click("Engineer")
	h.tt.Type("Admiral")
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	h.flushAll()
	h.wantFileOf("pages/Ada.md", strings.Replace(files["pages/Ada.md"], "Engineer", "Admiral", 1))
	h.wantFileOf("pages/People.md", files["pages/People.md"])

	if !h.a.renamePage(h.a.g.find("Organization"), "Company") {
		t.Fatal(h.a.notice)
	}
	h.flushAll()
	renamed := strings.Replace(files["pages/People.md"], "relation-tag: Organization", "relation-tag: Company", 1)
	h.wantFileOf("pages/People.md", renamed)
	if _, err := core.DeleteTag(h.a.dir, "Company", false, false, time.Now()); err != nil {
		t.Fatal(err)
	}
	h.wantFileOf("pages/People.md", renamed)
}

// A settings file from before loads without error and falls back: removed
// keys and values are ignored, and the next save drops them.
func TestSettingsWithRemovedKeysLoad(t *testing.T) {
	old := `{
  "graph": "/tmp/notes",
  "theme": "dark",
  "start": "organizer",
  "weight": 800,
  "features": ["ss01", "zero"],
  "look": "moon",
  "lightPalette": "solarized-light",
  "darkPalette": "gruvbox-dark",
  "uiSize": "large",
  "titleSize": "small",
  "uiFont": "Georgia",
  "codeFont": "Menlo",
  "textFont": "Charter",
  "textSize": 17,
  "sites": {"Ada": {"url": "https://example.pages.dev", "project": "ada"}},
  "tagViews": {"/tmp/notes\u0000people": {"cards": true, "layout": "cards", "sort": "Summary"}}
}`
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := loadSettings(path)
	if err != nil || s.Graph != "/tmp/notes" || s.Theme != "dark" || s.TextSize != 17 || s.TextFont != "Charter" || len(s.TagViews) != 1 {
		t.Fatalf("%+v %v", s, err)
	}
	for _, v := range s.TagViews {
		if v != (tableView{Sort: "Summary"}) {
			t.Fatalf("view %+v", v)
		}
	}
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"weight", "features", "look", "Palette", "uiSize", "titleSize", "uiFont", "codeFont", "sites", "cards", "layout"} {
		if strings.Contains(string(data), key) {
			t.Fatalf("%q written back: %s", key, data)
		}
	}
	// The app starts on Today, whatever "start" it did not know.
	h := open(t, "journals/2026_12_01.md", map[string]string{"journals/2026_12_01.md": "- today\n", "pages/p.md": "- p\n"})
	h.a.prefs = s
	h.a.recent = []string{"Tags", "p"}
	shown := h.a.shown
	h.a.openStart()
	h.tt.Frame()
	if h.a.shown != shown {
		t.Fatal("an unknown start value did not fall back to Today")
	}
}

// The organizer kept its data outside the notes folder; it is left there.
func TestOrganizerDataOutsideTheNotesIsLeftAlone(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("HOME", cfg)
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "Grove", "knowledge", "old.json")
	os.MkdirAll(filepath.Dir(path), 0o755)
	const data = `{"organized": true}`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- p\n"})
	h.tt.Frame()
	h.a.flushNow()
	if got, err := os.ReadFile(path); err != nil || string(got) != data {
		t.Fatalf("%q %v", got, err)
	}
	n := 0
	filepath.WalkDir(filepath.Dir(path), func(_ string, d fs.DirEntry, _ error) error {
		if d != nil && !d.IsDir() {
			n++
		}
		return nil
	})
	if n != 1 {
		t.Fatalf("%d files", n)
	}
}
