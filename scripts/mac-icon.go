//go:build ignore

// Run from the repository root with go run scripts/mac-icon.go.
// Render the sidebar's leaf on the macOS icon grid without opening a window.
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/egoist/mygo/ui"
	"grove/reicon"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}
func save(path string, img image.Image) {
	f, err := os.Create(path)
	must(err)
	must(png.Encode(f, img))
	must(f.Close())
}
func main() {
	root, err := os.MkdirTemp("", "grove-icons-")
	must(err)
	defer os.RemoveAll(root)
	dir := filepath.Join(root, "Grove.iconset")
	must(os.Mkdir(dir, 0700))
	leaf := ui.MustParseSVG(reicon.SVG("leaf"))
	t := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Center().Background(ui.Hex("#FFFFFF")).Children(func() {
			ui.Icon(c, leaf).Size(660, 660).TextColor(ui.Hex("#28684F"))
		})
	}, 1024, 1024)
	t.Frame()
	im := t.Image()
	for _, points := range []int{16, 32, 128, 256, 512} {
		for scale := 1; scale <= 2; scale++ {
			n := points * scale
			dst := image.NewNRGBA(image.Rect(0, 0, n, n))
			step := 1024 / n
			for y := range n {
				for x := range n {
					var red, green, blue, count int
					for j := y * step; j < (y+1)*step; j++ {
						for i := x * step; i < (x+1)*step; i++ {
							dx, dy := math.Max(math.Abs(float64(i)-511.5)-234, 0), math.Max(math.Abs(float64(j)-511.5)-234, 0)
							if dx*dx+dy*dy > 178*178 {
								continue
							}
							r, g, b, _ := im.At(i, j).RGBA()
							shade := float64(j) / 1024
							red += int(r>>8) - int(19*shade)
							green += int(g>>8) - int(11*shade)
							blue += int(b>>8) - int(18*shade)
							count++
						}
					}
					if count > 0 {
						dst.SetNRGBA(x, y, color.NRGBA{uint8(red / count), uint8(green / count), uint8(blue / count), uint8(255 * count / (step * step))})
					}
				}
			}
			suffix := ""
			if scale == 2 {
				suffix = "@2x"
			}
			save(filepath.Join(dir, fmt.Sprintf("icon_%dx%d%s.png", points, points, suffix)), dst)
			if n == 1024 {
				save("app/resources/icon.png", dst)
			}
		}
	}
	cmd := exec.Command("iconutil", "-c", "icns", dir, "-o", "app/Grove.icns")
	cmd.Stderr = os.Stderr
	must(cmd.Run())
}
