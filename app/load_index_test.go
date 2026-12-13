package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unsafe"
)

// loadGraph builds the name-keyed maps in parallel (addNamesAll): the
// index must be the one addIndex builds page by page, in the same order.
func TestLoadGraphIndexAsPageByPage(t *testing.T) {
	dir := t.TempDir()
	for _, sub := range []string{"pages", "journals"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(rel, text string) {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 300; i++ {
		var sb strings.Builder
		for k := 0; k < 12; k++ {
			fmt.Fprintf(&sb, "- see [[Page %d]] and [[page %d]] #Tag%d #tag%d #[[two words]]\n", (i*7+k)%50, (i+k)%50, k%5, k%5)
			if k%4 == 0 {
				fmt.Fprintf(&sb, "  id:: 6650f2a0-0000-4000-8000-%012d\n", (i*12+k)%40) // ids repeat across pages
			}
		}
		rel := fmt.Sprintf("pages/page %d.md", i)
		if i%10 == 0 {
			rel = fmt.Sprintf("journals/2026_%02d_%02d.md", i/30+1, i%28+1)
		}
		write(rel, sb.String())
	}
	write("pages/post.md", "- Supertag fields\n  supertag-template:: true\n\t- Status: Draft\n")

	g := loadGraph(dir)
	pages := make([]*pageState, 0, len(g.byName))
	for _, p := range g.byName {
		pages = append(pages, p)
	}
	type own struct {
		indexed  int
		template bool
	}
	got := map[*pageState]own{}
	for _, p := range pages {
		got[p] = own{p.indexed, p.template}
	}
	// The page-by-page index, in loadGraph's order: listPages's.
	want := &graph{linked: map[string]map[*pageState]int{}, blocks: map[string]*pageState{}, supertags: map[string]map[*pageState]string{}, tagBlocks: map[string]int{}}
	for _, f := range listPages(dir, g.dateFmt) {
		p := g.byName[strings.ToLower(f.name)]
		p.template = false
		want.addIndex(p, nil)
	}
	if !reflect.DeepEqual(g.linked, want.linked) {
		t.Error("linked differs")
	}
	if !reflect.DeepEqual(g.supertags, want.supertags) {
		t.Error("supertags differ")
	}
	if !reflect.DeepEqual(g.tagBlocks, want.tagBlocks) {
		t.Errorf("tagBlocks differ: %v, want %v", g.tagBlocks, want.tagBlocks)
	}
	if !reflect.DeepEqual(g.blocks, want.blocks) {
		t.Error("blocks differ")
	}
	if !reflect.DeepEqual(g.templates, want.templates) || len(g.templates) != 1 {
		t.Errorf("templates differ: %d, want %d", len(g.templates), len(want.templates))
	}
	if g.gen != want.gen || g.tagsGen != want.tagsGen {
		t.Errorf("gen %d tagsGen %d, want %d %d", g.gen, g.tagsGen, want.gen, want.tagsGen)
	}
	for _, p := range pages {
		if w := (own{p.indexed, p.template}); got[p] != w {
			t.Fatalf("%s: indexed, template %v, want %v", p.name, got[p], w)
		}
	}
	if len(g.linked["page 3"]) == 0 || len(g.supertags["tag1"]) == 0 || g.tagBlocks["two words"] == 0 {
		t.Fatal("the fixture has no references or tags")
	}
}

// A name the graph's maps keep as a key is its own string, not a slice of
// the page's file (core keeps one string a file): linked keeps its names
// after the page drops them, and must not keep old versions of the file.
func TestIndexKeysHoldNoFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "pages"), 0o755); err != nil {
		t.Fatal(err)
	}
	text := "- see [[unique-name]] #sometag\n" + strings.Repeat("- filler text\n", 100)
	if err := os.WriteFile(filepath.Join(dir, "pages", "a.md"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	g := loadGraph(dir)
	content := g.find("a").doc.Blocks[0].Content
	if !strings.Contains(content, "[[unique-name]]") {
		t.Fatalf("fixture: %q", content)
	}
	inFile := func(s string) bool {
		start := uintptr(unsafe.Pointer(unsafe.StringData(content))) - 2 // the content follows "- "
		p := uintptr(unsafe.Pointer(unsafe.StringData(s)))
		return p >= start && p < start+uintptr(len(text))
	}
	check := func(what string, keys []string) {
		for _, k := range keys {
			if inFile(k) {
				t.Errorf("%s key %q is a slice of the file", what, k)
			}
		}
	}
	check("linked", slices.Collect(maps.Keys(g.linked)))
	check("supertags", slices.Collect(maps.Keys(g.supertags)))
	check("tagBlocks", slices.Collect(maps.Keys(g.tagBlocks)))
	p := g.find("a")
	g.reindex(p) // a save's path, page by page
	check("linked after reindex", slices.Collect(maps.Keys(g.linked)))
	if _, ok := g.linked["unique-name"]; !ok {
		t.Fatal("no reference indexed")
	}
}
