package main

import (
	"embed"
	"log"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
)

// DESIGN.md section 0, Type: Paper Mono for all of Grove's text, the
// interface and the notes alike, bundled (SIL Open Font License 1.1; the
// license text is beside the fonts in fonts/). The variable font is
// instanced at its eight named weights, 100 to 800: MyGo picks the
// registered face nearest the weight asked for, so a weight in between
// draws in the nearest of the eight.
//
//go:embed fonts/*.ttf
var fontFiles embed.FS

const (
	fontText = "Paper Mono"
	fontMono = "Paper Mono"
)

// paperMonoFiles are the bundled instances, one per weight.
var paperMonoFiles = []string{
	"PaperMono-100.ttf", "PaperMono-200.ttf", "PaperMono-300.ttf", "PaperMono-400.ttf",
	"PaperMono-500.ttf", "PaperMono-600.ttf", "PaperMono-700.ttf", "PaperMono-800.ttf",
}

func init() {
	for _, f := range paperMonoFiles {
		data, err := fontFiles.ReadFile("fonts/" + f)
		if err != nil {
			log.Fatal(err)
		}
		if err := ui.RegisterFont(data, "Paper Mono"); err != nil {
			log.Fatalf("font %s: %v", f, err)
		}
	}
}

// A fontWeight is one of Paper Mono's named weights, as Settings offers
// them for Grove's text.
type fontWeight struct {
	weight int
	name   string
}

var fontWeights = []fontWeight{
	{100, "Thin"}, {200, "ExtraLight"}, {300, "Light"}, {400, "Regular"},
	{500, "Medium"}, {600, "SemiBold"}, {700, "Bold"}, {800, "ExtraBold"},
}

// A fontOption is one of Paper Mono's optional OpenType features, off by
// default as the font ships them; Settings turns each on for all of
// Grove's text and shows it in sample.
type fontOption struct {
	tag, name, sample string
}

var fontOptions = []fontOption{
	{"ss01", "Coding ligatures", "== != <= => -> |>"},
	{"ss02", "Duospace", "A few nice words"},
	{"ss03", "Narrow spaces", "npm run dev"},
	{"ss04", "Small arrows", "← ↑ → ↓ ↗ ↘"},
	{"cv01", "Single-story a", "a blank canvas"},
	{"zero", "Slashed zero", "0 / O  $1,280.50"},
}

// The type settings every piece of text takes, set from the settings by
// useType: the weight shift is the chosen text weight's distance from 400, and typeFeatures the chosen options' tags, as
// FontFeatures and ui.Font take them. Package state, as the registered
// fonts are, because the text measured outside elements (advances,
// hitRuns) must be shaped as the elements draw it.
var (
	weightShift  int
	typeFeatures string
)

// useType makes the settings' weight and options the ones text takes.
func useType(s settings) {
	weightShift = 0
	if s.Weight != 0 {
		weightShift = s.Weight - 400
	}
	var on []string
	for _, o := range fontOptions {
		if slices.Contains(s.Features, o.tag) {
			on = append(on, o.tag)
		}
	}
	typeFeatures = strings.Join(on, ",")
}

// wt is a weight of the type scale as drawn at the chosen text weight:
// moved by the same step, within the font's 100 to 800, so that bold,
// links and headings stay as far above the text as they are at 400; as
// MyGo is to be asked for it (faceWeight).
func wt(w int) int {
	return faceWeight(min(max(w+weightShift, 100), 800))
}

// typed gives el Paper Mono at the chosen text weight, with the chosen
// options, for its text and its children's: the window's root and each
// overlay's, which does not take the root's.
func typed(el ui.Element) ui.Element {
	el = el.Font(fontText).FontWeight(wt(400))
	if typeFeatures != "" {
		el = el.FontFeatures(typeFeatures)
	}
	return el
}

// textFont is Paper Mono at size and weight (already moved by wt) with
// the chosen options, for text shaped outside an element.
func textFont(size float32, weight int) ui.Font {
	return ui.Font{Family: fontText, Size: size, Weight: weight, Features: typeFeatures}
}
