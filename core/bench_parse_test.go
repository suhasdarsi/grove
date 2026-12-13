package core

import (
	"fmt"
	"strings"
	"testing"
)

// benchPage is a page of n blocks in the shapes notes take: one-line
// blocks with links and tags (as the app's speed suite writes them), tasks,
// blocks with properties, a block of several lines with a code fence, and
// plain prose. Every fifth block is top level, the rest one step in.
func benchPage(n int) []byte {
	var sb strings.Builder
	sb.WriteString("title:: A page\ntags:: one, two\n\n")
	for k := 0; k < n; k++ {
		if k%5 != 0 {
			sb.WriteString("\t")
		}
		switch k % 10 {
		case 0, 1, 2, 3:
			fmt.Fprintf(&sb, "- block %d, see [[page %05d]] and [[Page %05d]] #tag%d\n", k, k*7, k*13, k%40)
		case 4:
			fmt.Fprintf(&sb, "- TODO [#A] a task for #[[two words]] and ((6650f2a0-%04d))\n", k)
		case 5:
			fmt.Fprintf(&sb, "- a block with properties\n\t  id:: 6650f2a0-%04d\n\t  collapsed:: true\n", k)
		case 6:
			sb.WriteString("- some code:\n\t  ```go\n\t  x := a[[0]] // #not a tag\n\t  ```\n\t  and after it\n")
		default:
			sb.WriteString("- Plain prose without anything special in it, as most notes read, just words.\n")
		}
	}
	return []byte(sb.String())
}

// BenchmarkParse is one page of 50 blocks (the speed suite's page) and one
// of 5,000 parsed, as loading a graph parses every page:
//
//	go test ./core -run '^$' -bench Parse -benchmem
func BenchmarkParse(b *testing.B) {
	for _, n := range []int{50, 5_000} {
		raw := benchPage(n)
		b.Run(fmt.Sprintf("blocks/%d", n), func(b *testing.B) {
			b.SetBytes(int64(len(raw)))
			b.ReportAllocs()
			for b.Loop() {
				ParseBytes(raw)
			}
		})
	}
}

// BenchmarkScanTags is the tag scan of every block of that page, as the
// app's index reads each text with a #.
func BenchmarkScanTags(b *testing.B) {
	doc := ParseBytes(benchPage(500))
	var texts []string
	var walk func([]*Block)
	walk = func(bs []*Block) {
		for _, bl := range bs {
			texts = append(texts, bl.Content)
			walk(bl.Children)
		}
	}
	walk(doc.Blocks)
	b.ReportAllocs()
	for b.Loop() {
		for _, s := range texts {
			ScanTags(s, func(string) {})
		}
	}
}
