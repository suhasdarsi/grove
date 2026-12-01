package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestBoardShots renders the Board, an agent thread and the supertag colour
// picker headlessly for design review:
//
//	GROVE_BOARD_SHOTS=/tmp/board CGO_ENABLED=0 go test ./app -run TestBoardShots
func TestBoardShots(t *testing.T) {
	out := os.Getenv("GROVE_BOARD_SHOTS")
	if out == "" {
		t.Skip("set GROVE_BOARD_SHOTS to render the headless Board screens")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{false, true} {
		mode := pick(dark, "dark", "light")
		h := dailyHarness(t, map[string]string{
			"pages/Grove.md": "- TODO Draft the release notes\n- TODO Review attachment handling\n- TODO Add a release note\n" +
				"- DOING Build the Board tab\n- DONE Define task states\n- Ship the outline #launch\n",
			"pages/Field Notes.md": "- TODO Consolidate interview notes\n",
			"pages/launch.md":      "- Supertag fields\n  supertag-template:: true\n  supertag-color:: teal\n",
		})
		h.tt.SetSize(1440, 860)
		h.tt.SetScale(1.5)
		h.tt.SetTitleBar(lightsBar)
		h.tt.SetDark(dark)
		fakeCodex(t, h)
		a := h.a
		p := a.g.find("Grove")
		a.show(place{p: p})
		h.tt.Frame()
		draft, held := p.doc.Blocks[0], p.doc.Blocks[1]
		a.setBoardProperty(p, held, taskHold, "Waiting for sample files")
		if err := a.startBoardTask(boardTask{page: p, block: draft}); err != nil {
			t.Fatal(err)
		}
		h.tt.Frame()
		finishFakeDaily(t, h)
		capture := func(name string) {
			t.Helper()
			h.tt.Frame()
			h.tt.Advance(300 * time.Millisecond)
			h.tt.Frame()
			file, err := os.Create(filepath.Join(out, name+"-"+mode+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(file, h.tt.Image()); err != nil {
				file.Close()
				t.Fatal(err)
			}
			if err := file.Close(); err != nil {
				t.Fatal(err)
			}
		}
		a.navigate(place{board: true})
		h.tt.Frame()
		capture("01-board-open")
		h.click("All tasks")
		capture("02-board-all")
		h.click("Needs you")
		capture("03-board-needs-you")
		a.setBoardSelection(draft.ID)
		capture("04-board-pane")
		h.click("All tasks")
		a.setBoardSelection(draft.ID)
		capture("04b-board-all-pane")
		h.click("Needs you")
		a.taskBoard.selected = ""
		a.paneCloseAll = true
		h.tt.Frame()
		a.navigate(place{p: p})
		capture("05-agent-thread")
		a.openSupertagDefinition(a.g.find("launch"))
		capture("06-tag-colors")
	}
}
