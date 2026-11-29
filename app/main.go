// Command Grove is the desktop outliner: Go and MyGo only.
package main

import (
	"crypto/sha256"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// launched is when the process started, for GROVE_TIMING.
var launched = time.Now()

func main() {
	dir, err := graphDir()
	if err != nil {
		log.Fatal(err)
	}
	if err := ensureGraph(dir); err != nil {
		log.Fatalf("graph folder %s: %v", dir, err)
	}
	a, err := newApp(dir)
	if err != nil {
		log.Fatal(err)
	}
	a.scanAsync = true
	if cfg, err := os.UserConfigDir(); err == nil { // recent pages, per graph
		sum := sha256.Sum256([]byte(dir))
		a.recentFile = filepath.Join(cfg, "Grove", fmt.Sprintf("recent-%x.txt", sum[:8]))
		a.loadRecent()
	}
	mygo.App.WhenReady(func() {
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:     "Grove",
			Width:     1100,
			Height:    760,
			MinWidth:  640,
			MinHeight: 400,
			StateKey:  "main",
			Content:   ui.View(timed(a.view)),
		})
		w.OnClosed(a.shutdown)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	a.shutdown()
}

// timed reports, with GROVE_TIMING set, how long after launch the first
// frame was built and painted.
func timed(view func(*ui.Context)) func(*ui.Context) {
	if os.Getenv("GROVE_TIMING") == "" {
		return view
	}
	built, painted := false, false
	return func(c *ui.Context) {
		view(c)
		if !built {
			built = true
			fmt.Fprintf(os.Stderr, "grove: first frame built %.0f ms after launch\n", float64(time.Since(launched).Microseconds())/1000)
		}
		ui.Box(c.Key("timing")).Absolute().Size(1, 1).Draw(func(*ui.Painter, ui.Rect) {
			if !painted {
				painted = true
				fmt.Fprintf(os.Stderr, "grove: first frame painted %.0f ms after launch\n", float64(time.Since(launched).Microseconds())/1000)
			}
		})
	}
}
