package main

import (
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
	mermaid "github.com/zkrebbekx/go-mermaid"
)

const (
	mermaidSourceLimit = 32 << 10
	mermaidSVGLimit    = 2 << 20
	mermaidCacheLimit  = 64
	mermaidMaxHeight   = 480
)

type mermaidKey struct {
	source string
	size   float32
	dark   bool
}

func mermaidFence(line string) bool {
	line = strings.TrimLeft(line, " \t")
	if line == "" || line[0] != '`' && line[0] != '~' {
		return false
	}
	infoString := strings.TrimLeft(line, line[:1])
	if len(line)-len(infoString) < 3 {
		return false
	}
	info := strings.Fields(infoString)
	return len(info) > 0 && strings.EqualFold(info[0], "mermaid")
}

func (a *app) mermaidPreview(sg segment) *ui.SVG {
	source := plainRuns(sg.runs)
	if source == "" || len(source) > mermaidSourceLimit {
		return nil
	}
	key := mermaidKey{source: source, size: tsBody.size, dark: a.th.dark}
	if svg, cached := a.diagrams[key]; cached {
		return svg
	}
	if a.diagrams == nil {
		a.diagrams = make(map[mermaidKey]*ui.SVG)
	} else if len(a.diagrams) >= mermaidCacheLimit {
		clear(a.diagrams)
	}
	svg := renderMermaid(key)
	a.diagrams[key] = svg
	return svg
}

func renderMermaid(key mermaidKey) *ui.SVG {
	// The layout engine measures with Helvetica metrics for sans-serif labels.
	data, err := mermaid.Render(key.source,
		mermaid.WithTheme(pick(key.dark, mermaid.Dark, mermaid.Default)),
		mermaid.WithFont("Helvetica, Arial, sans-serif", float64(key.size)),
		mermaid.WithTransparentBackground())
	if err != nil || len(data) > mermaidSVGLimit {
		return nil
	}
	svg, err := ui.ParseSVG(data)
	if err != nil || len(svg.Unsupported()) > 0 {
		return nil
	}
	w, h := svg.Size()
	if ratio := float64(w / h); w <= 0 || h <= 0 || ratio <= 0 || math.IsNaN(ratio) || math.IsInf(ratio, 0) {
		return nil
	}
	return svg
}

func diagramImage(c *ui.Context, svg *ui.SVG) ui.Element {
	w, h := svg.Size()
	return ui.Image(c, svg).WidthPercent(100).MaxWidth(w * (min(h, mermaidMaxHeight) / h)).MinWidth(0).
		AspectRatio(w / h).AlignSelf(ui.Start).Fit(ui.Contain)
}

// mermaidPageText replaces successful previews in the page's unbulleted
// text. The remaining text, including any failed fence, is shown as before.
func (a *app) mermaidPageText(c *ui.Context, text string) bool {
	if !strings.Contains(strings.ToLower(text), "mermaid") {
		return false
	}
	type preview struct {
		start, end int
		svg        *ui.SVG
	}
	var previews []preview
	for _, sg := range codeSegments(restRuns(text, a.th, nil)) {
		if sg.mermaid {
			if svg := a.mermaidPreview(sg); svg != nil {
				previews = append(previews, preview{sg.fenceStart, sg.fenceEnd, svg})
			}
		}
	}
	if len(previews) == 0 {
		return false
	}
	runes := []rune(text)
	ui.Column(c.Key("page text")).MinWidth(0).Gap(4).Padding(4, 0, 0, 0).Children(func() {
		drawText := func(start, end int) {
			if part := strings.Trim(string(runes[start:end]), "\n"); strings.TrimSpace(part) != "" {
				tsUI.on(ui.Text(c, part)).TextColor(a.th.text2)
			}
		}
		end := 0
		for _, p := range previews {
			drawText(end, p.start)
			diagramImage(c.Key(p.start), p.svg).Role(ui.RoleImage).Label("Mermaid diagram")
			end = p.end
		}
		drawText(end, len(runes))
	})
	return true
}
