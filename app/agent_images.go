package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

const (
	imageProperty  = "grove-image"
	imageFolder    = "assets/grove-images"
	maxAgentImages = 4
	maxImageBytes  = 8 << 20
)

var imageName = regexp.MustCompile(`^[a-f0-9]{64}\.(png|jpg)$`)

type imageSelection struct {
	page   *pageState
	block  *core.Block
	result chan chosenImage
}

type chosenImage struct {
	file, asset string
	data        []byte
	thumb       *ui.Bitmap
	err         error
}

func imageData(f *os.File) ([]byte, string, error) {
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, "", errors.New("Choose a regular PNG or JPEG file.")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxImageBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxImageBytes {
		return nil, "", errors.New("Each image must be readable and no larger than 8 MB.")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "png" && format != "jpeg") ||
		cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 8192 || cfg.Height > 8192 ||
		int64(cfg.Width)*int64(cfg.Height) > 16_000_000 {
		return nil, "", errors.New("Choose a PNG or JPEG under 16 megapixels.")
	}
	ext := pick(format == "png", "png", "jpg")
	return data, fmt.Sprintf("%x.%s", sha256.Sum256(data), ext), nil
}

func readImageAsset(root *os.Root, name string) ([]byte, error) {
	if !imageName.MatchString(name) {
		return nil, errors.New("An image reference has an invalid filename.")
	}
	path := filepath.Join(imageFolder, name)
	info, err := root.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("An attached image is missing from this graph.")
	}
	f, err := root.Open(path)
	if err != nil {
		return nil, errors.New("An attached image is missing from this graph.")
	}
	defer f.Close()
	data, digest, err := imageData(f)
	if err != nil || digest != name {
		return nil, errors.New("An attached image changed. Attach it again before sending.")
	}
	return data, nil
}

func saveImageAsset(dir string, img chosenImage) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.MkdirAll(imageFolder, 0o700); err != nil {
		return err
	}
	name := filepath.Join(imageFolder, img.asset)
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, os.ErrExist) {
		_, err = readImageAsset(root, img.asset)
		return err
	}
	if err != nil {
		return err
	}
	_, err = f.Write(img.data)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		_ = root.Remove(name)
	}
	return err
}

func (a *app) chooseImage(r row) {
	if a.imageSelection != nil || a.pickImage == nil || r.p.doc.PathOf(r.b) == nil {
		return
	}
	done := make(chan chosenImage, 1)
	picker := a.pickImage
	a.imageSelection = &imageSelection{page: r.p, block: r.b, result: done}
	go func() {
		path := picker()
		if path == "" {
			done <- chosenImage{}
			return
		}
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			done <- chosenImage{err: errors.New("Choose a regular PNG or JPEG file.")}
			return
		}
		f, err := os.Open(path)
		if err != nil {
			done <- chosenImage{err: errors.New("Could not open the selected image.")}
			return
		}
		defer f.Close()
		data, asset, err := imageData(f)
		var thumb *ui.Bitmap
		if err == nil {
			thumb, err = ui.DecodeBitmapScaled(data, 480)
		}
		done <- chosenImage{file: filepath.Base(path), asset: asset, data: data, thumb: thumb, err: err}
	}()
}

func (a *app) imageSelectionTick(c *ui.Context) {
	selection := a.imageSelection
	if selection == nil {
		return
	}
	select {
	case img := <-selection.result:
		a.imageSelection = nil
		if img.err != nil {
			a.notice = img.err.Error()
			return
		}
		if img.asset == "" {
			return
		}
		p, parent := selection.page, selection.block
		if p.doc.PathOf(parent) == nil {
			a.notice = "The target block changed. Attach the image again."
			return
		}
		if err := saveImageAsset(a.dir, img); err != nil {
			a.notice = "Could not save the image in this graph."
			return
		}
		a.cacheImage(img.asset, img.thumb)
		prefix := "Image · "
		core.AppendBlock(p.doc, parent, prefix+trimRunes(img.file, 120), [2]string{imageProperty, img.asset})
		a.dailyEdit(p)
		if err := a.dailySave(p); err != nil {
			a.notice = "Could not save the attachment block."
		}
	default:
		c.After(100 * time.Millisecond)
	}
}

func (a *app) cacheImage(name string, thumb *ui.Bitmap) {
	if a.images == nil || len(a.images) >= 32 {
		a.images = make(map[string]*ui.Bitmap)
	}
	a.images[name] = thumb
}

func (a *app) imagePreview(c *ui.Context, b *core.Block) {
	name := property(b, imageProperty)
	if name == "" {
		return
	}
	thumb, seen := a.images[name]
	if !seen {
		if root, err := os.OpenRoot(a.dir); err == nil {
			if data, err := readImageAsset(root, name); err == nil {
				thumb, _ = ui.DecodeBitmapScaled(data, 480)
			}
			_ = root.Close()
		}
		a.cacheImage(name, thumb)
	}
	if thumb == nil {
		tsCaption.on(ui.Text(c, "Image unavailable")).TextColor(a.th.text2)
		return
	}
	w, h := ui.ImageSize(thumb)
	scale := min(float32(1), min(256/w, 144/h))
	ui.Image(c, thumb).Size(w*scale, h*scale).MaxWidthPercent(100).Fit(ui.Contain).Radius(6).Role(ui.RoleImage).Label(b.Content)
}

// A mention uses the image blocks attached to it or to its direct parent.
// Images on other features, or elsewhere in the graph, are never implicit inputs.
func mentionImages(r row) []string {
	var names []string
	for _, parent := range []*core.Block{r.parent, r.b} {
		if parent == nil {
			continue
		}
		for _, child := range parent.Children {
			if name := property(child, imageProperty); name != "" && !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	return names
}

func (b *codexBridge) imageInputs(names []string) ([]map[string]string, error) {
	if len(names) == 0 {
		return nil, nil
	}
	if len(names) > maxAgentImages {
		return nil, errors.New("Use up to four images per request.")
	}
	root, err := os.OpenRoot(b.imageRoot)
	if err != nil {
		return nil, errors.New("The graph’s image attachments are unavailable.")
	}
	defer root.Close()
	items := make([]map[string]string, 0, len(names))
	for i, name := range names {
		data, err := readImageAsset(root, name)
		if err != nil {
			return nil, err
		}
		path := filepath.Join(b.work, fmt.Sprintf("image-%d%s", i+1, filepath.Ext(name)))
		if err := os.WriteFile(path, data, 0o600); err != nil {
			return nil, errors.New("Could not stage the attached image.")
		}
		items = append(items, map[string]string{"type": "localImage", "path": path})
	}
	return items, nil
}

func imageSendLabel(target string, count int) string {
	if count == 0 {
		return target
	}
	return strings.TrimSpace(target) + " with " + plural(count, "image")
}
