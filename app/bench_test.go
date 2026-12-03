package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The M2 measurement: time per keystroke while typing in one block of a
// 5,000-block page, on Grove's real view (the app, its core document, a
// page file in a temporary graph). Each b.N is one keystroke and every
// frame it causes (key handling, the core op, view build, layout, paint).
// Run with:
//
//	CGO_ENABLED=0 GOMAXPROCS=1 go test ./app -run '^$' -bench Type5000 -benchtime=200x -count=3
//
// It must stay under 2 ms. The keys alternate x and Backspace, so the
// block stays the same length however many are timed: typing x alone
// grew it by b.N characters, and with -benchtime=4s the time went to
// shaping a paragraph thousands of characters long.

const benchRows = 5000

func BenchmarkType5000(b *testing.B) {
	var sb strings.Builder
	for i := 0; i < benchRows; i++ {
		if i%10 != 0 {
			sb.WriteString("\t")
		}
		sb.WriteString("- block number " + strconv.Itoa(i) + " with **bold**, a [[link]] and #tag\n")
	}
	dir := b.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "pages"), 0o755); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pages", "big.md"), []byte(sb.String()), 0o644); err != nil {
		b.Fatal(err)
	}
	if _, err := ensureGraph(dir); err != nil {
		b.Fatal(err)
	}
	a, err := newApp(dir)
	if err != nil {
		b.Fatal(err)
	}
	defer a.closeAll()
	tt := ui.NewTester(a.view, 1000, 700)
	a.show(place{p: a.g.find("big")}) // the window opens on the journal
	a.flatten()
	if len(a.rows) != benchRows {
		b.Fatalf("%d rows", len(a.rows))
	}
	target := a.rows[3].b
	a.edit(target, runeLen(target.Content))
	tt.Frame()
	if !tt.Focused("block") {
		b.Fatal("block 3 not focused")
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
		typeOrErase(tt, i)
	}
	b.StopTimer()
	if !strings.HasSuffix(a.rows[3].b.Content, "x") {
		b.Fatalf("typing did not reach block 3: %q", a.rows[3].b.Content)
	}
}

// typeOrErase is keystroke i of a typing benchmark: x, then Backspace,
// so the text stays one length.
func typeOrErase(tt *ui.Tester, i int) {
	if i%2 == 0 {
		tt.Type("x")
	} else {
		tt.Key(0, ui.KeyBackspace)
	}
}
