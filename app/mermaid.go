package main

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	mermaid "github.com/zkrebbekx/go-mermaid"
)

const (
	mermaidSourceLimit = 32 << 10
	mermaidSVGLimit    = 2 << 20
	mermaidCacheLimit  = 64
	mermaidMaxHeight   = 760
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

// mermaidHasBody: something follows the diagram's first line (comments
// aside). "flowchart LR" alone stays as its source, to edit, never an
// empty box.
func mermaidHasBody(source string) bool {
	n := 0
	for _, line := range strings.Split(source, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "%%") {
			continue // a comment, semicolons and all
		}
		for _, st := range strings.Split(line, ";") { // "graph TD; A --> B" on one line has a body too
			st = strings.TrimSpace(st)
			if strings.HasPrefix(st, "%%") {
				break // the rest of the line is a comment
			}
			if st != "" {
				n++
			}
		}
	}
	return n > 1
}

func (a *app) mermaidPreview(sg segment) *diagram {
	source := plainRuns(sg.runs)
	if source == "" || len(source) > mermaidSourceLimit || !mermaidHasBody(source) {
		return nil
	}
	key := mermaidKey{source: source, size: tsBody.size, dark: a.th.dark}
	if svg, cached := a.diagrams[key]; cached {
		return svg
	}
	if a.diagrams == nil {
		a.diagrams = make(map[mermaidKey]*diagram)
	} else if len(a.diagrams) >= mermaidCacheLimit {
		clear(a.diagrams)
	}
	svg := renderMermaid(key)
	a.diagrams[key] = svg
	return svg
}

func diagramSVG(key mermaidKey) []byte {
	// The layout engine measures with Helvetica metrics for sans-serif labels.
	render := func(gap float64) ([]byte, error) {
		return mermaid.Render(key.source,
			mermaid.WithCustomTheme(pick(key.dark, "grove-dark", "grove-light"), diagramPalette(key.dark)),
			mermaid.WithPadding(10), mermaid.WithSpacing(16, gap), mermaid.WithCurvedEdges(true),
			mermaid.WithFont("Helvetica, Arial, sans-serif", float64(key.size)),
			mermaid.WithTransparentBackground())
	}
	data, err := render(36)
	if err == nil && len(data) <= mermaidSVGLimit && horizontalFlow.MatchString(key.source) {
		// go-mermaid draws the label over the connector without reserving
		// space. Its SVG includes the actual measured width of each label.
		gap := float64(36)
		for _, m := range edgeLabel.FindAllSubmatch(data, -1) {
			width, _ := strconv.ParseFloat(string(m[1]), 64)
			gap = max(gap, width+32)
		}
		if gap > 36 {
			data, err = render(gap)
		}
	}
	if err != nil || len(data) > mermaidSVGLimit {
		return nil
	}
	if horizontalFlow.MatchString(key.source) {
		data = connectRoundNodes(data)
	}
	return data
}

func renderDiagram(key mermaidKey) *ui.SVG {
	data := diagramSVG(key)
	if len(data) == 0 {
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

var (
	roundNode = regexp.MustCompile(`<circle cx="([\d.]+)" cy="([\d.]+)" r="([\d.]+)"`)
	edgeStart = regexp.MustCompile(`<path d="M([\d.]+),([\d.]+) `)
)

// The renderer starts outgoing lines on a circle's bounding box. At a
// branch the outer lines float away from the rim. Extend just those paths
// under the circle, which is painted after the edges.
func connectRoundNodes(data []byte) []byte {
	circles := roundNode.FindAllSubmatch(data, 129)
	if len(circles) == 0 || len(circles) > 128 {
		return data
	}
	number := func(b []byte) float64 { n, _ := strconv.ParseFloat(string(b), 64); return n }
	type circle struct{ x, y, r float64 }
	nodes := make([]circle, 0, len(circles))
	for _, m := range circles {
		nodes = append(nodes, circle{number(m[1]), number(m[2]), number(m[3])})
	}
	return edgeStart.ReplaceAllFunc(data, func(start []byte) []byte {
		m := edgeStart.FindSubmatch(start)
		x, y := number(m[1]), number(m[2])
		for _, n := range nodes {
			if math.Abs(math.Abs(x-n.x)-n.r) < 0.02 && math.Abs(y-n.y) < n.r && math.Abs(y-n.y) > 0.1 {
				return []byte(`<path d="M` + strconv.FormatFloat(n.x, 'f', 2, 64) + "," + string(m[2]) + " L" + string(m[1]) + "," + string(m[2]) + " ")
			}
		}
		return start
	})
}

type diagram struct{ panels []diagramPanel }
type diagramPanel struct {
	title string
	svg   *ui.SVG
}

func diagramPalette(dark bool) mermaid.Palette {
	if dark {
		return mermaid.Palette{Background: "#222832", NodeFill: "#303E53", NodeStroke: "#849FC5", Text: "#F2F5FB", Edge: "#B9C8DB"}
	}
	return mermaid.Palette{Background: "#FFFFFF", NodeFill: "#EFF4FA", NodeStroke: "#7993B2", Text: "#192E47", Edge: "#526984"}
}

var (
	horizontalFlow = regexp.MustCompile(`(?m)^\s*(?:flowchart|graph)\s+(LR|RL)\b`)
	edgeLabel      = regexp.MustCompile(`<rect [^>]*width="([\d.]+)"[^>]*\/>\s*<text [^>]*dy="-2"`)
	groupHeader    = regexp.MustCompile(`^subgraph\s+([\w-]+)(?:\s*\[\s*"?([^"\]]+)"?\s*\])?$`)
	groupDirection = regexp.MustCompile(`^direction\s+(TB|TD|LR|RL|BT)\s*;?$`)
	groupLabel     = regexp.MustCompile(`\[[^\]]*\]|\([^)]*\)|\{[^}]*\}|:::[\w-]+|\|[^|]*\|`)
	groupID        = regexp.MustCompile(`[\pL\pN_]+(?:-[\pL\pN_]+)*`)
)

type flowGroup struct{ title, direction, body string }

// go-mermaid treats inner direction statements as nodes and puts disconnected
// components in a single tall column. Only split self-contained comparisons.
// Keep connected or nested graphs together so no edges are lost.
func comparisonGroups(source string) []flowGroup {
	header := false
	var groups []flowGroup
	var current *flowGroup
	owners := map[string]int{}
	for _, raw := range strings.Split(source, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "%%") || strings.HasPrefix(line, "accTitle:") || strings.HasPrefix(line, "accDescr:") {
			continue
		}
		if !header {
			if line != "flowchart LR" && line != "graph LR" {
				return nil
			}
			header = true
			continue
		}
		if current == nil {
			match := groupHeader.FindStringSubmatch(line)
			if match == nil || len(groups) >= 6 {
				return nil
			}
			groups = append(groups, flowGroup{title: pick(match[2] == "", match[1], match[2]), direction: "LR"})
			current = &groups[len(groups)-1]
			continue
		}
		if line == "end" {
			if current.body == "" {
				return nil
			}
			current = nil
			continue
		}
		if strings.HasPrefix(line, "subgraph ") {
			return nil
		}
		if m := groupDirection.FindStringSubmatch(line); m != nil {
			current.direction = m[1]
			continue
		}
		for _, id := range groupID.FindAllString(groupLabel.ReplaceAllString(line, " "), -1) {
			if prev := owners[id]; prev != 0 && prev != len(groups) {
				return nil
			}
			owners[id] = len(groups)
		}
		current.body += "\n" + line
	}
	if current != nil || len(groups) < 2 {
		return nil
	}
	return groups
}

func renderMermaid(key mermaidKey) *diagram {
	d := &diagram{}
	for _, g := range comparisonGroups(key.source) {
		sub := key
		sub.source = "flowchart " + g.direction + g.body
		svg := renderDiagram(sub)
		if svg == nil {
			return nil
		}
		// A wide fan-out can leave its labels illegible inside half a note.
		// Use a vertical list of branches if it substantially reduces the width.
		if w, _ := svg.Size(); w > 460 && (g.direction == "TB" || g.direction == "TD") {
			sub.source = "flowchart LR" + g.body
			if alt := renderDiagram(sub); alt != nil {
				if aw, ah := alt.Size(); aw < w*0.8 && ah < mermaidMaxHeight {
					svg = alt
				}
			}
		}
		d.panels = append(d.panels, diagramPanel{g.title, svg})
	}
	if len(d.panels) == 0 {
		// For linked groups the graph's overall direction takes precedence.
		if horizontalFlow.MatchString(key.source) && strings.Contains(key.source, "subgraph ") {
			lines := strings.Split(key.source, "\n")
			for i, line := range lines {
				if groupDirection.MatchString(strings.TrimSpace(line)) {
					lines[i] = ""
				}
			}
			key.source = strings.Join(lines, "\n")
		}
		svg := renderDiagram(key)
		if svg == nil {
			return nil
		}
		d.panels = []diagramPanel{{svg: svg}}
	}
	return d
}

func (a *app) diagramImage(c *ui.Context, d *diagram) ui.Element {
	th := a.th
	box := ui.Row(c).Wrap().Gap(12).MinWidth(0).AlignItems(ui.Stretch).Padding(6, 0)
	box.Children(func() {
		for i, p := range d.panels {
			panel := ui.Column(c.Key(i)).Basis(282).Grow(1).Shrink(1).MinWidth(0).Background(th.panelFill()).Radius(12).Padding(10)
			panel.Children(func() {
				if p.title != "" {
					tsUI.w(600).on(ui.Text(c, p.title)).TextColor(th.text).Padding(4, 6, 10, 6)
					ui.Box(c).Height(7)
				}
				w, h := p.svg.Size()
				scale := min(float32(1), mermaidMaxHeight/h)
				ui.Column(c).Grow(1).Justify(ui.Center).MinWidth(0).Children(func() {
					viewport := ui.ScrollHorizontal(c).MinWidth(0)
					available := viewport.Bounds().W
					if available == 0 {
						c.Invalidate()
					}
					// Keep labels legible and pan when the whole graph cannot fit.
					width := min(w*scale, max(w*scale*0.78, available))
					if available > 0 && width-available < 16 {
						width = min(width, available)
					} // avoid scrolling just for padding
					viewport.Children(func() {
						ui.Box(c).Width(max(width, available)).Height(width * h / w).Shrink(0).Center().Children(func() {
							ui.Image(c, p.svg).Width(width).Height(width * h / w).Fit(ui.Contain)
						})
					})
					if available > 0 && width > available+1 {
						tsCaption.on(ui.Text(c, "↔  Scroll horizontally")).TextColor(th.text2).AlignSelf(ui.Center).Padding(6, 0, 0, 0)
					}
				})
			})
		}
	})
	return box
}

// mermaidPageText replaces successful previews in the page's unbulleted
// text. The remaining text, including any failed fence, is shown as before.
func (a *app) mermaidPageText(c *ui.Context, text string) bool {
	if !strings.Contains(strings.ToLower(text), "mermaid") {
		return false
	}
	type preview struct {
		start, end int
		svg        *diagram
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
			a.diagramImage(c.Key(p.start), p.svg).Role(ui.RoleImage).Label("Mermaid diagram")
			end = p.end
		}
		drawText(end, len(runes))
	})
	return true
}
