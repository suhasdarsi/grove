// Package reicon is a curated set of the Reicon icon set's outline
// weight, for tags' icons: the icons icons.txt names, in its groups and
// order, compressed in chunks of 64 (outline.bin, made by gen.py from
// upstream's dataset), each decoded only when one of its icons is asked
// for. The names and groups are read once, on first use. Reicon is
// © 2025 REICON, MIT (LICENSE); see README.md.
package reicon

import (
	"bytes"
	"compress/zlib"
	_ "embed"
	"io"
	"sort"
	"strconv"
	"strings"
	"sync"
)

//go:embed outline.idx
var index string

//go:embed outline.bin
var blob []byte

// Icon is one icon: its name (as a tag stores it), its group (as the
// picker labels it), and where its SVG is.
type Icon struct {
	Name, Group string
	chunk       int
	start, end  int
}

type chunk struct{ off, n int }

var (
	once   sync.Once
	all    []Icon
	byName map[string]int
	chunks []chunk

	mu      sync.Mutex
	decoded = map[int][]byte{} // chunk -> its SVGs, the last few decoded
	order   []int
)

// keepChunks is how many decoded chunks stay in memory (each about
// 30 KB): enough for a picker's screenful and the tags in view.
const keepChunks = 6

func load() {
	once.Do(func() {
		byName = map[string]int{}
		for _, line := range strings.Split(strings.TrimSpace(index), "\n") {
			f := strings.Fields(line)
			if f[0] == "chunk" && len(f) == 3 {
				off, _ := strconv.Atoi(f[1])
				n, _ := strconv.Atoi(f[2])
				chunks = append(chunks, chunk{off, n})
				continue
			}
			if len(f) != 5 {
				continue
			}
			c, _ := strconv.Atoi(f[2])
			s, _ := strconv.Atoi(f[3])
			e, _ := strconv.Atoi(f[4])
			byName[f[0]] = len(all)
			all = append(all, Icon{Name: f[0], Group: strings.ReplaceAll(f[1], "_", " "), chunk: c, start: s, end: e})
		}
	})
}

// All is every icon, in the picker's order (by group).
func All() []Icon {
	load()
	return all
}

// Has is whether name is an icon.
func Has(name string) bool {
	load()
	_, ok := byName[name]
	return ok
}

// SVG is the named icon's SVG, or nil when there is none.
func SVG(name string) []byte {
	load()
	i, ok := byName[name]
	if !ok {
		return nil
	}
	ic := all[i]
	data := chunkData(ic.chunk)
	if data == nil || ic.end > len(data) {
		return nil
	}
	return data[ic.start:ic.end:ic.end]
}

func chunkData(k int) []byte {
	mu.Lock()
	defer mu.Unlock()
	if d, ok := decoded[k]; ok {
		return d
	}
	if k < 0 || k >= len(chunks) {
		return nil
	}
	c := chunks[k]
	r, err := zlib.NewReader(bytes.NewReader(blob[c.off : c.off+c.n]))
	if err != nil {
		return nil
	}
	d, err := io.ReadAll(r)
	if err != nil {
		return nil
	}
	if len(order) >= keepChunks {
		delete(decoded, order[0])
		order = order[1:]
	}
	decoded[k] = d
	order = append(order, k)
	return d
}

// Search is the icons whose name or group holds every word of query
// (case ignored): those whose name starts with the first word first,
// then the rest, each in the set's order. An empty query is All.
func Search(query string) []Icon {
	load()
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return all
	}
	var first, rest []Icon
	for _, ic := range all {
		ok := true
		for _, w := range words {
			if !strings.Contains(ic.Name, w) && !strings.Contains(strings.ToLower(ic.Group), w) {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		if strings.HasPrefix(ic.Name, words[0]) {
			first = append(first, ic)
		} else {
			rest = append(rest, ic)
		}
	}
	return append(first, rest...)
}

// Names is every icon's name, sorted.
func Names() []string {
	load()
	out := make([]string, len(all))
	for i, ic := range all {
		out[i] = ic.Name
	}
	sort.Strings(out)
	return out
}
