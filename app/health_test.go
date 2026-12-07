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

	"grove/core"
)

// heapNow is the live heap after a full collection.
func heapNow() uint64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// settledGoroutines waits briefly for goroutines that are finishing.
func settledGoroutines(want int) int {
	n := runtime.NumGoroutine()
	for i := 0; i < 50 && n > want; i++ {
		time.Sleep(10 * time.Millisecond)
		n = runtime.NumGoroutine()
	}
	return n
}

func sessionGraph(pages, blocks int) map[string]string {
	files := map[string]string{}
	for i := 0; i < pages; i++ {
		var b strings.Builder
		for j := 0; j < blocks; j++ {
			fmt.Fprintf(&b, "- block %d of page %d links [[page %d]] #tag%d\n", j, i, (i+1)%pages, j%7)
		}
		files[fmt.Sprintf("pages/page %d.md", i)] = b.String()
	}
	return files
}

// A long session: open many pages and panes, type, undo, search. Once
// every page has been opened, more of the same must not grow the heap or
// the goroutines.
func TestALongSessionHoldsSteadyHeapAndGoroutines(t *testing.T) {
	const pages = 24
	h := open(t, "pages/page 0.md", sessionGraph(pages, 40))
	h.tt.SetSize(1200, 800)
	h.tt.Frame()
	round := func() {
		for i := 0; i < pages; i++ {
			p := h.a.g.find(fmt.Sprintf("page %d", i))
			h.a.navigate(place{p: p})
			h.tt.Frame()
			if i%5 == 0 {
				h.a.pushPane(paneEntry{p: h.a.g.find(fmt.Sprintf("page %d", (i+3)%pages))})
				h.tt.Frame()
			}
			h.editAt(fmt.Sprintf("block 3 of page %d links [[page %d]] #tag3", i, (i+1)%pages), 0)
			h.tt.Type("x")
			h.key(0, ui.KeyEnter)
			h.tt.Frame()
			h.key(ui.Cmd, ui.KeyZ)
			h.key(ui.Cmd, ui.KeyZ)
			h.tt.Frame()
			h.key(0, ui.KeyEscape)
			h.a.openPalette()
			h.tt.Frame()
			h.tt.Type("block 7")
			h.tt.Frame()
			h.key(0, ui.KeyEscape)
			h.tt.Frame()
			if i%10 == 9 {
				h.a.paneCloseAll = true
				h.tt.Frame()
			}
			// A person's clock runs, and the next frame after the motions
			// started have finished lets go of what they held. The tester's
			// clock stands still unless moved; without this, with link
			// brackets hidden at rest, the heap grows with each round (the
			// rows held were not pinned down) and is flat once time passes.
			h.tt.Advance(time.Second)
			h.tt.Frame()
		}
		h.a.flushNow()
	}
	round()
	heap1, gor1 := heapNow(), runtime.NumGoroutine()
	round()
	round()
	heap3, gor3 := heapNow(), settledGoroutines(gor1)
	t.Logf("heap after round 1: %.1f MB, after round 3: %.1f MB; goroutines %d -> %d",
		float64(heap1)/1e6, float64(heap3)/1e6, gor1, gor3)
	if gor3 > gor1 {
		t.Errorf("goroutines grew from %d to %d", gor1, gor3)
	}
	if heap3 > heap1+heap1/4 {
		t.Errorf("heap grew from %.1f MB to %.1f MB over two more identical rounds", float64(heap1)/1e6, float64(heap3)/1e6)
	}
}

// Opening and closing graphs, as switching graphs does, leaves no
// goroutine behind.
func TestSwitchingGraphsLeavesNoGoroutines(t *testing.T) {
	dir := open(t, "pages/page 0.md", sessionGraph(20, 20)).a.dir
	base := runtime.NumGoroutine()
	var heap1 uint64
	for i := 0; i < 20; i++ {
		if i == 2 {
			heap1 = heapNow()
		}
		a, err := newApp(dir)
		if err != nil {
			t.Fatal(err)
		}
		tt := ui.NewTester(a.view, 1000, 700)
		for _, p := range a.g.files() {
			a.show(place{p: p})
			tt.Frame()
		}
		a.closeAll()
	}
	if n := settledGoroutines(base); n > base {
		t.Fatalf("goroutines %d after 20 graph opens, %d before", n, base)
	}
	if heap := heapNow(); heap > heap1+heap1/4 {
		t.Fatalf("heap %.1f MB after 20 graph opens, %.1f MB after 2", float64(heap)/1e6, float64(heap1)/1e6)
	}
}

// Undo keeps a copy of the page per step; on a large page many steps
// must not keep growing the heap without bound.
func TestUndoHistoryOnALargePageIsBounded(t *testing.T) {
	var b strings.Builder
	for j := 0; j < 5000; j++ {
		fmt.Fprintf(&b, "- block %d with some text [[a link]]\n", j)
	}
	h := openPage(t, b.String())
	h.tt.Frame()
	h.editAt("block 0 with some text [[a link]]", 0)
	step := func() {
		h.key(0, ui.KeyEnter)
		h.key(0, ui.KeyBackspace)
	}
	for i := 0; i < 300; i++ {
		step()
	}
	at300 := heapNow()
	for i := 0; i < 300; i++ {
		step()
	}
	at600 := heapNow()
	t.Logf("undo steps kept %d; heap %.1f MB after 300 steps, %.1f MB after 600", len(h.a.undo), float64(at300)/1e6, float64(at600)/1e6)
	if len(h.a.undo) > maxUndo || at600 > at300+at300/10 {
		t.Fatalf("undo kept %d steps and the heap went from %.1f MB to %.1f MB", len(h.a.undo), float64(at300)/1e6, float64(at600)/1e6)
	}
}

// The window scans the folders off the UI thread. A scan under way must
// not read what the UI thread changes meanwhile, such as the journal
// title format (run with -race).
func TestAScanOffTheUIThreadSharesNothingWithIt(t *testing.T) {
	h := open(t, "pages/page 0.md", sessionGraph(5, 3))
	h.a.scanAsync = true
	for i := 0; i < 50; i++ {
		h.a.poll(time.Now())
		h.a.g.setDateFormat([]string{"MMM do, yyyy", "yyyy-MM-dd"}[i%2])
		time.Sleep(time.Millisecond)
	}
	for h.a.scanning != nil {
		h.a.poll(time.Now())
		time.Sleep(time.Millisecond)
	}
}

// A page that could not be read when the graph opened loads empty. Text
// typed there must not replace the file once it can be read again: the
// file's version is backed up first, as for any change made on disk.
func TestAPageUnreadableAtLaunchIsBackedUpBeforeItIsWritten(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pages", "locked.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	const theirs = "- the only copy of these notes\n"
	if err := os.WriteFile(path, []byte(theirs), 0o000); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(path); err == nil {
		t.Skip("running as a user who can read mode-0 files")
	}
	a, err := newApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.closeAll() })
	tt := ui.NewTester(a.view, 1000, 700)
	p := a.g.find("locked")
	a.show(place{p: p})
	tt.Frame()
	a.cur = p
	a.do(core.Op{Op: "paste", Content: "- typed while it was unreadable"})
	tt.Advance(time.Second)
	a.flushNow()
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	a.do(core.Op{Op: "paste", Content: "- and more once it could be read"})
	tt.Advance(time.Second)
	a.flushNow()
	baks, _ := filepath.Glob(filepath.Join(dir, "grove", "bak", "pages", "locked", "*.md"))
	var kept bool
	for _, b := range baks {
		if data, _ := os.ReadFile(b); string(data) == theirs {
			kept = true
		}
	}
	data, _ := os.ReadFile(path)
	if string(data) != theirs && !kept {
		t.Fatalf("the file became %q and its notes were not backed up", data)
	}
}

// A write that fails (a full disk, a folder made read-only) is tried
// again once it can succeed, without another edit: the edits are not
// left only in memory.
func TestAFailedSaveIsRetriedWithoutAnotherEdit(t *testing.T) {
	h := openPage(t, "- first\n")
	h.tt.Frame()
	dir := filepath.Dir(h.a.shown.st.path)
	h.editAt("first", 5)
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	h.tt.Type(" edit")
	h.key(0, ui.KeyEscape)
	h.tt.Advance(time.Second)
	h.a.shown.st.flush()
	if h.a.writeError() == nil {
		t.Skip("the folder is still writable for this user")
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	h.tt.Advance(3 * time.Second)
	h.a.shown.st.flush()
	if data, _ := os.ReadFile(h.a.shown.st.path); string(data) != "- first edit\n" {
		t.Fatalf("the file holds %q after the folder became writable again", data)
	}
	if err := h.a.writeError(); err != nil {
		t.Fatalf("the error is still shown: %v", err)
	}
}

// What the view keeps per block (list keys, focus refs, bounds) lets go
// of blocks deleted by edits: writing and deleting all day stays bounded.
func TestWhatTheViewKeepsPerBlockForgetsDeletedBlocks(t *testing.T) {
	h := openPage(t, "- a\n- b\n")
	h.tt.Frame()
	h.editAt("a", 1)
	for i := 0; i < 3000; i++ {
		h.key(0, ui.KeyEnter)
		h.tt.Frame()
		h.key(0, ui.KeyBackspace)
		h.tt.Frame()
	}
	if n := max(len(h.a.ids), len(h.a.refs), len(h.a.note.boxes)); n > 2100 {
		t.Fatalf("after 3,000 blocks made and deleted the view keeps %d ids, %d refs, %d bounds",
			len(h.a.ids), len(h.a.refs), len(h.a.note.boxes))
	}
	h.tt.Type("!")
	h.key(0, ui.KeyEscape)
	h.wantFile("- a!\n- b\n")
}
