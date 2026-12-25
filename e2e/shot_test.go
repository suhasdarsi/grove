//go:build e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestRealWindowShot captures the built app's own window, showing today's
// journal, in the light and the dark theme (GROVE_THEME) at 2560 and 1440
// points wide (GROVE_WINDOW), into $GROVE_SHOTS/real-window-<theme>-<width>.png.
// Each capture is checked for its size and its theme's note color before it
// is written. Without GROVE_SHOTS it is skipped.
func TestRealWindowShot(t *testing.T) {
	dir := os.Getenv("GROVE_SHOTS")
	if dir == "" {
		t.Skip("GROVE_SHOTS not set")
	}
	day := time.Now().Format("2006_01_02")
	note := map[string][3]uint8{"light": {0xF9, 0xF6, 0xF0}, "dark": {0x1F, 0x1E, 0x1C}} // theme.go's surface
	for _, theme := range []string{"light", "dark"} {
		for _, size := range [][2]int{{2560, 1300}, {1440, 900}} {
			name := fmt.Sprintf("real-window-%s-%d.png", theme, size[0])
			t.Run(name, func(t *testing.T) {
				g := graph(t, map[string]string{
					"journals/" + day + ".md":  "- Read the [[Outliner Design]] notes #review\n- TODO Rebuild Grove.app\n\t- DONE Center the column at 820\n- Shot the wide window.\n",
					"pages/Outliner Design.md": "- Blocks nest under blocks.\n",
					"pages/Release Plan.md":    "- M4.1 owner review\n",
				})
				w := open(t, g, "Rebuild Grove.app",
					fmt.Sprintf("GROVE_WINDOW=%dx%d", size[0], size[1]), "GROVE_THEME="+theme)
				w.idle()
				var res struct {
					PNG           []byte
					Width, Height int
				}
				if err := json.Unmarshal(w.must("capture", nil), &res); err != nil {
					t.Fatal(err)
				}
				t.Logf("captured %dx%d pixels", res.Width, res.Height)
				img, err := png.Decode(bytes.NewReader(res.PNG))
				if err != nil {
					t.Fatal(err)
				}
				b := img.Bounds()
				if scale := float64(b.Dx()) / float64(size[0]); scale < 0.99 || scale > 2.01 || (scale > 1.01 && scale < 1.99) {
					t.Fatalf("%d pixels wide for a %d point window", b.Dx(), size[0])
				}
				// Bottom right of the note, below the outline.
				r, gg, bb, _ := img.At(b.Max.X-40, b.Max.Y-40).RGBA()
				got := [3]uint8{uint8(r >> 8), uint8(gg >> 8), uint8(bb >> 8)}
				if want := note[theme]; got != want {
					t.Fatalf("%s window's note is %x, want %x", theme, got, want)
				}
				if err := os.WriteFile(filepath.Join(dir, name), res.PNG, 0o644); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}
