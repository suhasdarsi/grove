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

// delete keeps the file in logseq/.recycle.
func TestDeleteRecyclesThePage(t *testing.T) {
	g := graph(t, map[string]string{"pages/a.md": "- a\n"})
	if got := grove(t, "", "delete", g, "a"); !strings.Contains(got, "logseq/.recycle/pages_a.md") {
		t.Fatalf("%q", got)
	}
	if _, err := os.Stat(filepath.Join(g, "pages", "a.md")); !os.IsNotExist(err) {
		t.Fatal("still there")
	}
	if file(t, g, "logseq/.recycle/pages_a.md") != "- a\n" {
		t.Fatal("not kept")
	}
}

func TestHelpIsTheGuide(t *testing.T) {
	if got := grove(t, "", "help"); got != Guide || !strings.Contains(got, "grove append") {
		t.Fatal("help is not the guide")
	}
}
