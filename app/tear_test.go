//go:build tear

package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"grove/core"
)

// A single headless process serves many independent trials. Only the
// provider is simulated, by making changes in a disposable folder.
func TestTearShared(t *testing.T) {
	in := bufio.NewScanner(os.Stdin)
	out := json.NewEncoder(os.Stdout)
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	var a *app
	var path, other, stub, cfg, cfgStub string
	var tick int64
	var previous *pageState
	for in.Scan() {
		op := in.Text()
		switch op {
		case "reset":
			if a != nil {
				must(a.closeAll())
				must(os.RemoveAll(a.dir))
			}
			h := open(t, "pages/p.md", map[string]string{"pages/p.md": "- red\n", "pages/q.md": "- second\n"})
			a = h.a
			a.prefs.Shared = true
			path = filepath.Join(a.dir, "pages", "p.md")
			other = filepath.Join(a.dir, "pages", "q.md")
			stub = filepath.Join(a.dir, "pages", ".q.md.icloud")
			a.toggleFavorite("q")
			cfg = configPath(a.dir)
			cfgStub = filepath.Join(filepath.Dir(cfg), ".config.json.icloud")
			tick = 1700000000
		case "evictSettings":
			must(os.Rename(cfg, cfgStub))
		case "favorite":
			a.toggleFavorite("p")
		case "evict":
			must(os.Rename(other, stub))
		case "download":
			must(os.Rename(stub, other))
		case "replace", "preserveTime":
			info, err := os.Stat(path)
			must(err)
			mod := info.ModTime()
			if op == "replace" {
				tick++
				mod = time.Unix(tick, 0)
			}
			data, err := os.ReadFile(path)
			must(err)
			next := "- red\n"
			if string(data) == next {
				next = "- sky\n"
			}
			must(core.WriteFileAtomic(path, []byte(next)))
			must(os.Chtimes(path, mod, mod))
		default:
			t.Fatal(op)
		}
		a.poll(time.Unix(tick, 0))
		// Exercise tag creation, source replacement, eviction and undo
		// interleaved with Tear's real filesystem actions.
		switch op {
		case "reset":
			previous = nil
		case "replace", "preserveTime":
			p := a.g.find("p")
			capture := core.Serialize(p.doc)
			object := observation{Kind: "Topics", Name: "Color", Quote: p.doc.Blocks[0].Content}
			a.applyExtraction(p, extraction{Hash: sourceHash(capture), Facts: []observation{object}})
			previous = p
		case "favorite":
			if len(a.knowledge.History) > 0 {
				a.undoOrganization()
			}
		}
		if problem := a.knowledge.problem; problem != "" {
			t.Fatal(problem)
		}
		n := len(a.tagged("Topic"))
		if len(a.knowledge.Sources) == 0 {
			if n != 0 {
				t.Fatal("undo left an orphaned object")
			}
		} else if n != 1 || previous == nil || len(a.knowledge.lookup().objects["Topics/color"]) != 1 {
			t.Fatalf("expected one indexed topic after %s, got %d", op, n)
		}
		disk, err := os.ReadFile(path)
		must(err)
		exists := func(name string) bool {
			_, err := os.Stat(name)
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			return err == nil
		}
		must(out.Encode(map[string]any{
			"disk": string(disk), "shown": string(core.Serialize(a.shown.doc)),
			"offline": exists(stub), "second": a.g.find("q").exists,
			"settingsOffline": exists(cfgStub), "settingsPresent": exists(cfg),
			"favorite": a.isFavorite("q"),
		}))
	}
	must(in.Err())
}
