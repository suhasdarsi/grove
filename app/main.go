// Command Grove is the desktop outliner: Go and MyGo only.
package main

import (
	"crypto/sha256"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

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
			Content:   ui.View(a.view),
		})
		w.OnClosed(a.shutdown)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	a.shutdown()
}
