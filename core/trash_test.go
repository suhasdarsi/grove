package core

import (
	"os"
	"path/filepath"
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
	if rel != "logseq/.recycle/pages_Project Alpha.md" {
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
	if err != nil || rel != "logseq/.recycle/pages_research.1.md" {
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
