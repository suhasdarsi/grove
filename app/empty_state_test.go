package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A new page holds one empty block. At rest it invites writing, as a page
// with no blocks does, rather than showing a lone bullet; clicking the
// invitation edits that block.
func TestANewPageInvitesWriting(t *testing.T) {
	h := openPage(t, "- a note\n")
	h.a.navigate(place{p: h.a.g.page("Fresh idea")})
	h.tt.Frame()
	h.shown("Click to start writing")
	h.click("Click to start writing")
	h.tt.Frame()
	h.notShown("Click to start writing")
	h.tt.Type("first words")
	h.key(0, ui.KeyEscape)
	h.tt.Frame()
	h.notShown("Click to start writing")
	h.shown("first words")
}

// Only a page's sole empty block invites writing: an empty block among
// others is an ordinary empty row.
func TestAnEmptyBlockAmongOthersShowsNoInvitation(t *testing.T) {
	h := openPage(t, "- one\n- \n- three\n")
	h.tt.Frame()
	h.notShown("Click to start writing")
}

// Settings names the graph folder as the Getting started page does: the
// home folder as ~.
func TestSettingsWritesTheHomeFolderAsTilde(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	if got := settingsPathSummary(filepath.Join(home, "Documents", "Grove")); got != "~/Documents/Grove" {
		t.Fatalf("settings shows %q", got)
	}
	if got := settingsPathSummary("/Volumes/Notes"); got != "/Volumes/Notes" {
		t.Fatalf("settings shows %q", got)
	}
}
