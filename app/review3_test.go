package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"grove/core"
)

// Review round 3 on the tag colours and cards (1a1c8dd..c93ec39).

// settledAgrees is the watcher's invariant once writer and scans settle:
// the page shown is the file on disk, or the page is marked unsaved;
// never clean and different.
func (r *saveRace) settledAgrees(t *testing.T) {
	t.Helper()
	r.h.flushAll()
	r.scan()
	r.h.flushAll()
	r.scan()
	if file := r.h.fileOf("pages/P.md"); !r.p.unsaved() && r.doc() != file {
		t.Fatalf("clean, but shows %q while the file holds %q", r.doc(), file)
	}
}

// The reviewer's case and its neighbours: an outside version lands while
// Grove's write is queued, and the writer finishes before the watcher's
// read (changedOnDisk), between that read and reload, or after reload.
// Whichever, the outside version is in grove/bak and the window shows
// what is on disk.
func TestTheShownPageIsTheFileWhateverTheWriterDoes(t *testing.T) {
	outside := "- outside edit\n"
	for _, order := range []string{"before the read", "between read and reload", "after reload"} {
		t.Run(order, func(t *testing.T) {
			r := newSaveRace(t, true)
			path := filepath.Join(r.h.a.dir, "pages", "P.md")
			os.WriteFile(path, []byte(outside), 0o644)
			if order == "before the read" {
				r.release()
			}
			read, changed := r.p.st.changedOnDisk()
			if order == "between read and reload" {
				r.release()
			}
			if changed {
				r.h.a.reloadRead(r.p, read, time.Now())
			}
			r.release()
			r.settledAgrees(t)
			if !backedUp(t, r.h.a.dir, "outside edit") {
				t.Fatal("the outside version is not in grove/bak")
			}
			if got := r.h.fileOf("pages/P.md"); !strings.Contains(got, "Grove edit") || !strings.Contains(r.doc(), "Grove edit") {
				t.Fatalf("file %q, page %q", got, r.doc())
			}
		})
	}
}

// Bytes on disk that are the pending save's own are no change: no
// backup, no notice, the page not made dirty again.
func TestThePendingSavesOwnBytesAreNoConflict(t *testing.T) {
	r := newSaveRace(t, true)
	mine := r.doc()
	os.WriteFile(filepath.Join(r.h.a.dir, "pages", "P.md"), []byte(mine), 0o644) // a second writer, the same bytes
	r.h.a.notice = ""
	r.scan()
	if r.h.a.notice != "" || r.p.dirty {
		t.Fatalf("notice %q, dirty %v", r.h.a.notice, r.p.dirty)
	}
	r.release()
	r.settledAgrees(t)
	if _, err := os.Stat(filepath.Join(r.h.a.dir, "grove", "bak")); err == nil {
		t.Fatal("a backup of Grove's own bytes")
	}
	if r.h.fileOf("pages/P.md") != mine {
		t.Fatalf("file %q", r.h.fileOf("pages/P.md"))
	}
}

// An arrow that leaves the swatch where it is (clamped at either end), or
// arrows away and back, chooses no colour: a colour changed on disk
// meanwhile stays. The reviewer's case: no icon, colour none, Up to the
// swatches, Right at None, orange written outside, Enter.
func TestASwatchArrowThatChangesNothingIsNoChoice(t *testing.T) {
	for _, c := range []struct {
		name, start string
		keys        []ui.Key
	}{
		{"right at None", core.NoColor, []ui.Key{ui.KeyRight}},
		{"left at the first", core.TagColors[0], []ui.Key{ui.KeyLeft}},
		{"away and back", core.NoColor, []ui.Key{ui.KeyLeft, ui.KeyRight}},
	} {
		t.Run(c.name, func(t *testing.T) {
			def := "- Supertag fields\n  supertag-template:: true\n  supertag-color:: " + c.start + "\n\t- Owner:\n"
			h := open(t, "journals/2026_12_01.md", map[string]string{
				"journals/2026_12_01.md": "- Ship it #project\n",
				"pages/project.md":       def,
			})
			h.tt.SetSize(1200, 800)
			h.tt.Frame()
			h.a.openIconPicker("project")
			h.tt.Frame()
			h.key(0, ui.KeyUp) // No icon → the swatches
			for _, k := range c.keys {
				h.key(0, k)
			}
			h.tt.Frame()
			if pk := h.a.picker; pk == nil || !pk.swatch || pk.color != c.start || pk.colorSet {
				t.Fatalf("picker %+v", pk)
			}
			orange := strings.Replace(def, "supertag-color:: "+c.start, "supertag-color:: orange", 1)
			os.WriteFile(filepath.Join(h.a.dir, "pages", "project.md"), []byte(orange), 0o644)
			h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
			h.tt.Frame()
			if h.a.tagColorName("project") != "orange" {
				t.Fatalf("the scan did not load orange: %q", h.a.tagColorName("project"))
			}
			h.key(0, ui.KeyEnter)
			h.tt.Frame()
			h.flushAll()
			if got := h.fileOf("pages/project.md"); got != orange {
				t.Fatalf("file %q", got)
			}
		})
	}
}

// A link that names a file the way Grove 0.16 did (a literal %) opens
// that file's page, never a new one.
func TestAnOldLiteralPercentLinkOpensItsFile(t *testing.T) {
	h := open(t, "pages/Index.md", map[string]string{
		"pages/Release%20Notes.md": "- original content\n",
		"pages/Index.md":           "- see [[Release%20Notes]]\n",
	})
	p := h.a.g.page("Release%20Notes")
	if p.rel != "pages/Release%20Notes.md" || p.name != "Release Notes" || !p.exists {
		t.Fatalf("page %q at %q", p.name, p.rel)
	}
	h.a.applyScan(scanGraph(h.a.dir, h.a.g.dateFmt), time.Now())
	if q := h.a.g.page("Release%20Notes"); q != p {
		t.Fatal("a scan made it another page")
	}
}
