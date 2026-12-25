package main

import (
	"embed"
	"log"

	"github.com/egoist/mygo/ui"
)

// DESIGN.md section 0, Type: the system sans for the notes, Paper Mono for
// code and for notes when Settings names it, bundled (SIL Open Font License 1.1; the license text is beside the fonts in
// fonts/). The variable font is instanced at the four weights Grove draws,
// 400 to 700: MyGo picks the registered face nearest the weight asked for.
//
//go:embed fonts/*.ttf
var fontFiles embed.FS

const (
	fontSans = "system-ui" // the interface's family: the system sans (DESIGN.md 0.11)
	fontText = fontSans    // the notes' family, unless Settings names another
	fontMono = "Paper Mono"
)

// paperMonoFiles are the bundled instances, one per weight.
var paperMonoFiles = []string{"PaperMono-400.ttf", "PaperMono-500.ttf", "PaperMono-600.ttf", "PaperMono-700.ttf"}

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

// The families text takes: the interface's and code's are fixed, the
// notes' is the system sans unless Settings names another (useType). A family
// list falls back along itself, then to the system's face. Package
// state, as the registered fonts are, because the text measured outside
// elements (advances, hitRuns) must be shaped as the elements draw it.
const (
	uiFace   = fontSans
	codeFace = fontMono
)

var textFace = fontText

// faceName is the family of f.
func faceName(f face) string {
	switch f {
	case faceText:
		return textFace
	case faceCode:
		return codeFace
	case faceSans:
		return fontSans
	}
	return uiFace
}

// A familyChoice is a family Settings offers for the notes: bundled Paper
// Mono, or one macOS has (the first is the default); nothing is downloaded or bundled for them.
type familyChoice struct{ family, name string }

var textFamilies = []familyChoice{
	{"", "Default"}, {fontMono, "Paper Mono"}, {fontSans, "System (SF Pro)"},
	{"New York", "New York"}, {"Charter", "Charter"}, {"Georgia", "Georgia"}, {"Iowan Old Style", "Iowan Old Style"},
}

// useType makes the settings' text size and note font the ones text takes
// this frame.
func useType(s settings) {
	applyType(classicType, s)
	textFace = pick(s.TextFont != "", s.TextFont, fontText)
	linkBrackets = s.ShowBrackets
}

// typed gives el the interface's family at the regular weight, for its
// text and its children's: the window's root and each overlay's, which
// does not take the root's.
func typed(el ui.Element) ui.Element { return el.Font(uiFace).FontWeight(400) }

// textFont is the notes' family at size and weight (already moved by wt),
// for text shaped outside an element; fontIn is any family's.
func textFont(size float32, weight int) ui.Font { return fontIn(textFace, size, weight) }

func fontIn(family string, size float32, weight int) ui.Font {
	return ui.Font{Family: family, Size: size, Weight: weight}
}
