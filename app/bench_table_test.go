package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// BenchmarkResultsTable is one frame of a tag's results table in a graph
// of n blocks, a twentieth of them tagged #post with a choice, a number,
// a date and a slug of its own:
//
//	CGO_ENABLED=0 go test ./app -run '^$' -bench ResultsTable -benchtime=200x -count=3
//
// Each b.N is a pointer move over the table and its frame.
func BenchmarkResultsTable(b *testing.B) {
	for _, n := range []int{1_000, 10_000, 100_000} {
		dir := tableGraph(b, n)
		b.Run(fmt.Sprintf("table/%d", n), func(b *testing.B) {
			a, tt := suiteApp(b, dir)
			a.prefs.TagViews = map[string]tableView{tagViewKey(a.dir, "post"): {}} // the list
			benchTableOpen(b, a, tt)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				tt.Move(600, float32(200+i%2*40))
				tt.Frame()
			}
		})
		benchTableViews(b, n, dir)
	}
}

func benchTableOpen(b *testing.B, a *app, tt interface {
	Click(string) error
	Frame()
	Advance(time.Duration)
}) {
	b.Helper()
	if err := tt.Click("Tag post"); err != nil { // the sidebar's row
		b.Fatal(err)
	}
	tt.Frame()
	tt.Advance(time.Second)
	if !a.supertagDetail {
		b.Fatal("the table did not open")
	}
}

// tableGraph is a graph of n blocks, 50 a page, every 20th tagged #post.
func tableGraph(b testing.TB, n int) string {
	b.Helper()
	dir := b.TempDir()
	os.MkdirAll(filepath.Join(dir, "pages"), 0o755)
	statuses := []string{"Draft", "In review", "Published", "draft", ""}
	for i := 0; i < n/50; i++ {
		var sb strings.Builder
		for k := 0; k < 50; k++ {
			j := i*50 + k
			if j%20 != 0 {
				fmt.Fprintf(&sb, "- block %d of page %d, see [[page %05d]]\n", k, i, (i*7+k)%(n/50))
				continue
			}
			fmt.Fprintf(&sb, "- post %d #post\n", j)
			if s := statuses[j/20%len(statuses)]; s != "" { // every status, the empty one too
				fmt.Fprintf(&sb, "\t- Status: %s\n", s)
			}
			fmt.Fprintf(&sb, "\t- Slug: post-%d\n", j)
			fmt.Fprintf(&sb, "\t- Words: %d\n\t- Published: 2026-%02d-%02d\n", (j*37)%5000, j%12+1, j%28+1)
		}
		os.WriteFile(filepath.Join(dir, "pages", fmt.Sprintf("page %05d.md", i)), []byte(sb.String()), 0o644)
	}
	os.WriteFile(filepath.Join(dir, "pages", "post.md"), []byte("- Supertag fields\n  supertag-template:: true\n"+
		"\t- Status: Draft\n\t\t- type: choice\n\t\t- options: Draft, In review, Published\n"+
		"\t- Words:\n\t\t- type: number\n\t- Published:\n\t\t- type: date\n\t- Slug:\n"), 0o644)
	return dir
}
