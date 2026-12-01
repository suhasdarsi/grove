package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func webpPasteFixture(t *testing.T) string {
	t.Helper()
	// A 2×2 red, lossless WebP.
	data, err := base64.StdEncoding.DecodeString("UklGRhwAAABXRUJQVlA4TA8AAAAvAUAAAAcQ/Y/+ByKi/wEA")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "Pasted Screenshot.webp")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestGrovePastesImagesUnderTheEditedBlock(t *testing.T) {
	h := openPage(t, "- Design\n")
	h.editAt("Design", 6)
	parent := h.a.editing
	pngPath := imageFixture(t, "Toolbar #1.png")
	pngData, err := os.ReadFile(pngPath)
	if err != nil {
		t.Fatal(err)
	}
	webpPath := webpPasteFixture(t)
	gifPath := filepath.Join(t.TempDir(), "Toolbar.gif")
	var gifData bytes.Buffer
	if err := gif.Encode(&gifData, image.NewRGBA(image.Rect(0, 0, 2, 2)), nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(gifPath, gifData.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	files, err := transfer.FileData(pngPath)
	if err != nil {
		t.Fatal(err)
	}
	localURL, err := files.Read(transfer.FileList)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name  string
		text  string
		data  transfer.Data
		files []string
	}{
		{name: "image data", data: transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, pngData))), files: []string{"Clipboard.png"}},
		{name: "native file reference", data: files, files: []string{"Toolbar #1.png"}},
		{name: "paths with spaces", text: pngPath + "\r\n" + webpPath, files: []string{"Toolbar #1.png", "Pasted Screenshot.webp"}},
		{name: "encoded file URLs", text: string(localURL) + " " + string(localURL), files: []string{"Toolbar #1.png", "Toolbar #1.png"}},
		{name: "GIF path", text: gifPath, files: []string{"Toolbar.gif"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			before := len(parent.Children)
			if test.text != "" {
				h.tt.SetClipboard(test.text)
			} else {
				h.tt.SetClipboardData(test.data)
			}
			h.tt.Key(ui.Cmd, ui.KeyV)
			if got := h.input(); got != "Design" {
				t.Fatalf("image paste changed the block text to %q", got)
			}
			children := parent.Children[before:]
			if len(children) != len(test.files) {
				t.Fatalf("added %d children, want %d", len(children), len(test.files))
			}
			for i, child := range children {
				asset := property(child, imageProperty)
				want := "Image · " + test.files[i]
				if child.Content != want || filepath.Ext(asset) != ".png" {
					t.Fatalf("child %q references %q, want %q and a PNG asset", child.Content, asset, want)
				}
				raw, err := os.ReadFile(filepath.Join(h.a.dir, imageFolder, asset))
				if err != nil {
					t.Fatal(err)
				}
				if _, err := png.Decode(bytes.NewReader(raw)); err != nil {
					t.Fatalf("stored attachment did not decode: %v", err)
				}
				if filepath.Ext(test.files[i]) == ".png" && !bytes.Equal(raw, pngData) {
					t.Fatal("paste changed the PNG bytes")
				}
			}
		})
	}
	h.a.images = nil // Re-render from disk without cached thumbnails.
	if err := os.Remove(webpPath); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	if _, ok := h.tt.AccessByRole(ui.RoleImage, "Image · Pasted Screenshot.webp"); !ok {
		t.Fatal("saved image did not render after removing its source")
	}
	if saved := h.file(); !strings.Contains(saved, imageProperty+":: ") || strings.Contains(saved, webpPath) {
		t.Fatalf("graph did not store independent attachment references: %s", saved)
	}
}

func TestGrovePastesTextWhenClipboardAlsoContainsPNG(t *testing.T) {
	h := openPage(t, "- Design\n")
	h.editAt("Design", 6)
	parent := h.a.editing
	pngData, err := os.ReadFile(imageFixture(t, "Clipboard.png"))
	if err != nil {
		t.Fatal(err)
	}
	const text = "A\tB\n1\t2"
	h.tt.SetClipboardData(transfer.New(transfer.NewItem(
		transfer.Bytes(transfer.Text, []byte(text)),
		transfer.Bytes(transfer.PNG, pngData),
	)))
	h.key(ui.Cmd, ui.KeyV)
	if got := h.input(); got != "Design"+text {
		t.Errorf("pasted text %q, want %q", got, "Design"+text)
	}
	if len(parent.Children) != 0 {
		t.Errorf("paste added %d attachment blocks", len(parent.Children))
	}
}

func TestGrovePreservesMixedPathTextAndReportsImagePasteLimits(t *testing.T) {
	path := imageFixture(t, "Toolbar.png")
	big := filepath.Join(t.TempDir(), "Large Screenshot.png")
	if err := os.WriteFile(big, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(big, maxAttachmentBytes+1); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ name, text, notice string }{
		{name: "prose with path", text: "See " + path + " for the toolbar."},
		{name: "path and prose on separate lines", text: path + "\nFor the toolbar."},
		{name: "oversize", text: big, notice: "exceeds the attachment size limit"},
		{name: "too many", text: strings.Repeat(path+"\n", maxAttachments+1), notice: "Choose up to four attachments at a time."},
	} {
		t.Run(test.name, func(t *testing.T) {
			h := openPage(t, "- Design\n")
			h.editAt("Design", 6)
			parent := h.a.editing
			h.tt.SetClipboard(test.text)
			h.tt.Key(ui.Cmd, ui.KeyV)
			want := "Design"
			if test.notice == "" {
				want += test.text
			}
			if got := h.input(); got != want || !strings.Contains(h.a.notice, test.notice) || len(parent.Children) != 0 {
				t.Fatalf("input %q, notice %q, added %d children", got, h.a.notice, len(parent.Children))
			}
		})
	}
}

func TestGroveSendsAnImagePastedIntoTheAgentRequest(t *testing.T) {
	h := dailyHarness(t, map[string]string{
		"pages/Design.md": "- TODO Sketch the toolbar\n  id:: " + agentTestAnchor + "\n  - \n",
	})
	a, s := h.a, h.a.daily
	fakeCodex(t, h)
	a.show(place{p: a.g.find("Design")})
	h.tt.Frame()
	_, parent := a.g.block(agentTestAnchor)
	request := parent.Children[0]
	a.edit(request, 0)
	h.tt.Frame()
	const prompt = "@agent Describe the fixture image."
	h.typeEach(prompt)
	source := webpPasteFixture(t)
	h.tt.SetClipboard(source)
	h.tt.Key(ui.Cmd, ui.KeyV)
	if s.active != "" || len(s.queue) != 0 || s.agentThreadAt(request.ID) != nil {
		t.Fatal("pasting the image submitted an agent run")
	}
	if got := h.input(); got != prompt {
		t.Fatalf("paste changed the request to %q", got)
	}
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	h.shown("↵ Send to @agent with 1 image")
	h.tt.Key(0, ui.KeyEnter)
	h.tt.Frame()
	finishFakeDaily(t, h)
	record := s.agentThreadAt(request.ID)
	if record == nil || record.Job.State != "Ready" || !record.Job.Delivered || len(record.Job.Agent.Images) != 1 {
		t.Fatalf("the provider did not receive the pasted image: %+v", record)
	}
}
