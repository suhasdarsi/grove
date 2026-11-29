package main

import (
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The M0 measurement: frame time while typing in one row of a 5,000-block
// outline. Each b.N is one keystroke, which runs every frame it causes
// (view build, layout, paint) in a Tester. Run with:
//
//	CGO_ENABLED=0 GOMAXPROCS=1 go test ./app -run '^$' -bench Type5000 -benchtime=200x -count=3

const benchRows = 5000

func benchContent(i int) string {
	return "block number " + strconv.Itoa(i) + " with **bold**, a [[link]] and #tag"
}

// BenchmarkType5000OneTextAreaPerRow is the design measured and rejected:
// every row a TextArea, all built every frame inside a Scroll.
func BenchmarkType5000OneTextAreaPerRow(b *testing.B) {
	contents := make([]string, benchRows)
	refs := make([]ui.Ref, benchRows)
	for i := range contents {
		contents[i] = benchContent(i)
	}
	view := func(c *ui.Context) {
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).Gap(6).Children(func() {
				for i := range contents {
					ui.TextArea(c.Key(i), &contents[i]).Bind(&refs[i]).Label("r"+strconv.Itoa(i)).Lines(1, 50)
				}
			})
		})
	}
	tt := ui.NewTester(view, 800, 600)
	refs[3].Focus()
	tt.Frame()
	if !tt.Focused("r3") {
		b.Fatal("row 3 not focused")
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Type("x")
	}
	b.StopTimer()
	if !strings.HasSuffix(contents[3], strings.Repeat("x", b.N)) {
		b.Fatalf("typing did not reach row 3: %q", contents[3])
	}
}

// BenchmarkType5000Virtualized is Grove's design: a ui.List building only
// the rows in view, one of them the TextArea of the block being edited and
// the rest RichText.
func BenchmarkType5000Virtualized(b *testing.B) {
	roots := make([]*block, benchRows)
	for i := range roots {
		roots[i] = &block{id: "r" + strconv.Itoa(i), content: benchContent(i)}
	}
	a := newApp(roots)
	tt := ui.NewTester(a.view, 800, 600)
	a.edit(roots[3], len([]rune(roots[3].content)))
	tt.Frame()
	if !tt.Focused("r3") {
		b.Fatal("row 3 not focused")
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tt.Type("x")
	}
	b.StopTimer()
	if !strings.HasSuffix(roots[3].content, strings.Repeat("x", b.N)) {
		b.Fatalf("typing did not reach row 3: %q", roots[3].content)
	}
}
