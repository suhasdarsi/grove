package main

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func imageFixture(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	canvas := image.NewRGBA(image.Rect(0, 0, 640, 360))
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(color.RGBA{242, 226, 184, 255}), image.Point{}, draw.Src)
	draw.Draw(canvas, image.Rect(70, 90, 270, 280), image.NewUniform(color.RGBA{180, 25, 45, 255}), image.Point{}, draw.Src)
	draw.Draw(canvas, image.Rect(365, 90, 565, 280), image.NewUniform(color.RGBA{45, 103, 203, 255}), image.Point{}, draw.Src)
	if name == "unrelated.png" {
		canvas.SetRGBA(0, 0, color.RGBA{255, 255, 255, 255})
	}
	if err := png.Encode(f, canvas); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func attachFixtureImage(t *testing.T, h *harness, label, file string) {
	t.Helper()
	h.a.pickAttachments = func() []string { return []string{file} }
	h.tt.Frame()
	if err := h.tt.RightClick(label); err != nil {
		t.Fatal(err)
	}
	h.chooseMenu("Attach files…")
	name := "Image · " + filepath.Base(file)
	deadline := time.Now().Add(4 * time.Second)
	for !h.tt.HasText(name) && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
		h.tt.Advance(120 * time.Millisecond)
	}
	h.shown(name)
	if _, ok := h.tt.AccessByRole(ui.RoleImage, name); !ok {
		t.Fatalf("missing preview for %q", name)
	}
}

func TestGroveSendsAnAttachedImageFromTheRequestParent(t *testing.T) {
	h := dailyHarness(t, map[string]string{
		"pages/Design.md": "- Sketch the toolbar\n  id:: " + agentTestAnchor + "\n  - \n- Another feature\n",
	})
	a, s := h.a, h.a.daily
	fakeCodex(t, h)
	a.show(place{p: a.g.find("Design")})
	h.tt.SetSize(1200, 750)
	h.tt.Frame()
	attachFixtureImage(t, h, "Another feature", imageFixture(t, "unrelated.png"))
	attachFixtureImage(t, h, "Sketch the toolbar", imageFixture(t, "toolbar.png"))
	_, parent := a.g.block(agentTestAnchor)
	a.edit(parent.Children[0], 0)
	h.tt.Frame()
	h.typeEach("@agent Describe the fixture image.")
	h.shown("↵ Send to @agent with 1 image")
	child := parent.Children[0]
	h.key(0, ui.KeyEnter)
	h.tt.Frame()
	finishFakeDaily(t, h)
	record := s.agentThreadAt(child.ID)
	if record == nil || !record.Job.Delivered || len(record.Job.Agent.Images) != 1 {
		t.Fatalf("image turn did not complete: %+v", record)
	}
	asset := record.Job.Agent.Images[0]
	if !strings.Contains(h.file(), imageProperty+":: "+asset) {
		t.Fatal("the editable outline did not save its attachment")
	}
	path := filepath.Join(a.dir, imageFolder, asset)
	if err := os.WriteFile(path, []byte("changed image"), 0600); err != nil {
		t.Fatal(err)
	}
	bridge := codexBridge{imageRoot: a.dir, work: t.TempDir()}
	if _, err := bridge.imageInputs([]string{asset}); err == nil {
		t.Fatal("the bridge accepted a changed image")
	}
}
