package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unsafe"
	"weak"

	"grove/core"
)

// retentionGraph is page a: a block linking [[oldref]] with the tag
// #shared, a block with an id, a block with a tag only its memo knows
// (#memo-only), then filler, the bulk of the file; and page z, sharing
// #shared.
func retentionGraph(t *testing.T) (*graph, *pageState) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "pages"), 0o755); err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	sb.WriteString("- see [[oldref]] #shared\n- a block with an id\n  id:: 6650f2a0-1111-4000-8000-000000000001\n- a note #memo-only\n")
	for i := 0; i < 400; i++ {
		fmt.Fprintf(&sb, "- filler line %d %s\n", i, strings.Repeat("x", 200))
	}
	if err := os.WriteFile(filepath.Join(dir, "pages", "a.md"), []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pages", "z.md"), []byte("- z #shared\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	g := loadGraph(dir)
	return g, g.find("a")
}

// fillerProbes are weak pointers to the text of a's filler blocks.
func fillerProbes(p *pageState) []weak.Pointer[byte] {
	var probes []weak.Pointer[byte]
	for _, b := range p.doc.Blocks {
		if strings.HasPrefix(b.Content, "filler line ") {
			probes = append(probes, weak.Make(unsafe.StringData(b.Content)))
		}
	}
	return probes
}

// alive reports how many probes still point at live memory after GC.
func alive(probes []weak.Pointer[byte]) int {
	for i := 0; i < 3; i++ {
		runtime.GC()
	}
	n := 0
	for _, w := range probes {
		if w.Value() != nil {
			n++
		}
	}
	return n
}

// Reloading a page (setDoc's index work: a new document, reindexed)
// must let the old file's text go: what the index keeps of the old page
// (references and ids in the page's reused slices, tag counts' keys, the
// tag memo's texts) never holds a whole file, only, at most, its own
// block's text.
func TestReloadLetsTheOldFileGo(t *testing.T) {
	g, p := retentionGraph(t)
	probes := fillerProbes(p)
	if len(probes) != 400 {
		t.Fatalf("fixture: %d filler blocks", len(probes))
	}
	p.doc = core.ParseBytes([]byte("- changed\n"))
	g.reindex(p)
	if n := alive(probes); n != 0 {
		t.Errorf("%d of %d old filler blocks still held after a reload", n, len(probes))
	}
	runtime.KeepAlive(g)
	runtime.KeepAlive(p)
}

// The probes see what is held: a document still referenced keeps its
// text (the control for TestReloadLetsTheOldFileGo).
func TestRetentionProbesSeeHeldText(t *testing.T) {
	g, p := retentionGraph(t)
	probes := fillerProbes(p)
	old := p.doc
	p.doc = core.ParseBytes([]byte("- changed\n"))
	g.reindex(p)
	if n := alive(probes); n != len(probes) {
		t.Errorf("%d of %d probes alive with the old document held", n, len(probes))
	}
	runtime.KeepAlive(old)
}

// reindex reuses a page's reference and id slices: what it no longer
// holds must not stay in them past their length, where nothing reads it
// but it keeps the old text alive.
func TestReindexClearsReusedSlices(t *testing.T) {
	g, p := retentionGraph(t)
	if len(p.refs) == 0 || len(p.ids) == 0 {
		t.Fatalf("fixture: refs %v ids %v", p.refs, p.ids)
	}
	p.doc = core.ParseBytes([]byte("- changed\n"))
	g.reindex(p)
	for _, s := range [][]string{p.refs[:cap(p.refs)], p.ids[:cap(p.ids)]} {
		for i, v := range s {
			if v != "" {
				t.Errorf("entry %d past the length still holds %q", i, v)
			}
		}
	}
}
