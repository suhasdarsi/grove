package main

// Measures the last Go version (tag v0.31.2) for tests/against_go.py, which copies this file into
// that version's app/ and runs it. app/timing.blood takes the same steps in the same order.

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func midUs(all []time.Duration) int64 {
	slices.Sort(all)
	return all[len(all)/2].Microseconds()
}

func TestAgainst(t *testing.T) {
	page, what := os.Getenv("AGAINST_PAGE"), os.Getenv("AGAINST_WHAT")
	if page == "" {
		t.Skip("run by tests/against_go.py")
	}
	a, err := newApp(os.Getenv("GROVE_GRAPH"))
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTesterWith(a.view, 1100, 760, ui.TesterOptions{Now: time.Now()})
	tt.SetScale(2) // a Retina screen's pixels, as the Blood runner draws
	tt.Frame()
	fmt.Fprintf(os.Stderr, "first drawing_us=%d\n", ui.Rastering.Microseconds())
	if what == "rest" {
		time.Sleep(4 * time.Second)
		return
	}
	began := time.Now()
	a.navigate(place{p: a.g.find(page)})
	tt.Frame()
	opened := time.Since(began)
	a.flatten()
	block := a.rows[3].b
	a.edit(block, runeLen(block.Content))
	tt.Frame()
	if !tt.Focused("block") {
		t.Fatal("block not focused")
	}
	tt.Advance(time.Second)
	tt.Type(" ")
	tt.Advance(time.Second)

	if n, ok := strings.CutPrefix(what, "keys:"); ok {
		keys, _ := strconv.Atoi(n)
		for i := range keys {
			typeOrErase(tt, i)
		}
		return
	}
	var keys []time.Duration
	for i := range 200 {
		from := time.Now()
		typeOrErase(tt, i)
		keys = append(keys, time.Since(from))
	}
	p := a.g.find(page)
	var holds, disks, nexts []time.Duration
	for i := range 20 {
		typeOrErase(tt, i) // no time passes on the Tester's clock, or it would save by itself
		from := time.Now()
		a.save(p)
		holds = append(holds, time.Since(from))
		p.st.flush()
		disks = append(disks, time.Since(from))
		from = time.Now()
		tt.Type("y")
		nexts = append(nexts, time.Since(from))
		tt.Key(0, ui.KeyBackspace)
	}
	tt.Key(ui.Cmd, ui.KeyZ) // all typed so far is one step; from here each key is its own
	tt.Advance(time.Second)
	// The block ends with #tag: a word after it changes only the text, a letter on it the tag too.
	var undone []int64
	for _, more := range []string{" x", "x"} {
		var undos []time.Duration
		for range 20 {
			a.flatten()
			was := a.rows[3].b.Content // undo puts another block in its place
			tt.Type(more)
			tt.Advance(time.Second)
			from := time.Now()
			tt.Key(ui.Cmd, ui.KeyZ)
			undos = append(undos, time.Since(from))
			a.flatten()
			if now := a.rows[3].b.Content; now != was {
				t.Fatalf("undone to %q, not %q", now, was)
			}
		}
		undone = append(undone, midUs(undos))
	}
	fmt.Fprintf(os.Stderr, "open_us=%d key_us=%d hold_us=%d disk_us=%d next_us=%d undo_us=%d untag_us=%d typed=true\n",
		opened.Microseconds(), midUs(keys), midUs(holds), midUs(disks), midUs(nexts), undone[0], undone[1])
	a.closeAll()
}
