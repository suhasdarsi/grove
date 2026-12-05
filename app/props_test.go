package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A block's properties show under it, 13px, without "::" or brackets;
// collapsed:: and id:: never show. Clicking a value edits it, beside its
// key, through core.
func TestBlockPropertiesShowUnderTheBlock(t *testing.T) {
	src := "- task\n  type:: [[Project]] work\n  id:: 6566b2a0-0000-4000-8000-000000000001\n  collapsed:: true\n\t- child\n- next\n"
	h := links(t, src, map[string]string{"pages/Project.md": "- projects\n"})
	for _, raw := range []string{"type::", "[[Project]]", "id", "collapsed", "true", "6566b2a0-0000-4000-8000-000000000001"} {
		if _, ok := h.tt.Find(raw); ok {
			t.Fatalf("%q shown; texts %q", raw, h.tt.Texts())
		}
	}
	key, ok := h.tt.Find("type")
	if !ok {
		t.Fatalf("no key; texts %q", h.tt.Texts())
	}
	task, _ := h.tt.Find("task")
	if key.Y <= task.Y || key.X != task.X {
		t.Fatalf("key at %v, not under the text at %v", key, task)
	}
	x, y := h.atRuns(propRuns("[[Project]] work", h.a.th, nil), "work", 13, 1.3)
	h.tt.ClickAt(x, y)
	h.tt.Frame()
	if !h.tt.Focused("property") || h.a.propText != "[[Project]] work" {
		t.Fatalf("not editing the value: %q", h.a.propText)
	}
	h.shown("type") // the key stays, as a label
	if h.tt.HasText("type:: [[Project]] work") {
		t.Fatal("the raw line is shown")
	}
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.tt.Type("[[Area]]")
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Frame()
	h.tt.Frame()
	h.wantFile("- task\n  type:: [[Area]]\n  id:: 6566b2a0-0000-4000-8000-000000000001\n  collapsed:: true\n\t- child\n- next\n")
	h.key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	h.wantFile(src)
}
