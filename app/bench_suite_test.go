package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The speed suite: the same measurements on graphs of 1,000, 10,000 and
// 100,000 blocks (pages of 50 blocks; one block in each links to the hub
// page, the others link two pages and tag one; a tenth are journals), and
// on single pages of that many blocks. Headless: the real view, layout and
// paint, on the Tester's clock. Run with:
//
//	CGO_ENABLED=0 go test ./app -run '^$' -bench Suite -benchtime=10x -count=3
//
// Each b.N is one: open (newApp to first frame, with the heap at rest as
// MB), index (reading and indexing the folder), page (showing a page of
// that many blocks), scroll (one wheel step and its frame), type (one
// keystroke in a graph that size, or on a page that size), search (one
// palette query), backlinks (the hub page's linked references rebuilt
// and drawn), today (finding the tasks Today carries, as after any
// save), save (serializing and reindexing a page that size after a
// keystroke) and undo (one keystroke undone).

var suiteSizes = []int{1_000, 10_000, 100_000}

const suiteBlocks = 50 // blocks a page

func suiteGraph(b testing.TB, blocks int) string {
	b.Helper()
	dir := b.TempDir()
	for _, sub := range []string{"pages", "journals"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			b.Fatal(err)
		}
	}
	pages := blocks / suiteBlocks
	for i := 0; i < pages; i++ {
		var sb strings.Builder
		for k := 0; k < suiteBlocks; k++ {
			if k%5 != 0 {
				sb.WriteString("\t")
			}
			if k == 0 {
				fmt.Fprintf(&sb, "- page %d starts here, under [[hub]]\n", i)
				continue
			}
			fmt.Fprintf(&sb, "- block %d of page %d, see [[page %05d]] and [[page %05d]] #tag%d\n",
				k, i, (i*7+k)%pages, (i*13+k*3)%pages, k%40)
		}
		rel := filepath.Join("pages", fmt.Sprintf("page %05d.md", i))
		if i%10 == 9 {
			d := time.Date(2026, 11, 30, 0, 0, 0, 0, time.Local).AddDate(0, 0, -i)
			rel = filepath.Join("journals", d.Format("2006_01_02")+".md")
		}
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(sb.String()), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "pages", "hub.md"), []byte("- the hub\n"), 0o644); err != nil {
		b.Fatal(err)
	}
	return dir
}

// suitePage is a graph holding one page, "big", of n blocks.
func suitePage(b testing.TB, n int) string {
	b.Helper()
	dir := b.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "pages"), 0o755); err != nil {
		b.Fatal(err)
	}
	var sb strings.Builder
	for i := 0; i < n; i++ {
		if i%10 != 0 {
			sb.WriteString("\t")
		}
		fmt.Fprintf(&sb, "- block number %d with **bold**, a [[link]] and #tag\n", i)
	}
	if err := os.WriteFile(filepath.Join(dir, "pages", "big.md"), []byte(sb.String()), 0o644); err != nil {
		b.Fatal(err)
	}
	return dir
}

func suiteApp(b *testing.B, dir string) (*app, *ui.Tester) {
	b.Helper()
	a, err := newApp(dir)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { a.closeAll() })
	tt := ui.NewTester(a.view, 1100, 760)
	tt.Frame()
	return a, tt
}

// typeReady puts the caret at the end of the page's block 3 and lets the
// open and the first key's animations finish, as BenchmarkType5000 does.
func typeReady(b *testing.B, a *app, tt *ui.Tester, page string) {
	b.Helper()
	a.navigate(place{p: a.g.find(page)})
	tt.Frame()
	a.flatten()
	target := a.rows[3].b
	a.edit(target, runeLen(target.Content))
	tt.Frame()
	if !tt.Focused("block") {
		b.Fatal("block not focused")
	}
	tt.Advance(time.Second)
	tt.Type(" ")
	tt.Advance(time.Second)
}

func BenchmarkSuite(b *testing.B) {
	for _, n := range suiteSizes {
		graph := suiteGraph(b, n)
		page := suitePage(b, n)
		b.Run(fmt.Sprintf("open/%d", n), func(b *testing.B) {
			var heap uint64
			for i := 0; i < b.N; i++ {
				a, err := newApp(graph)
				if err != nil {
					b.Fatal(err)
				}
				tt := ui.NewTester(a.view, 1100, 760)
				tt.Frame()
				b.StopTimer()
				heap = heapNow()
				runtime.KeepAlive(tt)
				a.closeAll()
				b.StartTimer()
			}
			b.ReportMetric(float64(heap)/1e6, "MB-at-rest")
		})
		b.Run(fmt.Sprintf("index/%d", n), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				loadGraph(graph)
			}
		})
		b.Run(fmt.Sprintf("page/%d", n), func(b *testing.B) {
			a, tt := suiteApp(b, page)
			big, other := a.g.find("big"), a.g.page("elsewhere")
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				b.StopTimer()
				a.navigate(place{p: other})
				tt.Frame()
				b.StartTimer()
				a.navigate(place{p: big})
				tt.Frame()
			}
		})
		b.Run(fmt.Sprintf("scroll/%d", n), func(b *testing.B) {
			a, tt := suiteApp(b, page)
			a.navigate(place{p: a.g.find("big")})
			tt.Frame()
			tt.Advance(time.Second)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				dy := float32(-120)
				if i%200 >= 100 {
					dy = 120
				}
				tt.Wheel(500, 400, 0, dy)
				tt.Frame()
			}
		})
		b.Run(fmt.Sprintf("type-graph/%d", n), func(b *testing.B) {
			a, tt := suiteApp(b, graph)
			typeReady(b, a, tt, "page 00001")
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				typeOrErase(tt, i)
			}
		})
		b.Run(fmt.Sprintf("type-page/%d", n), func(b *testing.B) {
			a, tt := suiteApp(b, page)
			typeReady(b, a, tt, "big")
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				typeOrErase(tt, i)
			}
		})
		b.Run(fmt.Sprintf("search/%d", n), func(b *testing.B) {
			a, tt := suiteApp(b, graph)
			a.openPalette()
			tt.Frame()
			tt.Advance(time.Second)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				a.pal.query = []string{"block 4", "tag3"}[i%2]
				tt.Frame()
			}
		})
		b.Run(fmt.Sprintf("backlinks/%d", n), func(b *testing.B) {
			a, tt := suiteApp(b, graph)
			a.navigate(place{p: a.g.find("hub")})
			tt.Frame()
			tt.Advance(time.Second)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				a.g.gen++ // as any edit elsewhere does
				tt.Frame()
			}
		})
		b.Run(fmt.Sprintf("today/%d", n), func(b *testing.B) {
			a, tt := suiteApp(b, graph)
			a.startDailyFeature()
			tt.Frame()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				a.g.gen++ // as any save does
				a.dailyTick()
			}
		})
		b.Run(fmt.Sprintf("save/%d", n), func(b *testing.B) {
			a, tt := suiteApp(b, page)
			typeReady(b, a, tt, "big")
			p := a.g.find("big")
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				b.StopTimer()
				tt.Type("x")
				b.StartTimer()
				a.save(p)
			}
		})
		b.Run(fmt.Sprintf("undo/%d", n), func(b *testing.B) {
			a, tt := suiteApp(b, page)
			typeReady(b, a, tt, "big")
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				b.StopTimer()
				tt.Type("x")
				tt.Advance(time.Second) // a new undo step
				b.StartTimer()
				tt.Key(ui.Cmd, ui.KeyZ)
			}
		})
	}
}
