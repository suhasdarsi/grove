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

// The M3 measurements on a 2,000-page, 100,000-block graph (50 blocks a
// page, each linking to two others and tagging a third): the time from
// newApp to the first frame, and the time per keystroke with the whole
// index live. Run with:
//
//	CGO_ENABLED=0 go test ./app -run '^$' -bench 'Graph2000' -benchtime=5x -count=3

const (
	graphPages  = 2000
	graphBlocks = 50
)

func bigGraph(b *testing.B) string {
	dir := b.TempDir()
	for _, sub := range []string{"pages", "journals"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			b.Fatal(err)
		}
	}
	for i := 0; i < graphPages; i++ {
		var sb strings.Builder
		for k := 0; k < graphBlocks; k++ {
			if k%5 != 0 {
				sb.WriteString("\t")
			}
			fmt.Fprintf(&sb, "- block %d of page %d, see [[page %04d]] and [[page %04d]] #tag%d\n",
				k, i, (i*7+k)%graphPages, (i*13+k*3)%graphPages, k%40)
		}
		rel := filepath.Join("pages", fmt.Sprintf("page %04d.md", i))
		if i < 200 { // some of them are journals
			d := time.Date(2026, 11, 30, 0, 0, 0, 0, time.Local).AddDate(0, 0, -i)
			rel = filepath.Join("journals", d.Format("2006_01_02")+".md")
		}
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(sb.String()), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	if _, err := ensureGraph(dir); err != nil {
		b.Fatal(err)
	}
	return dir
}

func BenchmarkOpenGraph2000(b *testing.B) {
	dir := bigGraph(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a, err := newApp(dir)
		if err != nil {
			b.Fatal(err)
		}
		tt := ui.NewTester(a.view, 1100, 760)
		tt.Frame()
		b.StopTimer()
		if n := len(a.g.byName); n < graphPages {
			b.Fatalf("%d pages", n)
		}
		a.closeAll()
		b.StartTimer()
	}
}

func BenchmarkTypeGraph2000(b *testing.B) {
	dir := bigGraph(b)
	a, err := newApp(dir)
	if err != nil {
		b.Fatal(err)
	}
	defer a.closeAll()
	tt := ui.NewTester(a.view, 1100, 760)
	a.navigate(place{p: a.g.find("page 1000")})
	tt.Frame()
	a.flatten()
	target := a.rows[3].b
	a.edit(target, runeLen(target.Content))
	tt.Frame()
	if !tt.Focused("block") {
		b.Fatal("block not focused")
	}
	// The page fades in over 120ms as it opens, and the first key opens
	// the completion list under the caret (the block may end in #tag),
	// which scales in over 120ms. The Tester's clock stands still while
	// it types, so those would never end: type the first key and let them
	// finish, as the window's clock would, then time the keys after it.
	tt.Advance(time.Second)
	tt.Type("x")
	tt.Advance(time.Second)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Type("x")
	}
	b.StopTimer()
	if !strings.HasSuffix(target.Content, strings.Repeat("x", b.N+1)) {
		b.Fatalf("typing did not reach the block: %q", target.Content)
	}
}

// BenchmarkScanGraph2000 is the once-a-second folder check (run off the
// UI thread in the window) and applying it when nothing changed (on it).
func BenchmarkScanGraph2000(b *testing.B) {
	dir := bigGraph(b)
	a, err := newApp(dir)
	if err != nil {
		b.Fatal(err)
	}
	defer a.closeAll()
	b.Run("scan", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			scanGraph(a.dir, a.g.dateFmt)
		}
	})
	r := scanGraph(a.dir, a.g.dateFmt)
	b.Run("apply", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			a.applyScan(r, time.Now())
		}
	})
}
