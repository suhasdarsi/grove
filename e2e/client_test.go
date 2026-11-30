//go:build e2e

package e2e

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// node is one element of the window, as the automation protocol gives it.
type node struct {
	ID     string   `json:"id"`
	Role   string   `json:"role"`
	Key    any      `json:"key"`
	Label  string   `json:"label"`
	Value  string   `json:"value"`
	States []string `json:"states"`
	Bounds struct {
		X, Y          float64
		Width, Height float64
	} `json:"bounds"`
	Selection []int `json:"selection"`
}

func (n node) center() (float64, float64) {
	return n.Bounds.X + n.Bounds.Width/2, n.Bounds.Y + n.Bounds.Height/2
}

// win is a connection to one running app.
type win struct {
	t     *testing.T
	conn  net.Conn
	r     *bufio.Reader
	id    int
	graph string
}

func dial(t *testing.T, sock string, graph string) *win {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		conn, err := net.Dial("unix", sock)
		if err == nil {
			return &win{t: t, conn: conn, r: bufio.NewReader(conn), graph: graph}
		}
		if time.Now().After(deadline) {
			t.Fatalf("no automation socket at %s: %v", sock, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (w *win) call(method string, params map[string]any) (json.RawMessage, error) {
	w.id++
	req := map[string]any{"id": w.id, "method": method}
	if params != nil {
		req["params"] = params
	}
	b, _ := json.Marshal(req)
	w.conn.SetDeadline(time.Now().Add(30 * time.Second))
	if _, err := w.conn.Write(append(b, '\n')); err != nil {
		return nil, err
	}
	line, err := w.r.ReadBytes('\n')
	if err != nil {
		return nil, err
	}
	var resp struct {
		Result json.RawMessage
		Error  *struct{ Code, Message string }
	}
	if err := json.Unmarshal(line, &resp); err != nil {
		return nil, err
	}
	if resp.Error != nil {
		return nil, fmt.Errorf("%s: %s: %s", method, resp.Error.Code, resp.Error.Message)
	}
	return resp.Result, nil
}

func (w *win) must(method string, params map[string]any) json.RawMessage {
	w.t.Helper()
	r, err := w.call(method, params)
	if err != nil {
		w.t.Fatal(err)
	}
	return r
}

func (w *win) idle() { w.t.Helper(); w.must("idle", map[string]any{"timeout": 5000}) }

func (w *win) tree() (nodes []node, focus string) {
	w.t.Helper()
	var res struct {
		Focus string
		Nodes []node
	}
	if err := json.Unmarshal(w.must("tree", nil), &res); err != nil {
		w.t.Fatal(err)
	}
	return res.Nodes, res.Focus
}

func (w *win) labels() []string {
	nodes, _ := w.tree()
	var out []string
	for _, n := range nodes {
		if n.Label != "" && (len(out) == 0 || out[len(out)-1] != n.Label) {
			out = append(out, n.Label)
		}
	}
	return out
}

// find waits for the first element with the label (in the note, right of
// the sidebar, when note is set), other than a list's row.
func (w *win) find(label string, note bool) node {
	w.t.Helper()
	n, ok := w.wait(func(nodes []node) (node, bool) {
		for _, n := range nodes {
			if n.Label == label && n.Role != "listItem" && (!note || n.Bounds.X >= 240) {
				return n, true
			}
		}
		return node{}, false
	})
	if !ok {
		w.t.Fatalf("no %q; labels %q", label, w.labels())
	}
	return n
}

// title waits for the page title with the label: the header row's crumb
// has the same label, one line of UI text high.
func (w *win) title(label string) node {
	w.t.Helper()
	n, ok := w.wait(func(nodes []node) (node, bool) {
		for _, n := range nodes {
			if n.Label == label && n.Bounds.Height >= 30 { // the title is 32 tall, a crumb 18
				return n, true
			}
		}
		return node{}, false
	})
	if !ok {
		w.t.Fatalf("no title %q; labels %q", label, w.labels())
	}
	return n
}

func (w *win) gone(label string) {
	w.t.Helper()
	if _, ok := w.wait(func(nodes []node) (node, bool) {
		for _, n := range nodes {
			if n.Label == label {
				return node{}, false
			}
		}
		return node{}, true
	}); !ok {
		w.t.Fatalf("%q still shown", label)
	}
}

func (w *win) wait(f func([]node) (node, bool)) (node, bool) {
	w.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		w.idle()
		nodes, _ := w.tree()
		if n, ok := f(nodes); ok {
			return n, true
		}
		if time.Now().After(deadline) {
			return node{}, false
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// edited is the input of the block being edited. It is the focused text
// field while the window has the keyboard. While it does not (macOS has
// not made it key yet, as on a first launch while the owner works in
// another app, or another window took the keyboard), MyGo reports no
// focus at all (ui/access.go: the tree's Focus only when windowFocus()),
// though the app is editing and takes keys: then it is the text field
// labelled "block", which the app builds only for the edited block.
func (w *win) edited() (node, bool) {
	w.t.Helper()
	nodes, focus := w.tree()
	for _, n := range nodes {
		if n.Role != "textField" {
			continue
		}
		if focus != "" && n.ID == focus || focus == "" && n.Label == "block" {
			return n, true
		}
	}
	return node{}, false
}

// editing is the edited block's text, or "" with ok false.
func (w *win) editing() (string, bool) {
	w.t.Helper()
	n, ok := w.edited()
	return n.Value, ok
}

func (w *win) wantEditing(want string) {
	w.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		w.idle()
		got, ok := w.editing()
		if ok && got == want {
			return
		}
		if time.Now().After(deadline) {
			w.t.Fatalf("editing %q (%v), want %q; windows %s", got, ok, want, w.must("windows", nil))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (w *win) input(events ...map[string]any) {
	w.t.Helper()
	w.must("input", map[string]any{"events": events})
	w.idle()
}

func (w *win) clickAt(x, y float64, mods ...string) {
	w.t.Helper()
	ev := map[string]any{"type": "click", "x": x, "y": y}
	if len(mods) > 0 {
		ev["mods"] = mods
	}
	w.input(ev)
}

func (w *win) click(n node, mods ...string) { x, y := n.center(); w.clickAt(x, y, mods...) }

// clickEnd clicks just inside the end of a one-line text: it edits with
// the caret at the end and misses a link at its start.
func (w *win) clickEnd(n node) {
	w.clickAt(n.Bounds.X+n.Bounds.Width-2, n.Bounds.Y+n.Bounds.Height/2)
}

func (w *win) key(k string) { w.t.Helper(); w.input(map[string]any{"type": "key", "key": k}) }

func (w *win) typ(s string) { w.t.Helper(); w.input(map[string]any{"type": "text", "text": s}) }

// file waits until the graph's file reads want.
func (w *win) file(rel, want string) {
	w.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var got string
	for {
		b, err := os.ReadFile(filepath.Join(w.graph, filepath.FromSlash(rel)))
		got = string(b)
		if err == nil && got == want {
			return
		}
		if time.Now().After(deadline) {
			w.t.Fatalf("%s:\ngot  %q (%v)\nwant %q", rel, got, err, want)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (w *win) fileHas(rel, part string) string {
	w.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		b, err := os.ReadFile(filepath.Join(w.graph, filepath.FromSlash(rel)))
		if err == nil && strings.Contains(string(b), part) {
			return string(b)
		}
		if time.Now().After(deadline) {
			w.t.Fatalf("%s has no %q: %q (%v)", rel, part, b, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (w *win) findWithin(label string, d time.Duration) node {
	w.t.Helper()
	var found node
	w.waitFor(func() bool {
		nodes, _ := w.tree()
		for _, n := range nodes {
			if n.Label == label {
				found = n
				return true
			}
		}
		return false
	}, d, "no "+label)
	return found
}

func (w *win) waitFor(f func() bool, d time.Duration, msg string) {
	w.t.Helper()
	deadline := time.Now().Add(d)
	for !f() {
		if time.Now().After(deadline) {
			w.t.Fatal(msg)
		}
		time.Sleep(50 * time.Millisecond)
		w.idle()
	}
}
