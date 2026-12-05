package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGraphTrashMovesThePageToRecycle(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "graph")
	if err := copyDir(testGraphDir(t), dst); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(dst, "pages", "Project Alpha.md"))
	if err != nil {
		t.Fatal(err)
	}
	g, err := LoadGraph(dst)
	if err != nil {
		t.Fatal(err)
	}
	links := len(g.Backlinks("Project Alpha"))
	rel, err := g.Trash("project alpha")
	if err != nil {
		t.Fatal(err)
	}
	if rel != "grove/.recycle/pages_Project Alpha.md" {
		t.Fatalf("trashed to %q", rel)
	}
	if _, err := os.Stat(filepath.Join(dst, "pages", "Project Alpha.md")); !os.IsNotExist(err) {
		t.Fatalf("the file is still there: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dst, filepath.FromSlash(rel)))
	if err != nil || string(got) != string(before) {
		t.Fatalf("recycled file %q, %v", got, err)
	}
	g2, err := LoadGraph(dst)
	if err != nil {
		t.Fatal(err)
	}
	if p := g2.ByLower["project alpha"]; p == nil || p.HasFile {
		t.Fatalf("the page should live on without a file: %+v", p)
	}
	if n := len(g2.Backlinks("Project Alpha")); n != links {
		t.Fatalf("links to it changed: %d, was %d", n, links)
	}
	for _, p := range g2.Pages {
		if filepath.Dir(filepath.FromSlash(p.File)) == filepath.FromSlash(RecycleDir) {
			t.Fatalf("a recycled file was loaded as a page: %s", p.File)
		}
	}
}

func TestGraphTrashKeepsAnEarlierDeletion(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "graph")
	if err := copyDir(testGraphDir(t), dst); err != nil {
		t.Fatal(err)
	}
	recycle := filepath.Join(dst, filepath.FromSlash(RecycleDir))
	if err := os.MkdirAll(recycle, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(recycle, "pages_research.md"), []byte("- older\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	g, err := LoadGraph(dst)
	if err != nil {
		t.Fatal(err)
	}
	rel, err := g.Trash("Research")
	if err != nil || rel != "grove/.recycle/2/pages_research.md" {
		t.Fatalf("trashed to %q, %v", rel, err)
	}
	if b, _ := os.ReadFile(filepath.Join(recycle, "pages_research.md")); string(b) != "- older\n" {
		t.Fatalf("the earlier deletion was overwritten: %q", b)
	}
	if _, err := g.Trash("Research"); err == nil {
		t.Fatal("trashed a page with no file")
	}
	if _, err := g.Trash("no such page"); err == nil {
		t.Fatal("trashed a page that does not exist")
	}
}

// B15: a page whose name ends in a number restores to that name; a second
// deletion of a file keeps its name, in a numbered folder; an older
// count-named file goes to its exact name first.
func TestRestoreKeepsANumberInTheName(t *testing.T) {
	dir := writeTagGraph(t, map[string]string{"pages/Release.2.md": "- two\n", "pages/Release.md": "- plain\n"})
	g, _ := LoadGraph(dir)
	rel, err := g.Trash("Release.2")
	if err != nil || rel != "grove/.recycle/pages_Release.2.md" {
		t.Fatalf("%q %v", rel, err)
	}
	list, _ := ListRecycled(dir)
	if len(list) != 1 || list[0].From != "pages/Release.2.md" {
		t.Fatalf("%+v", list)
	}
	if to, err := Restore(dir, rel, ""); err != nil || to != "pages/Release.2.md" {
		t.Fatalf("restored to %q %v", to, err)
	}
	// Twice: the second keeps its name, in grove/.recycle/2.
	for i := 0; i < 2; i++ {
		os.WriteFile(filepath.Join(dir, "pages", "Release.md"), []byte("- plain\n"), 0o644)
		g, _ = LoadGraph(dir)
		rel, _ = g.Trash("Release")
	}
	if rel != "grove/.recycle/2/pages_Release.md" {
		t.Fatalf("%q", rel)
	}
	if to, err := Restore(dir, rel, ""); err != nil || to != "pages/Release.md" {
		t.Fatalf("restored to %q %v", to, err)
	}
	// An older count-named file: its exact name when free.
	os.WriteFile(filepath.Join(dir, "grove", ".recycle", "pages_Old.1.md"), []byte("- old\n"), 0o644)
	if to, err := Restore(dir, "grove/.recycle/pages_Old.1.md", ""); err != nil || to != "pages/Old.1.md" {
		t.Fatalf("restored to %q %v", to, err)
	}
}

// R2.6: a recycled name restores to exactly the file it encodes; a page
// there refuses, and --as names another; no count is stripped.
func TestRestoreUsesTheExactNameOrRefuses(t *testing.T) {
	dir := writeTagGraph(t, map[string]string{"pages/Release.2.md": "- live\n"})
	os.MkdirAll(filepath.Join(dir, "grove", ".recycle"), 0o755)
	os.WriteFile(filepath.Join(dir, "grove", ".recycle", "pages_Release.2.md"), []byte("- recycled\n"), 0o644)
	if to, err := Restore(dir, "pages_Release.2.md", ""); err == nil || !strings.Contains(err.Error(), "pages/Release.2.md exists") {
		t.Fatalf("restored to %q %v", to, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "pages", "Release.md")); err == nil {
		t.Fatal("restored to a name with the count stripped")
	}
	if to, err := Restore(dir, "pages_Release.2.md", "Release two"); err != nil || to != "pages/Release two.md" {
		t.Fatalf("--as: %q %v", to, err)
	}
	// An older second copy: under its own name, not the first's.
	os.WriteFile(filepath.Join(dir, "grove", ".recycle", "pages_Release.md"), []byte("- first\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "grove", ".recycle", "pages_Release.1.md"), []byte("- second\n"), 0o644)
	if to, err := Restore(dir, "pages_Release.1.md", ""); err != nil || to != "pages/Release.1.md" {
		t.Fatalf("%q %v", to, err)
	}
}

// R3.2: a recycled file whose name is no file the loader reads is not
// restored there; --as names one it reads. One odd file in journals/
// does not stop the graph loading: it is left out, and said.
func TestRestoreRefusesAFileTheLoaderWouldNotRead(t *testing.T) {
	dir := writeTagGraph(t, map[string]string{"pages/A.md": "- a\n", "grove/.recycle/journals_2026_12_01.1.md": "- a day\n"})
	if to, err := Restore(dir, "journals_2026_12_01.1.md", ""); err == nil || !strings.Contains(err.Error(), "--as") {
		t.Fatalf("restored to %q %v", to, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "journals", "2026_12_01.1.md")); err == nil {
		t.Fatal("moved anyway")
	}
	if to, err := Restore(dir, "journals_2026_12_01.1.md", "Old day"); err != nil || to != "pages/Old day.md" {
		t.Fatalf("--as: %q %v", to, err)
	}

	var said []string
	warn := Warn
	Warn = func(msg string) { said = append(said, msg) }
	defer func() { Warn = warn }()
	os.MkdirAll(filepath.Join(dir, "journals"), 0o755)
	os.WriteFile(filepath.Join(dir, "journals", "notes.md"), []byte("- odd\n"), 0o644)
	g, err := LoadGraph(dir)
	if err != nil {
		t.Fatal(err)
	}
	if g.ByLower["a"] == nil || len(said) != 1 || !strings.Contains(said[0], "journals/notes.md") {
		t.Fatalf("said %q", said)
	}
}
