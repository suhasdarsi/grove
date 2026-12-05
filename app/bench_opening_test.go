package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// BenchmarkSharedOpening is the reviewer's measure: 10,000 tagged blocks
// on one page, each opening with the same boilerplate. cold reads every card's
// first line and finds the shared start (once per result set); memo-hit
// is a visible card's preview on a later frame.
func BenchmarkSharedOpening(b *testing.B) {
	dir := b.TempDir()
	var sb strings.Builder
	for n := 0; n < 10_000; n++ {
		fmt.Fprintf(&sb, "- Post %d #topic\n  - Common first line. File: notes.md\n  - Body %d\n", n, n)
	}
	os.MkdirAll(filepath.Join(dir, "pages"), 0o755)
	os.WriteFile(filepath.Join(dir, "pages", "Many.md"), []byte(sb.String()), 0o644)
	a, _ := suiteApp(b, dir)
	rows := a.g.taggedBlocks("topic")
	arr := a.arrangement("topic", rows, tableView{})
	b.Run("cold", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			arr.openingOK = false
			a.sharedOpening("topic", arr)
		}
	})
	op := a.sharedOpening("topic", arr)
	if op.prefix == "" {
		b.Fatal("no shared opening")
	}
	a.shownPreview("topic", rows[0], op)
	b.Run("memo-hit", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			a.shownPreview("topic", rows[0], op)
		}
	})
}
