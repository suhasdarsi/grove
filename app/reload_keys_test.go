package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A page read again gives the keys back only to the input that had them:
// a block left open under the palette, Find or a menu is not typed into.
func TestAReloadLeavesTheKeysWhereTheyAre(t *testing.T) {
	const page = "- alpha\n- beta\n"
	overlays := map[string]struct {
		open  func(h *harness)
		check func(h *harness) // after typing "zz"
		back  bool             // closing it gives the block the keys again
	}{
		"palette": {
			func(h *harness) { h.key(ui.Cmd, ui.KeyK) },
			func(h *harness) {
				if h.a.pal == nil || h.a.pal.query != "zz" {
					h.t.Fatalf("palette %+v", h.a.pal)
				}
			},
			true,
		},
		"find": {
			func(h *harness) { h.key(ui.Cmd, ui.KeyF) },
			func(h *harness) {
				if h.a.find == nil || h.a.find.query != "zz" {
					h.t.Fatalf("find %+v", h.a.find)
				}
			},
			false,
		},
		"menu": {
			func(h *harness) { h.click("More") },
			func(h *harness) {
				h.key(0, ui.KeyEscape)
				h.tt.Frame()
				if h.a.menuOpen {
					h.t.Fatal("Escape did not close the menu")
				}
			},
			false,
		},
	}
	changes := map[string]struct {
		files map[string]string
		want  string // of p afterwards
	}{
		"a page linking here": {map[string]string{"pages/Ref.md": "- see [[p]] again\n"}, page},
		"this page":           {map[string]string{"pages/p.md": page + "- gamma\n"}, page + "- gamma\n"},
		"both": {map[string]string{"pages/p.md": page + "- gamma\n", "pages/Ref.md": "- see [[p]] again\n"},
			page + "- gamma\n"},
	}
	for name, o := range overlays {
		for changed, c := range changes {
			for _, side := range []bool{false, true} {
				t.Run(name+", "+changed+pick(side, ", in the sidebar", ""), func(t *testing.T) {
					h := open(t, "pages/p.md", map[string]string{"pages/p.md": page, "pages/Ref.md": "- see [[p]]\n", "pages/Other.md": "- other\n"})
					if side {
						h.a.show(place{p: h.a.g.find("Other")})
						h.sideEntry("p")
					}
					if side {
						h.click("alpha")
						h.tt.Frame()
						h.key(0, ui.KeyEnd)
						if !h.tt.Focused("block") || h.a.editIn == &h.a.note {
							t.Fatal("not editing in the sidebar")
						}
					} else {
						h.editAt("alpha", 5)
					}
					o.open(h)
					h.tt.Frame()
					for rel, to := range c.files {
						h.syncedIn(rel, to)
					}
					h.scanDisk()
					h.tt.Frame()
					if h.tt.Focused("block") {
						t.Error("the block took the keys back")
					}
					h.typeEach("zz")
					o.check(h)
					h.commit()
					h.wantFileOf("pages/p.md", c.want)
					// Closing it does what it does with no change on disk.
					h.key(0, ui.KeyEscape)
					h.tt.Frame()
					h.tt.Frame()
					h.typeEach("q")
					if got := h.a.editing != nil && h.a.text == "alphaq"; got != o.back {
						t.Fatalf("closed: the block has the keys %v, text %q", got, h.a.text)
					}
				})
			}
		}
	}
}

// Settings and the page title keep the keys through a reload, and a block
// that had them keeps them, with its selection.
func TestAReloadAndTheOtherInputs(t *testing.T) {
	files := map[string]string{"pages/p.md": "- alpha\n", "pages/Ref.md": "- see [[p]]\n"}
	t.Run("title", func(t *testing.T) {
		h := open(t, "pages/p.md", files)
		h.editAt("alpha", 5)
		h.clickTitle()
		h.syncedIn("pages/Ref.md", "- see [[p]] again\n")
		h.scanDisk()
		h.tt.Frame()
		h.typeEach("zz")
		if h.a.editing != nil || !h.a.titleEdit || !strings.Contains(h.a.titleText, "zz") {
			t.Fatalf("title %v %q", h.a.titleEdit, h.a.titleText)
		}
		h.wantFileOf("pages/p.md", "- alpha\n")
	})
	t.Run("settings", func(t *testing.T) {
		h := open(t, "pages/p.md", files)
		h.editAt("alpha", 5)
		h.a.openSettings()
		h.tt.Frame()
		h.syncedIn("pages/p.md", "- alpha\n- beta\n")
		h.scanDisk()
		h.tt.Frame()
		h.typeEach("zz")
		h.key(0, ui.KeyEscape)
		h.tt.Frame()
		if h.a.settingsOpen || h.a.editing != nil {
			t.Fatalf("settings %v, editing %v", h.a.settingsOpen, h.a.editing)
		}
		h.commit()
		h.wantFileOf("pages/p.md", "- alpha\n- beta\n")
	})
	for name, c := range map[string]struct{ rel, to string }{
		"its own page": {"pages/p.md", "- alpha\n- beta\n"},
		"another page": {"pages/Ref.md", "- see [[p]] again\n"},
	} {
		t.Run("block keeps them, "+name, func(t *testing.T) {
			h := open(t, "pages/p.md", files)
			h.editAt("alpha", 5)
			h.key(ui.Shift, ui.KeyLeft)
			h.key(ui.Shift, ui.KeyLeft)
			h.syncedIn(c.rel, c.to)
			h.scanDisk()
			h.tt.Frame()
			h.tt.Type("Z")
			h.tt.Frame()
			if !h.tt.Focused("block") || h.a.text != "alpZ" {
				t.Fatalf("focused %v, text %q", h.tt.Focused("block"), h.a.text)
			}
		})
	}
}

// The edited block going, on disk or with its sidebar entry, leaves the
// keys where they are too.
func TestAReloadTakingTheBlockLeavesTheKeys(t *testing.T) {
	files := map[string]string{"pages/p.md": "- alpha\n- beta\n", "pages/Ref.md": "- see [[p]]\n", "pages/Other.md": "- other\n"}
	typed := func(t *testing.T, h *harness) {
		h.tt.Frame()
		h.typeEach("zz")
		if h.a.editing != nil || h.a.pal == nil || h.a.pal.query != "zz" {
			t.Fatalf("editing %v, palette %+v", h.a.editing != nil, h.a.pal)
		}
	}
	t.Run("removed from its page", func(t *testing.T) {
		h := open(t, "pages/p.md", files)
		h.editAt("alpha", 5)
		h.key(ui.Cmd, ui.KeyK)
		h.tt.Frame()
		h.syncedIn("pages/p.md", "- beta\n")
		h.scanDisk()
		typed(t, h)
		h.commit()
		h.wantFileOf("pages/p.md", "- beta\n")
	})
	t.Run("its sidebar entry closed", func(t *testing.T) {
		h := open(t, "pages/Other.md", files)
		h.sideEntry("p")
		h.click("see p") // p's linked reference, in the sidebar
		h.tt.Frame()
		if !h.tt.Focused("block") || h.a.editIn == &h.a.note {
			t.Fatalf("not editing in the sidebar; texts %q", h.tt.Texts())
		}
		h.key(ui.Cmd, ui.KeyF)
		h.tt.Frame()
		if err := os.Remove(filepath.Join(h.a.dir, "pages", "p.md")); err != nil {
			t.Fatal(err)
		}
		h.scanDisk()
		h.tt.Frame()
		h.tt.Frame()
		h.typeEach("zz")
		if h.a.editing != nil || h.a.find == nil || h.a.find.query != "zz" {
			t.Fatalf("editing %v, find %+v, pane %d", h.a.editing != nil, h.a.find, len(h.a.pane))
		}
	})
}
