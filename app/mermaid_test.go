package main

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

const mermaidFixture = "- ```mermaid\n  flowchart LR\n  A[Write a note] --> B[Read the diagram]\n  B --> C[Edit the Mermaid source]\n  ```\n- After the diagram\n"

func TestMermaidOutlinePreviewEditsRaw(t *testing.T) {
	h := openPage(t, mermaidFixture)
	h.tt.Frame()
	h.shown("After the diagram")
	h.notShown("flowchart LR\nA[Write a note] --> B[Read the diagram]\nB --> C[Edit the Mermaid source]")
	findPreview := func() ui.Rect {
		t.Helper()
		preview, ok := h.tt.AccessByRole(ui.RoleButton, "Edit Mermaid diagram")
		if !ok || preview.Bounds.W <= 0 || preview.Bounds.H <= 0 {
			t.Fatalf("no visible Mermaid preview, texts %q", h.tt.Texts())
		}
		return preview.Bounds
	}
	box := findPreview()
	bg := h.tt.Image().RGBAAt(int(box.X+1), int(box.Y+1))
	img := h.tt.Image()
	ink := 0
	for y := int(box.Y + 1); y < int(box.Y+box.H); y++ {
		for x := int(box.X + 1); x < int(box.X+box.W); x++ {
			if img.RGBAAt(x, y) != bg {
				ink++
			}
		}
	}
	if ink < 100 {
		t.Fatalf("diagram rendered only %d pixels distinct from the background", ink)
	}
	renderSupertag(t, h, "GROVE_MERMAID_PREVIEW")
	box = findPreview()
	h.tt.ClickAt(box.X+box.W/2, box.Y+box.H/2)
	block := h.a.shown.doc.Blocks[0]
	if got := h.input(); got != block.Content || !strings.HasPrefix(got, "```mermaid\n") {
		t.Fatalf("editing shows %q, want original Mermaid source", got)
	}
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	h.wantFile(mermaidFixture)
	h.tt.SetSize(660, 700)
	h.tt.Advance(time.Second)
	row := h.a.boxes[block]
	narrow := findPreview()
	if narrow.W >= box.W || narrow.X+narrow.W > row.X+row.W-h.a.gut+1 {
		t.Fatalf("narrow preview did not fit inside its row: preview %v, row %v", narrow, row)
	}
	h.tt.ClickAt(row.X+h.a.gut+bulletW/2, row.Y+tsBody.line/2)
	h.tt.Advance(time.Second)
	if h.a.zoom != block {
		t.Fatal("clicking the bullet did not zoom to the diagram")
	}
	findPreview()
	h.shown("Mermaid diagram")
}

func TestMermaidPageTextAndFallback(t *testing.T) {
	const content = "Résumé before\n\n~~~Mermaid\nxychart-beta\n  x-axis [Jan, Feb, Mar]\n  y-axis 0 --> 10\n  bar [3, 5, 7]\n~~~\n\nAfter the chart\n\n- ```mermaid\n  invalid diagram\n  ```\n"
	h := openPage(t, content)
	h.tt.SetDark(true)
	h.tt.Frame()
	if _, ok := h.tt.AccessByRole(ui.RoleImage, "Mermaid diagram"); !ok {
		t.Fatalf("no Mermaid chart in page text, texts %q", h.tt.Texts())
	}
	if _, ok := h.tt.AccessByRole(ui.RoleButton, "Edit Mermaid diagram"); ok {
		t.Fatal("invalid Mermaid produced a preview")
	}
	h.shown("Résumé before", "After the chart", "invalid diagram")
	h.click("invalid diagram")
	if got := h.input(); got != "```mermaid\ninvalid diagram\n```" {
		t.Fatalf("fallback editor shows %q", got)
	}
}

func TestMermaidComparisonReflowsAndEditsOriginal(t *testing.T) {
	const src = "flowchart LR\n  accTitle: Compare\n  subgraph first[\"Before\"]\n    direction TB\n    A[Start] --- B[End]\n  end\n  subgraph second[\"After\"]\n    direction TB\n    H((Hub)):::hub --- c[Start] & d[End]\n  end"
	groups := comparisonGroups(src)
	if len(groups) != 2 || groups[0].direction != "TB" || strings.Contains(groups[1].body, "direction") {
		t.Fatal(groups)
	}
	for _, connected := range []string{src + "\n B --> H", strings.Replace(src, "--- c[Start]", "--- B", 1)} {
		if comparisonGroups(connected) != nil {
			t.Fatal("split connected graph")
		}
	}
	md := "- " + strings.ReplaceAll("```mermaid\n"+src+"\n```", "\n", "\n  ") + "\n"
	h := openPage(t, md)
	for _, w := range []int{1280, 390} {
		h.tt.SetSize(w, 850)
		h.tt.Frame()
		h.tt.Advance(time.Second)
		before, ok := h.tt.Find("Before")
		after, found := h.tt.Find("After")
		if !ok || !found || (w > 600 && (before.Y != after.Y || before.X >= after.X)) || (w < 600 && (after.Y <= before.Y || after.X != before.X)) {
			t.Fatalf("width %d: %v %v", w, before, after)
		}
	}
	h.click("After")
	if !strings.Contains(h.input(), src) {
		t.Fatal(h.input())
	}
	h.key(0, ui.KeyEscape)
	h.wantFile(md)
}

func TestMermaidWideFlowScrolls(t *testing.T) {
	h := openPage(t, mermaidFixture)
	h.tt.SetSize(390, 740)
	h.tt.Frame()
	h.tt.Advance(time.Second)
	h.shown("↔  Scroll horizontally")
	r, _ := h.tt.Find("Edit Mermaid diagram")
	before := h.tt.Image()
	h.tt.Scroll(r.X+60, r.Y+40, 130, 0)
	h.tt.Advance(time.Second)
	after := h.tt.Image()
	diff := 0
	for y := int(r.Y + 15); y < int(r.Y+r.H-28); y++ {
		for x := int(r.X + 16); x < int(r.X+r.W-16); x++ {
			if before.RGBAAt(x, y) != after.RGBAAt(x, y) {
				diff++
			}
		}
	}
	if diff < 100 {
		t.Fatalf("scroll changed only %d pixels", diff)
	}
}
