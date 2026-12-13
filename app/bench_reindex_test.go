package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// BenchmarkReindexTags is a save's reindex of a page whose one block has
// n distinct tags (the memo warm), and of the speed suite's page of
// ordinary blocks (a few tags each):
//
//	go test ./app -run '^$' -bench ReindexTags -benchmem
func BenchmarkReindexTags(b *testing.B) {
	for _, n := range []int{10, 1_000, 10_000} {
		dir := b.TempDir()
		os.MkdirAll(filepath.Join(dir, "pages"), 0o755)
		var sb strings.Builder
		sb.WriteString("-")
		for i := 0; i < n; i++ {
			fmt.Fprintf(&sb, " #tag%d", i)
		}
		sb.WriteString("\n")
		os.WriteFile(filepath.Join(dir, "pages", "tags.md"), []byte(sb.String()), 0o644)
		g := loadGraph(dir)
		p := g.find("tags")
		b.Run(fmt.Sprintf("one-block/%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				g.reindex(p)
			}
		})
	}
	g := loadGraph(suiteGraph(b, 10_000))
	p := g.find("page 00001")
	b.Run("ordinary-page", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			g.reindex(p)
		}
	})
}
