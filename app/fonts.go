package main

import (
	"embed"
	"log"

	"github.com/egoist/mygo/ui"
)

// DESIGN.md section 2, Type: Inter for interface and content, JetBrains
// Mono for code and priorities, both bundled (SIL Open Font License 1.1;
// the license texts are beside the fonts in fonts/).
//
//go:embed fonts/*.ttf
var fontFiles embed.FS

const (
	fontText = "Inter"
	fontMono = "JetBrains Mono"
)

func init() {
	for _, f := range []struct{ file, family string }{
		{"Inter-Regular.ttf", fontText},
		{"Inter-Medium.ttf", fontText},
		{"Inter-SemiBold.ttf", fontText},
		{"Inter-Italic.ttf", fontText},
		{"JetBrainsMono-Regular.ttf", fontMono},
	} {
		data, err := fontFiles.ReadFile("fonts/" + f.file)
		if err != nil {
			log.Fatal(err)
		}
		if err := ui.RegisterFont(data, f.family); err != nil {
			log.Fatalf("font %s: %v", f.file, err)
		}
	}
}
