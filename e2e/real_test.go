//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestEditing types, splits, indents, undoes, follows links three ways,
// goes back, completes [[, opens pages with Cmd+K and renames, on the
// built app, checking the files after each step.
func TestEditing(t *testing.T) {
	g := graph(t, map[string]string{
		"pages/Alpha.md": "- first\n- [[Gamma]] here\n",
		"pages/Beta.md":  "- b\n",
		"pages/Gamma.md": "- g\n",
	})
	w := open(t, g, "Search")

	// Cmd+K opens a page.
	w.key("CmdOrCtrl+K")
	w.typ("Alpha")
	w.key("Enter")
	w.find("first", true)

	// Type at the end, Enter splits, Tab indents.
	w.clickEnd(w.find("first", true))
	w.wantEditing("first")
	w.typ(" one")
	w.key("Enter")
	w.typ("second")
	w.key("Tab")
	w.file("pages/Alpha.md", "- first one\n\t- second\n- [[Gamma]] here\n")

	// Undo takes back the indent.
	w.key("CmdOrCtrl+Z")
	w.file("pages/Alpha.md", "- first one\n- second\n- [[Gamma]] here\n")

	// [[ completes a page name.
	w.key("Enter")
	w.typ("see [[Be")
	w.find("Beta", true) // the popup's row
	w.key("Enter")
	w.wantEditing("see [[Beta]]")
	w.key("Escape")
	w.file("pages/Alpha.md", "- first one\n- second\n- see [[Beta]]\n- [[Gamma]] here\n")

	// A click on a link at rest opens it; Cmd+[ comes back.
	w.key("Escape")
	link := w.find("see [[Beta]]", true)
	w.clickAt(link.Bounds.X+40, link.Bounds.Y+link.Bounds.Height/2)
	w.find("b", true)
	w.key("CmdOrCtrl+[")
	w.find("see [[Beta]]", true)

	// Cmd+click on a link while editing opens it. Back returns to the
	// block, editing, with the caret where it was and no suggestion list.
	w.clickEnd(w.find("[[Gamma]] here", true))
	w.wantEditing("[[Gamma]] here")
	gamma, _ := w.edited()
	w.clickAt(gamma.Bounds.X+12, gamma.Bounds.Y+gamma.Bounds.Height/2, "cmdOrCtrl")
	w.find("g", true)
	w.key("CmdOrCtrl+[")
	w.wantEditing("[[Gamma]] here")
	w.gone("Suggestions")

	// Cmd+O follows the link under the caret.
	w.key("Home")
	w.key("Right")
	w.key("Right")
	w.key("Right")
	w.key("CmdOrCtrl+O")
	w.find("g", true)
	w.key("CmdOrCtrl+[")
	w.wantEditing("[[Gamma]] here")
	w.key("Escape")
	w.key("Escape")
	w.find("first one", true)

	// Rename Beta to Bravo through its title.
	w.key("CmdOrCtrl+K")
	w.typ("Beta")
	w.key("Enter")
	w.click(w.title("Beta"))
	w.key("CmdOrCtrl+A")
	w.typ("Bravo")
	w.key("Enter")
	w.file("pages/Bravo.md", "- b\n")
	w.file("pages/Alpha.md", "- first one\n- second\n- see [[Bravo]]\n- [[Gamma]] here\n")
	if _, err := os.Stat(filepath.Join(g, "pages", "Beta.md")); err == nil {
		t.Error("Beta.md is still there")
	}

	// Zoom into a block; its breadcrumb's page item opens the page.
	w.key("CmdOrCtrl+K")
	w.typ("Alpha")
	w.key("Enter")
	w.clickEnd(w.find("second", true))
	w.key("CmdOrCtrl+.")
	w.gone("first one")
	w.click(w.find("Back to Alpha", true))
	w.find("first one", true)
}

// TestOutsideChanges: a file changed by another program shows up when
// nothing is unsaved; with unsaved typing ours wins and theirs is kept in
// logseq/bak.
func TestOutsideChanges(t *testing.T) {
	g := graph(t, map[string]string{
		"pages/Alpha.md": "- one\n- two\n",
	})
	w := open(t, g, "Search")
	w.key("CmdOrCtrl+K")
	w.typ("Alpha")
	w.key("Enter")
	w.find("one", true)

	path := filepath.Join(g, "pages", "Alpha.md")
	time.Sleep(1100 * time.Millisecond) // a newer mtime than our read
	if err := os.WriteFile(path, []byte("- one\n- two\n- three from outside\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.findWithin("three from outside", 4*time.Second)

	// Unsaved typing, then an outside write before our save lands.
	w.clickEnd(w.find("two", true))
	w.wantEditing("two")
	w.typ(" mine")
	if err := os.WriteFile(path, []byte("- one\n- theirs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.file("pages/Alpha.md", "- one\n- two mine\n- three from outside\n")
	w.waitFor(func() bool {
		return len(baks(t, g)) > 0
	}, 4*time.Second, "no backup in logseq/bak")
	got := ""
	for _, b := range baks(t, g) {
		data, _ := os.ReadFile(b)
		got += string(data)
	}
	if !strings.Contains(got, "theirs") {
		t.Fatalf("backups %q", got)
	}
}

func baks(t *testing.T, g string) []string {
	var out []string
	filepath.Walk(filepath.Join(g, "logseq", "bak"), func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			out = append(out, p)
		}
		return nil
	})
	return out
}

// TestClipboard copies blocks to the real system clipboard and pastes
// them back; it puts back what the clipboard held.
func TestClipboard(t *testing.T) {
	saved, err := exec.Command("pbpaste").Output()
	if err != nil {
		t.Skip("no pbpaste")
	}
	t.Cleanup(func() {
		c := exec.Command("pbcopy")
		c.Stdin = strings.NewReader(string(saved))
		c.Run()
	})
	g := graph(t, map[string]string{
		"pages/Alpha.md": "- one\n\t- child\n- two\n",
	})
	w := open(t, g, "Search")
	w.key("CmdOrCtrl+K")
	w.typ("Alpha")
	w.key("Enter")

	w.clickEnd(w.find("one", true))
	w.key("Escape") // the block is selected
	w.key("CmdOrCtrl+C")
	w.waitFor(func() bool {
		out, _ := exec.Command("pbpaste").Output()
		return string(out) == "- one\n\t- child\n"
	}, 3*time.Second, "clipboard does not hold the outline")

	w.clickEnd(w.find("two", true))
	w.key("Enter")
	w.key("CmdOrCtrl+V")
	w.file("pages/Alpha.md", "- one\n\t- child\n- two\n- one\n\t- child\n")
}

// TestJournalReferences: today's journal shows the blocks that link to it.
func TestJournalReferences(t *testing.T) {
	today := time.Now()
	name := today.Format("Jan") + " " + ordinal(today.Day()) + ", " + today.Format("2006")
	g := graph(t, map[string]string{
		"journals/" + today.Format("2006_01_02") + ".md": "- today's note\n",
		"pages/Beta.md": "- due [[" + name + "]]\n",
	})
	w := open(t, g, "today's note")
	w.find("due [["+name+"]]", true)
}

func ordinal(d int) string {
	suf := "th"
	if d%100 < 11 || d%100 > 13 {
		switch d % 10 {
		case 1:
			suf = "st"
		case 2:
			suf = "nd"
		case 3:
			suf = "rd"
		}
	}
	return itoa(d) + suf
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}

// TestFirstFrame2000 opens a 2,000-page, 100,000-block graph (the M3
// benchmark's) and reports how long the real window took to its first
// frame, and to show the journal.
func TestFirstFrame2000(t *testing.T) {
	g := t.TempDir()
	for _, sub := range []string{"pages", "journals"} {
		os.MkdirAll(filepath.Join(g, sub), 0o755)
	}
	today := time.Now()
	for i := 0; i < 2000; i++ {
		var sb strings.Builder
		for k := 0; k < 50; k++ {
			if k%5 != 0 {
				sb.WriteString("\t")
			}
			fmt.Fprintf(&sb, "- block %d of page %d, see [[page %04d]] and [[page %04d]] #tag%d\n",
				k, i, (i*7+k)%2000, (i*13+k*3)%2000, k%40)
		}
		rel := filepath.Join("pages", fmt.Sprintf("page %04d.md", i))
		if i < 200 {
			rel = filepath.Join("journals", today.AddDate(0, 0, -i).Format("2006_01_02")+".md")
		}
		os.WriteFile(filepath.Join(g, rel), []byte(sb.String()), 0o644)
	}
	w := open(t, g, "block 0 of page 0")
	built, painted := w.timing("built"), w.timing("painted")
	t.Logf("%s", built)
	t.Logf("%s", painted)
	t.Logf("launch to a tree showing the journal: %d ms", w.treeAt.Milliseconds())
	if ms := msIn(painted); ms < 0 || ms >= 1000 {
		t.Errorf("first frame %d ms after launch, want under 1000", ms)
	}
}

// msIn is the number before " ms" in a timing line, or -1.
func msIn(line string) int {
	var ms int
	for _, f := range strings.Fields(line) {
		if n, err := fmt.Sscanf(f, "%d", &ms); err == nil && n == 1 {
			return ms
		}
	}
	return -1
}

// TestSidebarAndSettings: Shift+click opens a link in the right sidebar,
// beside the note; Settings changes the journal title format, which goes
// to the graph's config and renames the journals.
func TestSidebarAndSettings(t *testing.T) {
	g := graph(t, map[string]string{
		"pages/Alpha.md":         "- [[Gamma]] here\n",
		"pages/Gamma.md":         "- gamma body\n",
		"journals/2026_03_04.md": "- that day\n",
		"logseq/config.edn":      "{:meta/version 1}\n",
	})
	w := open(t, g, "Search")
	w.key("CmdOrCtrl+K")
	w.typ("Alpha")
	w.key("Enter")
	link := w.find("[[Gamma]] here", true)
	w.clickAt(link.Bounds.X+20, link.Bounds.Y+link.Bounds.Height/2, "shift")
	body := w.find("gamma body", true)
	note := w.find("[[Gamma]] here", true)
	if body.Bounds.X < note.Bounds.X+note.Bounds.Width {
		t.Fatalf("Gamma not beside the note: %v vs %v", body.Bounds, note.Bounds)
	}
	w.find("Close Gamma", false)
	w.click(w.find("Close Gamma", false))
	w.gone("gamma body")

	w.click(w.find("More", false))
	w.click(w.find("Settings", false))
	w.find("Journal title", false)
	w.click(w.find(time.Now().Format("2006-01-02"), false))
	w.file("logseq/config.edn", "{:meta/version 1\n :journal/page-title-format \"yyyy-MM-dd\"}\n")
	w.key("Escape")
	w.gone("Journal title")
	w.key("CmdOrCtrl+K")
	w.typ("2026-03-04")
	w.key("Enter")
	w.find("that day", true)
}
