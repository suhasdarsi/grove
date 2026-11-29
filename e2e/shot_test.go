//go:build e2e

package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestRealWindowShot captures the built app's own window, 2560 points
// wide, showing today's journal, into $GROVE_SHOTS/real-window-2560.png.
// Without GROVE_SHOTS it is skipped.
func TestRealWindowShot(t *testing.T) {
	dir := os.Getenv("GROVE_SHOTS")
	if dir == "" {
		t.Skip("GROVE_SHOTS not set")
	}
	day := time.Now().Format("2006_01_02")
	g := graph(t, map[string]string{
		"journals/" + day + ".md":  "- Read the [[Outliner Design]] notes #review\n- TODO Rebuild Grove.app\n\t- DONE Center the column at 820\n- Shot the wide window.\n",
		"pages/Outliner Design.md": "- Blocks nest under blocks.\n",
		"pages/Release Plan.md":    "- M4.1 owner review\n",
	})
	w := open(t, g, "Rebuild Grove.app", "GROVE_WINDOW=2560x1300")
	w.idle()
	var res struct {
		PNG           []byte
		Width, Height int
	}
	if err := json.Unmarshal(w.must("capture", nil), &res); err != nil {
		t.Fatal(err)
	}
	t.Logf("captured %dx%d pixels", res.Width, res.Height)
	if err := os.WriteFile(filepath.Join(dir, "real-window-2560.png"), res.PNG, 0o644); err != nil {
		t.Fatal(err)
	}
}
