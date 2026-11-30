package main

import (
	"embed"
	"log"

	"github.com/egoist/mygo/ui"
)

// DESIGN.md section 0, Type: Paper Mono for all of Grove's text, the
// interface and the notes alike, bundled (SIL Open Font License 1.1; the
// license text is beside the fonts in fonts/). The variable font is
// instanced at the four weights Grove draws (400, 500, 600 and 700).
//
//go:embed fonts/*.ttf
var fontFiles embed.FS

const (
	fontText = "Paper Mono"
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
