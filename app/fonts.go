package main

import (
	"embed"
	"log"

	"github.com/egoist/mygo/ui"
)

// DESIGN.md section 0, Type: the system's font (SF Pro on macOS) and its
// mono (SF Mono), as Quiet draws; Inter and JetBrains Mono, bundled (SIL
// Open Font License 1.1; the license texts are beside the fonts in
// fonts/), stand in where the system has none.
//
//go:embed fonts/*.ttf
var fontFiles embed.FS

const (
	fontText = "system-ui, Inter"
	fontMono = "monospace, JetBrains Mono"
)

func init() {
	for _, f := range []struct{ file, family string }{
		{"Inter-Regular.ttf", "Inter"},
		{"Inter-Medium.ttf", "Inter"},
		{"Inter-SemiBold.ttf", "Inter"},
		{"Inter-Italic.ttf", "Inter"},
		{"JetBrainsMono-Regular.ttf", "JetBrains Mono"},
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
