//go:build e2e

package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestReviewShots captures, at 1440 points wide in the light and the dark
// theme, (a) today's journal, (b) a page with # ## ### headings, code and
// tasks, and (c) that page opened in the right sidebar beside the
// journal, into $GROVE_REVIEW_SHOTS/<view>-<theme>.png. Without
// GROVE_REVIEW_SHOTS it is skipped.
func TestReviewShots(t *testing.T) {
	dir := os.Getenv("GROVE_REVIEW_SHOTS")
	if dir == "" {
		t.Skip("GROVE_REVIEW_SHOTS not set")
	}
	now := time.Now()
	day := now.Format("2006_01_02")
	yday := now.AddDate(0, 0, -1).Format("2006_01_02")
	files := map[string]string{
		"journals/" + day + ".md":  "- Plan the week in [[Type Specimen]] #review\n- TODO Rebuild Grove.app\n\t- DONE Center the column\n- Shot the window.\n",
		"journals/" + yday + ".md": "- Yesterday's note, with `code` in it\n",
		"pages/Type Specimen.md": "status:: draft\n\n" +
			"- # Heading one\n" +
			"- ## Heading two\n" +
			"- ### Heading three\n" +
			"- Body text with `inline code` and a [[link]] and a #tag\n" +
			"\t- TODO An open task\n" +
			"\t- DOING A task in progress\n" +
			"\t- DONE A finished task\n" +
			"- ```go\n  func main() { println(\"hi\") }\n  ```\n" +
			"- A parent block\n" +
			"\t- Its child\n" +
			"\t\t- Its grandchild\n",
	}
	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) {
			g := graph(t, files)
			w := open(t, g, "Rebuild Grove.app", "GROVE_WINDOW=1440x900", "GROVE_THEME="+theme)
			w.idle()
			shot(t, w, filepath.Join(dir, "a-journal-"+theme+".png"))

			// (b) the page itself.
			w.key("CmdOrCtrl+K")
			w.typ("Type Specimen")
			w.key("Enter")
			w.find("A parent block", true)
			time.Sleep(300 * time.Millisecond)
			w.idle()
			shot(t, w, filepath.Join(dir, "b-page-"+theme+".png"))

			// (c) the page in the right sidebar, beside the journal.
			w.click(w.find("More", false))
			w.click(w.find("Open in sidebar", false))
			w.find("Close Type Specimen", false)
			nodes, _ := w.tree()
			for _, n := range nodes {
				if n.Label == "Journals" && n.Bounds.X < 240 {
					w.click(n)
					break
				}
			}
			w.find("Rebuild Grove.app", true)
			time.Sleep(400 * time.Millisecond) // the sidebar's opening motion
			w.idle()
			shot(t, w, filepath.Join(dir, "c-sidebar-"+theme+".png"))
		})
	}
}

func shot(t *testing.T, w *running, path string) {
	t.Helper()
	var res struct{ PNG []byte }
	if err := json.Unmarshal(w.must("capture", nil), &res); err != nil {
		t.Fatal(err)
	}
	if len(res.PNG) == 0 {
		t.Fatal(fmt.Sprintf("empty capture for %s", path))
	}
	if err := os.WriteFile(path, res.PNG, 0o644); err != nil {
		t.Fatal(err)
	}
}
