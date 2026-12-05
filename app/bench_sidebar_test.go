package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// BenchmarkSidebar is one frame of the window with the sidebar in view,
// the pointer moving over it, in a graph of n blocks, 50 a page, every
// 10th block tagged with one of n/100 tags:
//
//	CGO_ENABLED=0 go test ./app -run '^$' -bench Sidebar -benchtime=100x -count=3
//
// sidebar-icons is the same with the first 60 tags given icons (each on
// its tag's page), so every tag row in view draws one.
func BenchmarkSidebar(b *testing.B) {
	for _, n := range []int{10_000, 100_000} {
		dir := tagsGraph(b, n)
		for _, icons := range []bool{false, true} {
			if icons {
				names := []string{"rocket", "book-open", "star", "bolt", "home", "folder"}
				for k := 0; k < 60; k++ {
					os.WriteFile(filepath.Join(dir, "pages", fmt.Sprintf("topic-%04d.md", k)),
						[]byte("- Supertag fields\n  supertag-template:: true\n  supertag-icon:: "+names[k%len(names)]+"\n"), 0o644)
				}
			}
			b.Run(fmt.Sprintf("%s/%d", pick(icons, "sidebar-icons", "sidebar"), n), func(b *testing.B) {
				a, tt := suiteApp(b, dir)
				a.navigate(place{p: a.g.find("page 00001")})
				tt.Frame()
				tt.Advance(time.Second)
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					tt.Move(100, float32(200+i%2*40))
					tt.Frame()
				}
			})
		}
	}
}

// BenchmarkIconPicker is one frame of the icon picker open over a 10k
// graph: the pointer moving over the grid (grid), and a letter typed
// into or erased from its search (search).
func BenchmarkIconPicker(b *testing.B) {
	dir := tagsGraph(b, 10_000)
	for _, typing := range []bool{false, true} {
		b.Run(pick(typing, "search", "grid"), func(b *testing.B) {
			a, tt := suiteApp(b, dir)
			a.navigate(place{p: a.g.find("page 00001")})
			a.openIconPicker("topic-0001")
			tt.Frame()
			tt.Advance(time.Second)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if typing {
					if i%2 == 0 {
						tt.Type("o")
					} else {
						tt.Key(0, ui.KeyBackspace)
					}
				} else {
					tt.Move(500, float32(250+i%4*44))
				}
				tt.Frame()
			}
			if a.picker == nil {
				b.Fatal("the picker closed")
			}
		})
	}
}

// tagsGraph is a graph of n blocks, 50 a page, every 10th block tagged
// with one of n/100 tags.
func tagsGraph(b testing.TB, n int) string {
	b.Helper()
	dir := b.TempDir()
	os.MkdirAll(filepath.Join(dir, "pages"), 0o755)
	tags := max(n/100, 1)
	for i := 0; i < n/50; i++ {
		var sb strings.Builder
		for k := 0; k < 50; k++ {
			j := i*50 + k
			if j%10 == 0 {
				fmt.Fprintf(&sb, "- note %d #topic-%04d\n\t- under it, see [[page %05d]]\n", j, (j/10)%tags, (i*7+k)%(n/50))
				continue
			}
			fmt.Fprintf(&sb, "- block %d of page %d\n", k, i)
		}
		os.WriteFile(filepath.Join(dir, "pages", fmt.Sprintf("page %05d.md", i)), []byte(sb.String()), 0o644)
	}
	return dir
}
