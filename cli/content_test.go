package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func graph(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func grove(t *testing.T, in string, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	if err := Run(args, &out, strings.NewReader(in)); err != nil {
		t.Fatalf("grove %q: %v", args, err)
	}
	return out.String()
}

func file(t *testing.T, dir, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestWhereIsTheGraphGroveOpens(t *testing.T) {
	t.Setenv("GROVE_GRAPH", "/tmp/notes")
	if got := grove(t, "", "where"); got != "{\"graph\":\"/tmp/notes\"}\n" {
		t.Fatalf("%q", got)
	}
	if got := grove(t, "", "where", "--plain"); got != "/tmp/notes\n" {
		t.Fatalf("%q", got)
	}
	t.Setenv("GROVE_GRAPH", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	cfg, _ := os.UserConfigDir()
	os.MkdirAll(filepath.Join(cfg, "Grove"), 0o755)
	os.WriteFile(filepath.Join(cfg, "Grove", "settings.json"), []byte(`{"graph": "/tmp/chosen", "theme": "dark"}`), 0o644)
	if got := grove(t, "", "where", "--plain"); got != "/tmp/chosen\n" {
		t.Fatalf("from the settings: %q", got)
	}
}

// append adds one line, to a page, a new page or today's journal; the
// rest of the file keeps its bytes.
func TestAppendAddsOneBlock(t *testing.T) {
	now = func() time.Time { return time.Date(2026, 12, 4, 9, 0, 0, 0, time.Local) }
	t.Cleanup(func() { now = time.Now })
	old := "title:: Garden\n\n- one\n\t- child   with  spaces\n"
	g := graph(t, map[string]string{"pages/Garden.md": old})
	if got := grove(t, "", "append", g, "garden", "TODO Call [[Sam]]"); !strings.Contains(got, `"file":"pages/Garden.md"`) {
		t.Fatalf("%q", got)
	}
	if got := file(t, g, "pages/Garden.md"); got != old+"- TODO Call [[Sam]]\n" {
		t.Fatalf("%q", got)
	}
	if got := grove(t, "", "append", g, "today", "Walked", "the", "dog"); !strings.Contains(got, `"created":true`) {
		t.Fatalf("%q", got)
	}
	if got := file(t, g, "journals/2026_12_04.md"); got != "- Walked the dog\n" {
		t.Fatalf("today: %q", got)
	}
	grove(t, "", "append", g, "New idea", "first")
	if got := file(t, g, "pages/New idea.md"); got != "- first\n" {
		t.Fatalf("new page: %q", got)
	}
	if got := grove(t, "", "read", g, "2026-12-04"); got != "- Walked the dog\n" {
		t.Fatalf("read by date: %q", got)
	}
}

// write replaces a page with standard input or a file; read prints it.
func TestWriteAndReadAPage(t *testing.T) {
	g := graph(t, map[string]string{"pages/a.md": "- old\n"})
	grove(t, "- new\n\t- child", "write", g, "a")
	if got := grove(t, "", "read", g, "A"); got != "- new\n\t- child\n" {
		t.Fatalf("%q", got)
	}
	src := filepath.Join(t.TempDir(), "b.md")
	os.WriteFile(src, []byte("- from a file\n"), 0o644)
	grove(t, "", "write", g, "b", src)
	if got := file(t, g, "pages/b.md"); got != "- from a file\n" {
		t.Fatalf("%q", got)
	}
	var out bytes.Buffer
	if err := Run([]string{"read", g, "missing"}, &out, nil); err == nil {
		t.Fatal("read a page with no file")
	}
}

// delete keeps the file in grove/.recycle.
func TestDeleteRecyclesThePage(t *testing.T) {
	g := graph(t, map[string]string{"pages/a.md": "- a\n"})
	if got := grove(t, "", "delete", g, "a"); !strings.Contains(got, "grove/.recycle/pages_a.md") {
		t.Fatalf("%q", got)
	}
	if _, err := os.Stat(filepath.Join(g, "pages", "a.md")); !os.IsNotExist(err) {
		t.Fatal("still there")
	}
	if file(t, g, "grove/.recycle/pages_a.md") != "- a\n" {
		t.Fatal("not kept")
	}
}

func TestHelpIsTheGuide(t *testing.T) {
	if got := grove(t, "", "help"); got != Guide || !strings.Contains(got, "grove append") {
		t.Fatal("help is not the guide")
	}
}

func baks(t *testing.T, g, page string) []string {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(g, "grove", "bak", "pages", page, "*.md"))
	var out []string
	for _, f := range files {
		data, _ := os.ReadFile(f)
		out = append(out, string(data))
	}
	return out
}

// write keeps the page as it was in grove/bak and says where; the same
// text again, or a new page, makes no backup.
func TestWriteKeepsThePageItReplaces(t *testing.T) {
	g := graph(t, map[string]string{"pages/Odd.md": "title:: Odd\n- keep me\n\t- and me"})
	out := grove(t, "- one line\n", "write", g, "odd")
	if !strings.Contains(out, `"backup":"grove/bak/pages/Odd/`) {
		t.Fatalf("%q", out)
	}
	if got := baks(t, g, "Odd"); len(got) != 1 || got[0] != "title:: Odd\n- keep me\n\t- and me" {
		t.Fatalf("backups %q", got)
	}
	if out := grove(t, "- one line\n", "write", g, "odd"); strings.Contains(out, "backup") {
		t.Fatalf("the same text again: %q", out)
	}
	grove(t, "- two\n", "write", g, "odd")
	grove(t, "- three\n", "write", g, "odd") // within the same millisecond, likely: kept apart
	if got := baks(t, g, "Odd"); len(got) != 3 {
		t.Fatalf("backups %q", got)
	}
	if out := grove(t, "- new\n", "write", g, "Fresh"); strings.Contains(out, "backup") {
		t.Fatalf("a new page: %q", out)
	}
}

// rename keeps every file it rewrites, and names the page as it is.
func TestRenameKeepsTheFilesItRewrites(t *testing.T) {
	g := graph(t, map[string]string{
		"pages/Sam.md":   "- about [[Sam]]\n",
		"pages/b.md":     "- ask [[sam]] and #Sam\n",
		"pages/plain.md": "- nothing here\n",
	})
	out := grove(t, "", "rename", g, "sam", "Sam Rivers")
	if !strings.Contains(out, `"page":"Sam"`) || !strings.Contains(out, `"renamed_to":"Sam Rivers"`) {
		t.Fatalf("%q", out)
	}
	if got := baks(t, g, "Sam"); len(got) != 1 || got[0] != "- about [[Sam]]\n" {
		t.Fatalf("Sam's backups %q", got)
	}
	if got := baks(t, g, "b"); len(got) != 1 || got[0] != "- ask [[sam]] and #Sam\n" {
		t.Fatalf("b's backups %q", got)
	}
	if got := baks(t, g, "plain"); len(got) != 0 {
		t.Fatalf("an unchanged page was backed up: %q", got)
	}
}

// append ends the file with a newline; delete names the page as it is.
func TestAppendEndsTheLineAndDeleteNamesThePage(t *testing.T) {
	g := graph(t, map[string]string{"pages/Garden.md": "- one"})
	grove(t, "", "append", g, "Garden", "two")
	if got := file(t, g, "pages/Garden.md"); got != "- one\n- two\n" {
		t.Fatalf("%q", got)
	}
	if out := grove(t, "", "delete", g, "garden"); !strings.Contains(out, `"page":"Garden"`) {
		t.Fatalf("%q", out)
	}
}

// An older graph's commands that only read write nothing, and name
// journals by logseq/config.edn's format; the first write carries the
// housekeeping to grove/ and keeps that format.
func TestCommandsOnAnOlderGraph(t *testing.T) {
	g := graph(t, map[string]string{
		"pages/p.md":              "- p\n",
		"logseq/config.edn":       "{:journal/page-title-format \"yyyy-MM-dd\"}\n",
		"logseq/bak/pages/p/1.md": "old",
	})
	grove(t, "", "pages", g)
	if _, err := os.Stat(filepath.Join(g, "grove")); err == nil {
		t.Fatal("a read made grove/")
	}
	grove(t, "", "append", g, "2026-03-04", "that day") // the format names it a journal day
	if file(t, g, "journals/2026_03_04.md") != "- that day\n" {
		t.Fatal("not the journal's file")
	}
	if file(t, g, "grove/bak/pages/p/1.md") != "old" || !strings.Contains(file(t, g, "grove/config.json"), `"journalTitleFormat": "yyyy-MM-dd"`) {
		t.Fatal("not carried")
	}
	if _, err := os.Stat(filepath.Join(g, "logseq", "bak")); err == nil {
		t.Fatal("logseq/bak stayed")
	}
}

// A grove/config.json Grove can't read: commands name journals by
// logseq/config.edn's format, as the app does, and leave the file alone.
func TestCommandsWithAConfigGroveCantRead(t *testing.T) {
	g := graph(t, map[string]string{
		"grove/config.json": "my own notes, not json",
		"logseq/config.edn": "{:journal/page-title-format \"yyyy-MM-dd\"}\n",
	})
	grove(t, "", "append", g, "2026-03-04", "that day")
	if file(t, g, "journals/2026_03_04.md") != "- that day\n" || file(t, g, "grove/config.json") != "my own notes, not json" {
		t.Fatal("not the journal's file, or the config changed")
	}
}

// A rename that fails undoes itself, saying so as the app does; one that
// works takes the favorite with it.
func TestRenameUndoesItselfAndTakesTheFavorite(t *testing.T) {
	g := graph(t, map[string]string{
		"pages/Sam.md":       "- about [[Sam]]\n",
		"pages/zz.md":        "- ask [[sam]]\n",
		"grove/config.json":  `{"favorites":["sam"]}`,
		"grove/bak/pages/zz": "in the way of zz's backups\n",
	})
	_, err := groveErr(t, "rename", g, "Sam", "Sam Rivers")
	if !strings.Contains(err.Error(), "could not keep pages/zz.md") || !strings.Contains(err.Error(), "nothing was renamed") {
		t.Fatal(err)
	}
	if got := file(t, g, "pages/Sam.md"); got != "- about [[Sam]]\n" {
		t.Fatalf("Sam: %q", got)
	}
	if _, err := os.Stat(filepath.Join(g, "pages", "Sam Rivers.md")); err == nil {
		t.Fatal("the new page was left behind")
	}
	if got := grove(t, "", "favorites", g); got != "{\"favorites\":[\"sam\"]}\n" {
		t.Fatalf("favorites %q", got)
	}
	if err := os.Remove(filepath.Join(g, "grove", "bak", "pages", "zz")); err != nil {
		t.Fatal(err)
	}
	grove(t, "", "rename", g, "Sam", "Sam Rivers")
	if got := file(t, g, "pages/zz.md"); got != "- ask [[Sam Rivers]]\n" {
		t.Fatalf("zz: %q", got)
	}
	if got := grove(t, "", "favorites", g); got != "{\"favorites\":[\"Sam Rivers\"]}\n" {
		t.Fatalf("favorites %q", got)
	}
}
