package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testGraphDir(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join(fixtureRoot, "graph"))
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func TestLoadGraphPages(t *testing.T) {
	g, err := LoadGraph(testGraphDir(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"nov 28th, 2026", "nov 29th, 2026", "project alpha", "books/dune", "research", "asha rao"} {
		if _, ok := g.ByLower[name]; !ok {
			t.Errorf("missing page %q", name)
		}
	}
	for _, name := range []string{"not a link", "code"} {
		if _, ok := g.ByLower[name]; ok {
			t.Errorf("page %q should not exist: it only appears inside code", name)
		}
	}
	if p := g.ByLower["asha rao"]; p.HasFile {
		t.Errorf("Asha Rao should be a virtual page with no file")
	}
	p := g.ByLower["project alpha"]
	if p.Name != "Project Alpha" || p.Journal || p.File != "pages/Project Alpha.md" {
		t.Errorf("project alpha page: %+v", p)
	}
}

func TestGraphBacklinks(t *testing.T) {
	g, err := LoadGraph(testGraphDir(t))
	if err != nil {
		t.Fatal(err)
	}
	refs := g.Backlinks("Project Alpha")
	if len(refs) != 3 {
		t.Fatalf("want 3 backlinks to Project Alpha, got %d: %+v", len(refs), refs)
	}
	refs = g.Backlinks("Not A Link")
	if len(refs) != 0 {
		t.Fatalf("Not A Link appears only in code, want 0 backlinks, got %+v", refs)
	}
}

func TestGraphResolve(t *testing.T) {
	g, err := LoadGraph(testGraphDir(t))
	if err != nil {
		t.Fatal(err)
	}
	ref, err := g.Resolve("6565a0e1-1c2b-4d3e-8f90-a1b2c3d4e5f6")
	if err != nil {
		t.Fatal(err)
	}
	if ref.Page != "Project Alpha" || len(ref.Path) != 1 || ref.Path[0] != 1 {
		t.Fatalf("resolve: %+v", ref)
	}
}

func TestGraphRename(t *testing.T) {
	src := testGraphDir(t)
	tmp := t.TempDir()
	dst := filepath.Join(tmp, "graph")
	if err := copyDir(src, dst); err != nil {
		t.Fatal(err)
	}
	g, err := LoadGraph(dst)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Rename("project alpha", "Project Apollo"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, "pages", "Project Alpha.md")); !os.IsNotExist(err) {
		t.Fatalf("old file should be gone, stat err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "pages", "Project Apollo.md")); err != nil {
		t.Fatalf("new file missing: %v", err)
	}
	g2, err := LoadGraph(dst)
	if err != nil {
		t.Fatal(err)
	}
	if len(g2.Backlinks("Project Apollo")) != 3 {
		t.Fatalf("backlinks should follow the rename: %+v", g2.Backlinks("Project Apollo"))
	}
}

func TestGraphRenameChangingOnlyCaseKeepsTheFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "pages"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(rel, s string) {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("pages/apple.md", "- the apple page\n")
	write("pages/other.md", "- see [[apple]]\n")
	g, err := LoadGraph(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Rename("apple", "Apple"); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "pages"))
	var names []string
	for _, e := range noSidecars(entries) {
		names = append(names, e.Name())
	}
	if strings.Join(names, ",") != "Apple.md,other.md" {
		t.Fatalf("files %q", names)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "pages", "Apple.md")); string(data) != "- the apple page\n" {
		t.Fatalf("Apple.md = %q", data)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "pages", "other.md")); string(data) != "- see [[Apple]]\n" {
		t.Fatalf("other.md = %q", data)
	}
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, raw, 0o644)
	})
}
